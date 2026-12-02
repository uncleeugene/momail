package actions

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
	"github.com/uncleeugene/momail/monitor"
)

func TestActions(t *testing.T) {
	dir := t.TempDir()
	addr, _ := ftn.ParseFidoAddress("2:5083/85", 2)
	cfg := &config.Config{Address: "2:5083/85", ParsedAddress: addr, DefaultZone: 2, Outbound: filepath.Join(dir, "out")}
	os.MkdirAll(filepath.Join(dir, "out", "outbound"), 0o755)

	if err := Do(cfg, "poll 2:5083/444", "test"); err != nil {
		t.Fatal(err)
	}
	if err := Do(cfg, "poll 5083/444 normal", "test"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"13db01bc.clo", "13db01bc.flo"} {
		if _, err := os.Stat(filepath.Join(dir, "out", "outbound", f)); err != nil {
			t.Errorf("poll file %s: %v", f, err)
		}
	}

	if err := Do(cfg, "mute", "test"); err != nil || !monitor.IsMuted() {
		t.Errorf("mute: %v", err)
	}
	if err := Do(cfg, "call 2:5083/444", "test"); err == nil {
		t.Error("called while muted")
	}
	if err := Do(cfg, "unmute", "test"); err != nil || monitor.IsMuted() {
		t.Errorf("unmute: %v", err)
	}

	reloaded := false
	Reload = func() { reloaded = true }
	defer func() { Reload = func() {} }()
	if err := Do(cfg, "reload", "test"); err != nil || !reloaded {
		t.Errorf("reload: %v %v", err, reloaded)
	}
	if err := Do(cfg, "scan", "test"); err != nil {
		t.Errorf("scan: %v", err)
	}
	if err := Do(cfg, "dance", "test"); err == nil {
		t.Error("an unknown action was done")
	}
}
