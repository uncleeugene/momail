package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/uncleeugene/momail/monitor"
)

// handleStream sends what happens, as Server-Sent Events, for programs
// that follow the mailer (an editor showing a toss and a call): every
// event is "event: <type>" with its data as JSON. Types: session_started,
// session_ended, toss_started, toss_finished. It needs the API token, as
// the rest of the API does.
func handleStream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	// A stream lasts: no deadlines from the server's settings.
	rc.SetWriteDeadline(time.Time{})
	rc.SetReadDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")

	events := monitor.Subscribe()
	defer monitor.Unsubscribe(events)
	fmt.Fprint(w, "retry: 10000\n\n")
	if err := rc.Flush(); err != nil {
		return
	}
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-events:
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data)
		case <-beat.C:
			fmt.Fprint(w, ": beat\n\n")
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}
