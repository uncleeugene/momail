package semaphore

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
	"github.com/uncleeugene/momail/jobs"
	"github.com/uncleeugene/momail/monitor"
)

func init() {
	PollInterval = 100 * time.Millisecond
	settle = 20 * time.Millisecond
}

// setup returns a semaphore path, and a command that adds a line to a log
// (after a pause, if slow) and a function that counts those lines.
func setup(t *testing.T, slow bool) (flag, cmd string, runs func() int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("commands here are for sh")
	}
	dir := t.TempDir()
	flag = filepath.Join(dir, "flags", "scan.now")
	if err := os.MkdirAll(filepath.Dir(flag), 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(dir, "runs.log")
	cmd = "echo run >> " + logFile
	if slow {
		cmd = "sleep 0.4; " + cmd
	}
	runs = func() int {
		b, _ := os.ReadFile(logFile)
		return strings.Count(string(b), "run\n")
	}
	return flag, cmd, runs
}

func raise(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("please\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// eventually waits up to two seconds for cond.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

func gone(path string) bool {
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

func TestRunsAndRemoves(t *testing.T) {
	flag, cmd, runs := setup(t, false)
	// Raised while momail was not running.
	raise(t, flag)
	stop := Start(&config.Config{Semaphores: []config.Semaphore{{Path: flag, Command: cmd}}})
	defer stop()
	eventually(t, "run at start", func() bool { return runs() == 1 && gone(flag) })

	// Raised while it runs.
	raise(t, flag)
	eventually(t, "second run", func() bool { return runs() == 2 && gone(flag) })

	// Nothing more without a semaphore.
	time.Sleep(3 * PollInterval)
	if n := runs(); n != 2 {
		t.Errorf("runs = %d, want 2", n)
	}
}

func TestPokesDuringARunFold(t *testing.T) {
	flag, cmd, runs := setup(t, true)
	stop := Start(&config.Config{Semaphores: []config.Semaphore{{Path: flag, Command: cmd}}})
	defer stop()
	raise(t, flag)
	eventually(t, "first run started", func() bool { return gone(flag) })
	// Three more requests while the command runs: one more run.
	for i := 0; i < 3; i++ {
		time.Sleep(50 * time.Millisecond)
		raise(t, flag)
	}
	eventually(t, "two runs", func() bool { return runs() == 2 })
	time.Sleep(600 * time.Millisecond)
	if n := runs(); n != 2 {
		t.Errorf("runs = %d, want 2", n)
	}
}

func TestKeep(t *testing.T) {
	flag, cmd, runs := setup(t, false)
	raise(t, flag)
	stop := Start(&config.Config{Semaphores: []config.Semaphore{{Path: flag, Command: cmd, Keep: true}}})
	defer stop()
	eventually(t, "run", func() bool { return runs() == 1 })
	time.Sleep(3 * PollInterval)
	if n := runs(); n != 1 || gone(flag) {
		t.Errorf("after an unchanged semaphore: runs %d, removed %v", n, gone(flag))
	}
	later := time.Now().Add(time.Minute)
	os.Chtimes(flag, later, later)
	eventually(t, "run on a newer time", func() bool { return runs() == 2 })
}

func TestPollsWithoutEvents(t *testing.T) {
	flag, cmd, runs := setup(t, false)
	// The directory does not exist yet, so it cannot be watched: only
	// looking every PollInterval finds the semaphore.
	flag = filepath.Join(filepath.Dir(flag), "later", "scan.now")
	stop := Start(&config.Config{Semaphores: []config.Semaphore{{Path: flag, Command: cmd}}})
	defer stop()
	os.MkdirAll(filepath.Dir(flag), 0o755)
	raise(t, flag)
	eventually(t, "run found by polling", func() bool { return runs() == 1 && gone(flag) })
}

func TestStopWaitsForTheCommand(t *testing.T) {
	flag, cmd, runs := setup(t, true)
	stop := Start(&config.Config{Semaphores: []config.Semaphore{{Path: flag, Command: cmd}}})
	raise(t, flag)
	eventually(t, "run started", func() bool { return gone(flag) })
	stop()
	if n := runs(); n != 1 {
		t.Errorf("stop returned before the command finished: runs %d", n)
	}
}

func TestConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(sems string) error {
		p := filepath.Join(dir, "config.yaml")
		os.WriteFile(p, []byte("address: \"2:5083/85\"\nsemaphores:\n"+sems), 0o644)
		_, err := config.Load(p)
		return err
	}
	if err := write("  - path: /tmp/x\n    command: true\n    keep: true\n"); err != nil {
		t.Errorf("good semaphore: %v", err)
	}
	if err := write("  - path: /tmp/x\n"); err == nil || !strings.Contains(err.Error(), "semaphore 1") {
		t.Errorf("semaphore without a command: %v", err)
	}
}

func TestEvents(t *testing.T) {
	flag, cmd, runs := setup(t, false)
	// With looking every 30 s, only a file system event can be this quick.
	saved := PollInterval
	PollInterval = 30 * time.Second
	defer func() { PollInterval = saved }()
	stop := Start(&config.Config{Semaphores: []config.Semaphore{{Path: flag, Command: cmd}}})
	defer stop()
	time.Sleep(50 * time.Millisecond)
	raise(t, flag)
	eventually(t, "run on the event", func() bool { return runs() == 1 && gone(flag) })
}

func TestSemaphoreAsksTheTosser(t *testing.T) {
	flag, cmd, runs := setup(t, false)
	stopTosser := jobs.Start(&config.Config{Jobs: map[string]*config.Job{"toss": {Command: cmd}}})
	defer stopTosser()
	stop := Start(&config.Config{Semaphores: []config.Semaphore{{Path: flag, Run: "toss"}}})
	defer stop()
	raise(t, flag)
	eventually(t, "tosser ran", func() bool { return runs() == 1 && gone(flag) })
	// The run is recorded when the command has exited.
	eventually(t, "toss recorded", func() bool { return jobs.Status()["toss"].Last != nil })
	if last := jobs.Status()["toss"].Last; last.Reason != "semaphore "+flag {
		t.Errorf("last toss: %+v", last)
	}
}

func TestTosserConfig(t *testing.T) {
	dir := t.TempDir()
	load := func(extra string) error {
		p := filepath.Join(dir, "config.yaml")
		os.WriteFile(p, []byte("address: \"2:5083/85\"\n"+extra), 0o644)
		_, err := config.Load(p)
		return err
	}
	for yaml, want := range map[string]string{
		"tosser: {command: \"motoss toss --json scan\", after_session: true}\nsemaphores: [{path: /tmp/x, toss: true}]\ntasks: [{cron_spec: \"@hourly\", toss: true}]\n": "",
		"semaphores: [{path: /tmp/x, toss: true}]\n":                                   "no tosser",
		"tasks: [{cron_spec: \"@hourly\", toss: true}]\n":                              "no tosser",
		"tosser: {command: x}\nsemaphores: [{path: /tmp/x, toss: true, command: y}]\n": "needs one of",
		"tosser: {after_session: true}\n":                                              "needs a 'command'",
	} {
		err := load(yaml)
		if want == "" && err != nil {
			t.Errorf("%s: %v", yaml, err)
		}
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v, want %q", yaml, err, want)
		}
	}
}

func TestSemaphoreAction(t *testing.T) {
	flag, _, _ := setup(t, false)
	addr, _ := ftn.ParseFidoAddress("2:5083/85", 2)
	cfg := &config.Config{Address: "2:5083/85", ParsedAddress: addr, Semaphores: []config.Semaphore{{Path: flag, Action: "mute"}}}
	stop := Start(cfg)
	defer stop()
	defer monitor.SetMuted(false)
	raise(t, flag)
	eventually(t, "muted", func() bool { return monitor.IsMuted() && gone(flag) })
}
