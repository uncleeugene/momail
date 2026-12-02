package binkp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
)

// QueuedFile is one file waiting to be sent to a node.
type QueuedFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Missing bool   `json:"missing"`
	Kind    string `json:"kind"`   // "netmail" or "file"
	Flavor  string `json:"flavor"` // "Crash", "Direct", "Hold", "Normal"
	// After is what happens to the file once the remote confirms it:
	// "delete", "truncate" or "keep".
	After string `json:"after"`
	// Source is the netmail bundle or flow file that lists the file.
	Source string `json:"source"`
}

// ListQueuedFiles returns everything queued for a node, in the order a
// session sends it: netmail bundles, then flow file entries.
func ListQueuedFiles(cfg *config.Config, addr *ftn.FidoAddress) []QueuedFile {
	var out []QueuedFile
	for _, nm := range FindNetmail(cfg, addr) {
		info, err := os.Stat(nm.Path)
		qf := QueuedFile{Name: filepath.Base(nm.Path), Path: nm.Path, Kind: "netmail", Flavor: nm.Flavor, After: "delete", Source: filepath.Base(nm.Path)}
		if err == nil {
			qf.Size = info.Size()
		} else {
			qf.Missing = true
		}
		out = append(out, qf)
	}
	for _, flow := range FindFlowFiles(cfg, addr) {
		data, err := os.ReadFile(flow.Path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			path, after, skip := ParseFlowLine(line)
			if skip {
				continue
			}
			qf := QueuedFile{Name: filepath.Base(path), Path: path, Kind: "file", Flavor: flow.State, Source: filepath.Base(flow.Path)}
			switch after {
			case DeleteFile:
				qf.After = "delete"
			case TruncateFile:
				qf.After = "truncate"
			default:
				qf.After = "keep"
			}
			if info, err := os.Stat(path); err == nil {
				qf.Size = info.Size()
			} else {
				qf.Missing = true
			}
			out = append(out, qf)
		}
	}
	return out
}

// NetmailBundle is a netmail packet waiting in the outbound.
type NetmailBundle struct {
	Path   string
	Flavor string
}

// FindNetmail locates the netmail bundles (.cut/.dut/.hut/.out) for a node,
// in priority order.
func FindNetmail(cfg *config.Config, remote *ftn.FidoAddress) []NetmailBundle {
	baseDir, nameBase := bsoBase(cfg, remote)
	var out []NetmailBundle
	for _, f := range []struct{ ext, flavor string }{{".cut", "Crash"}, {".dut", "Direct"}, {".hut", "Hold"}, {".out", "Normal"}} {
		path := filepath.Join(baseDir, nameBase+f.ext)
		if _, err := os.Stat(path); err == nil {
			out = append(out, NetmailBundle{Path: path, Flavor: f.flavor})
		}
	}
	return out
}

// bsoBase returns the outbound directory and file name base of a node in a
// Binkley-style outbound.
func bsoBase(cfg *config.Config, remote *ftn.FidoAddress) (string, string) {
	baseDir := filepath.Join(cfg.Outbound, "outbound")
	if remote.Zone != cfg.DefaultZone {
		baseDir = filepath.Join(cfg.Outbound, fmt.Sprintf("outbound.%03x", remote.Zone))
	}
	if remote.Point != 0 {
		return filepath.Join(baseDir, fmt.Sprintf("%04x%04x.pnt", remote.Net, remote.Node)), fmt.Sprintf("0000%04x", remote.Point)
	}
	return baseDir, fmt.Sprintf("%04x%04x", remote.Net, remote.Node)
}

// PartialFile is an incomplete transfer kept in TempInbound for resume.
type PartialFile struct {
	// ID is the path relative to TempInbound, used to delete it.
	ID       string    `json:"id"`
	Node     string    `json:"node"` // FTN address, or "" if unknown
	Secure   bool      `json:"secure"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"` // announced size; 0 if unknown (old layout)
	Have     int64     `json:"have"`
	Modified time.Time `json:"modified"`
	// Expires is when the stale partial cleanup removes it, if enabled.
	Expires *time.Time `json:"expires,omitempty"`
	InUse   bool       `json:"in_use"`
	Legacy  bool       `json:"legacy"` // left by the old flat temp layout
}

// ListPartials returns the partial files in TempInbound, newest first.
func ListPartials(cfg *config.Config) []PartialFile {
	var out []PartialFile
	add := func(rel string, info os.FileInfo, node string, secure, legacy bool) {
		p := PartialFile{ID: filepath.ToSlash(rel), Node: node, Secure: secure, Name: info.Name(), Have: info.Size(), Modified: info.ModTime(), Legacy: legacy}
		if !legacy {
			p.Name, p.Size = parsePartName(info.Name())
		}
		if cfg.StalePartialTimeout >= 0 {
			t := info.ModTime().Add(time.Duration(cfg.StalePartialTimeout) * time.Hour)
			p.Expires = &t
		}
		_, p.InUse = tempInUse.Load(filepath.Join(cfg.TempInbound, rel))
		out = append(out, p)
	}

	entries, _ := os.ReadDir(cfg.TempInbound)
	for _, e := range entries {
		if !e.IsDir() {
			if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
				add(e.Name(), info, "", false, true)
			}
			continue
		}
		node, secure := parseNodeDir(e.Name())
		files, _ := os.ReadDir(filepath.Join(cfg.TempInbound, e.Name()))
		for _, f := range files {
			if info, err := f.Info(); err == nil && info.Mode().IsRegular() {
				add(filepath.Join(e.Name(), f.Name()), info, node, secure, false)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

// ErrPartialInUse is returned when deleting a partial file a session is
// receiving right now.
var ErrPartialInUse = errors.New("a session is receiving this file")

// DeletePartial removes the partial file with the given ID (see ListPartials).
func DeletePartial(cfg *config.Config, id string) error {
	rel := filepath.Clean(filepath.FromSlash(id))
	if rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.Count(filepath.ToSlash(rel), "/") > 1 {
		return fmt.Errorf("invalid partial file id %q", id)
	}
	path := filepath.Join(cfg.TempInbound, rel)
	if !claimTemp(path, "api") {
		return ErrPartialInUse
	}
	defer releaseTemp(path)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a partial file: %q", id)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	if dir := filepath.Dir(rel); dir != "." {
		os.Remove(filepath.Join(cfg.TempInbound, dir)) // drop the node directory if now empty
	}
	return nil
}

// parsePartName splits "<name>.<size>.<time>.part" (see tempPartPath).
func parsePartName(file string) (name string, size int64) {
	base := strings.TrimSuffix(file, ".part")
	parts := strings.Split(base, ".")
	if len(parts) < 3 || !strings.HasSuffix(file, ".part") {
		return file, 0
	}
	size, err := strconv.ParseInt(parts[len(parts)-2], 10, 64)
	if err != nil {
		return file, 0
	}
	return strings.Join(parts[:len(parts)-2], "."), size
}

// parseNodeDir turns "2.5020.2.0" or "2.5020.2.0.insecure" back into an
// address (see tempPartPath).
func parseNodeDir(dir string) (string, bool) {
	secure := !strings.HasSuffix(dir, ".insecure")
	dir = strings.TrimSuffix(dir, ".insecure")
	var z, n, f, p uint16
	if _, err := fmt.Sscanf(dir, "%d.%d.%d.%d", &z, &n, &f, &p); err != nil {
		return "", secure
	}
	a := ftn.FidoAddress{Zone: z, Net: n, Node: f, Point: p}
	return a.String(), secure
}
