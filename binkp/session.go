package binkp

import (
	"bufio"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
	"github.com/uncleeugene/momail/logutil"
	"github.com/uncleeugene/momail/monitor"
)

// BinkP Commands (v1.0+)
const (
	M_NUL  = 0
	M_ADR  = 1
	M_PWD  = 2
	M_FILE = 3
	M_OK   = 4
	M_EOB  = 5
	M_GOT  = 6
	M_ERR  = 7
	M_BSY  = 8
	M_GET  = 9
	M_SKIP = 10
)

// errSessionFinished is a sentinel error to signal a clean session shutdown.
var errSessionFinished = errors.New("session finished normally")

// ErrRemoteBusy indicates the remote system sent M_BSY.
var ErrRemoteBusy = errors.New("remote system is busy")

// RunJob and DoAction let triggers start a job or do one of momail's
// actions; main sets them (this package cannot import those).
var (
	RunJob   func(name, reason string) error
	DoAction func(action, reason string) error
)

// OnSessionEnd is called when a session finishes.
// success is true if the session completed without error.
var OnSessionEnd func(success bool)

// AfterSend says what to do with a sent file once the remote confirms it.
type AfterSend int

const (
	KeepFile     AfterSend = iota // plain flow file line, FREQ
	DeleteFile                    // "^" or "-" in a flow file; netmail packets
	TruncateFile                  // "#" in a flow file
)

// RequestedFile represents a file queued for sending via FREQ.
type RequestedFile struct {
	Path   string
	SendAs string    // Optional: name to send as. If empty, uses filename.
	After  AfterSend // What to do with the file once the remote confirms it.
	Offset int64     // Starting offset for partial transfers.
}

// Session handles the state of a BinkP connection.
type Session struct {
	conn       net.Conn
	config     *config.Config
	reader     *bufio.Reader
	id         string
	isOutgoing bool

	// Receive state
	currentFile   *os.File
	recvName      string
	recvTmpPath   string // partial file in the temp dir; see tempPartPath
	recvTimestamp string
	recvSize      int64
	recvBytes     int64

	// skipData is set while we ignore data frames: after asking the remote
	// to restart a file (M_GET) or skipping one, until its next M_FILE.
	skipData bool

	// resumeAsked records the temp paths of files we sent M_GET for, so we
	// ask only once per file.
	resumeAsked map[string]bool

	// Remote addresses claimed in M_ADR
	remoteAddrs []*ftn.FidoAddress

	// activeLink is the authenticated link configuration (if any)
	activeLink *config.Link

	// Authentication state
	ourChallenge    string
	remoteChallenge string
	pwdSent         bool

	// remoteLink is the target link configuration for outgoing connections
	remoteLink *config.Link

	// pendingCommands holds triggers to be executed after session
	pendingCommands []string
	// pendingRuns holds triggers' jobs and actions, likewise.
	pendingRuns []func()

	// Concurrency control for full-duplex
	wg          sync.WaitGroup
	shutdown    chan struct{}
	eobMutex    sync.Mutex
	weSentEOB   bool
	theySentEOB bool

	// xferMu guards requestedFiles, sentFileMap and pendingAcks, which are
	// shared between the sender goroutine and the reader goroutine.
	xferMu sync.Mutex

	// requestedFiles holds paths to files requested by the remote system
	requestedFiles []RequestedFile

	// sentFileMap tracks files sent during this session to handle resumes (M_GET)
	// and confirmed deletions (M_GOT). Maps sent-as filename to info.
	sentFileMap map[string]SentFileInfo

	// pendingAcks holds the sent-as names of files the remote has not yet
	// confirmed with M_GOT or M_SKIP. M_EOB may only be sent once it is empty.
	pendingAcks map[string]bool

	// xferSignal wakes the sender when pendingAcks or requestedFiles change.
	xferSignal chan struct{}

	// confirmedPaths holds the paths of files the remote confirmed with M_GOT.
	confirmedPaths map[string]bool

	// flowFilesSent lists the flow files whose entries were offered in this
	// session; they are updated from confirmedPaths when the session ends.
	// Used only by the sender goroutine, and by Run after it has finished.
	flowFilesSent []string

	// finalErr is why the session failed, for the monitor.
	finalErr string

	// TLS: tls describes the connection ("TLS 1.3, pinned"; "" for plain);
	// tlsMode and tlsFingerprint are a call's mode and the certificate it
	// got, to pin once the session is checked; remoteTLSPort is the port the
	// remote announced (OPT BINKPS:port). handshakeOK is set once the
	// handshake is done.
	tls            string
	tlsMode        string
	tlsFingerprint string
	remoteTLSPort  int
	handshakeOK    bool

	// Statistics
	startTime time.Time
	// Updated by one goroutine and read by the other (updateMonitor).
	filesReceived atomic.Int64
	bytesReceived atomic.Int64
	filesSent     atomic.Int64
	bytesSent     atomic.Int64
}

// SentFileInfo tracks information about a file sent during the session.
type SentFileInfo struct {
	OriginalPath string
	After        AfterSend
}

// NewSession creates a new BinkP session.
func NewSession(conn net.Conn, cfg *config.Config, remoteLink *config.Link) *Session {
	var isOut bool
	if remoteLink != nil {
		isOut = true
	}
	return &Session{
		conn:        conn,
		config:      cfg,
		isOutgoing:  isOut,
		reader:      bufio.NewReader(conn),
		remoteLink:  remoteLink,
		id:          conn.RemoteAddr().String(),
		startTime:   time.Now(),
		shutdown:    make(chan struct{}),
		sentFileMap: make(map[string]SentFileInfo),
		pendingAcks: make(map[string]bool),
		xferSignal:  make(chan struct{}, 1),

		confirmedPaths: make(map[string]bool),
		resumeAsked:    make(map[string]bool),
	}
}

// notifySender wakes the sender goroutine if it is waiting for confirmations.
func (s *Session) notifySender() {
	select {
	case s.xferSignal <- struct{}{}:
	default:
	}
}

// errReaderStopped tells the sender that the reader side of the session has
// ended, so there is nobody left to deliver confirmations.
var errReaderStopped = errors.New("session reader stopped")

func (s *Session) performHandshake() error {
	log.Println(logutil.Debug("Starting handshake..."))
	s.updateMonitor("Handshake", "", 0, 0)

	// Send our initial info
	if err := s.sendHandshake(); err != nil {
		return fmt.Errorf("handshake failed: %w", err)
	}

	var remoteSentADR, authDone bool

	// Handshake loop: continues until we have the remote's address and authentication is resolved.
	for !remoteSentADR || !authDone {
		s.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		isCmd, payload, err := s.readFrame()
		if err != nil {
			return fmt.Errorf("handshake read failed: %w", err)
		}
		if !isCmd {
			return fmt.Errorf("protocol error: received data frame during handshake")
		}
		if len(payload) == 0 {
			continue
		}

		cmd := payload[0]
		data := string(payload[1:])

		switch cmd {
		case M_NUL:
			log.Println(logutil.Muted("[Remote] INFO: %s", data))
			var challenge string
			if strings.HasPrefix(data, "CRAM-MD5-") {
				challenge = data[9:]
			} else if strings.HasPrefix(data, "OPT ") {
				if p := parseAnnounce(data); p > 0 {
					s.remoteTLSPort = p
				}
				for _, part := range strings.Fields(data) {
					if strings.HasPrefix(part, "CRAM-MD5-") {
						challenge = part[9:]
						break
					}
				}
			}
			if challenge != "" {
				s.remoteChallenge = challenge
				// If we are outgoing and haven't sent PWD, send CRAM response now.
				// A password-less link sends "-" once M_ADR arrives instead.
				if s.isOutgoing && !s.pwdSent && s.remoteLink.Password != "" {
					log.Println(logutil.Debug("Remote supports CRAM-MD5, sending challenge response..."))
					s.sendCramResponse(s.remoteLink.Password)
				}
			}
		case M_ADR:
			log.Println(logutil.Remote("[Remote] ADR: %s", data))
			parts := strings.Fields(data)
			for _, p := range parts {
				if idx := strings.Index(p, "@"); idx != -1 {
					p = p[:idx]
				}
				if addr, err := ftn.ParseFidoAddress(p, s.config.ParsedAddress.Zone); err == nil && !s.hasRemoteAddr(addr) {
					// Skip repeats (e.g. "2:5020/2" and "2:5020/2.0"), or
					// the same outbound would be sent once per copy.
					s.remoteAddrs = append(s.remoteAddrs, addr)
				}
			}
			remoteSentADR = true
			s.updateMonitor("Handshake", "", 0, 0)

			// FTS-1026: the originating side must always send M_PWD ("-" when
			// there is no password) and wait for M_OK; the answering side must
			// wait for M_PWD and answer it with M_OK or M_ERR. Neither side may
			// start the file phase (M_FILE/M_EOB) before that exchange is done.
			// Strict mailers abort with "Unrec: M_EOB" otherwise.
			// When calling, the answering side must present the address we
			// called; otherwise we may be talking to the wrong system, and
			// its outbound would not be sent anyway.
			if s.isOutgoing && !s.hasRemoteAddr(s.remoteLink.ParsedAddress) {
				log.Println(logutil.Error("Called %s, but remote presented: %s", s.remoteLink.ParsedAddress, data))
				s.writeCommand(M_ERR, fmt.Sprintf("Called address %s not presented", s.remoteLink.ParsedAddress))
				return fmt.Errorf("handshake failed: remote did not present called address %s", s.remoteLink.ParsedAddress)
			}
			if s.isOutgoing && !s.pwdSent {
				if err := s.sendPassword(); err != nil {
					return fmt.Errorf("handshake failed: %w", err)
				}
			}
			// The answering side decides on authentication in the M_PWD case.
		case M_PWD:
			if s.isOutgoing {
				log.Println(logutil.Warn("Ignoring M_PWD from the answering side"))
				continue
			}
			log.Println(logutil.Remote("[Remote] Presented password"))
			link := s.findLink()
			if link == nil {
				log.Println(logutil.Warn("Unknown node (no address match), treating as unprotected session"))
				s.writeCommand(M_OK, "Unprotected session")
				authDone = true
				continue
			}

			if link.Password == "" {
				s.activeLink = link
				s.writeCommand(M_OK, "Password not required")
				log.Println(logutil.Success("No password required for this link, accepted"))
				authDone = true
				continue
			}

			valid := false
			if strings.HasPrefix(data, "CRAM-MD5-") {
				digest := data[9:]

				mac := hmac.New(md5.New, []byte(link.Password))
				challengeBytes, err := hex.DecodeString(s.ourChallenge)
				if err != nil {
					challengeBytes = []byte(s.ourChallenge)
				}
				mac.Write(challengeBytes)
				expected := hex.EncodeToString(mac.Sum(nil))

				if strings.EqualFold(digest, expected) {
					valid = true
				} else {
					mac2 := hmac.New(md5.New, []byte(link.Password))
					mac2.Write([]byte(s.ourChallenge))
					expected2 := hex.EncodeToString(mac2.Sum(nil))
					if strings.EqualFold(digest, expected2) {
						valid = true
					} else {
						log.Println(logutil.Debug("CRAM-MD5 mismatch"))
					}
				}
			} else if data == link.Password {
				valid = true
			}

			if valid {
				s.activeLink = link
				s.writeCommand(M_OK, "Password accepted")
				log.Println(logutil.Success("Password accepted"))
				authDone = true
			} else {
				s.writeCommand(M_ERR, "Bad password")
				return fmt.Errorf("authentication failed: bad password")
			}
		case M_OK:
			log.Println(logutil.Muted("[Remote] OK: %s", data))
			if s.isOutgoing && s.pwdSent && !authDone {
				authDone = true
				// "non-secure" means the remote did not check our password
				// (it has none for us). The session is then unprotected and
				// what we receive goes to the insecure inbound, unless the
				// link has no password in our config either.
				if s.remoteLink.Password != "" && strings.Contains(strings.ToLower(data), "non-secure") {
					log.Println(logutil.Warn("Remote has no password for us: session is unprotected."))
					break
				}
				s.activeLink = s.remoteLink
				log.Println(logutil.Success("Remote accepted session parameters, session is authenticated."))
			}
		case M_ERR:
			return fmt.Errorf("handshake failed, remote error: %s", data)
		case M_BSY:
			return ErrRemoteBusy
		default:
			log.Println(logutil.Warn("Received unexpected command %d during handshake", cmd))
		}
	}

	// If not authenticated by password, a configured password-less link
	// still counts as known (its files go to the secure inbound). Decided
	// here, before the sender and reader goroutines start.
	if s.activeLink == nil {
		if l := s.findLink(); l != nil && l.Password == "" {
			s.activeLink = l
		}
	}

	log.Println(logutil.Success("Handshake complete."))
	return nil
}

// Run starts the BinkP protocol loop.
func (s *Session) Run() (err error) {
	if monitor.IsMuted() {
		return fmt.Errorf("system is muted")
	}

	defer func() {
		// Ensure the connection is always closed when the session ends.
		s.conn.Close()

		if s.currentFile != nil {
			s.currentFile.Close()
			s.releaseTemp()
		}
		s.executePendingTriggers()
		s.rememberTLS()
		s.logSummary(err)

		finalState := "Finished"
		if err != nil && err != errSessionFinished {
			finalState = "Error"
			if errors.Is(err, ErrRemoteBusy) {
				finalState = "Busy"
			}
			s.finalErr = err.Error()
		}
		s.updateMonitor(finalState, "", 0, 0)
		monitor.UnregisterSession(s.id)
		if OnSessionEnd != nil {
			OnSessionEnd(err == nil || err == errSessionFinished)
		}
	}()

	// 1. Synchronous Handshake & Authentication
	if err = s.performHandshake(); err != nil {
		return err // The defer will handle logging this error
	}
	s.handshakeOK = true

	// Handshake is complete and session is authenticated (or determined to be insecure).
	// `s.activeLink` is now definitively set if applicable.

	// 2. Start concurrent file transfers
	s.wg.Add(1)
	go s.fileSender()

	// 3. This goroutine becomes the file reader
	readerErr := s.fileReader()

	// 4. Signal sender to stop and wait for it to finish
	close(s.shutdown)
	s.wg.Wait()

	// Drop confirmed entries from the flow files; unconfirmed ones stay queued.
	s.updateFlowFiles()

	// 5. Determine final error state
	if readerErr != nil && readerErr != errSessionFinished {
		err = readerErr
	}

	return err // The named return `err` will be used by the defer
}

func (s *Session) fileSender() {
	defer s.wg.Done()

	s.updateMonitor("Sending", "", 0, 0)
	if err := s.sendFiles(); errors.Is(err, errReaderStopped) {
		// The reader has already ended the session; nothing left to do.
		return
	} else if err != nil {
		// A sending error should terminate the session.
		log.Println(logutil.Error("Error during send: %v. Closing session.", err))
		s.conn.Close() // Force the reader to exit
	} else {
		s.eobMutex.Lock()
		s.weSentEOB = true
		theyAreDone := s.theySentEOB
		s.eobMutex.Unlock()
		if theyAreDone {
			log.Println(logutil.Debug("Both sides sent EOB, closing connection."))
			s.conn.Close()
		}
	}
}

func (s *Session) fileReader() error {
	for {
		s.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		isCmd, payload, err := s.readFrame()
		if err != nil {
			if err == io.EOF {
				return nil // Connection closed cleanly by remote
			}

			// When the fileSender determines the session is complete, it closes the
			// connection to unblock this fileReader. We check if this was an expected
			// closure and, if so, treat it as a clean exit, not an error.
			s.eobMutex.Lock()
			isFinished := s.weSentEOB && s.theySentEOB
			s.eobMutex.Unlock()
			if isFinished && errors.Is(err, net.ErrClosed) {
				return nil // This was a clean shutdown signal from the sender.
			}
			return err
		}

		if isCmd {
			if err := s.handleCommand(payload); err != nil {
				// errSessionFinished is a signal for a clean exit.
				if err == errSessionFinished {
					return err
				}
				return err
			}
		} else {
			if err := s.handleData(payload); err != nil {
				return err
			}
		}
	}
}

func (s *Session) sendHandshake() error {

	// First thingo send is MD5 challenge for CRAM-MD5 authentication if the remote supports it.
	// This is a common extension and allows us to do mutual authentication without sending
	// passwords in plain text.
	// Our TLS port, if we answer TLS: other mailers ignore the word.
	announce := ""
	if p := announcedTLSPort(s.config); p > 0 {
		announce = fmt.Sprintf(" %s%d", announceWord, p)
	}
	if !s.isOutgoing {
		s.ourChallenge = generateChallenge()
		s.writeCommand(M_NUL, "OPT CRAM-MD5-"+s.ourChallenge+announce)
	} else if announce != "" {
		s.writeCommand(M_NUL, "OPT"+announce)
	}

	// M_NUL is used for system info. Format: "KEY Value"
	// Standard BinkP info keys
	if s.config.SystemName != "" {
		s.writeCommand(M_NUL, "SYS "+s.config.SystemName)
	}
	if s.config.Sysop != "" {
		s.writeCommand(M_NUL, "ZYZ "+s.config.Sysop)
	}
	if s.config.Location != "" {
		s.writeCommand(M_NUL, "LOC "+s.config.Location)
	}
	// NDL: NodeList flags/capabilities
	s.writeCommand(M_NUL, "NDL "+s.config.NodelistFlags)
	// VER: Software version
	s.writeCommand(M_NUL, "VER momail v"+s.config.Version+" binkp/1.0")

	// CRAM-MD5: Send our challenge

	// M_ADR sends our address list
	if err := s.writeCommand(M_ADR, s.config.ParsedAddress.String()); err != nil {
		return err
	}

	return nil
}

func (s *Session) writeCommand(cmd byte, data string) error {
	// Frame: [Header (2 bytes)] [Cmd (1 byte)] [Data...]
	// Header = Length | 0x8000 (Command Bit)
	// Length includes the Cmd byte.
	payloadLen := 1 + len(data)
	buf := make([]byte, 2+payloadLen)

	binary.BigEndian.PutUint16(buf[0:2], uint16(payloadLen)|0x8000)
	buf[2] = cmd
	copy(buf[3:], data)

	_, err := s.conn.Write(buf)
	return err
}

func (s *Session) readFrame() (bool, []byte, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(s.reader, header); err != nil {
		return false, nil, err
	}

	val := binary.BigEndian.Uint16(header)
	isCmd := (val & 0x8000) != 0
	length := int(val & 0x7FFF)

	payload := make([]byte, length)
	if _, err := io.ReadFull(s.reader, payload); err != nil {
		return false, nil, err
	}

	return isCmd, payload, nil
}

func (s *Session) handleCommand(payload []byte) error {
	if len(payload) == 0 {
		return nil
	}
	cmd := payload[0]
	data := string(payload[1:])

	switch cmd {
	case M_FILE:
		return s.handleFile(data)
	case M_EOB:
		return s.handleEOB()
	case M_ERR:
		log.Println(logutil.Error("[Remote] ERR: %s", data))
		return fmt.Errorf("remote error: %s", data)
	case M_BSY:
		log.Println(logutil.Warn("[Remote] BSY: %s", data))
		return ErrRemoteBusy
	case M_GET:
		return s.handleGet(data)
	case M_GOT:
		return s.handleGot(data)
	case M_SKIP:
		return s.handleSkip(data)
	default:
		log.Println(logutil.Warn("[Remote] Unexpected CMD %d: %s", cmd, data))
	}
	return nil
}

// sendPassword sends the originating side's M_PWD: a CRAM-MD5 response when the
// remote offered a challenge, the plain password otherwise, and "-" for a link
// without a password.
func (s *Session) sendPassword() error {
	password := s.remoteLink.Password
	if password == "" {
		log.Println(logutil.Debug("Password-less link, sending M_PWD \"-\"."))
		s.pwdSent = true
		return s.writeCommand(M_PWD, "-")
	}
	if s.remoteChallenge != "" {
		return s.sendCramResponse(password)
	}
	// Fallback to plain password if CRAM is not offered by remote
	s.pwdSent = true
	return s.writeCommand(M_PWD, password)
}

func (s *Session) sendCramResponse(password string) error {
	if password == "" {
		return nil
	}
	mac := hmac.New(md5.New, []byte(password))
	challengeBytes, err := hex.DecodeString(s.remoteChallenge)
	if err != nil {
		challengeBytes = []byte(s.remoteChallenge)
	}

	mac.Write(challengeBytes)
	digest := hex.EncodeToString(mac.Sum(nil))
	s.pwdSent = true

	return s.writeCommand(M_PWD, "CRAM-MD5-"+digest)
}

func generateChallenge() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Session) handleGot(args string) error {
	// M_GOT args: filename size timestamp
	parts := strings.Fields(args)
	if len(parts) == 0 {
		return nil
	}
	filename := parts[0]

	s.xferMu.Lock()
	info, ok := s.sentFileMap[filename]
	delete(s.pendingAcks, filename)
	if ok {
		s.confirmedPaths[info.OriginalPath] = true
	}
	s.xferMu.Unlock()
	s.notifySender()

	if ok {
		log.Println(logutil.Success("Remote confirmed receipt of %s.", filename))
		switch info.After {
		case DeleteFile:
			log.Println(logutil.Debug("Deleting original file: %s", info.OriginalPath))
			if err := os.Remove(info.OriginalPath); err != nil {
				// Log error but don't kill session. Maybe file was already gone.
				log.Println(logutil.Warn("Failed to delete file after sending: %v", err))
			}
		case TruncateFile:
			log.Println(logutil.Debug("Truncating original file: %s", info.OriginalPath))
			if err := os.Truncate(info.OriginalPath, 0); err != nil {
				log.Println(logutil.Warn("Failed to truncate file after sending: %v", err))
			}
		}
	} else {
		log.Println(logutil.Warn("Received M_GOT for unknown file: %s", filename))
	}
	return nil
}

func (s *Session) handleGet(args string) error {
	if s.config.FreqDir == "" {
		// Even if filebox is disabled, this could be a resume request for a file we sent.
		// We'll check for that first.
	}

	// M_GET arguments: name [size] [time] [offset].
	parts := strings.Fields(args)
	if len(parts) == 0 {
		return nil
	}
	name := parts[0]
	var offset int64
	if len(parts) > 3 {
		offset, _ = strconv.ParseInt(parts[3], 10, 64)
	}

	// First, check if this is a request to resume a file we just sent.
	s.xferMu.Lock()
	info, ok := s.sentFileMap[name]
	s.xferMu.Unlock()
	if ok {
		if _, err := os.Stat(info.OriginalPath); err == nil {
			log.Println(logutil.Info("Queuing requested resume for %s (original: %s, offset: %d)", name, filepath.Base(info.OriginalPath), offset))
			s.queueRequest(RequestedFile{Path: info.OriginalPath, SendAs: name, Offset: offset, After: info.After})
			return nil
		}
		log.Println(logutil.Warn("Remote requested resume for %s, but original file %s is gone.", name, info.OriginalPath))
		// We cannot resend it, so stop waiting for its confirmation.
		s.xferMu.Lock()
		delete(s.pendingAcks, name)
		s.xferMu.Unlock()
		s.notifySender()
	}

	// If it wasn't a resume request, now we check the filebox.
	if s.config.FreqDir == "" {
		log.Println(logutil.Warn("Remote requested file '%s' but filebox is disabled and it's not a resume request", name))
		return nil
	}

	// Security: Prevent directory traversal
	cleanPath := filepath.Clean(filepath.Join(s.config.FreqDir, name))
	absFileBox, _ := filepath.Abs(s.config.FreqDir)
	absPath, _ := filepath.Abs(cleanPath)

	if !strings.HasPrefix(absPath, absFileBox) {
		log.Println(logutil.Error("Security: Remote tried to access invalid path: %s", name))
		return nil
	}

	if _, err := os.Stat(absPath); err != nil {
		log.Println(logutil.Warn("Remote requested missing file: %s", name))
		return nil
	}

	log.Println(logutil.Info("Queuing requested file: %s (offset: %d)", name, offset))
	s.queueRequest(RequestedFile{Path: absPath, Offset: offset})
	return nil
}

// queueRequest adds a file for the sender to send and wakes it up.
func (s *Session) queueRequest(req RequestedFile) {
	s.xferMu.Lock()
	s.requestedFiles = append(s.requestedFiles, req)
	s.xferMu.Unlock()
	s.notifySender()
}

// handleSkip processes M_SKIP: the remote will not accept the file in this
// session. The file is not deleted.
func (s *Session) handleSkip(args string) error {
	parts := strings.Fields(args)
	if len(parts) == 0 {
		return nil
	}
	filename := parts[0]

	s.xferMu.Lock()
	_, ok := s.sentFileMap[filename]
	delete(s.pendingAcks, filename)
	s.xferMu.Unlock()
	s.notifySender()

	if ok {
		log.Println(logutil.Warn("Remote skipped %s; the file was not deleted.", filename))
	} else {
		log.Println(logutil.Warn("Received M_SKIP for unknown file: %s", filename))
	}
	return nil
}

// hasRemoteAddr reports whether addr is already in the remote's address list.
func (s *Session) hasRemoteAddr(addr *ftn.FidoAddress) bool {
	for _, a := range s.remoteAddrs {
		if *a == *addr {
			return true
		}
	}
	return false
}

// findLink attempts to find a configured link that matches one of the
// remote system's addresses.
func (s *Session) findLink() *config.Link {
	for _, remoteAddr := range s.remoteAddrs {
		for i := range s.config.Links {
			link := &s.config.Links[i]
			// Compare Zone, Net, Node. Ignore point for link matching.
			if link.ParsedAddress.Zone == remoteAddr.Zone &&
				link.ParsedAddress.Net == remoteAddr.Net &&
				link.ParsedAddress.Node == remoteAddr.Node &&
				link.ParsedAddress.Point == remoteAddr.Point {
				return link
			}
		}
	}

	// If we initiated the connection, fallback to the target link configuration.
	// This handles cases where M_PWD arrives before M_ADR.
	if s.remoteLink != nil {
		return s.remoteLink
	}
	return nil
}

func (s *Session) handleFile(args string) error {
	if s.currentFile != nil {
		// Every complete file is finished as soon as its last byte arrives,
		// so an open file here was cut short by the remote.
		s.abandonCurrentFile("remote started another file")
	}
	s.skipData = false

	// M_FILE format: "filename size timestamp offset"
	parts := strings.Fields(args)
	if len(parts) < 2 {
		return fmt.Errorf("malformed M_FILE: %s", args)
	}

	name := parts[0]
	size, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || size < 0 {
		return fmt.Errorf("malformed M_FILE size: %s", args)
	}
	timestamp := "0"
	if len(parts) > 2 {
		timestamp = parts[2]
	}
	var offset int64
	if len(parts) > 3 {
		offset, err = strconv.ParseInt(parts[3], 10, 64)
		// -1: the sender is in non-reliable (NR) mode and waits for us
		// to name the offset with M_GET.
		if err != nil || offset < -1 || offset > size {
			return fmt.Errorf("malformed M_FILE offset: %s", args)
		}
	}

	// Security: Ensure we only write to the temp directory
	baseName := filepath.Base(name)
	tmpPath := s.tempPath(baseName, size, timestamp)
	if err := os.MkdirAll(filepath.Dir(tmpPath), 0755); err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}

	var f *os.File
	var claimed bool

	// Receiver-initiated resume: if we hold part of this exact file (same
	// node, name, size and time) from an interrupted session, ask the sender
	// to continue from there (FTS-1026: M_GET) and ignore the data it sends
	// until its new M_FILE. Asked once per file: a sender that offers it
	// from the start again gets it accepted from the start.
	if offset == -1 || (offset == 0 && !s.resumeAsked[tmpPath]) {
		have := partialSize(tmpPath, size)
		if offset == -1 || have > 0 {
			if have > 0 {
				log.Println(logutil.Info("Have %d of %d bytes of %s from an earlier session; asking remote to resume.", have, size, baseName))
			}
			s.resumeAsked[tmpPath] = true
			s.skipData = true
			return s.writeCommand(M_GET, fmt.Sprintf("%s %d %s %d", name, size, timestamp, have))
		}
	}

	if offset > 0 {
		// The remote wants to resume. We can continue only if we hold at
		// least `offset` bytes of the file; otherwise ask it to restart from
		// what we have (FTS-1026: M_GET) and ignore its data until it does.
		var have int64
		if info, statErr := os.Stat(tmpPath); statErr == nil {
			have = info.Size()
		}
		if have < offset {
			if s.resumeAsked[tmpPath] {
				// We already asked once and the remote did not follow.
				log.Println(logutil.Warn("Remote ignored our resume request for %s; skipping it.", baseName))
				s.skipData = true
				return s.writeCommand(M_SKIP, fmt.Sprintf("%s %d %s", name, size, timestamp))
			}
			log.Println(logutil.Warn("Cannot resume %s at offset %d: we have %d bytes. Asking remote to send from %d.", baseName, offset, have, have))
			s.resumeAsked[tmpPath] = true
			s.skipData = true
			return s.writeCommand(M_GET, fmt.Sprintf("%s %d %s %d", name, size, timestamp, have))
		}
		if !claimTemp(tmpPath, s.id) {
			return s.skipBusyTemp(name, size, timestamp)
		}
		claimed = true
		log.Println(logutil.Info("Resuming download for %s at offset %d", baseName, offset))
		f, err = os.OpenFile(tmpPath, os.O_WRONLY, 0644)
		if err == nil {
			// Drop anything we hold past the offset the remote sends from.
			err = f.Truncate(offset)
		}
		if err == nil {
			_, err = f.Seek(offset, io.SeekStart)
		}
	} else {
		// Start from beginning
		if !claimTemp(tmpPath, s.id) {
			return s.skipBusyTemp(name, size, timestamp)
		}
		claimed = true
		f, err = os.Create(tmpPath)
	}

	if err != nil {
		if f != nil {
			f.Close()
		}
		if claimed {
			releaseTemp(tmpPath)
		}
		s.skipData = true
		s.writeCommand(M_SKIP, fmt.Sprintf("%s %d %s", name, size, timestamp)) // Tell remote to skip this file
		return fmt.Errorf("failed to open/create file %s: %w", tmpPath, err)
	}

	s.currentFile = f
	s.recvName = baseName
	s.recvTmpPath = tmpPath
	s.recvTimestamp = timestamp
	s.recvSize = size
	s.recvBytes = offset // Start counting from the offset

	s.updateMonitor("Receiving", baseName, offset, size)
	log.Println(logutil.Warn("Receiving %s (%d bytes)...", baseName, size))

	// A file with nothing left to transfer (an empty file, or a resume at its
	// full size) gets no data frames, so confirm it now. The remote waits for
	// our M_GOT before it sends M_EOB.
	if s.recvBytes >= size {
		return s.finishCurrentFile()
	}
	return nil
}

func (s *Session) handleData(data []byte) error {
	if s.currentFile == nil || s.skipData {
		return nil // No file open, or waiting for the remote to restart a file
	}
	if s.recvBytes+int64(len(data)) > s.recvSize {
		s.abandonCurrentFile("remote sent more data than announced")
		return fmt.Errorf("protocol error: %s is longer than its announced %d bytes", s.recvName, s.recvSize)
	}
	n, err := s.currentFile.Write(data)
	if err != nil {
		return err
	}
	s.recvBytes += int64(n)
	s.updateMonitor("Receiving", s.recvName, s.recvBytes, s.recvSize)

	pct := float64(s.recvBytes) / float64(s.recvSize) * 100.0
	fmt.Printf("\rReceiving %s: %.1f%% (%d/%d)...", s.recvName, pct, s.recvBytes, s.recvSize)

	if s.recvBytes == s.recvSize {
		return s.finishCurrentFile()
	}
	return nil
}

// abandonCurrentFile closes a file that did not arrive in full. The partial
// file stays in the temp directory so a later session can resume it; it is
// not moved to inbound and not confirmed.
func (s *Session) abandonCurrentFile(reason string) {
	fmt.Println() // Finish progress bar line
	log.Println(logutil.Warn("%s incomplete (%d of %d bytes): %s. Keeping it for resume.", s.recvName, s.recvBytes, s.recvSize, reason))
	s.currentFile.Close()
	s.currentFile = nil
	s.releaseTemp()
}

func (s *Session) handleEOB() error {
	if s.currentFile != nil {
		s.abandonCurrentFile("remote sent M_EOB")
	}
	s.skipData = false

	log.Println(logutil.Info("Remote finished sending (M_EOB)."))

	s.eobMutex.Lock()
	s.theySentEOB = true
	weAreDone := s.weSentEOB
	s.eobMutex.Unlock()

	if weAreDone {
		log.Println(logutil.Debug("Both sides sent EOB, closing connection."))
		// We can close the connection here, but returning errSessionFinished
		// allows for a more graceful shutdown of the reader loop.
		return errSessionFinished
	}

	return nil
}

func (s *Session) finishCurrentFile() error {
	fmt.Println() // Finish progress bar line
	s.currentFile.Close()
	s.currentFile = nil
	defer s.releaseTemp()

	var destDir string

	if s.activeLink != nil {
		// Protected session
		if s.config.SecureInbound != "" {
			destDir = s.config.SecureInbound
		} else {
			destDir = s.config.InsecureInbound
		}
	} else {
		// Unprotected session
		destDir = s.config.InsecureInbound
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}
	dst, err := moveToInbound(s.recvTmpPath, destDir, s.recvName)
	if err != nil {
		log.Println(logutil.Error("Error moving file to inbound: %v", err))
		// The remote waits for a reply to every file before M_EOB; M_SKIP
		// tells it to keep the file and offer it again later.
		return s.writeCommand(M_SKIP, fmt.Sprintf("%s %d %s", s.recvName, s.recvBytes, s.recvTimestamp))
	}

	if filepath.Base(dst) != s.recvName {
		log.Println(logutil.Warn("%s already exists in inbound; saved as %s.", s.recvName, filepath.Base(dst)))
	}
	log.Println(logutil.Success("Received %s successfully.", s.recvName))

	s.filesReceived.Add(1)
	s.bytesReceived.Add(s.recvBytes)

	s.executeTriggers(dst)

	// Send M_GOT to confirm receipt
	// M_GOT args: filename size timestamp
	return s.writeCommand(M_GOT, fmt.Sprintf("%s %d %s", s.recvName, s.recvBytes, s.recvTimestamp))
}

// tempPath returns where a file being received is kept until it is complete.
func (s *Session) tempPath(name string, size int64, timestamp string) string {
	var owner *ftn.FidoAddress
	secure := false
	switch {
	case s.activeLink != nil && s.activeLink.Password != "":
		// Authenticated by password: the address is proven.
		owner, secure = s.activeLink.ParsedAddress, true
	case s.isOutgoing:
		// We called this address and the remote presented it.
		owner = s.remoteLink.ParsedAddress
	case len(s.remoteAddrs) > 0:
		owner = s.remoteAddrs[0]
	}
	return tempPartPath(s.config.TempInbound, owner, secure, name, size, timestamp)
}

// tempPartPath names a partial file after the sending node and the file's
// name, size and time, so files of the same name from different nodes, or a
// changed file under an old name, never share (and resume into) one temp
// file. Unauthenticated sessions get their own directory per node, so a
// system claiming someone else's address cannot feed data into their resumes.
func tempPartPath(tempDir string, owner *ftn.FidoAddress, secure bool, name string, size int64, timestamp string) string {
	node := "unknown"
	if owner != nil {
		node = fmt.Sprintf("%d.%d.%d.%d", owner.Zone, owner.Net, owner.Node, owner.Point)
	}
	if !secure {
		node += ".insecure"
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		ts = 0
	}
	return filepath.Join(tempDir, node, fmt.Sprintf("%s.%d.%d.part", name, size, ts))
}

// partialSize returns how much of a file we can resume from tempPath: the
// size of the partial file, or 0 if there is none or it is not shorter than
// the file (a complete copy that never made it to inbound is received anew).
func partialSize(tempPath string, size int64) int64 {
	info, err := os.Stat(tempPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() >= size {
		return 0
	}
	return info.Size()
}

// tempInUse holds the partial files being written by running sessions, so
// two sessions with the same node never write one file at the same time.
var tempInUse sync.Map

func claimTemp(path, sessionID string) bool {
	_, busy := tempInUse.LoadOrStore(path, sessionID)
	return !busy
}

func releaseTemp(path string) {
	tempInUse.Delete(path)
}

// CleanStalePartials removes partial files in TempInbound that have not been
// written to for longer than StalePartialTimeout, and node directories left
// empty. Files a session is receiving are never touched. It returns the
// number of files removed.
func CleanStalePartials(cfg *config.Config) int {
	if cfg.StalePartialTimeout < 0 || cfg.TempInbound == "" {
		return 0
	}
	maxAge := time.Duration(cfg.StalePartialTimeout) * time.Hour
	removed := 0

	var clean func(dir string, top bool)
	clean = func(dir string, top bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if top { // node directories are one level deep
					clean(path, false)
				}
				continue
			}
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) < maxAge {
				continue
			}
			// Claim it like a session would, so no session can start
			// resuming it while we remove it.
			if !claimTemp(path, "cleanup") {
				continue
			}
			if err := os.Remove(path); err == nil {
				log.Println(logutil.Info("Removed stale partial file %s (last written %s).", path, info.ModTime().Format("2006-01-02 15:04")))
				removed++
			} else {
				log.Println(logutil.Warn("Failed to remove stale partial file %s: %v", path, err))
			}
			releaseTemp(path)
		}
		if !top {
			os.Remove(dir) // only succeeds if the directory is now empty
		}
	}
	clean(cfg.TempInbound, true)
	return removed
}

func (s *Session) releaseTemp() {
	if s.recvTmpPath != "" {
		releaseTemp(s.recvTmpPath)
		s.recvTmpPath = ""
	}
}

// skipBusyTemp refuses a file another session is receiving right now; the
// remote keeps it and offers it again later.
func (s *Session) skipBusyTemp(name string, size int64, timestamp string) error {
	log.Println(logutil.Warn("%s is being received by another session; skipping it for now.", name))
	s.skipData = true
	return s.writeCommand(M_SKIP, fmt.Sprintf("%s %d %s", name, size, timestamp))
}

// inboundMu serialises choosing a free name in inbound and moving the file
// there, so concurrent sessions cannot pick the same name.
var inboundMu sync.Mutex

// moveToInbound moves a completed file into dir under name, or under a free
// variant of name if a file of that name is already waiting there (os.Rename
// would silently replace it). It returns the final path.
func moveToInbound(src, dir, name string) (string, error) {
	inboundMu.Lock()
	defer inboundMu.Unlock()

	dst := filepath.Join(dir, name)
	for i := 0; fileExists(dst); i++ {
		alt, ok := altInboundName(name, i)
		if !ok {
			return "", fmt.Errorf("no free name in %s for %s", dir, name)
		}
		dst = filepath.Join(dir, alt)
	}
	if err := os.Rename(src, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

const bundleSuffixes = "0123456789abcdefghijklmnopqrstuvwxyz"

// altInboundName returns the i-th alternative for name. For ArcMail bundles
// (.mo0 to .su9 etc.) only the last character of the extension changes, so
// tossers still recognise the file; other files get "-N" before the
// extension.
func altInboundName(name string, i int) (string, bool) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if isBundleExt(ext) {
		if i >= len(bundleSuffixes) {
			return "", false
		}
		c := string(bundleSuffixes[i])
		if strings.ToUpper(ext) == ext {
			c = strings.ToUpper(c)
		}
		return base + ext[:3] + c, true
	}
	if i >= 1000 {
		return "", false
	}
	return fmt.Sprintf("%s-%d%s", base, i+1, ext), true
}

func isBundleExt(ext string) bool {
	if len(ext) != 4 {
		return false
	}
	switch strings.ToLower(ext[1:3]) {
	case "mo", "tu", "we", "th", "fr", "sa", "su":
		return strings.ContainsRune(bundleSuffixes, rune(strings.ToLower(ext[3:])[0]))
	}
	return false
}

// matchTriggerMask reports whether filename matches mask, ignoring case: FTN
// mailers send the same kinds of files as both 0000FFFF.MO0 and 0000ffff.mo0.
func matchTriggerMask(mask, filename string) (bool, error) {
	return filepath.Match(strings.ToLower(mask), strings.ToLower(filename))
}

func (s *Session) executeTriggers(path string) {
	filename := filepath.Base(path)
	for _, t := range s.config.Triggers {
		for _, mask := range t.Masks {
			matched, err := matchTriggerMask(mask, filename)
			if err != nil {
				log.Println(logutil.Error("Error matching trigger mask '%s': %v\n", mask, err))
				continue
			}
			if matched && (t.Run != "" || t.Action != "") {
				reason := "trigger " + mask + ": " + filename
				run, action := t.Run, t.Action
				do := func() {
					var err error
					switch {
					case run != "" && RunJob != nil:
						err = RunJob(run, reason)
					case action != "" && DoAction != nil:
						err = DoAction(action, reason)
					}
					if err != nil {
						log.Println(logutil.Error("Trigger '%s': %v", mask, err))
					}
				}
				if t.RunAfterSession {
					s.pendingRuns = append(s.pendingRuns, do)
				} else {
					do()
				}
				break
			}
			if matched && t.Command != "" {
				// Use forward slashes for paths in commands for better cross-platform compatibility.
				cmdStr := strings.ReplaceAll(t.Command, "{file}", filepath.ToSlash(path))
				if t.RunAfterSession {
					log.Println(logutil.Debug("Trigger match '%s': queueing for later '%s'\n", mask, cmdStr))
					s.pendingCommands = append(s.pendingCommands, cmdStr)
				} else {
					log.Println(logutil.Debug("Trigger match '%s': executing '%s'\n", mask, cmdStr))
					s.runCommand(cmdStr)
				}
				break
			}
		}
	}
}

func (s *Session) executePendingTriggers() {
	for _, do := range s.pendingRuns {
		do()
	}
	s.pendingRuns = nil
	if len(s.pendingCommands) > 0 {
		log.Println(logutil.Debug("Executing pending triggers..."))
		for _, cmdStr := range s.pendingCommands {
			s.runCommand(cmdStr)
		}
	}
}

func (s *Session) runCommand(cmdStr string) {
	cmd := getShellCommand(cmdStr)
	if output, err := cmd.CombinedOutput(); err != nil {
		log.Println(logutil.Error("Trigger execution failed for command \"%s\": %v\nOutput: %s", cmdStr, err, string(output)))
	}
}

func (s *Session) sendFiles() error {

	if s.config.RefuseInsecureSending && s.activeLink == nil && s.remoteLink == nil {
		log.Println(logutil.Warn("Session is insecure (unauthenticated). Skipping outbound files."))
		// Nothing to send, but keep the session up so we can still receive.
		return s.writeCommand(M_EOB, "")
	}

	// Iterate over all addresses the remote node claims to have
	for _, addr := range s.remoteAddrs {
		netmails := s.processNetmail(s.config, addr)
		for _, item := range netmails {
			if err := s.sendFile(item.Path, item.Filename, 0, DeleteFile); err != nil {
				if os.IsNotExist(err) {
					log.Println(logutil.Warn("Netmail file disappeared before sending: %s", item.Path))
					continue
				}
				return err
			}
		}
		flowFiles := FindFlowFiles(s.config, addr)
		for _, flowFile := range flowFiles {
			if err := s.processFlowFile(flowFile.Path); err != nil {
				return err
			}
		}
	}

	// Send what the remote asked for (M_GET) and wait until it has confirmed
	// every file with M_GOT or M_SKIP. Only then may we send M_EOB (FTS-1026).
	if err := s.serveRequestsAndWaitForAcks(); err != nil {
		return err
	}

	log.Println(logutil.Info("Finished sending outbound queue."))
	return s.writeCommand(M_EOB, "")
}

// serveRequestsAndWaitForAcks sends files queued by M_GET and returns when the
// request queue is empty and no sent file is waiting for M_GOT or M_SKIP.
func (s *Session) serveRequestsAndWaitForAcks() error {
	waitLogged := false
	for {
		s.xferMu.Lock()
		var req *RequestedFile
		if len(s.requestedFiles) > 0 {
			r := s.requestedFiles[0]
			s.requestedFiles = s.requestedFiles[1:]
			req = &r
		}
		pending := len(s.pendingAcks)
		s.xferMu.Unlock()

		if req != nil {
			if err := s.sendFile(req.Path, req.SendAs, req.Offset, req.After); err != nil {
				if !os.IsNotExist(err) {
					return err
				}
				log.Println(logutil.Warn("Requested file disappeared before sending: %s", req.Path))
				name := req.SendAs
				if name == "" {
					name = filepath.Base(req.Path)
				}
				s.xferMu.Lock()
				delete(s.pendingAcks, name)
				s.xferMu.Unlock()
			}
			continue
		}
		if pending == 0 {
			return nil
		}

		if !waitLogged {
			log.Println(logutil.Debug("Waiting for remote to confirm %d file(s)...", pending))
			waitLogged = true
		}
		select {
		case <-s.xferSignal:
		case <-s.shutdown:
			return errReaderStopped
		}
	}
}

// FlowFileInfo holds information about a found flow file.
type FlowFileInfo struct {
	Path  string
	State string // "Crash", "Normal", "Direct", "Hold"
}

// FindFlowFiles locates Binkley-style flow files.
func FindFlowFiles(cfg *config.Config, remote *ftn.FidoAddress) []FlowFileInfo {
	var flows []FlowFileInfo

	// 1. Determine Base Directory
	// If zones match: outbound/outbound
	// If zones differ: outbound/outbound.ZZZ (hex zone)
	var baseDir string
	if remote.Zone == cfg.DefaultZone {
		baseDir = filepath.Join(cfg.Outbound, "outbound")
	} else {
		baseDir = filepath.Join(cfg.Outbound, fmt.Sprintf("outbound.%03x", remote.Zone))
	}

	// 2. Determine Filename Base
	var nameBase string
	if remote.Point != 0 {
		// Points: outbound/NNNNFFFF.pnt/0000PPPP
		// NNNN=Net, FFFF=Node, PPPP=Point (all hex)
		dir := filepath.Join(baseDir, fmt.Sprintf("%04x%04x.pnt", remote.Net, remote.Node))
		baseDir = dir
		nameBase = fmt.Sprintf("0000%04x", remote.Point)
	} else {
		// Nodes: outbound/NNNNFFFF
		nameBase = fmt.Sprintf("%04x%04x", remote.Net, remote.Node)
	}

	// 3. Check extensions in priority order
	extMap := map[string]string{
		".clo": "Crash",
		".dlo": "Direct",
		".hlo": "Hold",
		".flo": "Normal",
	}
	// Check in priority order
	for _, ext := range []string{".clo", ".dlo", ".hlo", ".flo"} {
		path := filepath.Join(baseDir, nameBase+ext)
		if _, err := os.Stat(path); err == nil {
			flows = append(flows, FlowFileInfo{Path: path, State: extMap[ext]})
		}
	}
	return flows
}

type NetmailQueueItem struct {
	Path     string
	Filename string // The name to send the file as (e.g. a random .pkt name)
}

func (s *Session) processNetmail(cfg *config.Config, remote *ftn.FidoAddress) []NetmailQueueItem {
	var files []NetmailQueueItem
	for _, nm := range FindNetmail(cfg, remote) {
		// Netmail bundles are sent as uniquely named packet files. To ensure
		// compatibility with older systems (like DOS), the name is 8.3.
		files = append(files, NetmailQueueItem{Path: nm.Path, Filename: nextPacketName()})
	}
	return files
}

// ParseFlowLine splits a flow file line into its file path and what to do
// with the file after it is sent. skip is true for blank lines and for
// entries marked as already sent ("~").
func ParseFlowLine(line string) (path string, after AfterSend, skip bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", KeepFile, true
	}
	switch line[0] {
	case '~':
		return "", KeepFile, true
	case '^', '-':
		return line[1:], DeleteFile, false
	case '#':
		return line[1:], TruncateFile, false
	case '@':
		return line[1:], KeepFile, false
	}
	return line, KeepFile, false
}

// processFlowFile sends the files listed in a flow file. The flow file itself
// is left alone here: updateFlowFiles removes the confirmed entries when the
// session ends, so files the remote did not confirm stay queued.
func (s *Session) processFlowFile(flowPath string) error {
	log.Println(logutil.Debug("Processing flow file: %s", flowPath))
	data, err := os.ReadFile(flowPath)
	if err != nil {
		return nil // Skip if we can't read it
	}
	s.flowFilesSent = append(s.flowFilesSent, flowPath)

	for _, line := range strings.Split(string(data), "\n") {
		path, after, skip := ParseFlowLine(line)
		if skip {
			continue
		}
		if err := s.sendFile(path, "", 0, after); err != nil {
			// A missing file is dropped from the flow file later.
			// Anything else is a network error and aborts the session.
			if os.IsNotExist(err) {
				log.Println(logutil.Warn("File not found: %s", path))
				continue
			}
			return err
		}
	}
	return nil
}

// updateFlowFiles rewrites the flow files offered in this session, dropping
// entries the remote confirmed and entries whose file no longer exists. A flow
// file with nothing left is removed. The file is read again, so lines a
// tosser appended during the session are kept.
func (s *Session) updateFlowFiles() {
	s.xferMu.Lock()
	confirmed := make(map[string]bool, len(s.confirmedPaths))
	for p := range s.confirmedPaths {
		confirmed[p] = true
	}
	s.xferMu.Unlock()

	done := make(map[string]bool)
	for _, flowPath := range s.flowFilesSent {
		if done[flowPath] {
			continue
		}
		done[flowPath] = true

		data, err := os.ReadFile(flowPath)
		if err != nil {
			continue
		}
		var keep []string
		dropped := false
		for _, line := range strings.Split(string(data), "\n") {
			path, _, skip := ParseFlowLine(line)
			if skip && strings.TrimSpace(line) == "" {
				continue
			}
			if skip || confirmed[path] {
				dropped = true
				continue
			}
			if _, err := os.Stat(path); os.IsNotExist(err) {
				dropped = true
				continue
			}
			keep = append(keep, strings.TrimRight(line, "\r"))
		}
		if len(keep) == 0 {
			// Everything went out, or it was an empty poll file.
			if err := os.Remove(flowPath); err != nil {
				log.Println(logutil.Warn("Failed to remove flow file %s: %v", flowPath, err))
			}
			continue
		}
		if !dropped {
			continue // nothing was confirmed; leave the flow file as it is
		}
		log.Println(logutil.Info("%d file(s) in %s were not confirmed and stay queued.", len(keep), filepath.Base(flowPath)))
		tmp := flowPath + ".tmp"
		if err := os.WriteFile(tmp, []byte(strings.Join(keep, "\n")+"\n"), 0644); err != nil {
			log.Println(logutil.Error("Failed to update flow file %s: %v", flowPath, err))
			continue
		}
		if err := os.Rename(tmp, flowPath); err != nil {
			log.Println(logutil.Error("Failed to update flow file %s: %v", flowPath, err))
			os.Remove(tmp)
		}
	}
}

// packetSeq makes netmail packet names unique within the process, even when
// the clock does not advance between two names (common on Windows).
var packetSeq atomic.Uint32

func init() {
	packetSeq.Store(uint32(time.Now().UnixNano()))
}

func nextPacketName() string {
	return fmt.Sprintf("%08x.pkt", packetSeq.Add(1))
}

func (s *Session) sendFile(path string, sendAs string, offset int64, after AfterSend) error {
	// Open before announcing the file, so a file we cannot read is never
	// offered with M_FILE and never left waiting for a confirmation.
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}

	name := sendAs
	if name == "" {
		name = filepath.Base(path)
	}

	// Add to the map for potential M_GET and M_GOT handling, and wait for the
	// remote to confirm it before M_EOB.
	s.xferMu.Lock()
	s.sentFileMap[name] = SentFileInfo{
		OriginalPath: path,
		After:        after,
	}
	s.pendingAcks[name] = true
	s.xferMu.Unlock()

	if offset > 0 {
		log.Println(logutil.Warn("Resuming send for %s (%d bytes) at offset %d...", name, info.Size(), offset))
	} else {
		log.Println(logutil.Warn("Sending %s (%d bytes)...", name, info.Size()))
	}
	s.updateMonitor("Sending", name, offset, info.Size())

	// M_FILE: "name size timestamp offset"
	fileArgs := fmt.Sprintf("%s %d %d %d", name, info.Size(), info.ModTime().Unix(), offset)
	if err := s.writeCommand(M_FILE, fileArgs); err != nil {
		return err
	}

	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return fmt.Errorf("failed to seek in file %s: %w", path, err)
		}
	}

	// Never send more than announced, even if the file grows meanwhile.
	src := io.LimitReader(f, info.Size()-offset)
	buf := make([]byte, 4096)
	sentBytes := offset
	for {
		if reason := s.stopSending(name); reason != "" {
			log.Println(logutil.Info("Stopped sending %s: %s.", name, reason))
			return nil
		}
		n, err := src.Read(buf)
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		if err := s.writeData(buf[:n]); err != nil {
			return err
		}
		s.bytesSent.Add(int64(n))
		sentBytes += int64(n)
		s.updateMonitor("Sending", name, sentBytes, info.Size())
	}
	if sentBytes < info.Size() {
		return fmt.Errorf("%s shrank while sending (%d of %d bytes)", path, sentBytes, info.Size())
	}
	s.filesSent.Add(1)
	return nil
}

// stopSending reports why the file being sent should not be sent further: the
// remote already confirmed or skipped it, or asked for it again from another
// offset (M_GET; it is resent from the request queue). Empty means go on.
func (s *Session) stopSending(name string) string {
	s.xferMu.Lock()
	defer s.xferMu.Unlock()
	if !s.pendingAcks[name] {
		return "remote already accepted or skipped it"
	}
	for _, r := range s.requestedFiles {
		if r.SendAs == name {
			return "remote asked to resend it from another offset"
		}
	}
	return ""
}

func (s *Session) writeData(data []byte) error {
	// Frame: [Header (2 bytes)] [Data...]
	// Header = Length (15 bits). High bit is 0 for data.
	payloadLen := len(data)
	buf := make([]byte, 2+payloadLen)

	binary.BigEndian.PutUint16(buf[0:2], uint16(payloadLen))
	copy(buf[2:], data)

	_, err := s.conn.Write(buf)
	return err
}

func (s *Session) logSummary(err error) {
	duration := time.Since(s.startTime)
	directionColored := logutil.Debug("IN")
	if s.remoteLink != nil {
		directionColored = logutil.Debug("OUT")
	}

	statusColored := logutil.Success("OK")
	if err != nil && err != errSessionFinished {
		statusColored = logutil.Error("ERR")
	}

	remote := "unknown"
	if len(s.remoteAddrs) > 0 {
		remote = s.remoteAddrs[0].String()
	} else if s.remoteLink != nil {
		remote = s.remoteLink.Address
	}

	remoteColored := logutil.Remote(remote)

	summary := fmt.Sprintf("SESSION %s %s %s R:%d/%d S:%d/%d Time:%s",
		directionColored, remoteColored, statusColored,
		s.filesReceived.Load(), s.bytesReceived.Load(),
		s.filesSent.Load(), s.bytesSent.Load(),
		duration.Round(time.Millisecond))
	if s.tls != "" {
		summary += " (" + s.tls + ")"
	}

	// The main log gets a line per session; the session history
	// (session_history) keeps each one in full.
	log.Println(summary)
}

// secure reports whether the session was authenticated by a password. It is
// settled during the handshake, before the transfer goroutines start.
func (s *Session) secure() bool {
	return s.activeLink != nil && s.activeLink.Password != ""
}

func (s *Session) updateMonitor(state, file string, pos, size int64) {
	direction := "IN"
	if s.remoteLink != nil {
		direction = "OUT"
	}

	// The node: for calls, the address we called (it matches the outbound
	// queue even if the remote lists another AKA first).
	remote := s.conn.RemoteAddr().String()
	if s.remoteLink != nil && s.remoteLink.ParsedAddress != nil {
		remote = s.remoteLink.ParsedAddress.String()
	} else if len(s.remoteAddrs) > 0 {
		remote = s.remoteAddrs[0].String()
	}

	var endTime time.Time
	var errText string
	if state == "Finished" || state == "Error" || state == "Busy" {
		endTime = time.Now()
		errText = s.finalErr
	}

	monitor.RegisterSession(s.id, monitor.SessionInfo{
		ID:            s.id,
		Remote:        remote,
		Direction:     direction,
		State:         state,
		CurrentFile:   file,
		FilePos:       pos,
		FileSize:      size,
		StartedAt:     s.startTime,
		EndTime:       endTime,
		Error:         errText,
		Secure:        s.secure(),
		TLS:           s.tls,
		FilesSent:     int(s.filesSent.Load()),
		BytesSent:     s.bytesSent.Load(),
		FilesReceived: int(s.filesReceived.Load()),
		BytesReceived: s.bytesReceived.Load(),
	})
}
