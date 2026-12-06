package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

// The node configuration (docs/node-config-spec.md in motoss): one file
// that momail, motoss, moread and avocado read. momail reads node, paths, the links'
// mailer blocks and the mailer section, turned into its own layout, which
// is then loaded as its own file is.

var nodeSections = map[string]bool{"node": true, "paths": true, "links": true, "mailer": true, "tosser": true, "reader": true, "bbs": true}

// IsNode reports whether data is a node configuration: a top-level "node".
func IsNode(data []byte) bool {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return false
	}
	return valueOf(doc.Content[0], "node") != nil
}

// FromNode turns a node configuration, read from path, into momail's own
// configuration.
func FromNode(data []byte, path string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("not a node configuration")
	}
	root := doc.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if k := root.Content[i].Value; !nodeSections[k] {
			return nil, fmt.Errorf("line %d: unknown section %q (node, paths, links, mailer, tosser, reader, bbs)", root.Content[i].Line, k)
		}
	}
	node := valueOf(root, "node")
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, errors.New("node: not a mapping")
	}
	paths, mailer := valueOf(root, "paths"), valueOf(root, "mailer")
	if mailer != nil && mailer.Kind != yaml.MappingNode {
		return nil, errors.New("mailer: not a mapping")
	}
	if l := valueOf(mailer, "links"); l != nil {
		return nil, fmt.Errorf("line %d: mailer.links: links go in the top-level links, with a mailer block", l.Line)
	}
	// Typos in momail's parts, with their lines in this file.
	if err := checkKeys(mailer, "mailer", reflect.TypeOf(Config{})); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	dir := filepath.Dir(abs)

	out := &yaml.Node{Kind: yaml.MappingNode}
	if as := valueOf(node, "addresses"); as != nil && as.Kind == yaml.SequenceNode && len(as.Content) > 0 {
		setKey(out, "address", as.Content[0])
	}
	for _, k := range [][2]string{{"name", "system_name"}, {"sysop", "sysop"}, {"location", "location"}} {
		if v := valueOf(node, k[0]); v != nil {
			setKey(out, k[1], v)
		}
	}
	if paths != nil {
		for _, k := range []string{"secure_inbound", "insecure_inbound", "outbound", "nodelist_dir"} {
			if v := valueOf(paths, k); v != nil {
				setKey(out, k, scalar(absFrom(dir, v.Value)))
			}
		}
	}

	links := &yaml.Node{Kind: yaml.SequenceNode}
	if ls := valueOf(root, "links"); ls != nil {
		for _, l := range ls.Content {
			m := valueOf(l, "mailer")
			if m == nil {
				continue
			}
			addr := valueOf(l, "address")
			if addr == nil {
				return nil, fmt.Errorf("line %d: a link without an address", l.Line)
			}
			if err := checkKeys(m, "link "+addr.Value+" mailer", reflect.TypeOf(Link{})); err != nil {
				return nil, err
			}
			link := &yaml.Node{Kind: yaml.MappingNode}
			setKey(link, "address", addr)
			if v := valueOf(l, "password"); v != nil {
				setKey(link, "password", v)
			}
			mergeInto(link, m)
			links.Content = append(links.Content, link)
		}
	}
	setKey(out, "links", links)
	mergeInto(out, mailer)

	// What the node configuration lets momail derive (spec section 4). The
	// tosser is "tosser", or the job "toss" in "jobs": either way, without
	// a command it runs motoss with this file.
	tossCmd := scalar("motoss toss --json -c " + shellQuote(abs) + " scan")
	hasTosser := false
	if t := valueOf(out, "tosser"); t != nil && t.Kind == yaml.MappingNode {
		hasTosser = true
		if valueOf(t, "command") == nil {
			// Its own copy, so the file's node is left as it was.
			nt := &yaml.Node{Kind: yaml.MappingNode, Content: append([]*yaml.Node(nil), t.Content...)}
			setKey(nt, "command", tossCmd)
			setKey(out, "tosser", nt)
		}
	}
	if js := valueOf(out, "jobs"); js != nil && js.Kind == yaml.MappingNode {
		if t := valueOf(js, "toss"); t != nil && t.Kind == yaml.MappingNode {
			hasTosser = true
			if valueOf(t, "command") == nil {
				nt := &yaml.Node{Kind: yaml.MappingNode, Content: append([]*yaml.Node(nil), t.Content...)}
				setKey(nt, "command", tossCmd)
				njs := &yaml.Node{Kind: yaml.MappingNode, Content: append([]*yaml.Node(nil), js.Content...)}
				setKey(njs, "toss", nt)
				setKey(out, "jobs", njs)
			}
		}
	}
	if hasTosser {
		if flags := valueOf(paths, "flags"); flags != nil && flags.Value != "" {
			poke := filepath.Join(absFrom(dir, flags.Value), "moread.poke")
			sems := valueOf(out, "semaphores")
			watched := false
			if sems != nil {
				for _, s := range sems.Content {
					if p := valueOf(s, "path"); p != nil && filepath.Clean(p.Value) == poke {
						watched = true
					}
				}
			}
			if !watched {
				ns := &yaml.Node{Kind: yaml.SequenceNode}
				if sems != nil {
					ns.Content = append(ns.Content, sems.Content...)
				}
				s := &yaml.Node{Kind: yaml.MappingNode}
				setKey(s, "path", scalar(poke))
				setKey(s, "run", scalar("toss"))
				ns.Content = append(ns.Content, s)
				setKey(out, "semaphores", ns)
			}
		}
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Projection is what momail reads from the file at path: the file itself,
// or its part of a node configuration. The config watcher compares it, so
// that motoss's edits to a node configuration do not restart the mailer.
func Projection(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if IsNode(data) {
		return FromNode(data, path)
	}
	return data, nil
}

// checkKeys reports keys of m that the type t does not have, with their
// lines, as decoding momail's own file would.
func checkKeys(m *yaml.Node, what string, t reflect.Type) error {
	if m == nil {
		return nil
	}
	known := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		if tag := strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0]; tag != "" && tag != "-" {
			known[tag] = true
		}
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := m.Content[i]; !known[k.Value] {
			return fmt.Errorf("line %d: %s: unknown setting %q", k.Line, what, k.Value)
		}
	}
	return nil
}

// shellQuote quotes a path for sh.
func shellQuote(s string) string {
	if runtime.GOOS == "windows" {
		return `"` + s + `"`
	}
	if strings.IndexFunc(s, func(r rune) bool {
		return !(r == '/' || r == '.' || r == '-' || r == '_' || r == ':' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func valueOf(m *yaml.Node, key string) *yaml.Node {
	if m == nil {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func scalar(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Value: v} }

func setKey(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = v
			return
		}
	}
	m.Content = append(m.Content, scalar(key), v)
}

func mergeInto(dst, src *yaml.Node) {
	if src == nil || src.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(src.Content); i += 2 {
		setKey(dst, src.Content[i].Value, src.Content[i+1])
	}
}

func absFrom(dir, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// Find says which configuration file to use when none is given with -c:
// MOMAIL_CONFIG, FTN_CONFIG, config.yaml in the current directory, then
// the node configuration in the user's and the system's configuration
// folder.
func Find() (string, error) {
	for _, env := range []string{"MOMAIL_CONFIG", "FTN_CONFIG"} {
		if p := os.Getenv(env); p != "" {
			return p, nil
		}
	}
	candidates := append([]string{"config.yaml"}, NodePlaces()...)
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no configuration: give one with -c, or create config.yaml here or %s", NodePlaces()[0])
}

// NodePlaces are where the node configuration is looked for.
func NodePlaces() []string {
	var out []string
	if runtime.GOOS == "windows" {
		if d := os.Getenv("APPDATA"); d != "" {
			out = append(out, filepath.Join(d, "ftn", "node.yaml"))
		}
		return out
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		out = append(out, filepath.Join(d, "ftn", "node.yaml"))
	} else if home, err := os.UserHomeDir(); err == nil {
		out = append(out, filepath.Join(home, ".config", "ftn", "node.yaml"))
	}
	return append(out, "/etc/ftn/node.yaml")
}
