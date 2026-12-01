// Package tosser runs the tosser as one job. Everything that wants mail
// processed asks here: a session that brought files, a semaphore (an
// editor asking for its mail to be sent), a scheduled task, the API.
// Requests while the tosser runs make it run once more afterwards, however
// many there are. Each run is announced (toss_started, toss_finished) with
// what it did, read from the tosser's report (motoss --json).
package tosser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"uncleeugene.kz/momail/config"
	"uncleeugene.kz/momail/logutil"
	"uncleeugene.kz/momail/monitor"
)

// ErrNotConfigured is returned when no tosser is configured.
var ErrNotConfigured = errors.New("no tosser is configured (tosser.command)")

var (
	mu      sync.Mutex
	current *runner // nil when not configured
)

type runner struct {
	cfg  config.Tosser
	kick chan struct{} // capacity 1

	mu      sync.Mutex
	reasons []string // asked for since the last run started
	running *monitor.TossRun
	last    *monitor.TossRun
}

// Start runs the tosser's queue until the returned function is called;
// that function waits for a running toss to finish.
func Start(cfg *config.Config) (shutdown func()) {
	if cfg.Tosser == nil || cfg.Tosser.Command == "" {
		mu.Lock()
		current = nil
		mu.Unlock()
		monitor.SetTosser(monitor.TosserStatus{})
		return func() {}
	}
	r := &runner{cfg: *cfg.Tosser, kick: make(chan struct{}, 1)}
	// Keep the last run across a configuration reload.
	mu.Lock()
	if current != nil {
		current.mu.Lock()
		r.last = current.last
		current.mu.Unlock()
	}
	current = r
	mu.Unlock()
	r.publishState()

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		r.loop(stop)
	}()
	if r.cfg.AfterSession {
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
					if s, ok := ev.Data.(monitor.SessionInfo); ok && s.FilesReceived > 0 {
						r.request("session with " + s.Remote)
					}
				}
			}
		}()
	}
	log.Println(logutil.Debug("Tosser: '%s'", r.cfg.Command))
	return func() {
		close(stop)
		wg.Wait()
	}
}

// Request asks for the tosser to run; reason says what asks. It returns at
// once: the run is announced through events and /api/status.
func Request(reason string) error {
	mu.Lock()
	r := current
	mu.Unlock()
	if r == nil {
		return ErrNotConfigured
	}
	r.request(reason)
	return nil
}

// Status is the tosser's state.
func Status() monitor.TosserStatus {
	mu.Lock()
	r := current
	mu.Unlock()
	if r == nil {
		return monitor.TosserStatus{}
	}
	return r.status()
}

func (r *runner) request(reason string) {
	r.mu.Lock()
	r.reasons = append(r.reasons, reason)
	r.mu.Unlock()
	select {
	case r.kick <- struct{}{}:
	default:
	}
	r.publishState()
}

func (r *runner) status() monitor.TosserStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return monitor.TosserStatus{Configured: true, Running: r.running, Pending: r.running != nil && len(r.reasons) > 0, Last: r.last}
}

func (r *runner) publishState() { monitor.SetTosser(r.status()) }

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

func (r *runner) run(reason string) {
	run := &monitor.TossRun{Reason: reason, Started: time.Now()}
	r.mu.Lock()
	r.running = run
	r.mu.Unlock()
	r.publishState()
	monitor.Publish(monitor.EventTossStarted, *run)
	log.Println(logutil.Info("Tosser: running (%s)", reason))

	var stdout, stderr bytes.Buffer
	cmd := shell(r.cfg.Command)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	done := time.Now()
	run.Finished = &done
	run.OK = err == nil
	if rep, sum, ok := readReport(stdout.Bytes()); ok {
		run.Report, run.Summary = rep, sum
		if okField, has := rep["ok"].(bool); has && !okField {
			run.OK = false
		}
		if e, _ := rep["error"].(string); e != "" {
			run.Error = e
		}
	}
	if err != nil && run.Error == "" {
		run.Error = strings.TrimSpace(lastLines(stderr.String(), 3))
		if run.Error == "" {
			run.Error = err.Error()
		} else {
			run.Error = err.Error() + ": " + run.Error
		}
	}

	r.mu.Lock()
	r.running, r.last = nil, run
	r.mu.Unlock()
	r.publishState()
	monitor.Publish(monitor.EventTossFinished, *run)
	took := done.Sub(run.Started).Round(time.Millisecond)
	if run.OK {
		msg := "Tosser: done in " + took.String()
		if s := run.Summary; s != nil {
			msg += fmt.Sprintf(": %d packets, %d messages stored, %d exported", s.Packets, s.Stored, s.Exported)
		}
		log.Println(logutil.Success("%s", msg))
	} else {
		log.Println(logutil.Error("Tosser failed after %s: %s", took, run.Error))
	}
}

// readReport reads the tosser's report (motoss --json) and sums it up.
func readReport(out []byte) (map[string]any, *monitor.TossSummary, bool) {
	out = bytes.TrimSpace(out)
	if len(out) == 0 || out[0] != '{' {
		return nil, nil, false
	}
	var rep map[string]any
	if json.Unmarshal(out, &rep) != nil {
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
	return strings.Join(lines, "\n")
}

// shell runs a command the way triggers and tasks do.
func shell(cmd string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/C", cmd)
	}
	return exec.Command("sh", "-c", cmd)
}
