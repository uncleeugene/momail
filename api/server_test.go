package api

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
	"github.com/uncleeugene/momail/jobs"
	"github.com/uncleeugene/momail/logstream"
	"github.com/uncleeugene/momail/monitor"
)

func testConfig(t *testing.T, token string) *config.Config {
	t.Helper()
	dir := t.TempDir()
	addr, _ := ftn.ParseFidoAddress("2:5020/1", 2)
	cfg := &config.Config{
		Address:             "2:5020/1",
		ParsedAddress:       addr,
		DefaultZone:         2,
		APIToken:            token,
		APIListen:           "127.0.0.1",
		Outbound:            filepath.Join(dir, "out"),
		TempInbound:         filepath.Join(dir, "tmp"),
		SecureInbound:       filepath.Join(dir, "sec"),
		InsecureInbound:     filepath.Join(dir, "in"),
		LogFile:             filepath.Join(dir, "momail.log"),
		StalePartialTimeout: 72,
		HoldTime:            60,
	}
	if token != "" {
		cfg.APIListen = ""
	}
	return cfg
}

type req struct {
	method, path, host, origin, ctype, body, auth, cookie, upgrade string
}

func do(t *testing.T, h http.Handler, r req) *httptest.ResponseRecorder {
	t.Helper()
	if r.method == "" {
		r.method = http.MethodGet
	}
	var body io.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	hr := httptest.NewRequest(r.method, "http://localhost:8080"+r.path, body)
	hr.Host = "localhost:8080"
	if r.host != "" {
		hr.Host = r.host
	}
	if r.origin != "" {
		hr.Header.Set("Origin", r.origin)
	}
	if r.ctype != "" {
		hr.Header.Set("Content-Type", r.ctype)
	}
	if r.auth != "" {
		hr.Header.Set("Authorization", r.auth)
	}
	if r.cookie != "" {
		hr.AddCookie(&http.Cookie{Name: authCookie, Value: r.cookie})
	}
	if r.upgrade != "" {
		hr.Header.Set("Upgrade", r.upgrade)
		hr.Header.Set("Connection", "Upgrade")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, hr)
	return w
}

func TestNoTokenOnlyLocalhostNames(t *testing.T) {
	h := NewHandler(testConfig(t, ""), nil)
	if w := do(t, h, req{path: "/api/status"}); w.Code != 200 {
		t.Fatalf("localhost: %d", w.Code)
	}
	if w := do(t, h, req{path: "/api/status", host: "127.0.0.1:8080"}); w.Code != 200 {
		t.Fatalf("127.0.0.1: %d", w.Code)
	}
	// DNS rebinding: attacker.example resolving to 127.0.0.1.
	if w := do(t, h, req{path: "/api/status", host: "attacker.example:8080"}); w.Code != http.StatusForbidden {
		t.Fatalf("foreign host name: %d, want 403", w.Code)
	}
}

func TestCrossSiteRequestsRejected(t *testing.T) {
	h := NewHandler(testConfig(t, ""), nil)
	mute := `{"action":"mute","x":"="}`

	// A plain HTML form on another site (text/plain, foreign Origin).
	if w := do(t, h, req{method: "POST", path: "/api/control", origin: "http://evil.example", ctype: "text/plain", body: mute}); w.Code != http.StatusForbidden {
		t.Fatalf("cross-site form: %d, want 403", w.Code)
	}
	// Same, from a browser that sends no Origin: still not JSON.
	if w := do(t, h, req{method: "POST", path: "/api/control", ctype: "text/plain", body: mute}); w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("form without Origin: %d, want 415", w.Code)
	}
	// The dashboard itself.
	if w := do(t, h, req{method: "POST", path: "/api/control", origin: "http://localhost:8080", ctype: "application/json", body: `{"action":"force_scan"}`}); w.Code != 200 {
		t.Fatalf("same-origin JSON: %d, want 200 (%s)", w.Code, w.Body)
	}
	// Another site opening the log or event stream.
	for _, p := range []string{"/api/logstream", "/api/events"} {
		if w := do(t, h, req{path: p, origin: "http://evil.example", upgrade: "websocket"}); w.Code != http.StatusForbidden {
			t.Fatalf("cross-site websocket %s: %d, want 403", p, w.Code)
		}
	}
}

func TestTokenCookieAndLogin(t *testing.T) {
	h := NewHandler(testConfig(t, "s3cret"), nil)

	if w := do(t, h, req{path: "/api/status"}); w.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", w.Code)
	}
	if w := do(t, h, req{path: "/api/status", auth: "Bearer s3cret"}); w.Code != 200 {
		t.Fatalf("header: %d", w.Code)
	}
	if w := do(t, h, req{path: "/api/status", cookie: "s3cret"}); w.Code != 200 {
		t.Fatalf("cookie: %d", w.Code)
	}
	if w := do(t, h, req{path: "/api/status", cookie: "wrong"}); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong cookie: %d", w.Code)
	}
	// With a token, other host names are fine (the token protects it).
	if w := do(t, h, req{path: "/api/status", host: "mailer.example.org", auth: "Bearer s3cret"}); w.Code != 200 {
		t.Fatalf("other host with token: %d", w.Code)
	}

	if w := do(t, h, req{path: "/api/login"}); !strings.Contains(w.Body.String(), `"auth_required":true`) {
		t.Fatalf("GET /api/login: %s", w.Body)
	}
	if w := do(t, h, req{method: "POST", path: "/api/login", ctype: "application/json", body: `{"token":"nope"}`}); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong login: %d", w.Code)
	}
	w := do(t, h, req{method: "POST", path: "/api/login", ctype: "application/json", body: `{"token":"s3cret"}`})
	c := w.Result().Cookies()
	if w.Code != 200 || len(c) != 1 || c[0].Value != "s3cret" || !c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("login: %d %+v", w.Code, c)
	}

	// Old bookmarks with ?token= get the cookie and a clean URL.
	w = do(t, h, req{path: "/dashboard?token=s3cret"})
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/dashboard" || len(w.Result().Cookies()) != 1 {
		t.Fatalf("token bookmark: %d %s", w.Code, w.Header().Get("Location"))
	}
}

func TestDashboardHeadersAndNoMarkupInjection(t *testing.T) {
	h := NewHandler(testConfig(t, ""), nil)
	w := do(t, h, req{path: "/dashboard"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "MoMail") {
		t.Fatalf("dashboard: %d", w.Code)
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("CSP: %q", csp)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing X-Frame-Options")
	}

	// The CSP forbids inline script and style, so the page must have none,
	// and the script must never turn strings into markup.
	page := w.Body.String()
	if regexp.MustCompile(`<script>|<script [^>]*>[^<]|\son[a-z]+=|\sstyle=`).MatchString(page) {
		t.Fatal("index.html has inline script, event handlers or style attributes")
	}
	js, _ := webFiles.ReadFile("web/app.js")
	if regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|setAttribute\('style'`).Match(js) {
		t.Fatal("app.js builds markup from strings")
	}
	for _, f := range []string{"/dashboard/app.js", "/dashboard/app.css", "/dashboard/theme.js"} {
		if w := do(t, h, req{path: f}); w.Code != 200 {
			t.Fatalf("%s: %d", f, w.Code)
		}
	}
}

func TestDeletePartialRejectsPathsOutsideTemp(t *testing.T) {
	cfg := testConfig(t, "")
	h := NewHandler(cfg, nil)
	secret := filepath.Join(filepath.Dir(cfg.TempInbound), "config.yaml")
	os.WriteFile(secret, []byte("x"), 0644)
	os.MkdirAll(filepath.Join(cfg.TempInbound, "2.5020.2.0"), 0755)
	for _, id := range []string{"../config.yaml", "2.5020.2.0/../../config.yaml", "/etc/passwd", "..", "a/b/c"} {
		w := do(t, h, req{method: "DELETE", path: "/api/partials?id=" + id, origin: "http://localhost:8080"})
		if w.Code != http.StatusBadRequest && w.Code != http.StatusNotFound {
			t.Errorf("id %q: %d", id, w.Code)
		}
	}
	if _, err := os.Stat(secret); err != nil {
		t.Fatal("file outside temp was deleted")
	}

	part := filepath.Join(cfg.TempInbound, "2.5020.2.0", "a.pkt.10.0.part")
	os.WriteFile(part, []byte("abc"), 0644)
	if w := do(t, h, req{method: "DELETE", path: "/api/partials?id=2.5020.2.0/a.pkt.10.0.part"}); w.Code != 200 {
		t.Fatalf("delete partial: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal("partial not deleted")
	}
}

// "Delete poll" with "also delete the queued mail" must delete only what
// sending would have deleted: never plain flow entries.
func TestDeletePollKeepsPlainFlowEntries(t *testing.T) {
	cfg := testConfig(t, "")
	h := NewHandler(cfg, nil)
	files := t.TempDir()
	out := filepath.Join(cfg.Outbound, "outbound")
	os.MkdirAll(out, 0755)
	mk := func(name, content string) string {
		p := filepath.Join(files, name)
		os.WriteFile(p, []byte(content), 0644)
		return p
	}
	bundle, original, trunc := mk("bundle.su0", "b"), mk("original.zip", "keep me"), mk("arc.mo0", "t")
	os.WriteFile(filepath.Join(out, "139c0002.flo"), []byte("^"+bundle+"\n"+original+"\n#"+trunc+"\n"), 0644)
	netmail := filepath.Join(out, "139c0002.dut")
	os.WriteFile(netmail, []byte("pkt"), 0644)

	if w := do(t, h, req{method: "DELETE", path: "/api/queue/2:5020/2?delete_files=true"}); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(original); err != nil {
		t.Fatal("plain flow entry was deleted")
	}
	for _, p := range []string{bundle, netmail, filepath.Join(out, "139c0002.flo")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s not deleted", filepath.Base(p))
		}
	}
	if info, err := os.Stat(trunc); err != nil || info.Size() != 0 {
		t.Error("# entry not truncated")
	}
}

// The dashboard's live streams deliver data to a same-origin client.
func TestLiveStreams(t *testing.T) {
	srv := httptest.NewServer(NewHandler(testConfig(t, ""), nil))
	defer srv.Close()
	u := "ws" + strings.TrimPrefix(srv.URL, "http")
	hdr := http.Header{"Origin": []string{srv.URL}}

	c, _, err := websocket.DefaultDialer.Dial(u+"/api/events", hdr)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var msg struct {
		Type string         `json:"type"`
		Data map[string]any `json:"data"`
	}
	if err := c.ReadJSON(&msg); err != nil || msg.Type != "status" || msg.Data["started_at"] == nil {
		t.Fatalf("first event: %v %+v", err, msg)
	}
	monitor.SetMuted(true) // a change is pushed without waiting for the keepalive
	defer monitor.SetMuted(false)
	if err := c.ReadJSON(&msg); err != nil || msg.Data["muted"] != true {
		t.Fatalf("pushed change: %v %+v", err, msg.Data["muted"])
	}

	go logstream.LogHub.Run()
	logstream.LogHub.Write([]byte("backlog line\n"))
	time.Sleep(50 * time.Millisecond)
	l, _, err := websocket.DefaultDialer.Dial(u+"/api/logstream", hdr)
	if err != nil {
		t.Fatalf("logstream: %v", err)
	}
	defer l.Close()
	l.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, data, err := l.ReadMessage(); err != nil || !strings.Contains(string(data), "backlog line") {
		t.Fatalf("log backlog: %v %q", err, data)
	}
}

func TestStreamAndToss(t *testing.T) {
	cfg := testConfig(t, "s3cret")
	srv := httptest.NewServer(NewHandler(cfg, nil))
	defer srv.Close()

	// The token is needed, as for the rest of the API.
	resp, err := http.Get(srv.URL + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("stream without token: %d", resp.StatusCode)
	}

	// A program (no Origin header) follows the stream with the token.
	r, _ := http.NewRequest("GET", srv.URL+"/api/stream", nil)
	r.Header.Set("Authorization", "Bearer s3cret")
	resp, err = http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	lines := make(chan string, 20)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	time.Sleep(50 * time.Millisecond)
	monitor.Publish(monitor.EventSessionEnded, monitor.SessionInfo{Remote: "2:5083/444", FilesReceived: 2})
	var event, data string
	for event == "" || data == "" {
		select {
		case l := <-lines:
			if strings.HasPrefix(l, "event: ") {
				event = strings.TrimPrefix(l, "event: ")
			}
			if strings.HasPrefix(l, "data: ") {
				data = strings.TrimPrefix(l, "data: ")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no event")
		}
	}
	if event != "session_ended" || !strings.Contains(data, `"remote":"2:5083/444"`) || !strings.Contains(data, `"files_received":2`) {
		t.Errorf("event %q data %s", event, data)
	}

	// Asking for a toss without a tosser.
	jobs.Start(cfg)()
	w := do(t, NewHandler(cfg, nil), req{method: "POST", path: "/api/control", ctype: "application/json",
		body: `{"action":"toss"}`, auth: "Bearer s3cret"})
	if w.Code != http.StatusConflict {
		t.Errorf("toss without a tosser: %d %s", w.Code, w.Body)
	}
	// With one.
	cfg.Jobs = map[string]*config.Job{"toss": {Command: "true"}}
	stop := jobs.Start(cfg)
	defer stop()
	w = do(t, NewHandler(cfg, nil), req{method: "POST", path: "/api/control", ctype: "application/json",
		body: `{"action":"toss"}`, auth: "Bearer s3cret"})
	if w.Code != http.StatusOK {
		t.Errorf("toss: %d %s", w.Code, w.Body)
	}
	// A named job.
	for body, want := range map[string]int{
		`{"action":"run","job":"toss"}`: http.StatusOK,
		`{"action":"run","job":"nope"}`: http.StatusNotFound,
		`{"action":"run"}`:              http.StatusBadRequest,
	} {
		w = do(t, NewHandler(cfg, nil), req{method: "POST", path: "/api/control", ctype: "application/json",
			body: body, auth: "Bearer s3cret"})
		if w.Code != want {
			t.Errorf("%s: %d %s, want %d", body, w.Code, w.Body, want)
		}
	}
}
