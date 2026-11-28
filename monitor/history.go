package monitor

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NodeStat summarises the sessions with one node.
type NodeStat struct {
	Address     string     `json:"address"`
	Sessions    int        `json:"sessions"`
	LastSuccess *time.Time `json:"last_success,omitempty"`
	LastFailure *time.Time `json:"last_failure,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	// FailedInARow counts failed sessions and calls since the last success.
	FailedInARow int `json:"failed_in_a_row"`
	// LastSecure is whether the last successful session was password-protected.
	LastSecure bool `json:"last_secure"`
}

// DayStat holds the traffic of one calendar day (local time).
type DayStat struct {
	Date     string `json:"date"` // YYYY-MM-DD
	Sessions int    `json:"sessions"`
	Failed   int    `json:"failed"`
	FilesIn  int    `json:"files_in"`
	FilesOut int    `json:"files_out"`
	BytesIn  int64  `json:"bytes_in"`
	BytesOut int64  `json:"bytes_out"`
}

const (
	// historyInMemory is how many finished sessions are kept for /api/sessions.
	historyInMemory = 1000
	// HistoryKeepDays is how long the history file keeps sessions.
	HistoryKeepDays = 90
)

var (
	histPath   string
	histFileMu sync.Mutex
	nodeStats  = make(map[string]*NodeStat)
	daily      = make(map[string]*DayStat)
)

// recordHistory adds a finished session to the history, the statistics and
// the history file.
func recordHistory(s SessionInfo) {
	mu.Lock()
	history = append([]SessionInfo{s}, history...)
	if len(history) > historyInMemory {
		history = history[:historyInMemory]
	}
	account(s)
	path := histPath
	mu.Unlock()

	if path != "" {
		appendHistoryFile(path, s)
	}
	notify()
}

// account updates the daily and per-node statistics. Callers hold mu and
// pass sessions in the order they ended.
func account(s SessionInfo) {
	day := s.StartedAt.Local().Format("2006-01-02")
	d := daily[day]
	if d == nil {
		d = &DayStat{Date: day}
		daily[day] = d
	}
	d.Sessions++
	if s.Failed() {
		d.Failed++
	}
	d.FilesIn += s.FilesReceived
	d.FilesOut += s.FilesSent
	d.BytesIn += s.BytesReceived
	d.BytesOut += s.BytesSent

	if s.Remote == "" || s.Remote == "unknown" || strings.Contains(s.Remote, "]:") || strings.Count(s.Remote, ":") != 1 {
		return // not an FTN address (e.g. an IP:port of a caller that never sent M_ADR)
	}
	n := nodeStats[s.Remote]
	if n == nil {
		n = &NodeStat{Address: s.Remote}
		nodeStats[s.Remote] = n
	}
	n.Sessions++
	end := s.EndTime
	if end.IsZero() {
		end = s.StartedAt
	}
	if s.Failed() {
		n.LastFailure = &end
		n.LastError = s.Error
		if n.LastError == "" {
			n.LastError = s.State
		}
		n.FailedInARow++
	} else {
		n.LastSuccess = &end
		n.LastSecure = s.Secure && !s.Imported
		n.FailedInARow = 0
	}
}

func appendHistoryFile(path string, s SessionInfo) {
	histFileMu.Lock()
	defer histFileMu.Unlock()
	line, err := json.Marshal(s)
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(line, '\n'))
}

// LoadHistory restores the session history and statistics from path, a file
// of one JSON session per line, and keeps appending finished sessions to it.
// If path does not exist yet it is seeded from the session log, so traffic
// statistics start with what the log already holds (without error reasons,
// which the session log does not record). Sessions older than
// HistoryKeepDays are dropped from the file. An empty path keeps the history
// in memory only.
func LoadHistory(path, sessionLog string) error {
	mu.Lock()
	histPath = ""
	history = nil
	nodeStats = make(map[string]*NodeStat)
	daily = make(map[string]*DayStat)
	mu.Unlock()
	if path == "" {
		return nil
	}

	histFileMu.Lock()
	defer histFileMu.Unlock()

	var entries []SessionInfo
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if sessionLog != "" {
			entries = parseSessionLog(sessionLog)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := writeHistoryFile(path, entries); err != nil {
			return err
		}
	} else {
		var dropped bool
		entries, dropped, err = readHistoryFile(path)
		if err != nil {
			return err
		}
		if dropped {
			if err := writeHistoryFile(path, entries); err != nil {
				return err
			}
		}
	}

	sort.SliceStable(entries, func(i, j int) bool { return endOf(entries[i]).Before(endOf(entries[j])) })

	mu.Lock()
	for _, s := range entries {
		account(s)
	}
	start := 0
	if len(entries) > historyInMemory {
		start = len(entries) - historyInMemory
	}
	for i := len(entries) - 1; i >= start; i-- {
		history = append(history, entries[i])
	}
	histPath = path
	mu.Unlock()
	notify()
	return nil
}

func endOf(s SessionInfo) time.Time {
	if !s.EndTime.IsZero() {
		return s.EndTime
	}
	return s.StartedAt
}

func readHistoryFile(path string) (entries []SessionInfo, dropped bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	cutoff := time.Now().AddDate(0, 0, -HistoryKeepDays)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var s SessionInfo
		if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
			dropped = true // damaged line, e.g. from a crash mid-write
			continue
		}
		if endOf(s).Before(cutoff) {
			dropped = true
			continue
		}
		entries = append(entries, s)
	}
	return entries, dropped, sc.Err()
}

func writeHistoryFile(path string, entries []SessionInfo) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	for _, s := range entries {
		if err := enc.Encode(s); err != nil {
			f.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	f.Close()
	return os.Rename(tmp, path)
}

// sessionLogLine matches the session log written by binkp.Session.logSummary,
// e.g. "2026/02/20 19:37:47 SESSION IN 2:5083/85.1 OK R:0/0 S:0/0 Time:1ms".
var sessionLogLine = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}) SESSION (\w+) (\S+) (\w+) R:(\d+)/(\d+) S:(\d+)/(\d+) Time:(\S+)$`)

func parseSessionLog(path string) []SessionInfo {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cutoff := time.Now().AddDate(0, 0, -HistoryKeepDays)
	var out []SessionInfo
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := sessionLogLine.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		end, err := time.ParseInLocation("2006/01/02 15:04:05", m[1], time.Local)
		if err != nil || end.Before(cutoff) {
			continue
		}
		dur, _ := time.ParseDuration(m[9])
		atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
		atoi64 := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
		s := SessionInfo{
			ID:            fmt.Sprintf("log-%d-%d", end.Unix(), len(out)),
			Remote:        m[3],
			Direction:     m[2],
			State:         "Finished",
			StartedAt:     end.Add(-dur),
			EndTime:       end,
			FilesReceived: atoi(m[5]),
			BytesReceived: atoi64(m[6]),
			FilesSent:     atoi(m[7]),
			BytesSent:     atoi64(m[8]),
			Imported:      true,
		}
		if m[4] != "OK" {
			s.State = "Error"
			s.Error = "failed (from session log; reason not recorded)"
		}
		out = append(out, s)
	}
	return out
}

// Sessions returns finished sessions, newest first, from the most recent
// historyInMemory: the page [offset, offset+limit) of those matching the
// filters, and how many match in total.
func Sessions(offset, limit int, remote string, failedOnly bool) ([]SessionInfo, int) {
	mu.RLock()
	defer mu.RUnlock()
	var matched []SessionInfo
	for _, s := range history {
		if remote != "" && s.Remote != remote {
			continue
		}
		if failedOnly && !s.Failed() {
			continue
		}
		matched = append(matched, s)
	}
	total := len(matched)
	if offset >= total {
		return []SessionInfo{}, total
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	page := make([]SessionInfo, end-offset)
	copy(page, matched[offset:end])
	return page, total
}

// DailyStats returns one entry per day for the last `days` days, oldest
// first, with zeros for days without sessions.
func DailyStats(days int) []DayStat {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]DayStat, 0, days)
	today := time.Now()
	for i := days - 1; i >= 0; i-- {
		key := today.AddDate(0, 0, -i).Format("2006-01-02")
		if d, ok := daily[key]; ok {
			out = append(out, *d)
		} else {
			out = append(out, DayStat{Date: key})
		}
	}
	return out
}

// RecentResults counts the sessions and calls that ended within `within`,
// and how many of them failed.
func RecentResults(within time.Duration) (total, failed int) {
	mu.RLock()
	defer mu.RUnlock()
	cutoff := time.Now().Add(-within)
	for _, s := range history { // newest first
		if endOf(s).Before(cutoff) {
			break
		}
		total++
		if s.Failed() {
			failed++
		}
	}
	return total, failed
}

// NodeStatOf returns the statistics for one node.
func NodeStatOf(addr string) (NodeStat, bool) {
	mu.RLock()
	defer mu.RUnlock()
	n, ok := nodeStats[addr]
	if !ok {
		return NodeStat{Address: addr}, false
	}
	return *n, true
}

// nodeStatsFor returns the statistics of the queued nodes.
func nodeStatsFor(queue []QueueEntry) map[string]NodeStat {
	mu.RLock()
	defer mu.RUnlock()
	out := make(map[string]NodeStat, len(queue))
	for _, q := range queue {
		if n, ok := nodeStats[q.Address]; ok {
			out[q.Address] = *n
		}
	}
	return out
}
