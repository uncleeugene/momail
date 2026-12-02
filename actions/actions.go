// Package actions does momail's own actions for semaphores, tasks and
// triggers, the things the API can be asked to do: call a system now,
// queue a poll, rescan the outbound, mute and unmute the mailer, reload the
// configuration.
package actions

import (
	"fmt"
	"log"
	"os"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
	"github.com/uncleeugene/momail/logutil"
	"github.com/uncleeugene/momail/monitor"
	"github.com/uncleeugene/momail/scheduler"
)

// Reload reloads the configuration; main sets it.
var Reload = func() {}

// Do does an action ("call 2:5083/444", "poll 2:5083/444 normal", "scan",
// "mute", "unmute", "reload"). reason says what asked, for the log.
func Do(cfg *config.Config, action, reason string) error {
	a, err := config.ParseAction(action, cfg.ParsedAddress.Zone)
	if err != nil {
		return err
	}
	log.Println(logutil.Info("Action %s (%s)", a, reason))
	switch a.Verb {
	case "scan":
		scheduler.TriggerScan(reason)
	case "mute":
		monitor.SetMuted(true)
	case "unmute":
		monitor.SetMuted(false)
	case "reload":
		Reload()
	case "call":
		addr, err := ftn.ParseFidoAddress(a.Address, cfg.ParsedAddress.Zone)
		if err != nil {
			return err
		}
		if monitor.IsMuted() {
			return fmt.Errorf("call %s: the mailer is muted", addr)
		}
		if monitor.IsNodeActive(addr.String()) {
			return nil // already in a session with it
		}
		return scheduler.CallNow(cfg, addr)
	case "poll":
		addr, err := ftn.ParseFidoAddress(a.Address, cfg.ParsedAddress.Zone)
		if err != nil {
			return err
		}
		flavor := a.Flavor
		if flavor == "" {
			flavor = "crash"
		}
		p, err := scheduler.GetPollFilePath(cfg, addr, flavor)
		if err != nil {
			return err
		}
		// Never truncate an existing flow file: it may list files to send.
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		f.Close()
		scheduler.TriggerScan("poll queued: " + reason)
	}
	return nil
}
