package binkp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/uncleeugene/momail/config"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// waitListening waits until something answers on the port.
func waitListening(t *testing.T, port int) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			c.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("nothing listens on %d", port)
}

// twoMomails is a momail answering (2:5020/1, with a TLS port) and one
// calling it (2:5020/2), each with the other as a link with a password.
func twoMomails(t *testing.T, setup ...func(answer *config.Config)) (answer, call *config.Config, link *config.Link, restartTLS func()) {
	t.Helper()
	answer = testConfig(t, config.Link{Address: "2:5020/2", Password: "secret"})
	answer.Port, answer.TLSPort = freePort(t), freePort(t)
	adir := t.TempDir()
	answer.TLSCert, answer.TLSKey, answer.TLSState = filepath.Join(adir, "c.crt"), filepath.Join(adir, "c.key"), filepath.Join(adir, "tls.json")

	call = testConfig(t, config.Link{Address: "2:5020/1", Password: "secret", Host: "127.0.0.1:" + strconv.Itoa(answer.Port)})
	call.Address, call.ParsedAddress = "2:5020/2", mustAddr(t, "2:5020/2")
	call.TLSState = filepath.Join(t.TempDir(), "tls.json")
	call.DialTimeout, call.ProxyDialTimeout = 5, 5
	link = &call.Links[0]
	for _, f := range setup {
		f(answer)
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go Serve(ctx, answer)
	var tlsCancel context.CancelFunc
	startTLS := func() {
		var c context.Context
		c, tlsCancel = context.WithCancel(ctx)
		go ServeTLS(c, answer)
		waitListening(t, answer.TLSPort)
	}
	startTLS()
	waitListening(t, answer.Port)
	restartTLS = func() {
		tlsCancel()
		time.Sleep(100 * time.Millisecond)
		startTLS()
	}
	return answer, call, link, restartTLS
}

func readPeers(t *testing.T, path string) map[string]TLSPeer {
	t.Helper()
	m := map[string]TLSPeer{}
	data, err := os.ReadFile(path)
	if err != nil {
		return m
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBinkpsLearnPinAndRefuse(t *testing.T) {
	answer, call, link, restartTLS := twoMomails(t)

	// 1. Nothing known: a plain call, which learns the TLS port.
	if tc := tlsFor(call, link); tc.mode != "" {
		t.Fatalf("first call: %+v", tc)
	}
	if err := Dial(call, link); err != nil {
		t.Fatalf("plain call: %v", err)
	}
	peer := readPeers(t, call.TLSState)["2:5020/1"]
	if peer.Port != answer.TLSPort || peer.Pin != "" {
		t.Fatalf("after the plain call: %+v", peer)
	}

	// 2. The next call goes over TLS and pins the certificate.
	if tc := tlsFor(call, link); tc.mode != "pinned" || tc.port != answer.TLSPort {
		t.Fatalf("second call: %+v", tc)
	}
	if err := Dial(call, link); err != nil {
		t.Fatalf("TLS call: %v", err)
	}
	peer = readPeers(t, call.TLSState)["2:5020/1"]
	if len(peer.Pin) != 64 {
		t.Fatalf("not pinned: %+v", peer)
	}
	// And again, against the pin.
	if err := Dial(call, link); err != nil {
		t.Fatalf("TLS call against the pin: %v", err)
	}

	// 3. Another certificate: refused, with no session.
	os.Remove(answer.TLSCert)
	os.Remove(answer.TLSKey)
	restartTLS()
	err := Dial(call, link)
	if err == nil || !errors.Is(err, errPinMismatch) || !strings.Contains(err.Error(), call.TLSState) {
		t.Fatalf("a changed certificate: %v", err)
	}

	// Removing the pin from the file, while momail runs, accepts the new
	// certificate on the next call.
	peers := readPeers(t, call.TLSState)
	p := peers["2:5020/1"]
	p.Pin = ""
	peers["2:5020/1"] = p
	data, _ := json.Marshal(peers)
	time.Sleep(10 * time.Millisecond) // a new modification time
	if err := os.WriteFile(call.TLSState, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Dial(call, link); err != nil {
		t.Fatalf("after removing the pin: %v", err)
	}
	if got := readPeers(t, call.TLSState)["2:5020/1"]; len(got.Pin) != 64 || got.Pin == peer.Pin || got.Port != answer.TLSPort {
		t.Fatalf("the new pin: %+v (old %s)", got, peer.Pin)
	}

	// 4. tls: off calls it plain again.
	link.TLS = "off"
	if err := Dial(call, link); err != nil {
		t.Fatalf("tls: off: %v", err)
	}
}

// A link set to pinned is called over TLS on its tls_port from the start.
func TestBinkpsConfigured(t *testing.T) {
	answer, call, link, _ := twoMomails(t)
	link.TLS, link.TLSPort = "pinned", answer.TLSPort
	if err := Dial(call, link); err != nil {
		t.Fatal(err)
	}
	if peer := readPeers(t, call.TLSState)["2:5020/1"]; len(peer.Pin) != 64 || peer.Port != 0 {
		t.Errorf("a configured link: %+v", peer)
	}
	// verified fails on a self-signed certificate.
	link.TLS = "verified"
	if err := Dial(call, link); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Errorf("verified against a self-signed certificate: %v", err)
	}
}

// Only a session checked by password teaches a port: a wrong password
// does not.
func TestBinkpsNotLearnedWithoutPassword(t *testing.T) {
	_, call, link, _ := twoMomails(t)
	link.Password = "wrong"
	Dial(call, link)
	if peer := readPeers(t, call.TLSState)["2:5020/1"]; peer.Port != 0 {
		t.Errorf("learned from a failed session: %+v", peer)
	}
}

func TestParseAnnounce(t *testing.T) {
	for in, want := range map[string]int{
		"OPT CRAM-MD5-abcd BINKPS:24553": 24553,
		"OPT binkps:1000":                1000,
		"OPT CRAM-MD5-abcd":              0,
		"OPT BINKPS:":                    0,
		"OPT BINKPS:99999":               0,
	} {
		if got := parseAnnounce(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}

// tls_announce_port: the caller learns the announced port, not tls_port;
// -1 teaches nothing.
func TestBinkpsAnnouncePort(t *testing.T) {
	_, call, link, _ := twoMomails(t, func(a *config.Config) { a.TLSAnnouncePort = 443 })
	if err := Dial(call, link); err != nil {
		t.Fatal(err)
	}
	if peer := readPeers(t, call.TLSState)["2:5020/1"]; peer.Port != 443 {
		t.Errorf("learned %+v, want port 443", peer)
	}

	answer, call, link, _ := twoMomails(t, func(a *config.Config) { a.TLSAnnouncePort = -1 })
	if err := Dial(call, link); err != nil {
		t.Fatal(err)
	}
	if peer := readPeers(t, call.TLSState)["2:5020/1"]; peer.Port != 0 {
		t.Errorf("learned %+v with nothing announced", peer)
	}
	// The TLS port still answers a link told to use it.
	link.TLS, link.TLSPort = "pinned", answer.TLSPort
	if err := Dial(call, link); err != nil {
		t.Errorf("TLS call: %v", err)
	}
}

func TestAnnouncedTLSPort(t *testing.T) {
	for _, c := range []struct{ port, announce, want int }{
		{0, 0, 0}, {0, 443, 0}, {24553, 0, 24553}, {24553, 443, 443}, {24553, -1, 0},
	} {
		if got := announcedTLSPort(&config.Config{TLSPort: c.port, TLSAnnouncePort: c.announce}); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}
