package binkp

// BinkP over TLS ("binkps"): TLS from the first byte on a port of its own
// (24553 by convention, as BinkIT, Mystic and NetBBS use), with an ordinary
// BinkP session inside. Passwords and CRAM-MD5 work as without TLS.
//
// momail also announces its TLS port in every session, as an OPT word
// ("BINKPS:24553"), which other mailers ignore (binkd's OPT parser skips
// words it does not know). A momail that calls a link and sees it, in a
// session checked by password, remembers it: from then on it calls that
// link over TLS only, pins the certificate it gets on the first such call,
// and never falls back to plain.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/logutil"
)

// announcedTLSPort is the TLS port momail tells others about: 0 for none.
func announcedTLSPort(cfg *config.Config) int {
	if cfg.TLSPort <= 0 || cfg.TLSAnnouncePort < 0 {
		return 0
	}
	if cfg.TLSAnnouncePort > 0 {
		return cfg.TLSAnnouncePort
	}
	return cfg.TLSPort
}

// DefaultTLSPort is the usual binkps port.
const DefaultTLSPort = 24553

// announceWord is the OPT word announcing momail's TLS port.
const announceWord = "BINKPS:"

// TLSPeer is what momail knows about a link's TLS: the port it announced
// and the certificate it pinned.
type TLSPeer struct {
	Port int `json:"port,omitempty"`
	// Pin is the SHA-256 of the link's certificate (hex), kept from the
	// first TLS call that ended in a checked session.
	Pin       string    `json:"pin,omitempty"`
	LearnedAt time.Time `json:"learned_at,omitzero"`
	PinnedAt  time.Time `json:"pinned_at,omitzero"`
}

// tlsStore keeps TLSPeer per link address in a JSON file (tls_state).
type tlsStore struct {
	mu    sync.Mutex
	path  string
	peers map[string]TLSPeer
	err   error     // why the file could not be read, if it could not
	mtime time.Time // of the file when read: a changed one is read again
	size  int64
}

var (
	storesMu sync.Mutex
	stores   = map[string]*tlsStore{}
)

// store returns the store for the file path (one per file, shared by all
// sessions).
func store(path string) *tlsStore {
	storesMu.Lock()
	defer storesMu.Unlock()
	if s, ok := stores[path]; ok {
		return s
	}
	s := &tlsStore{path: path, peers: map[string]TLSPeer{}}
	stores[path] = s
	return s
}

// refresh reads the file again if it changed since it was read (the
// sysop removed a pin, say). Called with mu held.
func (s *tlsStore) refresh() {
	if s.path == "" {
		return
	}
	fi, err := os.Stat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.peers, s.err, s.mtime, s.size = map[string]TLSPeer{}, nil, time.Time{}, 0
		return
	}
	if err == nil && fi.ModTime().Equal(s.mtime) && fi.Size() == s.size && s.err == nil {
		return
	}
	peers := map[string]TLSPeer{}
	data, err := os.ReadFile(s.path)
	if err == nil {
		if err = json.Unmarshal(data, &peers); err != nil {
			err = fmt.Errorf("%s: %w", s.path, err)
		}
	}
	if err != nil {
		s.err = err
		return
	}
	s.peers, s.err, s.mtime, s.size = peers, nil, fi.ModTime(), fi.Size()
}

func (s *tlsStore) get(addr string) TLSPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	return s.peers[addr]
}

// update changes a peer's entry and writes the file.
func (s *tlsStore) update(addr string, fn func(*TLSPeer)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	if s.err != nil {
		// Do not overwrite a file we could not read: it may hold pins.
		return s.err
	}
	p := s.peers[addr]
	fn(&p)
	s.peers[addr] = p
	return s.save()
}

// remove forgets a peer and writes the file. It reports whether there
// was anything to forget.
func (s *tlsStore) remove(addr string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	if s.err != nil {
		return false, s.err
	}
	if _, ok := s.peers[addr]; !ok {
		return false, nil
	}
	delete(s.peers, addr)
	return true, s.save()
}

// save writes the file. Called with mu held.
func (s *tlsStore) save() error {
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.peers, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	if fi, err := os.Stat(s.path); err == nil {
		s.mtime, s.size = fi.ModTime(), fi.Size()
	}
	return nil
}

// LinkTLS is what momail knows and does about a link's TLS, for the
// dashboard.
type LinkTLS struct {
	// Mode is the link's tls setting: auto, pinned, verified or off.
	Mode string `json:"mode"`
	// Port is where the next call goes over TLS; 0 for a plain call.
	Port int `json:"port,omitempty"`
	// Announced is the TLS port the link announced in a session, learned
	// (auto mode only acts on it).
	Announced int        `json:"announced,omitempty"`
	LearnedAt *time.Time `json:"learned_at,omitzero"`
	// Pin is the SHA-256 of the certificate pinned for the link (hex).
	Pin      string     `json:"pin,omitempty"`
	PinnedAt *time.Time `json:"pinned_at,omitzero"`
	// Error is why tls_state could not be read, if it could not.
	Error string `json:"error,omitempty"`
}

// TLSOf tells what momail knows about a link's TLS.
func TLSOf(cfg *config.Config, link *config.Link) LinkTLS {
	st := store(cfg.TLSState)
	st.mu.Lock()
	st.refresh()
	peer, err := st.peers[linkAddr(link)], st.err
	st.mu.Unlock()
	t := LinkTLS{Mode: strings.ToLower(link.TLS), Announced: peer.Port, Pin: peer.Pin}
	if t.Mode == "" {
		t.Mode = "auto"
	}
	if err != nil {
		t.Error = err.Error()
	}
	if !peer.LearnedAt.IsZero() {
		at := peer.LearnedAt
		t.LearnedAt = &at
	}
	if !peer.PinnedAt.IsZero() {
		at := peer.PinnedAt
		t.PinnedAt = &at
	}
	t.Port = tlsFor(cfg, link).port
	return t
}

// ForgetTLS forgets the TLS port a link announced and the certificate
// pinned for it: a link in auto mode is called plain again until it
// announces TLS anew, and the next TLS call pins whatever certificate the
// link has then. It reports whether there was anything to forget.
func ForgetTLS(cfg *config.Config, addr string) (bool, error) {
	return store(cfg.TLSState).remove(addr)
}

func linkAddr(link *config.Link) string {
	if link.ParsedAddress != nil {
		return link.ParsedAddress.String()
	}
	return link.Address
}

// fingerprint is the SHA-256 of a certificate, hex.
func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// tlsCall is how a call uses TLS, decided before dialing.
type tlsCall struct {
	mode string // "pinned" or "verified"; "" for a plain call
	port int
	pin  string // the pinned certificate, "" for none yet
}

// tlsFor decides whether and how to call a link over TLS: its tls setting,
// or (by default) what it announced.
func tlsFor(cfg *config.Config, link *config.Link) tlsCall {
	mode := strings.ToLower(link.TLS)
	if mode == "off" {
		return tlsCall{}
	}
	peer := store(cfg.TLSState).get(linkAddr(link))
	if mode == "" {
		if peer.Port == 0 {
			return tlsCall{} // nothing announced: plain
		}
		mode = "pinned"
	}
	port := link.TLSPort
	if port == 0 {
		port = peer.Port
	}
	if port == 0 {
		port = DefaultTLSPort
	}
	c := tlsCall{mode: mode, port: port}
	if mode == "pinned" {
		c.pin = peer.Pin
	}
	return c
}

// errPinMismatch is a pinned link presenting another certificate.
var errPinMismatch = errors.New("certificate changed")

// clientTLS wraps a connection to a link in TLS and does the handshake.
// It returns the certificate's fingerprint, to pin it once the session
// has been checked.
func clientTLS(conn net.Conn, c tlsCall, serverName string, timeout time.Duration) (*tls.Conn, string, error) {
	var got string
	conf := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: serverName}
	if c.mode == "pinned" {
		// The certificate is checked against the pin, not against
		// certificate authorities: links mostly have self-signed ones.
		conf.InsecureSkipVerify = true
		conf.VerifyConnection = func(st tls.ConnectionState) error {
			if len(st.PeerCertificates) == 0 {
				return errors.New("no certificate")
			}
			got = fingerprint(st.PeerCertificates[0].Raw)
			if c.pin != "" && got != c.pin {
				return fmt.Errorf("%w: pinned %s, got %s", errPinMismatch, short(c.pin), short(got))
			}
			return nil
		}
	}
	tc := tls.Client(conn, conf)
	tc.SetDeadline(time.Now().Add(timeout))
	if err := tc.Handshake(); err != nil {
		return nil, "", fmt.Errorf("TLS: %w", err)
	}
	tc.SetDeadline(time.Time{})
	if got == "" && len(tc.ConnectionState().PeerCertificates) > 0 {
		got = fingerprint(tc.ConnectionState().PeerCertificates[0].Raw)
	}
	return tc, got, nil
}

func short(fp string) string {
	if len(fp) > 16 {
		return fp[:16] + "…"
	}
	return fp
}

// tlsLabel describes a TLS connection for the log and the session list.
func tlsLabel(st tls.ConnectionState, mode string) string {
	v := map[uint16]string{tls.VersionTLS12: "TLS 1.2", tls.VersionTLS13: "TLS 1.3"}[st.Version]
	if v == "" {
		v = "TLS"
	}
	if mode != "" {
		v += ", " + mode
	}
	return v
}

// serverCertificate loads tls_cert and tls_key, or makes a self-signed
// certificate and keeps it there when neither file exists.
func serverCertificate(cfg *config.Config) (tls.Certificate, error) {
	certFile, keyFile := cfg.TLSCert, cfg.TLSKey
	_, certErr := os.Stat(certFile)
	_, keyErr := os.Stat(keyFile)
	if errors.Is(certErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) {
		if err := makeSelfSigned(certFile, keyFile, cfg.Address); err != nil {
			return tls.Certificate{}, fmt.Errorf("making a self-signed certificate: %w", err)
		}
	}
	return tls.LoadX509KeyPair(certFile, keyFile)
}

func makeSelfSigned(certFile, keyFile, address string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "momail " + address},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(20, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	for _, f := range []string{certFile, keyFile} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	return os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

// parseAnnounce reads the TLS port from an OPT line ("OPT CRAM-MD5-...
// BINKPS:24553"); 0 when there is none.
func parseAnnounce(opt string) int {
	for _, w := range strings.Fields(opt) {
		if strings.HasPrefix(strings.ToUpper(w), announceWord) {
			if p, err := strconv.Atoi(w[len(announceWord):]); err == nil && p > 0 && p < 65536 {
				return p
			}
		}
	}
	return 0
}

// rememberTLS keeps what a checked session taught about the link's TLS: the
// port it announced (unless its tls setting is given), and on a pinned call
// the certificate, if none was pinned yet.
func (s *Session) rememberTLS() {
	if !s.handshakeOK || !s.secure() {
		return
	}
	link := s.activeLink
	addr := linkAddr(link)
	st := store(s.config.TLSState)
	peer := st.get(addr)
	if s.remoteTLSPort > 0 && link.TLS == "" && peer.Port != s.remoteTLSPort {
		err := st.update(addr, func(p *TLSPeer) { p.Port, p.LearnedAt = s.remoteTLSPort, time.Now() })
		if err != nil {
			log.Println(logutil.Error("TLS: remembering that %s answers TLS: %v", addr, err))
		} else if peer.Port == 0 {
			log.Println(logutil.Success("%s answers TLS on port %d: calls to it go over TLS from now on", addr, s.remoteTLSPort))
		}
	}
	if s.isOutgoing && s.tlsMode == "pinned" && s.tlsFingerprint != "" && peer.Pin == "" {
		err := st.update(addr, func(p *TLSPeer) { p.Pin, p.PinnedAt = s.tlsFingerprint, time.Now() })
		if err != nil {
			log.Println(logutil.Error("TLS: pinning the certificate of %s: %v", addr, err))
		} else {
			log.Println(logutil.Success("TLS: pinned the certificate of %s (%s)", addr, short(s.tlsFingerprint)))
		}
	}
}

// ServeTLS answers binkps on tls_port until ctx ends.
func ServeTLS(ctx context.Context, cfg *config.Config) error {
	cert, err := serverCertificate(cfg)
	if err != nil {
		return err
	}
	conf := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	addr := fmt.Sprintf(":%d", cfg.TLSPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}
	defer ln.Close()
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	if leaf, err := x509.ParseCertificate(cert.Certificate[0]); err == nil {
		ann := "announced as port " + strconv.Itoa(announcedTLSPort(cfg))
		if announcedTLSPort(cfg) == 0 {
			ann = "not announced"
		}
		log.Println(logutil.Info("BinkP over TLS listening on %s (certificate %s, %s)", addr, short(fingerprint(leaf.Raw)), ann))
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				log.Println(logutil.Error("Accept error (TLS): %v", err))
				continue
			}
		}
		go func() {
			tc := tls.Server(conn, conf)
			tc.SetDeadline(time.Now().Add(30 * time.Second))
			if err := tc.Handshake(); err != nil {
				log.Println(logutil.Warn("TLS handshake with %s failed: %v", conn.RemoteAddr(), err))
				conn.Close()
				return
			}
			tc.SetDeadline(time.Time{})
			label := tlsLabel(tc.ConnectionState(), "")
			log.Println(logutil.Info("Incoming connection from %s (%s)", conn.RemoteAddr(), label))
			session := NewSession(tc, cfg, nil)
			session.tls = label
			defer tc.Close()
			if err := session.Run(); err != nil {
				log.Println(logutil.Error("Session error with %s: %v", conn.RemoteAddr(), err))
			}
		}()
	}
}

func tconnState(c net.Conn) tls.ConnectionState {
	if tc, ok := c.(*tls.Conn); ok {
		return tc.ConnectionState()
	}
	return tls.ConnectionState{}
}
