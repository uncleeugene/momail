package binkp

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
	"github.com/uncleeugene/momail/monitor"
)

// peer is a minimal, strict binkp peer used to check what momail sends and
// in which order.
type peer struct {
	t    *testing.T
	conn net.Conn
}

func (p *peer) send(cmd byte, data string) {
	p.t.Helper()
	buf := make([]byte, 3+len(data))
	binary.BigEndian.PutUint16(buf, uint16(1+len(data))|0x8000)
	buf[2] = cmd
	copy(buf[3:], data)
	if _, err := p.conn.Write(buf); err != nil {
		p.t.Fatalf("peer write: %v", err)
	}
}

func (p *peer) sendData(data []byte) {
	p.t.Helper()
	buf := make([]byte, 2+len(data))
	binary.BigEndian.PutUint16(buf, uint16(len(data)))
	copy(buf[2:], data)
	if _, err := p.conn.Write(buf); err != nil {
		p.t.Fatalf("peer write: %v", err)
	}
}

// read returns the next frame; cmd is -1 for a data frame.
func (p *peer) read() (cmd int, data []byte) {
	p.t.Helper()
	p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(p.conn, hdr); err != nil {
		p.t.Fatalf("peer read: %v", err)
	}
	v := binary.BigEndian.Uint16(hdr)
	payload := make([]byte, v&0x7FFF)
	if _, err := io.ReadFull(p.conn, payload); err != nil {
		p.t.Fatalf("peer read: %v", err)
	}
	if v&0x8000 == 0 {
		return -1, payload
	}
	return int(payload[0]), payload[1:]
}

// readCmd skips M_NUL frames and returns the next command or data frame.
func (p *peer) readCmd() (int, string) {
	p.t.Helper()
	for {
		cmd, data := p.read()
		if cmd != M_NUL {
			return cmd, string(data)
		}
	}
}

// expectClosed checks that momail sends nothing more and closes the connection.
func (p *peer) expectClosed() {
	p.t.Helper()
	p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, err := p.conn.Read(make([]byte, 1)); err == nil || n > 0 {
		p.t.Fatalf("expected connection close, got more data")
	}
}

func mustAddr(t *testing.T, s string) *ftn.FidoAddress {
	t.Helper()
	a, err := ftn.ParseFidoAddress(s, 2)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func testConfig(t *testing.T, links ...config.Link) *config.Config {
	dir := t.TempDir()
	for i := range links {
		links[i].ParsedAddress = mustAddr(t, links[i].Address)
	}
	return &config.Config{
		Address:         "2:5020/1",
		ParsedAddress:   mustAddr(t, "2:5020/1"),
		DefaultZone:     2,
		NodelistFlags:   "CM,IBN",
		Version:         "test",
		Outbound:        filepath.Join(dir, "out"),
		TempInbound:     filepath.Join(dir, "tmp"),
		InsecureInbound: filepath.Join(dir, "in"),
		SecureInbound:   filepath.Join(dir, "secure"),
		Links:           links,
	}
}

// startSession runs a momail session on one end of a loopback TCP connection
// and returns the strict peer on the other end and the session's result.
func startSession(t *testing.T, cfg *config.Config, remoteLink *config.Link) (*peer, <-chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close(); server.Close() })

	done := make(chan error, 1)
	go func() { done <- NewSession(server, cfg, remoteLink).Run() }()
	return &peer{t: t, conn: client}, done
}

func waitSession(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil && err != errSessionFinished {
			t.Fatalf("session ended with error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("session did not finish")
	}
}

// Calling a password-less link: momail must send M_PWD "-" and must not send
// M_FILE or M_EOB before the answering side's M_OK.
func TestOutgoingPasswordlessSendsPwdAndWaitsForOK(t *testing.T) {
	link := config.Link{Address: "2:5020/2"}
	cfg := testConfig(t, link)
	p, done := startSession(t, cfg, &cfg.Links[0])

	p.send(M_NUL, "OPT CRAM-MD5-0123456789abcdef0123456789abcdef")
	p.send(M_ADR, "2:5020/2@fidonet")

	if cmd, _ := p.readCmd(); cmd != M_ADR {
		t.Fatalf("expected M_ADR, got %d", cmd)
	}
	if cmd, data := p.readCmd(); cmd != M_PWD || data != "-" {
		t.Fatalf("expected M_PWD \"-\", got cmd %d %q", cmd, data)
	}

	// Nothing may follow until we answer with M_OK.
	p.conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, _ := p.conn.Read(make([]byte, 1)); n > 0 {
		t.Fatal("momail sent a frame before receiving M_OK")
	}

	p.send(M_OK, "non-secure")
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB, got %d", cmd)
	}
	p.send(M_EOB, "")
	waitSession(t, done)
}

// An unknown node calls in: momail must wait for its M_PWD and answer with
// M_OK before starting the file phase, and must never send M_PWD itself.
func TestIncomingUnknownNodeWaitsForPwd(t *testing.T) {
	cfg := testConfig(t)
	p, done := startSession(t, cfg, nil)

	p.send(M_NUL, "SYS strict peer")
	p.send(M_ADR, "2:5020/99@fidonet")

	if cmd, _ := p.readCmd(); cmd != M_ADR {
		t.Fatalf("expected M_ADR, got %d", cmd)
	}
	p.conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, _ := p.conn.Read(make([]byte, 1)); n > 0 {
		t.Fatal("momail sent a frame before receiving M_PWD")
	}

	p.send(M_PWD, "-")
	if cmd, _ := p.readCmd(); cmd != M_OK {
		t.Fatalf("expected M_OK, got %d", cmd)
	}
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB, got %d", cmd)
	}
	p.send(M_EOB, "")
	waitSession(t, done)
}

// momail must not send M_EOB until the remote has confirmed every file it
// was sent, and must delete netmail only after M_GOT.
func TestEOBWaitsForGot(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)

	outDir := filepath.Join(cfg.Outbound, "outbound")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	netmail := filepath.Join(outDir, fmt.Sprintf("%04x%04x.out", 5020, 2))
	if err := os.WriteFile(netmail, []byte("packet"), 0644); err != nil {
		t.Fatal(err)
	}

	p, done := startSession(t, cfg, &cfg.Links[0])
	p.send(M_ADR, "2:5020/2@fidonet")
	if cmd, _ := p.readCmd(); cmd != M_ADR {
		t.Fatalf("expected M_ADR, got %d", cmd)
	}
	if cmd, data := p.readCmd(); cmd != M_PWD || data != "secret" {
		t.Fatalf("expected plain M_PWD, got cmd %d %q", cmd, data)
	}
	p.send(M_OK, "secure")

	cmd, args := p.readCmd()
	if cmd != M_FILE {
		t.Fatalf("expected M_FILE, got %d", cmd)
	}
	var name string
	var size int
	fmt.Sscanf(args, "%s %d", &name, &size)
	if c, data := p.read(); c != -1 || len(data) != size {
		t.Fatalf("expected %d-byte data frame, got cmd %d len %d", size, c, len(data))
	}

	// Hold back M_GOT: momail must not send M_EOB in the meantime.
	p.conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, _ := p.conn.Read(make([]byte, 1)); n > 0 {
		t.Fatal("momail sent M_EOB before the file was confirmed")
	}
	if _, err := os.Stat(netmail); err != nil {
		t.Fatal("netmail deleted before M_GOT")
	}

	p.send(M_GOT, fmt.Sprintf("%s %d 0", name, size))
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB after M_GOT, got %d", cmd)
	}

	// Our turn to send: an empty file must be confirmed without data frames.
	p.send(M_FILE, "empty.txt 0 0 0")
	if cmd, data := p.readCmd(); cmd != M_GOT {
		t.Fatalf("expected M_GOT for empty file, got cmd %d %q", cmd, data)
	}
	p.send(M_EOB, "")
	p.expectClosed()
	waitSession(t, done)

	if _, err := os.Stat(netmail); !os.IsNotExist(err) {
		t.Fatal("netmail not deleted after M_GOT")
	}
	if _, err := os.Stat(filepath.Join(cfg.SecureInbound, "empty.txt")); err != nil {
		t.Fatalf("empty file not in secure inbound: %v", err)
	}
}

// M_SKIP also counts as a confirmation; the skipped file must not be deleted.
func TestEOBAfterSkipKeepsFile(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)

	outDir := filepath.Join(cfg.Outbound, "outbound")
	os.MkdirAll(outDir, 0755)
	netmail := filepath.Join(outDir, fmt.Sprintf("%04x%04x.out", 5020, 2))
	os.WriteFile(netmail, []byte("packet"), 0644)

	p, done := startSession(t, cfg, &cfg.Links[0])
	p.send(M_ADR, "2:5020/2@fidonet")
	p.readCmd() // M_ADR
	p.readCmd() // M_PWD
	p.send(M_OK, "secure")

	_, args := p.readCmd()
	var name string
	fmt.Sscanf(args, "%s", &name)
	p.read() // data
	p.send(M_SKIP, name+" 6 0")
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB after M_SKIP, got %d", cmd)
	}
	p.send(M_EOB, "")
	waitSession(t, done)

	if _, err := os.Stat(netmail); err != nil {
		t.Fatal("skipped netmail was deleted")
	}
}

func writeNetmail(t *testing.T, cfg *config.Config, ext, content string) string {
	t.Helper()
	outDir := filepath.Join(cfg.Outbound, "outbound")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(outDir, fmt.Sprintf("%04x%04x%s", 5020, 2, ext))
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// outgoingHandshake plays the answering side of a password-protected session.
func outgoingHandshake(t *testing.T, p *peer, adr string) {
	t.Helper()
	p.send(M_ADR, adr)
	if cmd, _ := p.readCmd(); cmd != M_ADR {
		t.Fatalf("expected M_ADR, got %d", cmd)
	}
	if cmd, _ := p.readCmd(); cmd != M_PWD {
		t.Fatalf("expected M_PWD, got %d", cmd)
	}
	p.send(M_OK, "secure")
}

// receiveFile reads one M_FILE and its data frames and returns the name.
func (p *peer) receiveFile() (string, int) {
	p.t.Helper()
	cmd, args := p.readCmd()
	if cmd != M_FILE {
		p.t.Fatalf("expected M_FILE, got %d %q", cmd, args)
	}
	var name string
	var size int
	fmt.Sscanf(args, "%s %d", &name, &size)
	for got := 0; got < size; {
		c, data := p.read()
		if c != -1 {
			p.t.Fatalf("expected data frame, got cmd %d", c)
		}
		got += len(data)
	}
	return name, size
}

// A typical outgoing call: the remote has nothing for us and sends M_EOB
// straight away. Its M_GOT for our netmail arrives after that, and the
// netmail must still be deleted.
func TestNetmailDeletedWhenRemoteSentEOBFirst(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	netmail := writeNetmail(t, cfg, ".dut", "direct netmail packet")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	p.send(M_EOB, "")

	name, size := p.receiveFile()
	time.Sleep(100 * time.Millisecond)
	p.send(M_GOT, fmt.Sprintf("%s %d 0", name, size))
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB, got %d", cmd)
	}
	waitSession(t, done)

	if _, err := os.Stat(netmail); !os.IsNotExist(err) {
		t.Fatal("direct netmail was not deleted after M_GOT")
	}
}

// Several netmail flavours in one session must go out under distinct names,
// and each must be deleted by its own M_GOT. A remote that lists the same
// AKA twice must not get the netmail twice.
func TestNetmailFlavoursUniqueNamesAndNoDuplicates(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	crash := writeNetmail(t, cfg, ".cut", "crash")
	direct := writeNetmail(t, cfg, ".dut", "direct")
	normal := writeNetmail(t, cfg, ".out", "normal")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet 2:5020/2.0@fidonet")
	p.send(M_EOB, "")

	names := map[string]bool{}
	for i := 0; i < 3; i++ {
		name, size := p.receiveFile()
		if names[name] {
			t.Fatalf("netmail name %s sent twice", name)
		}
		names[name] = true
		p.send(M_GOT, fmt.Sprintf("%s %d 0", name, size))
	}
	if cmd, args := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB after 3 files, got %d %q", cmd, args)
	}
	waitSession(t, done)

	for _, f := range []string{crash, direct, normal} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Fatalf("%s was not deleted", filepath.Base(f))
		}
	}
}

// writeFlow creates the files and a .flo for 2:5020/2 and returns the paths.
func writeFlow(t *testing.T, cfg *config.Config, lines func(dir string) []string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	outDir := filepath.Join(cfg.Outbound, "outbound")
	os.MkdirAll(outDir, 0755)
	flo := filepath.Join(outDir, fmt.Sprintf("%04x%04x.flo", 5020, 2))
	content := ""
	for _, l := range lines(dir) {
		content += l + "\r\n"
	}
	if err := os.WriteFile(flo, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return flo, dir
}

func mkfile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Confirmed entries leave the flow file ("^" deleted, "#" truncated),
// skipped and missing ones are handled, and the flow file keeps only what
// still has to go out.
func TestFlowFileKeepsUnconfirmedEntries(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)

	var delFile, keepFile, truncFile, skipFile string
	flo, _ := writeFlow(t, cfg, func(dir string) []string {
		delFile = mkfile(t, filepath.Join(dir, "a.pkt"), "aaaa")
		keepFile = mkfile(t, filepath.Join(dir, "b.zip"), "bbbb")
		truncFile = mkfile(t, filepath.Join(dir, "c.su0"), "cccc")
		skipFile = mkfile(t, filepath.Join(dir, "d.tic"), "dddd")
		return []string{
			"^" + delFile,
			keepFile,
			"#" + truncFile,
			skipFile,
			"^" + filepath.Join(dir, "missing.pkt"),
			"~" + filepath.Join(dir, "already-sent.zip"),
		}
	})

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	p.send(M_EOB, "")

	for i := 0; i < 4; i++ {
		name, size := p.receiveFile()
		if name == "d.tic" {
			p.send(M_SKIP, fmt.Sprintf("%s %d 0", name, size))
		} else {
			p.send(M_GOT, fmt.Sprintf("%s %d 0", name, size))
		}
	}
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB, got %d", cmd)
	}
	waitSession(t, done)

	if _, err := os.Stat(delFile); !os.IsNotExist(err) {
		t.Error("^ file not deleted")
	}
	if info, err := os.Stat(truncFile); err != nil || info.Size() != 0 {
		t.Error("# file not truncated")
	}
	if _, err := os.Stat(keepFile); err != nil {
		t.Error("plain file was deleted")
	}
	data, err := os.ReadFile(flo)
	if err != nil {
		t.Fatalf("flow file removed although an entry was skipped: %v", err)
	}
	if got, want := string(data), skipFile+"\n"; got != want {
		t.Errorf("flow file = %q, want %q", got, want)
	}
}

// If the session breaks before M_GOT, the flow file and its files must stay.
func TestFlowFileUntouchedWhenSessionDrops(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)

	var bundle string
	flo, _ := writeFlow(t, cfg, func(dir string) []string {
		bundle = mkfile(t, filepath.Join(dir, "e.we1"), "eeee")
		return []string{"^" + bundle}
	})
	before, _ := os.ReadFile(flo)

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	p.receiveFile()
	p.conn.Close()
	<-done

	after, err := os.ReadFile(flo)
	if err != nil || string(after) != string(before) {
		t.Fatalf("flow file changed: %q -> %q (%v)", before, after, err)
	}
	if _, err := os.Stat(bundle); err != nil {
		t.Fatal("bundle deleted without M_GOT")
	}
}

// An empty flow file is a poll; it must be removed after the session.
func TestPollFileRemoved(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	outDir := filepath.Join(cfg.Outbound, "outbound")
	os.MkdirAll(outDir, 0755)
	poll := mkfile(t, filepath.Join(outDir, fmt.Sprintf("%04x%04x.clo", 5020, 2)), "")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB, got %d", cmd)
	}
	p.send(M_EOB, "")
	waitSession(t, done)

	if _, err := os.Stat(poll); !os.IsNotExist(err) {
		t.Fatal("poll file not removed")
	}
}

// next returns the next command from momail, skipping M_NUL and M_EOB (when
// momail has nothing to send, its M_EOB can come at any point).
func (p *peer) next() (int, string) {
	p.t.Helper()
	for {
		cmd, data := p.readCmd()
		if cmd != M_EOB {
			return cmd, data
		}
	}
}

// finish ends a session in which momail had nothing to send and checks that
// it sends no further command (such as M_GOT) before closing.
func (p *peer) finish(done <-chan error) {
	p.t.Helper()
	p.send(M_EOB, "")
	for {
		p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		hdr := make([]byte, 2)
		if _, err := io.ReadFull(p.conn, hdr); err != nil {
			break // closed
		}
		v := binary.BigEndian.Uint16(hdr)
		payload := make([]byte, v&0x7FFF)
		io.ReadFull(p.conn, payload)
		if v&0x8000 != 0 && payload[0] != M_EOB && payload[0] != M_NUL {
			p.t.Fatalf("unexpected command %d %q at end of session", payload[0], payload[1:])
		}
	}
	waitSession(p.t, done)
}

func TestResumeAtUnknownOffsetAsksForWhatWeHave(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	mkpart(t, cfg, "2:5020/2", true, "x.pkt", 10, "123", "abc")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")

	p.send(M_FILE, "x.pkt 10 123 5")
	if cmd, data := p.next(); cmd != M_GET || data != "x.pkt 10 123 3" {
		t.Fatalf("expected M_GET \"x.pkt 10 123 3\", got %d %q", cmd, data)
	}
	p.sendData([]byte("zzzzz")) // in flight before the remote saw M_GET: ignored
	p.send(M_FILE, "x.pkt 10 123 3")
	p.sendData([]byte("defghij"))
	if cmd, data := p.next(); cmd != M_GOT || data != "x.pkt 10 123" {
		t.Fatalf("expected M_GOT, got %d %q", cmd, data)
	}
	p.finish(done)

	got, _ := os.ReadFile(filepath.Join(cfg.SecureInbound, "x.pkt"))
	if string(got) != "abcdefghij" {
		t.Fatalf("received %q, want %q", got, "abcdefghij")
	}
}

func TestResumeDropsBytesPastOffset(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	mkpart(t, cfg, "2:5020/2", true, "x.pkt", 10, "123", "abcXXXXXX")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")

	p.send(M_FILE, "x.pkt 10 123 3")
	p.sendData([]byte("defghij"))
	if cmd, _ := p.next(); cmd != M_GOT {
		t.Fatalf("expected M_GOT, got %d", cmd)
	}
	p.finish(done)

	got, _ := os.ReadFile(filepath.Join(cfg.SecureInbound, "x.pkt"))
	if string(got) != "abcdefghij" {
		t.Fatalf("received %q, want %q", got, "abcdefghij")
	}
}

// A file cut short by M_EOB is neither confirmed nor moved to inbound; the
// partial file stays in temp for a later resume.
func TestPartialFileAtEOBNotAccepted(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	p.send(M_FILE, "y.pkt 10 0 0")
	p.sendData([]byte("1234"))
	p.finish(done)

	if _, err := os.Stat(filepath.Join(cfg.SecureInbound, "y.pkt")); !os.IsNotExist(err) {
		t.Fatal("partial file was moved to inbound")
	}
	part := tempPartPath(cfg.TempInbound, mustAddr(t, "2:5020/2"), true, "y.pkt", 10, "0")
	if info, err := os.Stat(part); err != nil || info.Size() != 4 {
		t.Fatal("partial file not kept in temp for resume")
	}
}

// "M_OK non-secure" after we sent a real password: the session is unprotected.
func TestNonSecureOKGoesToInsecureInbound(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)

	p, done := startSession(t, cfg, &cfg.Links[0])
	p.send(M_ADR, "2:5020/2@fidonet")
	p.readCmd() // M_ADR
	p.readCmd() // M_PWD
	p.send(M_OK, "non-secure")

	p.send(M_FILE, "z.pkt 3 0 0")
	p.sendData([]byte("zzz"))
	if cmd, _ := p.next(); cmd != M_GOT {
		t.Fatalf("expected M_GOT, got %d", cmd)
	}
	p.finish(done)

	if _, err := os.Stat(filepath.Join(cfg.InsecureInbound, "z.pkt")); err != nil {
		t.Fatal("file from non-secure session not in insecure inbound")
	}
	if _, err := os.Stat(filepath.Join(cfg.SecureInbound, "z.pkt")); !os.IsNotExist(err) {
		t.Fatal("file from non-secure session went to secure inbound")
	}
}

func TestCalledAddressMustBePresented(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	writeNetmail(t, cfg, ".dut", "for 5020/2 only")

	p, done := startSession(t, cfg, &cfg.Links[0])
	p.send(M_ADR, "2:5020/3@fidonet")
	if cmd, _ := p.readCmd(); cmd != M_ADR {
		t.Fatalf("expected M_ADR, got %d", cmd)
	}
	if cmd, data := p.readCmd(); cmd != M_ERR {
		t.Fatalf("expected M_ERR, got %d %q", cmd, data)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("session succeeded without the called address")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("session did not end")
	}
}

// mkpart creates a partial file in temp as a session with addr would have left it.
func mkpart(t *testing.T, cfg *config.Config, addr string, secure bool, name string, size int64, ts, content string) string {
	t.Helper()
	path := tempPartPath(cfg.TempInbound, mustAddr(t, addr), secure, name, size, ts)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	return mkfile(t, path, content)
}

// A partial file left by one node must not be resumed by another node that
// sends a file of the same name, nor by the same node for a changed file.
func TestPartialFilesAreNotShared(t *testing.T) {
	cases := []struct {
		name, partAddr string
		partSize       int64
		partTime       string
	}{
		{"other node, same file", "2:5020/3", 10, "0"},
		{"same node, changed file", "2:5020/2", 12, "99"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			link := config.Link{Address: "2:5020/2", Password: "secret"}
			cfg := testConfig(t, link)
			mkpart(t, cfg, tc.partAddr, true, "same.pkt", tc.partSize, tc.partTime, "OTHR")

			p, done := startSession(t, cfg, &cfg.Links[0])
			outgoingHandshake(t, p, "2:5020/2@fidonet")
			p.send(M_FILE, "same.pkt 10 0 4")
			if cmd, data := p.next(); cmd != M_GET || data != "same.pkt 10 0 0" {
				t.Fatalf("expected M_GET from 0, got %d %q", cmd, data)
			}
			p.send(M_FILE, "same.pkt 10 0 0")
			p.sendData([]byte("0123456789"))
			if cmd, _ := p.next(); cmd != M_GOT {
				t.Fatalf("expected M_GOT, got %d", cmd)
			}
			p.finish(done)

			got, _ := os.ReadFile(filepath.Join(cfg.SecureInbound, "same.pkt"))
			if string(got) != "0123456789" {
				t.Fatalf("received %q", got)
			}
		})
	}
}

// A file of the same name already waiting in inbound must not be replaced.
func TestInboundFileNotOverwritten(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	os.MkdirAll(cfg.SecureInbound, 0755)
	mkfile(t, filepath.Join(cfg.SecureInbound, "0000fffe.SU0"), "first")
	mkfile(t, filepath.Join(cfg.SecureInbound, "0000fffe.SU1"), "second")
	mkfile(t, filepath.Join(cfg.SecureInbound, "abc.pkt"), "first")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	for _, name := range []string{"0000fffe.SU0", "abc.pkt"} {
		p.send(M_FILE, name+" 3 0 0")
		p.sendData([]byte("new"))
		if cmd, data := p.next(); cmd != M_GOT || data != name+" 3 0" {
			t.Fatalf("expected M_GOT for %s, got %d %q", name, cmd, data)
		}
	}
	p.finish(done)

	want := map[string]string{
		"0000fffe.SU0": "first",
		"0000fffe.SU1": "second",
		"0000fffe.SU2": "new",
		"abc.pkt":      "first",
		"abc-1.pkt":    "new",
	}
	for name, content := range want {
		got, err := os.ReadFile(filepath.Join(cfg.SecureInbound, name))
		if err != nil || string(got) != content {
			t.Errorf("%s = %q (%v), want %q", name, got, err, content)
		}
	}
}

// Two sessions must never write the same partial file at once.
func TestBusyPartialFileIsSkipped(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	path := tempPartPath(cfg.TempInbound, mustAddr(t, "2:5020/2"), true, "busy.pkt", 10, "0")
	if !claimTemp(path, "other session") {
		t.Fatal("could not claim")
	}
	defer releaseTemp(path)

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	p.send(M_FILE, "busy.pkt 10 0 0")
	p.sendData([]byte("0123456789"))
	if cmd, data := p.next(); cmd != M_SKIP || data != "busy.pkt 10 0" {
		t.Fatalf("expected M_SKIP, got %d %q", cmd, data)
	}
	p.finish(done)
}

func TestCleanStalePartials(t *testing.T) {
	cfg := testConfig(t)
	cfg.StalePartialTimeout = 72
	old := time.Now().Add(-73 * time.Hour)
	age := func(path string) string {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		return path
	}

	stale := age(mkpart(t, cfg, "2:5020/2", true, "old.pkt", 10, "0", "old"))
	fresh := mkpart(t, cfg, "2:5020/2", true, "new.pkt", 10, "0", "new")
	busy := age(mkpart(t, cfg, "2:5020/3", true, "busy.pkt", 10, "0", "busy"))
	lonely := age(mkpart(t, cfg, "2:5020/4", false, "gone.pkt", 10, "0", "gone"))
	legacy := age(mkfile(t, filepath.Join(cfg.TempInbound, "legacy.pkt"), "v1 layout"))

	claimTemp(busy, "a session")
	defer releaseTemp(busy)

	if n := CleanStalePartials(cfg); n != 3 {
		t.Errorf("removed %d files, want 3", n)
	}
	for _, f := range []string{stale, lonely, legacy} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s not removed", f)
		}
	}
	for _, f := range []string{fresh, busy} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s removed: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(lonely)); !os.IsNotExist(err) {
		t.Error("empty node directory not removed")
	}
	if _, err := os.Stat(cfg.TempInbound); err != nil {
		t.Error("temp_inbound itself removed")
	}

	// A negative timeout keeps everything.
	cfg.StalePartialTimeout = -1
	age(fresh)
	if n := CleanStalePartials(cfg); n != 0 {
		t.Errorf("removed %d files with cleanup disabled", n)
	}
}

// The remote offers a file from the start, but we hold part of it from an
// interrupted session: we ask it to continue from there.
func TestReceiverInitiatedResume(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	mkpart(t, cfg, "2:5020/2", true, "x.pkt", 10, "123", "abcd")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")

	p.send(M_FILE, "x.pkt 10 123 0")
	p.sendData([]byte("ABCDEFGHIJ")) // sent before the remote saw M_GET: ignored
	if cmd, data := p.next(); cmd != M_GET || data != "x.pkt 10 123 4" {
		t.Fatalf("expected M_GET \"x.pkt 10 123 4\", got %d %q", cmd, data)
	}
	p.send(M_FILE, "x.pkt 10 123 4")
	p.sendData([]byte("efghij"))
	if cmd, data := p.next(); cmd != M_GOT || data != "x.pkt 10 123" {
		t.Fatalf("expected M_GOT, got %d %q", cmd, data)
	}
	p.finish(done)

	got, _ := os.ReadFile(filepath.Join(cfg.SecureInbound, "x.pkt"))
	if string(got) != "abcdefghij" {
		t.Fatalf("received %q, want %q", got, "abcdefghij")
	}
}

// A remote that ignores our M_GET and offers the file from the start again
// gets it accepted from the start; a partial file of another version of the
// file does not trigger a resume at all.
func TestReceiverResumeFallbacks(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	mkpart(t, cfg, "2:5020/2", true, "x.pkt", 10, "123", "abcd")
	mkpart(t, cfg, "2:5020/2", true, "y.pkt", 12, "1", "stale")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")

	p.send(M_FILE, "x.pkt 10 123 0")
	if cmd, _ := p.next(); cmd != M_GET {
		t.Fatalf("expected M_GET, got %d", cmd)
	}
	p.send(M_FILE, "x.pkt 10 123 0")
	p.sendData([]byte("0123456789"))
	if cmd, _ := p.next(); cmd != M_GOT {
		t.Fatalf("expected M_GOT for x.pkt from start, got %d", cmd)
	}

	p.send(M_FILE, "y.pkt 10 0 0")
	p.sendData([]byte("0123456789"))
	if cmd, data := p.next(); cmd != M_GOT || data != "y.pkt 10 0" {
		t.Fatalf("expected M_GOT for y.pkt without resume, got %d %q", cmd, data)
	}
	p.finish(done)

	for _, n := range []string{"x.pkt", "y.pkt"} {
		got, _ := os.ReadFile(filepath.Join(cfg.SecureInbound, n))
		if string(got) != "0123456789" {
			t.Errorf("%s = %q", n, got)
		}
	}
}

// NR mode: the sender announces offset -1 and waits for our M_GET.
func TestNonReliableModeOffset(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	mkpart(t, cfg, "2:5020/2", true, "r.pkt", 10, "7", "abc")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")

	p.send(M_FILE, "n.pkt 5 7 -1")
	if cmd, data := p.next(); cmd != M_GET || data != "n.pkt 5 7 0" {
		t.Fatalf("expected M_GET from 0, got %d %q", cmd, data)
	}
	p.send(M_FILE, "n.pkt 5 7 0")
	p.sendData([]byte("hello"))
	if cmd, _ := p.next(); cmd != M_GOT {
		t.Fatalf("expected M_GOT, got %d", cmd)
	}

	p.send(M_FILE, "r.pkt 10 7 -1")
	if cmd, data := p.next(); cmd != M_GET || data != "r.pkt 10 7 3" {
		t.Fatalf("expected M_GET from 3, got %d %q", cmd, data)
	}
	p.send(M_FILE, "r.pkt 10 7 3")
	p.sendData([]byte("defghij"))
	if cmd, _ := p.next(); cmd != M_GOT {
		t.Fatalf("expected M_GOT, got %d", cmd)
	}
	p.finish(done)

	if got, _ := os.ReadFile(filepath.Join(cfg.SecureInbound, "r.pkt")); string(got) != "abcdefghij" {
		t.Fatalf("r.pkt = %q", got)
	}
}

// The other direction: the remote holds part of our file and asks for the
// rest with M_GET. We resend from that offset and delete the netmail once
// it is confirmed.
func TestSenderHonoursResumeRequest(t *testing.T) {
	link := config.Link{Address: "2:5020/2", Password: "secret"}
	cfg := testConfig(t, link)
	netmail := writeNetmail(t, cfg, ".dut", "0123456789")

	p, done := startSession(t, cfg, &cfg.Links[0])
	outgoingHandshake(t, p, "2:5020/2@fidonet")
	p.send(M_EOB, "")

	cmd, args := p.readCmd()
	if cmd != M_FILE {
		t.Fatalf("expected M_FILE, got %d", cmd)
	}
	var name, ts string
	var size int
	fmt.Sscanf(args, "%s %d %s", &name, &size, &ts)
	p.send(M_GET, fmt.Sprintf("%s %d %s 4", name, size, ts))

	// Skip whatever was already in flight until the resent M_FILE.
	want := fmt.Sprintf("%s %d %s 4", name, size, ts)
	for {
		c, data := p.read()
		if c == M_FILE {
			if string(data) != want {
				t.Fatalf("resent M_FILE %q, want %q", data, want)
			}
			break
		}
	}
	if c, data := p.read(); c != -1 || string(data) != "456789" {
		t.Fatalf("expected rest of file, got %d %q", c, data)
	}
	p.send(M_GOT, fmt.Sprintf("%s %d %s", name, size, ts))
	if cmd, _ := p.readCmd(); cmd != M_EOB {
		t.Fatalf("expected M_EOB, got %d", cmd)
	}
	waitSession(t, done)

	if _, err := os.Stat(netmail); !os.IsNotExist(err) {
		t.Fatal("netmail not deleted after resumed transfer")
	}
}

// The dashboard shows why a session failed.
func TestFailedSessionReasonReachesMonitor(t *testing.T) {
	link := config.Link{Address: "2:5020/7", Password: "secret"}
	cfg := testConfig(t, link)
	p, done := startSession(t, cfg, &cfg.Links[0])
	p.send(M_ADR, "2:5020/8@fidonet")
	p.readCmd() // M_ADR
	p.readCmd() // M_ERR
	<-done

	items, _ := monitor.Sessions(0, 50, "2:5020/7", false)
	if len(items) == 0 || items[0].State != "Error" || !strings.Contains(items[0].Error, "did not present called address") {
		t.Fatalf("monitor history: %+v", items)
	}
}

func TestTriggerMaskIgnoresCase(t *testing.T) {
	cases := []struct {
		mask, name string
		want       bool
	}{
		{"*.mo?", "0000FFFF.MO0", true},
		{"*.mo?", "0000ffff.mo0", true},
		{"*.MO?", "0000ffff.mo1", true},
		{"*.tic", "ABCD1234.TIC", true},
		{"*.pkt", "0000ffff.mo0", false},
	}
	for _, c := range cases {
		got, err := matchTriggerMask(c.mask, c.name)
		if err != nil {
			t.Fatalf("matchTriggerMask(%q, %q): %v", c.mask, c.name, err)
		}
		if got != c.want {
			t.Errorf("matchTriggerMask(%q, %q) = %v, want %v", c.mask, c.name, got, c.want)
		}
	}
}

func TestUppercaseBundleQueuesLowercaseTrigger(t *testing.T) {
	s := &Session{config: &config.Config{Triggers: []config.Trigger{
		{Masks: []string{"*.mo?"}, Command: "toss {file}", RunAfterSession: true},
	}}}
	s.executeTriggers("/inbound/0000FFFF.MO0")
	if len(s.pendingCommands) != 1 || s.pendingCommands[0] != "toss /inbound/0000FFFF.MO0" {
		t.Fatalf("pendingCommands = %q, want the bundle's toss command", s.pendingCommands)
	}
}

func TestTriggersRunJobsAndActions(t *testing.T) {
	var got []string
	RunJob = func(name, reason string) error { got = append(got, "job "+name+" ("+reason+")"); return nil }
	DoAction = func(action, reason string) error { got = append(got, "action "+action); return nil }
	defer func() { RunJob, DoAction = nil, nil }()
	s := &Session{config: &config.Config{Triggers: []config.Trigger{
		{Masks: []string{"nodelist.*"}, Run: "nodelist", RunAfterSession: true},
		{Masks: []string{"*.req"}, Action: "scan"},
	}}}
	s.executeTriggers("/inbound/NODELIST.335")
	if len(got) != 0 {
		t.Fatalf("ran before the session ended: %v", got)
	}
	s.executeTriggers("/inbound/0000ffff.req")
	if len(got) != 1 || got[0] != "action scan" {
		t.Fatalf("immediate action: %v", got)
	}
	s.executePendingTriggers()
	if len(got) != 2 || got[1] != "job nodelist (trigger nodelist.*: NODELIST.335)" {
		t.Fatalf("after the session: %v", got)
	}
}
