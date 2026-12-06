package monitor

import (
	"fmt"
	"sync"
	"time"
)

// SessionInfo represents the state of a single BinkP session, running or
// finished.
type SessionInfo struct {
	ID          string    `json:"id"`
	Remote      string    `json:"remote"`
	Direction   string    `json:"direction"` // "IN" or "OUT"
	State       string    `json:"state"`     // "Handshake", "Receiving", "Sending", "Finished", "Error"
	CurrentFile string    `json:"current_file"`
	FilePos     int64     `json:"file_pos"`
	FileSize    int64     `json:"file_size"`
	StartedAt   time.Time `json:"started_at"`
	EndTime     time.Time `json:"end_time,omitempty"`

	// Error is why the session failed; empty when it did not.
	Error string `json:"error,omitempty"`
	// Secure is true when the session was authenticated by password.
	Secure bool `json:"secure"`
	// TLS describes the session's TLS ("TLS 1.3, pinned"); empty for a
	// plain session.
	TLS           string `json:"tls,omitempty"`
	FilesSent     int    `json:"files_sent"`
	BytesSent     int64  `json:"bytes_sent"`
	FilesReceived int    `json:"files_received"`
	BytesReceived int64  `json:"bytes_received"`
	// Imported marks sessions taken over from the session log, which does
	// not record security or error reasons.
	Imported bool `json:"imported,omitempty"`
}

// Failed reports whether a finished session ended in an error.
func (s SessionInfo) Failed() bool {
	return s.State == "Error" || s.State == "Busy" || s.Error != ""
}

// QueueEntry represents a node in the outbound queue.
type QueueEntry struct {
	Address      string `json:"address"`
	Flavor       string `json:"flavor"`        // "Crash", "Normal", "Direct", "Hold"
	Files        int    `json:"files"`         // Number of files in the flow file
	NetmailSize  int64  `json:"netmail_size"`  // Total size of netmail bundles
	EchomailSize int64  `json:"echomail_size"` // Total size of echomail bundles
	IsSuspended  bool   `json:"is_suspended"`  // Whether the node is suspended
	IsBusy       bool   `json:"is_busy"`       // Whether the node is busy

	// SuspendedUntil is when a suspension expires, if suspended.
	SuspendedUntil *time.Time `json:"suspended_until,omitempty"`
	// SuspendReason is what suspended the node (from the .hld file).
	SuspendReason string `json:"suspend_reason,omitempty"`
}

// AppStatus represents the global state of the mailer.
type AppStatus struct {
	Address        string                 `json:"address"`
	Version        string                 `json:"version"`
	Uptime         string                 `json:"uptime"`
	StartedAt      time.Time              `json:"started_at"`
	Sessions       map[string]SessionInfo `json:"sessions"`
	RecentSessions []SessionInfo          `json:"recent_sessions"`
	NextScanIn     int                    `json:"next_scan_in"`
	NextScanAt     *time.Time             `json:"next_scan_at,omitempty"`
	Muted          bool                   `json:"muted"`
	OutboundQueue  []QueueEntry           `json:"outbound_queue"`
	// Nodes holds per-node results, keyed by address, for the nodes in the
	// queue and the configured links.
	Nodes map[string]NodeStat `json:"nodes"`
	// Tosser is the tosser's state (the "toss" job), if one is configured.
	Tosser TosserStatus `json:"tosser"`
	// Jobs are the configured jobs and their state, by name.
	Jobs map[string]JobStatus `json:"jobs"`
}

// recentInStatus is how many finished sessions /api/status carries.
const recentInStatus = 20

// OutboundQueue manages the list of nodes waiting to be polled.
type OutboundQueue struct {
	items []QueueEntry
	mu    sync.RWMutex
}

func (q *OutboundQueue) Set(items []QueueEntry) {
	q.mu.Lock()
	q.items = items
	q.mu.Unlock()
	notify()
}

func (q *OutboundQueue) Get() []QueueEntry {
	q.mu.RLock()
	defer q.mu.RUnlock()
	items := make([]QueueEntry, len(q.items))
	copy(items, q.items)
	return items
}

var (
	mu          sync.RWMutex
	sessions    = make(map[string]SessionInfo)
	startTime   = time.Now()
	nextScan    time.Time
	nodeAddress string
	appVersion  string
	isMuted     bool
	history     []SessionInfo // newest first, at most historyInMemory
	Queue       = &OutboundQueue{}

	changeMu sync.Mutex
	changed  = make(chan struct{})
)

// Changed returns a channel that is closed at the next change of the state
// GetStatus reports. Call it again after it fires to wait for the next one.
func Changed() <-chan struct{} {
	changeMu.Lock()
	defer changeMu.Unlock()
	return changed
}

func notify() {
	changeMu.Lock()
	close(changed)
	changed = make(chan struct{})
	changeMu.Unlock()
}

// SetNodeAddress sets the node address for monitoring.
func SetNodeAddress(addr string) {
	mu.Lock()
	nodeAddress = addr
	mu.Unlock()
	notify()
}

// SetVersion sets the application version reported in the status.
func SetVersion(version string) {
	mu.Lock()
	appVersion = version
	mu.Unlock()
	notify()
}

// SetMuted updates the muted state of the mailer.
func SetMuted(muted bool) {
	mu.Lock()
	isMuted = muted
	mu.Unlock()
	notify()
}

// IsMuted returns the current muted state.
func IsMuted() bool {
	mu.RLock()
	defer mu.RUnlock()
	return isMuted
}

// SetNextScan updates the time of the next scheduled scan.
func SetNextScan(t time.Time) {
	mu.Lock()
	nextScan = t
	mu.Unlock()
	notify()
}

// RegisterSession adds or updates a session in the monitor.
func RegisterSession(id string, info SessionInfo) {
	mu.Lock()
	_, known := sessions[id]
	sessions[id] = info
	mu.Unlock()
	notify()
	if !known {
		Publish(EventSessionStarted, info)
	}
}

// UnregisterSession removes a finished session and records it in the history.
func UnregisterSession(id string) {
	mu.Lock()
	s, ok := sessions[id]
	if ok {
		delete(sessions, id)
	}
	mu.Unlock()
	if ok {
		if s.EndTime.IsZero() {
			s.EndTime = time.Now()
		}
		recordHistory(s)
		Publish(EventSessionEnded, s)
	}
}

// RecordDialFailure records an outgoing call that failed before a session
// started (connection refused, timeout, ...), so it shows up in the history
// and in the node's results like a failed session.
func RecordDialFailure(remote string, started time.Time, err error) {
	s := SessionInfo{
		ID:        fmt.Sprintf("dial-%s-%d", remote, started.UnixNano()),
		Remote:    remote,
		Direction: "OUT",
		State:     "Error",
		StartedAt: started,
		EndTime:   time.Now(),
		Error:     err.Error(),
	}
	recordHistory(s)
	// A call that failed before its session started ends here.
	Publish(EventSessionEnded, s)
}

// HasActiveSessions checks if there are any active sessions.
func HasActiveSessions() bool {
	mu.RLock()
	defer mu.RUnlock()
	return len(sessions) > 0
}

// IsNodeActive checks if there is an active session for the given address.
func IsNodeActive(addr string) bool {
	mu.RLock()
	defer mu.RUnlock()
	for _, s := range sessions {
		if s.Remote == addr {
			return true
		}
	}
	return false
}

// UpdateProgress is a helper to update just the file progress of a session.
func UpdateProgress(id string, state, file string, pos, size int64) {
	mu.Lock()
	if s, ok := sessions[id]; ok {
		s.State = state
		s.CurrentFile = file
		s.FilePos = pos
		s.FileSize = size
		sessions[id] = s
	}
	mu.Unlock()
	notify()
}

// GetStatus returns a snapshot of the current application state.
func GetStatus() AppStatus {
	queueCopy := Queue.Get()

	mu.RLock()
	sessionsCopy := make(map[string]SessionInfo, len(sessions))
	for k, v := range sessions {
		sessionsCopy[k] = v
	}
	n := len(history)
	if n > recentInStatus {
		n = recentInStatus
	}
	historyCopy := make([]SessionInfo, n)
	copy(historyCopy, history[:n])

	var nextScanIn int
	var nextScanAt *time.Time
	if !nextScan.IsZero() {
		t := nextScan
		nextScanAt = &t
		if d := time.Until(nextScan); d > 0 {
			nextScanIn = int(d.Seconds())
		}
	}

	duration := time.Since(startTime).Round(time.Second)
	uptimeStr := fmt.Sprintf("%02d:%02d:%02d", int(duration.Hours()), int(duration.Minutes())%60, int(duration.Seconds())%60)

	status := AppStatus{
		Address:        nodeAddress,
		Version:        appVersion,
		Uptime:         uptimeStr,
		StartedAt:      startTime,
		Sessions:       sessionsCopy,
		RecentSessions: historyCopy,
		NextScanIn:     nextScanIn,
		NextScanAt:     nextScanAt,
		Muted:          isMuted,
		OutboundQueue:  queueCopy,
	}
	mu.RUnlock()

	status.Nodes = nodeStatsFor(queueCopy)
	status.Tosser = tosserStatus()
	status.Jobs = jobsStatus()
	return status
}
