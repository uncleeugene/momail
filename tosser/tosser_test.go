package tosser

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"uncleeugene.kz/momail/config"
	"uncleeugene.kz/momail/monitor"
)

// report is what motoss --json prints, shortened.
const report = `{"version":"0.3.1","ok":true,"steps":[
 {"step":"toss","packets":2,"stored":5,"dupes":1,"areas":{"RU.TEST":{"received":4},"RU.OTHER":{"received":1}},"waiting":["2:5083/444"]},
 {"step":"scan","exported":1},{"step":"pack"}]}`

// setup starts a tosser whose command writes report (after a pause, if
// slow) and adds a line to a log; runs counts those lines.
func setup(t *testing.T, script string, afterSession bool) (runs func() int, events chan monitor.Event) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("commands here are for sh")
	}
	dir := t.TempDir()
	logFile := filepath.Join(dir, "runs.log")
	cmd := "echo run >> " + logFile + "; " + script
	events = monitor.Subscribe()
	t.Cleanup(func() { monitor.Unsubscribe(events) })
	stop := Start(&config.Config{Tosser: &config.Tosser{Command: cmd, AfterSession: afterSession}})
	t.Cleanup(stop)
	runs = func() int {
		b, _ := os.ReadFile(logFile)
		return strings.Count(string(b), "run\n")
	}
	return runs, events
}

// next waits for the next event of a type.
func next(t *testing.T, events chan monitor.Event, typ string) monitor.Event {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Type == typ {
				return ev
			}
		case <-deadline:
			t.Fatalf("no %s event", typ)
		}
	}
}

func TestRunAndReport(t *testing.T) {
	_, events := setup(t, "cat <<'EOF'\n"+report+"\nEOF\necho 'a log line' >&2", false)
	if err := Request("API"); err != nil {
		t.Fatal(err)
	}
	started := next(t, events, monitor.EventTossStarted).Data.(monitor.TossRun)
	if started.Reason != "API" || started.Finished != nil {
		t.Errorf("started: %+v", started)
	}
	run := next(t, events, monitor.EventTossFinished).Data.(monitor.TossRun)
	if !run.OK || run.Error != "" || run.Finished == nil || run.Report == nil {
		t.Fatalf("finished: %+v", run)
	}
	s := run.Summary
	if s == nil || s.Packets != 2 || s.Stored != 5 || s.Exported != 1 || s.Dupes != 1 ||
		s.Areas["RU.TEST"] != 4 || s.Areas["RU.OTHER"] != 1 ||
		len(s.Problems) != 1 || !strings.Contains(s.Problems[0], "2:5083/444 is busy") {
		t.Errorf("summary: %+v", s)
	}
	st := Status()
	if !st.Configured || st.Running != nil || st.Last == nil || !st.Last.OK {
		t.Errorf("status: %+v", st)
	}
	if got := monitor.GetStatus().Tosser; got.Last == nil || !got.Configured {
		t.Errorf("/api/status tosser: %+v", got)
	}
}

func TestRequestsDuringARunFold(t *testing.T) {
	runs, events := setup(t, "sleep 0.4", false)
	Request("first")
	next(t, events, monitor.EventTossStarted)
	for _, r := range []string{"a", "b", "a"} {
		Request(r)
	}
	if st := Status(); st.Running == nil || !st.Pending {
		t.Errorf("status during the run: %+v", st)
	}
	next(t, events, monitor.EventTossFinished)
	second := next(t, events, monitor.EventTossStarted).Data.(monitor.TossRun)
	if second.Reason != "a, b" {
		t.Errorf("folded reason %q", second.Reason)
	}
	next(t, events, monitor.EventTossFinished)
	time.Sleep(600 * time.Millisecond)
	if n := runs(); n != 2 {
		t.Errorf("runs = %d, want 2", n)
	}
}

func TestFailures(t *testing.T) {
	_, events := setup(t, "echo 'motoss: cannot open base' >&2; exit 1", false)
	Request("API")
	run := next(t, events, monitor.EventTossFinished).Data.(monitor.TossRun)
	if run.OK || !strings.Contains(run.Error, "cannot open base") {
		t.Errorf("failed command: %+v", run)
	}

	// The report says it failed, though the command exited 0.
	_, events = setup(t, `echo '{"ok":false,"error":"toss: disk full","steps":[]}'`, false)
	Request("API")
	run = next(t, events, monitor.EventTossFinished).Data.(monitor.TossRun)
	if run.OK || run.Error != "toss: disk full" {
		t.Errorf("failed report: %+v", run)
	}
}

func TestAfterSession(t *testing.T) {
	runs, events := setup(t, "true", true)
	time.Sleep(50 * time.Millisecond) // the listener subscribes
	monitor.Publish(monitor.EventSessionEnded, monitor.SessionInfo{Remote: "2:5083/444", FilesReceived: 0})
	time.Sleep(200 * time.Millisecond)
	if n := runs(); n != 0 {
		t.Errorf("a session without files ran the tosser")
	}
	monitor.Publish(monitor.EventSessionEnded, monitor.SessionInfo{Remote: "2:5083/444", FilesReceived: 3})
	run := next(t, events, monitor.EventTossStarted).Data.(monitor.TossRun)
	if run.Reason != "session with 2:5083/444" {
		t.Errorf("reason %q", run.Reason)
	}
}

func TestNotConfigured(t *testing.T) {
	stop := Start(&config.Config{})
	defer stop()
	if err := Request("API"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("request without a tosser: %v", err)
	}
	if Status().Configured {
		t.Error("configured without a command")
	}
}
