package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
)

// The links list shows what momail knows of each link's TLS, and the
// dashboard can forget it.
func TestLinksTLSAndForget(t *testing.T) {
	cfg := testConfig(t, "")
	cfg.TLSState = filepath.Join(t.TempDir(), "momail-tls.json")
	pin := strings.Repeat("ab", 32)
	os.WriteFile(cfg.TLSState, []byte(`{"2:5020/2": {"port": 24553, "pin": "`+pin+`", "learned_at": "2026-11-01T10:00:00Z", "pinned_at": "2026-11-01T10:05:00Z"}}`), 0o600)
	for _, l := range []struct{ addr, tls string }{{"2:5020/2", ""}, {"2:5020/3", "off"}, {"2:5020/4", "pinned"}} {
		a, _ := ftn.ParseFidoAddress(l.addr, 2)
		cfg.Links = append(cfg.Links, config.Link{Address: l.addr, ParsedAddress: a, TLS: l.tls})
	}
	h := NewHandler(cfg, nil)

	links := func() map[string]LinkInfo {
		t.Helper()
		w := do(t, h, req{path: "/api/links"})
		if w.Code != 200 {
			t.Fatalf("links: %d %s", w.Code, w.Body)
		}
		var list []LinkInfo
		if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		m := map[string]LinkInfo{}
		for _, l := range list {
			m[l.Address] = l
		}
		return m
	}
	m := links()
	if got := m["2:5020/2"].TLS; got.Mode != "auto" || got.Port != 24553 || got.Announced != 24553 || got.Pin != pin || got.PinnedAt == nil || got.LearnedAt == nil {
		t.Errorf("learned link: %+v", got)
	}
	if got := m["2:5020/3"].TLS; got.Mode != "off" || got.Port != 0 {
		t.Errorf("tls off: %+v", got)
	}
	if got := m["2:5020/4"].TLS; got.Mode != "pinned" || got.Port != 24553 || got.Pin != "" {
		t.Errorf("pinned, nothing known: %+v", got)
	}

	forget := func(addr string) string {
		t.Helper()
		w := do(t, h, req{method: "POST", path: "/api/control", ctype: "application/json", body: `{"action":"forget_tls","address":"` + addr + `"}`})
		if w.Code != 200 {
			t.Fatalf("forget %s: %d %s", addr, w.Code, w.Body)
		}
		return w.Body.String()
	}
	if b := forget("5020/2"); !strings.Contains(b, "Forgot TLS for 2:5020/2") {
		t.Errorf("forget: %s", b)
	}
	if got := links()["2:5020/2"].TLS; got.Port != 0 || got.Pin != "" || got.Announced != 0 {
		t.Errorf("after forgetting: %+v", got)
	}
	data, _ := os.ReadFile(cfg.TLSState)
	if strings.Contains(string(data), "5020/2") {
		t.Errorf("still in the file: %s", data)
	}
	if b := forget("2:5020/2"); !strings.Contains(b, "Nothing known") {
		t.Errorf("forget again: %s", b)
	}
	w := do(t, h, req{method: "POST", path: "/api/control", ctype: "application/json", body: `{"action":"forget_tls","address":"nonsense"}`})
	if w.Code != 400 {
		t.Errorf("a bad address: %d", w.Code)
	}

	// A file that cannot be read is not overwritten, and the list says why.
	os.WriteFile(cfg.TLSState, []byte("{not json"), 0o600)
	if got := links()["2:5020/2"].TLS; got.Error == "" {
		t.Error("no error for a broken file")
	}
	if w := do(t, h, req{method: "POST", path: "/api/control", ctype: "application/json", body: `{"action":"forget_tls","address":"2:5020/2"}`}); w.Code != 500 {
		t.Errorf("forget with a broken file: %d", w.Code)
	}
	if data, _ := os.ReadFile(cfg.TLSState); string(data) != "{not json" {
		t.Errorf("the broken file was overwritten: %s", data)
	}
}
