package binkp

import (
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/logutil"
	"github.com/uncleeugene/momail/monitor"
)

// Dial initiates a BinkP connection to a remote link.
func Dial(cfg *config.Config, link *config.Link) error {
	host := link.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(strings.Trim(host, "[]"), "24554")
	}

	started := time.Now()
	r, err := routeFor(cfg, link, host)
	var conn net.Conn
	if err == nil {
		if r.proxy == "" {
			log.Println(logutil.Info("Dialing %s (%s)...", link.Address, host))
		} else {
			log.Println(logutil.Info("Dialing %s (%s, %s)...", link.Address, host, r))
		}
		conn, err = dial(r, host)
	}
	if err != nil {
		err = fmt.Errorf("failed to connect to %s: %w", host, err)
		// No session starts, so record the failed call in the history here.
		remote := link.Address
		if link.ParsedAddress != nil {
			remote = link.ParsedAddress.String()
		}
		monitor.RecordDialFailure(remote, started, err)
		return err
	}

	session := NewSession(conn, cfg, link)
	return session.Run()
}
