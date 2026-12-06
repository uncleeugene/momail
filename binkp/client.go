package binkp

import (
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/logutil"
	"github.com/uncleeugene/momail/monitor"
)

// Dial initiates a BinkP connection to a remote link: over TLS when its
// tls setting says so or it has announced TLS (see tls.go), else plain.
func Dial(cfg *config.Config, link *config.Link) error {
	host := link.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(strings.Trim(host, "[]"), "24554")
	}
	name, _, _ := net.SplitHostPort(host)
	tc := tlsFor(cfg, link)
	if tc.mode != "" {
		host = net.JoinHostPort(name, strconv.Itoa(tc.port))
	}

	started := time.Now()
	r, err := routeFor(cfg, link, host)
	var conn net.Conn
	if err == nil {
		how := []string{host}
		if tc.mode != "" {
			how = append(how, "TLS")
		}
		if r.proxy != "" {
			how = append(how, r.String())
		}
		log.Println(logutil.Info("Dialing %s (%s)...", link.Address, strings.Join(how, ", ")))
		conn, err = dial(r, host)
	}
	var label, fp string
	if err == nil && tc.mode != "" {
		var tconn net.Conn
		tconn, fp, err = clientTLS(conn, tc, name, r.timeout)
		if err != nil {
			conn.Close()
		} else {
			conn = tconn
			label = tlsLabel(tconnState(tconn), tc.mode)
		}
	}
	if err != nil {
		err = fmt.Errorf("failed to connect to %s: %w", host, err)
		if tc.mode != "" {
			err = fmt.Errorf("%w%s", err, tlsHint(cfg, link, tc, err))
		}
		// No session starts, so record the failed call in the history here.
		remote := link.Address
		if link.ParsedAddress != nil {
			remote = link.ParsedAddress.String()
		}
		monitor.RecordDialFailure(remote, started, err)
		return err
	}

	session := NewSession(conn, cfg, link)
	session.tls, session.tlsMode, session.tlsFingerprint = label, tc.mode, fp
	return session.Run()
}

// tlsHint says what to do when a TLS call fails.
func tlsHint(cfg *config.Config, link *config.Link, tc tlsCall, err error) string {
	switch {
	case errors.Is(err, errPinMismatch):
		return fmt.Sprintf(" (if the link really changed its certificate, remove its pin from %s)", cfg.TLSState)
	case link.TLS == "":
		return fmt.Sprintf(" (it announced TLS on port %d, so momail calls it over TLS only; tls: off for the link calls it plain)", tc.port)
	}
	return ""
}
