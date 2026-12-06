package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"github.com/uncleeugene/momail/binkp"
	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/monitor"
	"github.com/uncleeugene/momail/scheduler"
)

func queryInt(r *http.Request, name string, def, min, max int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// handleSessions pages through the session history:
// /api/sessions?offset=0&limit=50&remote=2:5020/2&failed=true
func handleSessions(w http.ResponseWriter, r *http.Request) {
	offset := queryInt(r, "offset", 0, 0, 1<<30)
	limit := queryInt(r, "limit", 50, 1, 500)
	items, total := monitor.Sessions(offset, limit, r.URL.Query().Get("remote"), r.URL.Query().Get("failed") == "true")
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "offset": offset, "sessions": items})
}

// handleStats returns traffic per day: /api/stats?days=30
func handleStats(w http.ResponseWriter, r *http.Request) {
	days := queryInt(r, "days", 30, 1, monitor.HistoryKeepDays)
	writeJSON(w, http.StatusOK, map[string]any{"days": monitor.DailyStats(days)})
}

// LinkInfo is a configured link with its recent results.
type LinkInfo struct {
	Address      string              `json:"address"`
	Host         string              `json:"host,omitempty"`
	HasPassword  bool                `json:"has_password"`
	LookupMethod string              `json:"lookup_method,omitempty"`
	WorkingTime  string              `json:"working_time,omitempty"`
	Stats        monitor.NodeStat    `json:"stats"`
	Queue        *monitor.QueueEntry `json:"queue,omitempty"`
	Active       bool                `json:"active"`
	TLS          binkp.LinkTLS       `json:"tls"`
}

func handleLinks(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	queue := map[string]monitor.QueueEntry{}
	for _, q := range monitor.Queue.Get() {
		queue[q.Address] = q
	}
	links := make([]LinkInfo, 0, len(cfg.Links))
	for _, l := range cfg.Links {
		addr := l.Address
		if l.ParsedAddress != nil {
			addr = l.ParsedAddress.String()
		}
		stat, _ := monitor.NodeStatOf(addr)
		li := LinkInfo{
			Address:      addr,
			Host:         l.Host,
			HasPassword:  l.Password != "",
			LookupMethod: l.LookupMethod,
			WorkingTime:  l.WorkingTime,
			Stats:        stat,
			Active:       monitor.IsNodeActive(addr),
			TLS:          binkp.TLSOf(cfg, &l),
		}
		if q, ok := queue[addr]; ok {
			li.Queue = &q
		}
		links = append(links, li)
	}
	writeJSON(w, http.StatusOK, links)
}

// HealthCheck is one line of the health summary.
type HealthCheck struct {
	ID     string `json:"id"`
	Level  string `json:"level"` // "ok", "warn" or "error"
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

// InboundDir describes files waiting in an inbound directory.
type InboundDir struct {
	Name   string     `json:"name"` // "secure" or "insecure"
	Path   string     `json:"path"`
	Files  int        `json:"files"`
	Bytes  int64      `json:"bytes"`
	Oldest *time.Time `json:"oldest,omitempty"`
}

// DiskInfo is the free space on the file system holding a directory.
type DiskInfo struct {
	Dirs  []string `json:"dirs"`
	Free  uint64   `json:"free"`
	Total uint64   `json:"total"`
}

const (
	// inboundStaleAfter is how long files may wait in inbound before the
	// dashboard suspects the tosser is not running.
	inboundStaleAfter = time.Hour
	nodelistOldAfter  = 21 * 24 * time.Hour
	diskLowBytes      = 1 << 30 // 1 GiB
	diskLowPercent    = 5
)

func inboundDirs(cfg *config.Config) []InboundDir {
	var out []InboundDir
	seen := map[string]bool{}
	for _, d := range []struct{ name, path string }{{"secure", cfg.SecureInbound}, {"insecure", cfg.InsecureInbound}} {
		if d.path == "" || seen[d.path] {
			continue
		}
		seen[d.path] = true
		in := InboundDir{Name: d.name, Path: d.path}
		entries, _ := os.ReadDir(d.path)
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			in.Files++
			in.Bytes += info.Size()
			if mt := info.ModTime(); in.Oldest == nil || mt.Before(*in.Oldest) {
				in.Oldest = &mt
			}
		}
		out = append(out, in)
	}
	return out
}

func disks(cfg *config.Config) []DiskInfo {
	var out []DiskInfo
	for _, dir := range []string{cfg.Outbound, cfg.SecureInbound, cfg.InsecureInbound, cfg.TempInbound, filepath.Dir(cfg.LogFile)} {
		if dir == "" {
			continue
		}
		free, total, err := diskSpace(dir)
		if err != nil || total == 0 {
			continue
		}
		merged := false
		for i := range out { // same file system (same totals): list once
			if out[i].Total == total && absDiff(out[i].Free, free) < 64<<20 {
				out[i].Dirs = append(out[i].Dirs, dir)
				merged = true
				break
			}
		}
		if !merged {
			out = append(out, DiskInfo{Dirs: []string{dir}, Free: free, Total: total})
		}
	}
	return out
}

func absDiff(a, b uint64) uint64 {
	if a > b {
		return a - b
	}
	return b - a
}

func handleHealth(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	var checks []HealthCheck
	add := func(id, level, title, detail string) {
		checks = append(checks, HealthCheck{ID: id, Level: level, Title: title, Detail: detail})
	}

	// Inbound: files piling up usually means the tosser is not running.
	inbound := inboundDirs(cfg)
	for _, in := range inbound {
		if in.Oldest != nil && time.Since(*in.Oldest) > inboundStaleAfter {
			add("inbound-"+in.Name, "warn", "Files waiting in "+in.Name+" inbound",
				strconv.Itoa(in.Files)+" file(s), the oldest for "+humanDuration(time.Since(*in.Oldest))+". Is the tosser running?")
		}
	}

	// Disk space.
	diskList := disks(cfg)
	for _, d := range diskList {
		if d.Free < diskLowBytes || d.Free*100/d.Total < diskLowPercent {
			add("disk", "error", "Low disk space", humanBytes(d.Free)+" free of "+humanBytes(d.Total)+" ("+d.Dirs[0]+")")
		}
	}

	// Nodelist.
	nodelists := scheduler.LoadedNodelists()
	if cfg.NodelistDir != "" && len(nodelists) == 0 {
		add("nodelist", "warn", "No nodelist loaded", "Nothing found in "+cfg.NodelistDir+"; nodes not in config cannot be called.")
	}
	for _, n := range nodelists {
		if age := time.Since(n.Modified); age > nodelistOldAfter {
			add("nodelist", "warn", "Nodelist is old", filepath.Base(n.Path)+" is "+humanDuration(age)+" old.")
		}
	}

	// Failures over the last day.
	total, failed := monitor.RecentResults(24 * time.Hour)
	if total >= 4 && failed*2 > total {
		add("failures", "warn", "Many failed sessions", strconv.Itoa(failed)+" of "+strconv.Itoa(total)+" sessions and calls in the last 24 hours failed.")
	}

	if len(checks) == 0 {
		add("all", "ok", "All good", "")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"checks":    checks,
		"inbound":   inbound,
		"disks":     diskList,
		"nodelists": nodelists,
		"last_24h":  map[string]int{"total": total, "failed": failed},
		"partials":  len(binkp.ListPartials(cfg)),
	})
}

// handlePartials lists partial transfers (GET) or deletes one
// (DELETE /api/partials?id=...).
func handlePartials(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	switch r.Method {
	case http.MethodGet:
		list := binkp.ListPartials(cfg)
		if list == nil {
			list = []binkp.PartialFile{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"partials": list, "timeout_hours": cfg.StalePartialTimeout})
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if err := binkp.DeletePartial(cfg, id); err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, binkp.ErrPartialInUse) {
				code = http.StatusConflict
			} else if errors.Is(err, os.ErrNotExist) {
				code = http.StatusNotFound
			}
			writeError(w, code, err.Error())
			return
		}
		writeOK(w, "Partial file deleted")
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// The origin was already checked by the sameOrigin middleware.
var eventsUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// handleEvents pushes the status to the dashboard whenever it changes (at
// most four times a second), and at least every 15 seconds.
func handleEvents(w http.ResponseWriter, r *http.Request) {
	conn, err := eventsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	closed := make(chan struct{})
	go func() { // detect the browser going away
		defer close(closed)
		for {
			if _, _, err := conn.NextReader(); err != nil {
				return
			}
		}
	}()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()
	for {
		changed := monitor.Changed()
		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteJSON(map[string]any{"type": "status", "data": monitor.GetStatus()}); err != nil {
			return
		}
		select {
		case <-closed:
			return
		case <-changed:
			select { // let a burst of changes settle
			case <-closed:
				return
			case <-time.After(250 * time.Millisecond):
			}
		case <-keepalive.C:
		}
	}
}

func humanBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return strconv.FormatUint(b, 10) + " B"
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return strconv.FormatFloat(float64(b)/float64(div), 'f', 1, 64) + " " + string("KMGTPE"[exp]) + "iB"
}

func humanDuration(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return strconv.Itoa(int(d.Hours()/24)) + " days"
	case d >= 2*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " hours"
	default:
		return strconv.Itoa(int(d.Minutes())) + " minutes"
	}
}
