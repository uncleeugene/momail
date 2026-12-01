package monitor

import (
	"sync"
	"time"
)

// Event is something that happened, for programs that follow the mailer
// (GET /api/stream): sessions starting and ending, the tosser running.
type Event struct {
	Type string    `json:"type"`
	Time time.Time `json:"time"`
	Data any       `json:"data"`
}

// Event types.
const (
	EventSessionStarted = "session_started" // Data: SessionInfo
	EventSessionEnded   = "session_ended"   // Data: SessionInfo
	EventTossStarted    = "toss_started"    // Data: JobRun of the "toss" job
	EventTossFinished   = "toss_finished"   // Data: JobRun of the "toss" job
	EventJobStarted     = "job_started"     // Data: JobRun
	EventJobFinished    = "job_finished"    // Data: JobRun
)

var (
	subsMu sync.Mutex
	subs   = map[chan Event]struct{}{}
)

// Subscribe returns a channel of events. Unsubscribe it when done. A
// subscriber that falls behind misses events rather than slowing the rest.
func Subscribe() chan Event {
	ch := make(chan Event, 32)
	subsMu.Lock()
	subs[ch] = struct{}{}
	subsMu.Unlock()
	return ch
}

// Unsubscribe stops events to ch.
func Unsubscribe(ch chan Event) {
	subsMu.Lock()
	delete(subs, ch)
	subsMu.Unlock()
}

// Publish sends an event to every subscriber.
func Publish(typ string, data any) {
	ev := Event{Type: typ, Time: time.Now(), Data: data}
	subsMu.Lock()
	defer subsMu.Unlock()
	for ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// JobRun is one run of a job.
type JobRun struct {
	// Job is the job's name ("toss" for the tosser).
	Job string `json:"job"`
	// Reason says what asked for it: "API", "session with 2:5083/444",
	// "semaphore ...", "task".
	Reason   string     `json:"reason"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished,omitempty"`
	OK       bool       `json:"ok"`
	Error    string     `json:"error,omitempty"`
	// ExitCode is the command's exit status.
	ExitCode int `json:"exit_code"`
	// Output is the last lines the command wrote (its report aside).
	Output string `json:"output,omitempty"`
	// Summary adds up the report's steps; Report is the tosser's own
	// (motoss --json), when it gave one.
	Summary *TossSummary `json:"summary,omitempty"`
	Report  any          `json:"report,omitempty"`
}

// TossRun is a run of the tosser: the "toss" job.
type TossRun = JobRun

// JobStatus is a job's state, in /api/status.
type JobStatus struct {
	Command      string  `json:"command"`
	AfterSession bool    `json:"after_session"`
	Running      *JobRun `json:"running,omitempty"`
	// Pending is true when another run was asked for during this one.
	Pending bool    `json:"pending"`
	Last    *JobRun `json:"last,omitempty"`
}

// TossSummary is what a toss did, in brief.
type TossSummary struct {
	Packets  int `json:"packets"`
	Stored   int `json:"stored"`   // messages stored in the base
	Exported int `json:"exported"` // messages written here and sent
	Bad      int `json:"bad"`
	Dupes    int `json:"dupes"`
	// Areas counts messages stored per area.
	Areas map[string]int `json:"areas,omitempty"`
	// Problems lists packets set aside, busy links and warnings.
	Problems []string `json:"problems,omitempty"`
}

// TosserStatus is the tosser's state, in /api/status.
type TosserStatus struct {
	Configured bool     `json:"configured"`
	Running    *TossRun `json:"running,omitempty"`
	// Pending is true when another run was asked for during this one.
	Pending bool     `json:"pending"`
	Last    *TossRun `json:"last,omitempty"`
}

var (
	jobsMu sync.Mutex
	jobs   = map[string]JobStatus{}
)

// SetJobs records the jobs' state for /api/status.
func SetJobs(st map[string]JobStatus) {
	jobsMu.Lock()
	jobs = st
	jobsMu.Unlock()
	notify()
}

func jobsStatus() map[string]JobStatus {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	out := make(map[string]JobStatus, len(jobs))
	for k, v := range jobs {
		out[k] = v
	}
	return out
}

// tosserStatus is the "toss" job's state, as /api/status has carried it
// since before there were other jobs.
func tosserStatus() TosserStatus {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	j, ok := jobs["toss"]
	if !ok {
		return TosserStatus{}
	}
	return TosserStatus{Configured: true, Running: j.Running, Pending: j.Pending, Last: j.Last}
}
