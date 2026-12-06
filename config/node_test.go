package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const nodeYAML = `
node:
  name: Jazz Station
  sysop: Eugene Erokhin
  location: Almaty
  addresses: [2:5083/85, 2:5083/85.1]
paths:
  secure_inbound: inbound
  insecure_inbound: inbound/unprotected
  outbound: /srv/ftn/outbound
  message_base: /srv/ftn/mail/msgbase.sqlite
  flags: /srv/ftn/flags
links:
  - address: 2:5083/444
    password: shared
    mailer: {host: fido.example.org}
    tosser: {areafix_password: afix}
  - address: 2:5083/555
    password: packets
    mailer: {host: other.example.org, password: session-only}
    tosser: {}
  - address: 2:5083/666
    password: tosser-only
    tosser: {}
mailer:
  port: 24555
  temp_inbound: /srv/ftn/partial
  log_file: /srv/ftn/logs/momail.log
  tosser:
    after_session: true
tosser:
  areas: [{tag: RU.HOME, links: [2:5083/444]}]
reader:
  listen: 0.0.0.0:8090
`

func writeNode(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "node.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadNode(t *testing.T) {
	p := writeNode(t, nodeYAML)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(p)
	if c.Address != "2:5083/85" || c.SystemName != "Jazz Station" || c.Sysop != "Eugene Erokhin" || c.Port != 24555 {
		t.Errorf("node: %+v", c)
	}
	if c.SecureInbound != filepath.Join(dir, "inbound") || c.Outbound != "/srv/ftn/outbound" || c.TempInbound != "/srv/ftn/partial" {
		t.Errorf("paths: secure %s outbound %s temp %s", c.SecureInbound, c.Outbound, c.TempInbound)
	}
	if len(c.Links) != 2 {
		t.Fatalf("links: %+v", c.Links)
	}
	if c.Links[0].Password != "shared" || c.Links[0].Host != "fido.example.org" {
		t.Errorf("link 444: %+v", c.Links[0])
	}
	if c.Links[1].Password != "session-only" {
		t.Errorf("mailer.password does not win: %+v", c.Links[1])
	}
	// Derived: the tosser runs motoss with this file, and the reader's poke
	// flag asks for it.
	if c.Tosser == nil || c.Tosser.Command != "motoss toss --json -c "+p+" scan" || !c.Tosser.AfterSession {
		t.Errorf("tosser: %+v", c.Tosser)
	}
	if len(c.Semaphores) != 1 || c.Semaphores[0].Path != "/srv/ftn/flags/moread.poke" || c.Semaphores[0].Run != "toss" {
		t.Errorf("semaphores: %+v", c.Semaphores)
	}
}

func TestNodeDerivedOnlyWhenNotSet(t *testing.T) {
	body := strings.Replace(nodeYAML, "  tosser:\n    after_session: true\n",
		"  tosser:\n    command: my-tosser\n  semaphores:\n    - path: /srv/ftn/flags/moread.poke\n      command: echo hi\n", 1)
	c, err := Load(writeNode(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if c.Tosser.Command != "my-tosser" || len(c.Semaphores) != 1 || c.Semaphores[0].Command != "echo hi" {
		t.Errorf("own settings overridden: %+v %+v", c.Tosser, c.Semaphores)
	}
	// Without a tosser, nothing is derived.
	body = strings.Replace(nodeYAML, "  tosser:\n    after_session: true\n", "", 1)
	if c, err = Load(writeNode(t, body)); err != nil || c.Tosser != nil || len(c.Semaphores) != 0 {
		t.Errorf("without a tosser: %v %+v %+v", err, c.Tosser, c.Semaphores)
	}
}

func TestNodeErrors(t *testing.T) {
	for body, want := range map[string]string{
		strings.Replace(nodeYAML, "  port: 24555", "  port: 24555\n  prot: 1", 1):             "line 27: mailer: unknown setting \"prot\"",
		strings.Replace(nodeYAML, "mailer: {host: fido.example.org}", "mailer: {hots: x}", 1): "link 2:5083/444 mailer: unknown setting \"hots\"",
		strings.Replace(nodeYAML, "  port: 24555", "  port: 24555\n  links: []", 1):           "mailer.links",
		nodeYAML + "readers: {}\n": "unknown section \"readers\"",
	} {
		_, err := Load(writeNode(t, body))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want %q", err, want)
		}
	}
}

func TestProjectionIgnoresOtherSections(t *testing.T) {
	p := writeNode(t, nodeYAML)
	before, err := Projection(p)
	if err != nil {
		t.Fatal(err)
	}
	// motoss's areafix adds an area: momail's part is the same.
	os.WriteFile(p, []byte(strings.Replace(nodeYAML, "links: [2:5083/444]}]", "links: [2:5083/444]}, {tag: RU.NEW, links: [2:5083/444]}]", 1)), 0o600)
	after, _ := Projection(p)
	if !bytes.Equal(before, after) {
		t.Error("a change to the tosser section changed momail's settings")
	}
	// Nor does avocado's section.
	os.WriteFile(p, []byte(nodeYAML+"bbs:\n  telnet_listen: \":2323\"\n  levels: {10: {minutes_per_day: 60}}\n"), 0o600)
	if after, err = Projection(p); err != nil || !bytes.Equal(before, after) {
		t.Errorf("the bbs section changed momail's settings: %v", err)
	}
	// A change to momail's own section does change them.
	os.WriteFile(p, []byte(strings.Replace(nodeYAML, "port: 24555", "port: 24556", 1)), 0o600)
	if after, _ = Projection(p); bytes.Equal(before, after) {
		t.Error("a change to the mailer section went unnoticed")
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	os.MkdirAll(filepath.Join(home, ".config", "ftn"), 0o755)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("MOMAIL_CONFIG", "")
	t.Setenv("FTN_CONFIG", "")
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir)
	if _, err := Find(); err == nil {
		t.Error("found a configuration where there is none")
	}
	node := filepath.Join(home, ".config", "ftn", "node.yaml")
	os.WriteFile(node, []byte("node: {}\n"), 0o600)
	if p, _ := Find(); p != node {
		t.Errorf("node configuration: %q", p)
	}
	os.WriteFile("config.yaml", []byte("address: x\n"), 0o600)
	if p, _ := Find(); p != "config.yaml" {
		t.Errorf("own file: %q", p)
	}
	t.Setenv("FTN_CONFIG", "/etc/ftn/a.yaml")
	if p, _ := Find(); p != "/etc/ftn/a.yaml" {
		t.Errorf("FTN_CONFIG: %q", p)
	}
	t.Setenv("MOMAIL_CONFIG", "/srv/momail.yaml")
	if p, _ := Find(); p != "/srv/momail.yaml" {
		t.Errorf("MOMAIL_CONFIG: %q", p)
	}
}

func TestProxySettings(t *testing.T) {
	write := func(body string) string {
		p := t.TempDir() + "/config.yaml"
		if err := os.WriteFile(p, []byte("address: 2:5083/85\n"+body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := []string{
		"tor_proxy: 127.0.0.1:9050\nlinks:\n  - {address: 2:5083/444, host: abcd.onion}\n",
		"i2p_proxy: 127.0.0.1:4447\nlinks:\n  - {address: 2:5083/444, host: abcd.b32.i2p:24554}\n",
		"links:\n  - {address: 2:5083/444, host: abcd.onion, proxy: 10.0.0.1:1080}\n",
		"links:\n  - {address: 2:5083/444, host: example.org, proxy: none}\n",
	}
	for _, g := range good {
		cfg, err := Load(write(g))
		if err != nil {
			t.Errorf("%s: %v", g, err)
		} else if cfg.ProxyDialTimeout != 120 {
			t.Errorf("proxy_dial_timeout default: %d", cfg.ProxyDialTimeout)
		}
	}
	bad := map[string]string{
		"links:\n  - {address: 2:5083/444, host: abcd.onion}\n":               "tor_proxy",
		"links:\n  - {address: 2:5083/444, host: example.org, proxy: tor}\n":  "tor_proxy",
		"links:\n  - {address: 2:5083/444, host: abcd.i2p}\n":                 "i2p_proxy",
		"links:\n  - {address: 2:5083/444, host: example.org, proxy: tour}\n": "not tor, i2p",
		"tor_proxy: localhost\n": "not host:port",
	}
	for b, want := range bad {
		if _, err := Load(write(b)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", b, err, want)
		}
	}
}

// In node.yaml the proxies are mailer settings, and a link's proxy goes in
// its mailer block.
func TestProxyInNode(t *testing.T) {
	body := strings.Replace(nodeYAML, "    mailer: {host: other.example.org, password: session-only}",
		"    mailer: {host: abcd.onion, password: session-only}", 1)
	body = strings.Replace(body, "    mailer: {host: fido.example.org}", "    mailer: {host: fido.example.org, proxy: tor}", 1)
	body = strings.Replace(body, "mailer:\n  port: 24555", "mailer:\n  port: 24555\n  tor_proxy: tor:9050\n  proxy_dial_timeout: 90", 1)
	c, err := Load(writeNode(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if c.TorProxy != "tor:9050" || c.ProxyDialTimeout != 90 || c.Links[0].Proxy != "tor" || c.Links[1].Host != "abcd.onion" {
		t.Errorf("proxies from node.yaml: %q %d %+v", c.TorProxy, c.ProxyDialTimeout, c.Links)
	}
}

func TestTLSSettings(t *testing.T) {
	write := func(body string) string {
		p := t.TempDir() + "/config.yaml"
		if err := os.WriteFile(p, []byte("address: 2:5083/85\nlog_file: /srv/logs/momail.log\n"+body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	c, err := Load(write("tls_port: 24553\nlinks:\n  - {address: 2:5083/444, host: a.example, tls: Pinned, tls_port: 24600}\n  - {address: 2:5083/555, host: b.example, tls: auto}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.TLSPort != 24553 || c.TLSCert != "/srv/logs/momail-tls.crt" || c.TLSKey != "/srv/logs/momail-tls.key" || c.TLSState != "/srv/logs/momail-tls.json" {
		t.Errorf("defaults: %d %s %s %s", c.TLSPort, c.TLSCert, c.TLSKey, c.TLSState)
	}
	if c.Links[0].TLS != "pinned" || c.Links[0].TLSPort != 24600 || c.Links[1].TLS != "" {
		t.Errorf("links: %+v", c.Links)
	}
	for b, want := range map[string]string{
		"links:\n  - {address: 2:5083/444, host: a.example, tls: yes}\n":        "not pinned",
		"links:\n  - {address: 2:5083/444, host: a.example, tls_port: 70000}\n": "not a port",
		"tls_port: -1\n":          "not a port",
		"tls_announce_port: -2\n": "not a port",
	} {
		if _, err := Load(write(b)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", b, err)
		}
	}
}
