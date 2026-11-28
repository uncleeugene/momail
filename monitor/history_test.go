package monitor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHistoryPersistsAndSeedsFromSessionLog(t *testing.T) {
	dir := t.TempDir()
	sessLog := filepath.Join(dir, "session.log")
	now := time.Now()
	line := func(ago time.Duration, rest string) string {
		return now.Add(-ago).Format("2006/01/02 15:04:05") + " SESSION " + rest + "\n"
	}
	os.WriteFile(sessLog, []byte(
		line(200*24*time.Hour, "OUT 2:5020/2 OK R:1/1 S:1/1 Time:1s")+ // older than 90 days: dropped
			line(2*time.Hour, "OUT 2:5020/2 OK R:2/2048 S:1/100 Time:3.5s")+
			line(time.Hour, "IN 2:5020/3 ERR R:0/0 S:0/0 Time:120ms")+
			"garbage line\n"), 0644)
	hist := filepath.Join(dir, "sessions.jsonl")

	if err := LoadHistory(hist, sessLog); err != nil {
		t.Fatal(err)
	}
	items, total := Sessions(0, 10, "", false)
	if total != 2 || items[0].Remote != "2:5020/3" || !items[0].Failed() || items[1].BytesReceived != 2048 {
		t.Fatalf("seeded history: %d %+v", total, items)
	}

	// A new session and a failed call are recorded and survive a restart.
	RegisterSession("s1", SessionInfo{ID: "s1", Remote: "2:5020/2", Direction: "OUT", StartedAt: now.Add(-time.Minute)})
	RegisterSession("s1", SessionInfo{ID: "s1", Remote: "2:5020/2", Direction: "OUT", State: "Error", Error: "remote did not present called address 2:5020/2", StartedAt: now.Add(-time.Minute), EndTime: now})
	UnregisterSession("s1")
	RecordDialFailure("2:5020/2", now, errors.New("failed to connect: connection refused"))

	if err := LoadHistory(hist, sessLog); err != nil {
		t.Fatal(err)
	}
	items, total = Sessions(0, 10, "2:5020/2", true)
	if total != 2 || !strings.Contains(items[0].Error, "connection refused") || !strings.Contains(items[1].Error, "called address") {
		t.Fatalf("after restart: %d %+v", total, items)
	}

	n, ok := NodeStatOf("2:5020/2")
	if !ok || n.FailedInARow != 2 || n.LastSuccess == nil || !strings.Contains(n.LastError, "connection refused") {
		t.Fatalf("node stat: %+v", n)
	}

	days := DailyStats(3)
	if len(days) != 3 || days[2].Date != now.Format("2006-01-02") {
		t.Fatalf("daily: %+v", days)
	}
	var sessions, failed int
	var in int64
	for _, d := range days {
		sessions += d.Sessions
		failed += d.Failed
		in += d.BytesIn
	}
	if sessions != 4 || failed != 3 || in != 2048 {
		t.Fatalf("totals: sessions %d failed %d in %d", sessions, failed, in)
	}
	if total, failed := RecentResults(24 * time.Hour); total != 4 || failed != 3 {
		t.Fatalf("recent: %d/%d", failed, total)
	}
}

func TestStatusReportsVersionAndWakesListeners(t *testing.T) {
	ch := Changed()
	SetVersion("9.9.9-test")
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("no change notification")
	}
	if s := GetStatus(); s.Version != "9.9.9-test" || s.StartedAt.IsZero() {
		t.Fatalf("status: %+v", s)
	}
}
