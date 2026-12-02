// Package semaphore runs commands when semaphore files appear, as
// BinkleyTerm and its kin did: another program (an editor asking for a
// scan, a script) creates a file, momail removes it and runs the command.
//
// Files are noticed through file system events, and by looking every few
// seconds as well, since events do not always arrive (some network and
// container mounts). A semaphore that appears while its command runs makes
// it run once more afterwards; any number of them makes it run once more.
package semaphore

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/uncleeugene/momail/actions"
	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/jobs"
	"github.com/uncleeugene/momail/logutil"
)

// PollInterval is how often semaphores are looked at besides events.
var PollInterval = 5 * time.Second

// settle is how long to wait after an event before acting, so that the
// program writing the semaphore has finished with it.
var settle = 200 * time.Millisecond

type watched struct {
	cfg     *config.Config
	sem     config.Semaphore
	abs     string
	kick    chan struct{} // capacity 1: a pending check
	lastMod time.Time     // keep: the time of the semaphore last acted on
}

// Start watches the configured semaphores until the returned function is
// called; that function waits for a running command to finish.
func Start(cfg *config.Config) (shutdown func()) {
	if len(cfg.Semaphores) == 0 {
		return func() {}
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup

	var sems []*watched
	byPath := map[string]*watched{}
	for _, s := range cfg.Semaphores {
		abs, err := filepath.Abs(s.Path)
		if err != nil {
			abs = s.Path
		}
		w := &watched{cfg: cfg, sem: s, abs: abs, kick: make(chan struct{}, 1)}
		sems = append(sems, w)
		byPath[abs] = w
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Println(logutil.Warn("Semaphores: no file system events (%v); looking every %s", err, PollInterval))
	} else {
		dirs := map[string]bool{}
		for _, w := range sems {
			dir := filepath.Dir(w.abs)
			if dirs[dir] {
				continue
			}
			dirs[dir] = true
			if err := watcher.Add(dir); err != nil {
				log.Println(logutil.Warn("Semaphores: cannot watch %s (%v); looking every %s", dir, err, PollInterval))
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer watcher.Close()
			for {
				select {
				case <-stop:
					return
				case ev, ok := <-watcher.Events:
					if !ok {
						return
					}
					if ev.Has(fsnotify.Create) || ev.Has(fsnotify.Write) || ev.Has(fsnotify.Chmod) {
						if w := byPath[filepath.Clean(ev.Name)]; w != nil {
							w.poke()
						}
					}
				case err, ok := <-watcher.Errors:
					if !ok {
						return
					}
					log.Println(logutil.Warn("Semaphores: %v", err))
				}
			}
		}()
	}

	for _, w := range sems {
		w := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.run(stop)
		}()
	}
	log.Println(logutil.Debug("Watching %d semaphore(s).", len(sems)))

	return func() {
		close(stop)
		wg.Wait()
	}
}

// poke asks for a check; checks asked for meanwhile fold into one.
func (w *watched) poke() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// run checks the semaphore at start (it may have been raised while momail
// was down), on events and every PollInterval, until stop is closed.
func (w *watched) run(stop <-chan struct{}) {
	t := time.NewTicker(PollInterval)
	defer t.Stop()
	w.check()
	for {
		select {
		case <-stop:
			return
		case <-w.kick:
			select {
			case <-stop:
				return
			case <-time.After(settle):
			}
		case <-t.C:
		}
		w.check()
	}
}

// check runs the command if the semaphore is raised. It removes the
// semaphore first, so that one raised while the command runs is seen
// afterwards and runs it once more; with Keep it only notes the
// semaphore's time instead, and runs when that changes.
func (w *watched) check() {
	fi, err := os.Stat(w.abs)
	if err != nil {
		return
	}
	if w.sem.Keep {
		if !fi.ModTime().After(w.lastMod) {
			return
		}
		w.lastMod = fi.ModTime()
	} else if err := os.Remove(w.abs); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Println(logutil.Error("Semaphore %s: cannot remove it (%v); not running its command", w.sem.Path, err))
		return
	}
	// toss: true is run: toss (the configuration says so).
	if run := w.sem.Run; run != "" || w.sem.Toss {
		if run == "" {
			run = config.TossJob
		}
		if err := jobs.Request(run, "semaphore "+w.sem.Path); err != nil {
			log.Println(logutil.Error("Semaphore %s: %v", w.sem.Path, err))
		}
		return
	}
	if w.sem.Action != "" {
		if err := actions.Do(w.cfg, w.sem.Action, "semaphore "+w.sem.Path); err != nil {
			log.Println(logutil.Error("Semaphore %s: %v", w.sem.Path, err))
		}
		return
	}
	log.Println(logutil.Info("Semaphore %s: running '%s'", w.sem.Path, w.sem.Command))
	start := time.Now()
	if out, err := shell(w.sem.Command).CombinedOutput(); err != nil {
		log.Println(logutil.Error("Semaphore %s: command failed: %v\nOutput: %s", w.sem.Path, err, string(out)))
		return
	}
	log.Println(logutil.Debug("Semaphore %s: done in %s", w.sem.Path, time.Since(start).Round(time.Millisecond)))
}

// shell runs a command the way triggers and tasks do.
func shell(cmd string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/C", cmd)
	}
	return exec.Command("sh", "-c", cmd)
}
