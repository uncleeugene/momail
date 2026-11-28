package binkp

import (
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"uncleeugene.kz/momail/config"
	"uncleeugene.kz/momail/logutil"
	"uncleeugene.kz/momail/monitor"
)

// Dial initiates a BinkP connection to a remote link.
func Dial(cfg *config.Config, link *config.Link) error {
	host := link.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(strings.Trim(host, "[]"), "24554")
	}

	log.Println(logutil.Info("Dialing %s (%s)...", link.Address, host))
	timeout := time.Duration(cfg.DialTimeout) * time.Second
	started := time.Now()
	conn, err := net.DialTimeout("tcp", host, timeout)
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
