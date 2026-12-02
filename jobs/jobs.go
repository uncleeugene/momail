// Package jobs runs commands as named jobs. The API, semaphores, tasks and
// triggers start them by name; a job may also run after every session that
// received files. One run at a time per job: requests while it runs make it
// run once more afterwards, however many there are. Each run is announced
// (job_started, job_finished; for the "toss" job also toss_started,
// toss_finished, as before there were other jobs) with its result. A job
// that prints motoss's --json report is summed up (messages stored,
// exported, problems).
package jobs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/logutil"
	"github.com/uncleeugene/momail/monitor"
)

// ErrUnknown is returned for a job that is not configured.
var ErrUnknown = errors.New("no such job")

var (
	mu      sync.Mutex
	runners = map[string]*runner{}
	// last keeps the last run of each job across configuration reloads.
	lastRuns = map[string]*monitor.JobRun{}
)

type runner struct {
	name string
	cfg  config.Job
	kick chan struct{} // capacity 1

	mu      sync.Mutex
	reasons []string // asked for since the last run started
	running *monitor.JobRun
	last    *monitor.JobRun
}

// Start runs the configured jobs' queues until the returned function is
// called; that function waits for running jobs to finish.
func Start(cfg *config.Config) (shutdown func()) {
	stop := make(chan struct{})
	var wg sync.WaitGroup

	mu.Lock()
	for name, r := range runners {
		r.mu.Lock()
		if r.last != nil {
			lastRuns[name] = r.last
		}
		r.mu.Unlock()
	}
	runners = map[string]*runner{}
	afterSession := false
	for name, j := range cfg.Jobs {
		r := &runner{name: name, cfg: *j, kick: make(chan struct{}, 1), last: lastRuns[name]}
		runners[name] = r
		afterSession = afterSession || j.AfterSession
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.loop(stop)
		}()
		log.Println(logutil.Debug("Job %s: '%s'", name, j.Command))
	}
	mu.Unlock()
	publishState()

	if afterSession {
		events := monitor.Subscribe()
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer monitor.Unsubscribe(events)
			for {
				select {
				case <-stop:
					return
				case ev := <-events:
					if ev.Type != monitor.EventSessionEnded {
						continue
					}
					s, ok := ev.Data.(monitor.SessionInfo)
					if !ok || s.FilesReceived == 0 {
						continue
					}
					mu.Lock()
					var names []string
					for name, r := range runners {
						if r.cfg.AfterSession {
							names = append(names, name)
						}
					}
					mu.Unlock()
					for _, name := range names {
						Request(name, "session with "+s.Remote)
					}
				}
			}
		}()
	}
	return func() {
		close(stop)
		wg.Wait()
	}
}

// Request asks for a job to run; reason says what asks. It returns at
// once: the run is announced through events and /api/status.
func Request(name, reason string) error {
	mu.Lock()
	r := runners[name]
	mu.Unlock()
	if r == nil {
		if name == config.TossJob {
			return fmt.Errorf("%w: no tosser is configured (tosser, or jobs.%s)", ErrUnknown, config.TossJob)
		}
		return fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	r.mu.Lock()
	r.reasons = append(r.reasons, reason)
	r.mu.Unlock()
	select {
	case r.kick <- struct{}{}:
	default:
	}
	publishState()
	return nil
}

// Status is every job's state, by name.
func Status() map[string]monitor.JobStatus {
	mu.Lock()
	defer mu.Unlock()
	out := make(map[string]monitor.JobStatus, len(runners))
	for name, r := range runners {
		out[name] = r.status()
	}
	return out
}

// Names lists the configured jobs.
func Names() []string {
	mu.Lock()
	defer mu.Unlock()
	var out []string
	for name := range runners {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (r *runner) status() monitor.JobStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return monitor.JobStatus{Command: r.cfg.Command, AfterSession: r.cfg.AfterSession,
		Running: r.running, Pending: r.running != nil && len(r.reasons) > 0, Last: r.last}
}

func publishState() { monitor.SetJobs(Status()) }

func (r *runner) loop(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-r.kick:
		}
		r.mu.Lock()
		reasons := r.reasons
		r.reasons = nil
		r.mu.Unlock()
		if len(reasons) == 0 {
			continue
		}
		r.run(describe(reasons))
	}
}

// describe says what asked for a run, folding repeated requests.
func describe(reasons []string) string {
	seen := map[string]bool{}
	var out []string
	for _, s := range reasons {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

// announce publishes a job event, and the tosser's own for the "toss" job.
func (r *runner) announce(started bool, run monitor.JobRun) {
	if started {
		monitor.Publish(monitor.EventJobStarted, run)
		if r.name == config.TossJob {
			monitor.Publish(monitor.EventTossStarted, run)
		}
		return
	}
	monitor.Publish(monitor.EventJobFinished, run)
	if r.name == config.TossJob {
		monitor.Publish(monitor.EventTossFinished, run)
	}
}

func (r *runner) run(reason string) {
	run := &monitor.JobRun{Job: r.name, Reason: reason, Started: time.Now()}
	r.mu.Lock()
	r.running = run
	r.mu.Unlock()
	publishState()
	r.announce(true, *run)
	log.Println(logutil.Info("Job %s: running (%s)", r.name, reason))

	var stdout, stderr bytes.Buffer
	cmd := shell(r.cfg.Command)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	done := time.Now()
	run.Finished = &done
	run.OK = err == nil
	if cmd.ProcessState != nil {
		run.ExitCode = cmd.ProcessState.ExitCode()
	}
	output := stderr.String()
	if rep, sum, ok := readReport(stdout.Bytes()); ok {
		run.Report, run.Summary = rep, sum
		if okField, has := rep["ok"].(bool); has && !okField {
			run.OK = false
		}
		if e, _ := rep["error"].(string); e != "" {
			run.Error = e
		}
	} else if s := strings.TrimSpace(stdout.String()); s != "" {
		output = s + "\n" + output
	}
	run.Output = lastLines(output, 10)
	if err != nil && run.Error == "" {
		if tail := lastLines(stderr.String(), 3); tail != "" {
			run.Error = err.Error() + ": " + tail
		} else {
			run.Error = err.Error()
		}
	}

	r.mu.Lock()
	r.running, r.last = nil, run
	r.mu.Unlock()
	publishState()
	r.announce(false, *run)
	took := done.Sub(run.Started).Round(time.Millisecond)
	if run.OK {
		msg := fmt.Sprintf("Job %s: done in %s", r.name, took)
		if s := run.Summary; s != nil {
			msg += fmt.Sprintf(": %d packets, %d messages stored, %d exported", s.Packets, s.Stored, s.Exported)
		}
		log.Println(logutil.Success("%s", msg))
	} else {
		log.Println(logutil.Error("Job %s failed after %s: %s", r.name, took, run.Error))
	}
}

// readReport reads a tosser's report (motoss --json) and sums it up.
func readReport(out []byte) (map[string]any, *monitor.TossSummary, bool) {
	out = bytes.TrimSpace(out)
	if len(out) == 0 || out[0] != '{' {
		return nil, nil, false
	}
	var rep map[string]any
	if json.Unmarshal(out, &rep) != nil {
		return nil, nil, false
	}
	if _, isReport := rep["steps"]; !isReport {
		return nil, nil, false
	}
	var steps struct {
		Steps []struct {
			Packets  int      `json:"packets"`
			Stored   int      `json:"stored"`
			Exported int      `json:"exported"`
			Bad      int      `json:"bad"`
			Dupes    int      `json:"dupes"`
			Error    string   `json:"error"`
			Rejected []string `json:"rejected"`
			Waiting  []string `json:"waiting"`
			Warnings []string `json:"warnings"`
			Areas    map[string]struct {
				Received int `json:"received"`
			} `json:"areas"`
		} `json:"steps"`
	}
	json.Unmarshal(out, &steps)
	sum := &monitor.TossSummary{}
	for _, s := range steps.Steps {
		sum.Packets += s.Packets
		sum.Stored += s.Stored
		sum.Exported += s.Exported
		sum.Bad += s.Bad
		sum.Dupes += s.Dupes
		for tag, a := range s.Areas {
			if a.Received > 0 {
				if sum.Areas == nil {
					sum.Areas = map[string]int{}
				}
				sum.Areas[tag] += a.Received
			}
		}
		sum.Problems = append(sum.Problems, s.Rejected...)
		for _, w := range s.Waiting {
			sum.Problems = append(sum.Problems, w+" is busy; its mail waits")
		}
		sum.Problems = append(sum.Problems, s.Warnings...)
		if s.Error != "" {
			sum.Problems = append(sum.Problems, s.Error)
		}
	}
	return rep, sum, true
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// shell runs a command the way triggers and tasks do.
func shell(cmd string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/C", cmd)
	}
	return exec.Command("sh", "-c", cmd)
}
