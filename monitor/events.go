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
	EventTossStarted    = "toss_started"    // Data: TossRun
	EventTossFinished   = "toss_finished"   // Data: TossRun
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

// TossRun is one run of the tosser.
type TossRun struct {
	// Reason says what asked for it: "API", "session with 2:5083/444",
	// "semaphore ...", "task".
	Reason   string     `json:"reason"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished,omitempty"`
	OK       bool       `json:"ok"`
	Error    string     `json:"error,omitempty"`
	// Summary adds up the report's steps; Report is the tosser's own
	// (motoss --json), when it gave one.
	Summary *TossSummary `json:"summary,omitempty"`
	Report  any          `json:"report,omitempty"`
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
	tosserMu sync.Mutex
	tosser   TosserStatus
)

// SetTosser records the tosser's state for /api/status.
func SetTosser(st TosserStatus) {
	tosserMu.Lock()
	tosser = st
	tosserMu.Unlock()
	notify()
}

func tosserStatus() TosserStatus {
	tosserMu.Lock()
	defer tosserMu.Unlock()
	return tosser
}
