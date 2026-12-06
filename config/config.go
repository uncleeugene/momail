package config

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/uncleeugene/momail/ftn"
	"gopkg.in/yaml.v3"
)

// Link defines a configuration for a remote system.
type Link struct {
	Address      string `yaml:"address"`
	Host         string `yaml:"host"`
	Password     string `yaml:"password"`
	WorkingTime  string `yaml:"working_time"`
	LookupMethod string `yaml:"lookup_method"`

	// Proxy is how calls to this link go: "tor" (through tor_proxy), "i2p"
	// (through i2p_proxy), "none" (directly), or a SOCKS5 proxy's
	// host:port. Default: Tor for .onion hosts, I2P for .i2p hosts,
	// directly for the rest.
	Proxy string `yaml:"proxy"`

	// TLS is how calls to this link use TLS (binkps): "pinned" (its
	// certificate is kept on the first call and must not change),
	// "verified" (checked against the system's certificate authorities and
	// the host name), or "off". Default: plain, until the link announces
	// TLS in a session checked by password; pinned from then on.
	TLS string `yaml:"tls"`

	// TLSPort is the link's TLS port. Default: the one it announced, or
	// 24553.
	TLSPort int `yaml:"tls_port"`

	// ParsedAddress is the parsed version of the Address field.
	// It is not loaded from yaml directly.
	ParsedAddress *ftn.FidoAddress `yaml:"-"`
}

// Trigger defines an action to execute when a file matching the mask is received.
// It runs a command, a job (Run) or one of momail's actions (Action).
type Trigger struct {
	Masks           []string `yaml:"masks"`
	Command         string   `yaml:"command"`
	Run             string   `yaml:"run"`
	Action          string   `yaml:"action"`
	RunAfterSession bool     `yaml:"run_after_session"`
}

// Semaphore runs a command when a file appears: another program creates
// the file to ask for the command (an editor asking for its mail to be
// scanned and sent, say). momail removes the file, then runs the command.
type Semaphore struct {
	// Path is the semaphore file.
	Path string `yaml:"path"`
	// Command is the shell command to run.
	Command string `yaml:"command"`
	// Toss runs the tosser (see Tosser) instead of a command: the same as
	// Run: toss.
	Toss bool `yaml:"toss"`
	// Run runs a job (see Jobs) instead of a command.
	Run string `yaml:"run"`
	// Action does one of momail's actions instead: "call ADDRESS",
	// "poll ADDRESS [FLAVOR]", "scan", "mute", "unmute", "reload".
	Action string `yaml:"action"`
	// Keep leaves the file in place and runs the command when its time
	// changes instead, for a semaphore that other programs watch too.
	Keep bool `yaml:"keep"`
}

// ScheduledTask defines a command to be run on a schedule.
type ScheduledTask struct {
	// CronSpec is a cron-style specification for when to run the command.
	CronSpec string `yaml:"cron_spec"`
	// Command is the shell command to execute.
	Command string `yaml:"command"`
	// Toss runs the tosser (see Tosser) instead of a command: the same as
	// Run: toss.
	Toss bool `yaml:"toss"`
	// Run runs a job (see Jobs) instead of a command.
	Run string `yaml:"run"`
	// Action does one of momail's actions instead (see Semaphore.Action).
	Action string `yaml:"action"`
}

// Job is a command momail runs as one job: one run at a time, requests
// during a run fold into one more run, and each run is announced (job_started,
// job_finished) with its result. The API, semaphores, tasks and triggers
// start it by name. The job named "toss" is the tosser.
type Job struct {
	// Command is the shell command. For motoss, give --json: momail then
	// reads its report.
	Command string `yaml:"command"`
	// AfterSession runs the job after every session that received files.
	AfterSession bool `yaml:"after_session"`
}

// TossJob is the name of the tosser's job.
const TossJob = "toss"

// Action is one of momail's own actions, as semaphores, tasks and triggers
// name them.
type Action struct {
	Verb    string // call, poll, scan, mute, unmute, reload
	Address string // call and poll
	Flavor  string // poll: crash (default), normal, direct, hold
}

func (a Action) String() string {
	return strings.TrimSpace(strings.Join([]string{a.Verb, a.Address, a.Flavor}, " "))
}

// ParseAction reads an action: "call 2:5083/444", "poll 2:5083/444 normal",
// "scan", "mute", "unmute", "reload". zone completes addresses without one.
func ParseAction(s string, zone uint16) (Action, error) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return Action{}, fmt.Errorf("empty action")
	}
	a := Action{Verb: strings.ToLower(f[0])}
	switch a.Verb {
	case "scan", "mute", "unmute", "reload":
		if len(f) != 1 {
			return Action{}, fmt.Errorf("action %q takes no arguments", a.Verb)
		}
	case "call", "poll":
		if len(f) < 2 || (a.Verb == "call" && len(f) > 2) || len(f) > 3 {
			return Action{}, fmt.Errorf("action %q needs an address%s", a.Verb, map[bool]string{true: " and maybe a flavor", false: ""}[a.Verb == "poll"])
		}
		addr, err := ftn.ParseFidoAddress(f[1], zone)
		if err != nil {
			return Action{}, fmt.Errorf("action %q: %v", s, err)
		}
		a.Address = addr.String()
		if len(f) == 3 {
			a.Flavor = strings.ToLower(f[2])
			switch a.Flavor {
			case "crash", "normal", "direct", "hold":
			default:
				return Action{}, fmt.Errorf("action %q: flavor must be crash, normal, direct or hold", s)
			}
		}
	default:
		return Action{}, fmt.Errorf("unknown action %q (call, poll, scan, mute, unmute, reload)", f[0])
	}
	return a, nil
}

// Tosser is the program that processes mail, run as one job: after
// sessions that brought files, and when a semaphore, a task or the API asks
// for it. Requests while it runs make it run once more afterwards.
type Tosser struct {
	// Command runs the tosser. With motoss, give --json: momail then knows
	// what each run did ("motoss toss --json -c motoss.yaml scan").
	Command string `yaml:"command"`
	// AfterSession runs it after every session that received files.
	AfterSession bool `yaml:"after_session"`
}

// Config holds the application's configuration.
type Config struct {
	// Your primary FidoNet address (AKA)
	Address string `yaml:"address"`

	// System Name (e.g. "My BBS")
	SystemName string `yaml:"system_name"`

	// Sysop Name (e.g. "John Doe")
	Sysop string `yaml:"sysop"`

	// Location (e.g. "City, Country")
	Location string `yaml:"location"`

	// NodelistFlags defines capabilities sent in NDL handshake (default: "TCP,BINKP")
	NodelistFlags string `yaml:"nodelist_flags"`

	// RefuseInsecureSending, if true, prevents sending files to unauthenticated nodes.
	RefuseInsecureSending bool `yaml:"refuse_insecure_sending"`

	// DisableDNS prevents looking up addresses via DNS.
	DisableDNS bool `yaml:"disable_dns"`

	// DNSRoot is the root domain for BinkP DNS lookups (default: "binkp.net").
	DNSRoot string `yaml:"dns_root"`

	// LookupMethod defines the global preference for address lookup ("nodelist" or "dns").
	LookupMethod string `yaml:"lookup_method"`

	// LogFile is the path to the log file.
	LogFile string `yaml:"log_file"`

	// LogMaxSize is the maximum size of log files in kilobytes (KB). 0 means no limit.
	LogMaxSize int `yaml:"log_max_size"`

	// NodelistFile is the path to the FidoNet nodelist file (e.g. NODELIST.007)
	NodelistFile string `yaml:"nodelist_file"`

	// NodelistDir is the directory containing nodelist files.
	// If set, the mailer will load the file with the highest numeric extension.
	NodelistDir string `yaml:"nodelist_dir"`

	// Nodelists is a list of filename bases to look for in NodelistDir.
	// Example: ["nodelist", "r50pnt"] will look for the latest nodelist.xxx and r50pnt.xxx
	Nodelists []string `yaml:"nodelists"`

	// SessionLog is the old text session log. momail no longer writes it:
	// SessionHistory keeps every session. When the history file does not
	// exist yet, it is seeded from this file once.
	SessionLog string `yaml:"session_log"`

	// SessionHistory is the file the dashboard's session history and
	// traffic statistics are kept in (one JSON object per line, last 90
	// days). Default: sessions.jsonl next to log_file; "off" disables it.
	SessionHistory string `yaml:"session_history"`

	// Port for the BinkP server (default: 24554)
	Port int `yaml:"port"`

	// APIPort is the port for the HTTP API server (optional).
	APIPort int `yaml:"api_port"`

	// APIListen is the address the API server listens on (without the port).
	// Default: "127.0.0.1" (this machine only) when no api_token is set,
	// all interfaces when one is.
	APIListen string `yaml:"api_listen"`

	// APIToken is the secret token required to access the API.
	// If empty, the API is unprotected.
	APIToken string `yaml:"api_token"`

	// RescanPeriod is the interval in seconds to scan for outbound mail (default: 60)
	RescanPeriod int `yaml:"rescan_period"`

	// DialTimeout is the timeout in seconds for establishing an outgoing connection (default: 20)
	DialTimeout int `yaml:"dial_timeout"`

	// TLSPort is the port momail answers BinkP over TLS on (binkps; 24553
	// by convention). momail announces it in its sessions, so other momails
	// call it over TLS from then on. Default: 0, no TLS.
	TLSPort int `yaml:"tls_port"`

	// TLSAnnouncePort is the TLS port momail announces, when others reach
	// tls_port at another number (a port mapping, a router forwarding
	// 443). -1 announces nothing: momail answers TLS, but other momails
	// learn nothing (they call it over TLS only when told to). Default: 0,
	// tls_port.
	TLSAnnouncePort int `yaml:"tls_announce_port"`

	// TLSCert and TLSKey are the certificate and key (PEM) for tls_port.
	// When neither file exists, momail makes a self-signed pair there.
	// Default: momail-tls.crt and momail-tls.key next to log_file.
	TLSCert string `yaml:"tls_cert"`
	TLSKey  string `yaml:"tls_key"`

	// TLSState is the file momail keeps the links' TLS in: the ports they
	// announced and their pinned certificates. Default: momail-tls.json
	// next to log_file.
	TLSState string `yaml:"tls_state"`

	// TorProxy is Tor's SOCKS port (host:port, e.g. 127.0.0.1:9050), for
	// calls to .onion hosts and links with proxy: tor. Default: none.
	TorProxy string `yaml:"tor_proxy"`

	// I2PProxy is i2pd's SOCKS proxy (host:port, e.g. 127.0.0.1:4447), for
	// calls to .i2p hosts and links with proxy: i2p. Default: none.
	I2PProxy string `yaml:"i2p_proxy"`

	// ProxyDialTimeout is the timeout in seconds for a call through a proxy
	// (Tor and I2P take a while to build a path; default: 120).
	ProxyDialTimeout int `yaml:"proxy_dial_timeout"`

	// MaxDialAttempts is the number of failed attempts before suspending a node (default: 3)
	MaxDialAttempts int `yaml:"max_dial_attempts"`

	// HoldTime is the suspension duration in minutes (default: 60)
	HoldTime int `yaml:"hold_time"`

	// StaleBusyTimeout is the age in hours after which a busy flag is considered stale and removed (default: 24).
	StaleBusyTimeout int `yaml:"stale_busy_timeout"`

	// StalePartialTimeout is the age in hours after which a partial file left
	// in TempInbound by an interrupted transfer is removed (default: 72).
	// A negative value keeps partial files forever.
	StalePartialTimeout int `yaml:"stale_partial_timeout"`

	// Directory for insecure incoming files (unprotected sessions)
	InsecureInbound string `yaml:"insecure_inbound"`

	// Directory for outgoing mail bundles
	Outbound string `yaml:"outbound"`

	// Directory for temporary files during sessions
	TempInbound string `yaml:"temp_inbound"`

	// Directory for secure inbound files
	SecureInbound string `yaml:"secure_inbound"`

	// FreqDir is the directory for public files available for request (FREQ).
	FreqDir string `yaml:"freq_dir"`

	// DefaultZone for outbound structure
	DefaultZone uint16 `yaml:"default_zone"`

	// Links holds configurations for remote systems.
	Links []Link `yaml:"links"`

	// Triggers holds file processing rules.
	Triggers []Trigger `yaml:"triggers"`

	// Tasks holds scheduled commands to run.
	Tasks []ScheduledTask `yaml:"tasks"`

	// Semaphores holds commands to run when a file appears.
	Semaphores []Semaphore `yaml:"semaphores"`

	// Tosser runs the tosser as one job (optional): the job named "toss".
	Tosser *Tosser `yaml:"tosser"`

	// Jobs are commands run as jobs, by name (optional).
	Jobs map[string]*Job `yaml:"jobs"`

	// ParsedAddress is the parsed version of the Address field.
	// It is not loaded from yaml directly.
	ParsedAddress *ftn.FidoAddress `yaml:"-"`

	Version string `yaml:"-"`
}

// Load reads a YAML file from the given path and returns a Config struct.
// It also parses the FidoNet address.
func Load(path string) (*Config, error) {
	f, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("could not read config file %s: %w", path, err)
	}
	if IsNode(f) {
		if f, err = FromNode(f, path); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}

	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(f))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("could not parse config file %s: %w", path, err)
	}

	if cfg.LogFile == "" {
		cfg.LogFile = "momail.log"
	}

	switch cfg.SessionHistory {
	case "":
		cfg.SessionHistory = filepath.Join(filepath.Dir(cfg.LogFile), "sessions.jsonl")
	case "off":
		cfg.SessionHistory = ""
	}

	// For containers: listen on all interfaces inside the container and let
	// the port mapping decide who can connect (see docker-compose.yaml).
	if v := os.Getenv("MOMAIL_API_LISTEN"); v != "" {
		cfg.APIListen = v
	}
	if cfg.APIListen == "" && cfg.APIToken == "" {
		cfg.APIListen = "127.0.0.1"
	}

	if cfg.NodelistFlags == "" {
		cfg.NodelistFlags = "TCP,BINKP"
	}

	if cfg.DNSRoot == "" {
		cfg.DNSRoot = "binkp.net"
	}

	if cfg.Port == 0 {
		cfg.Port = 24554
	}

	if cfg.RescanPeriod == 0 {
		cfg.RescanPeriod = 60
	}

	if cfg.DialTimeout == 0 {
		cfg.DialTimeout = 20
	}

	logDir := filepath.Dir(cfg.LogFile)
	if cfg.TLSCert == "" {
		cfg.TLSCert = filepath.Join(logDir, "momail-tls.crt")
	}
	if cfg.TLSKey == "" {
		cfg.TLSKey = filepath.Join(logDir, "momail-tls.key")
	}
	if cfg.TLSState == "" {
		cfg.TLSState = filepath.Join(logDir, "momail-tls.json")
	}
	if cfg.TLSPort < 0 || cfg.TLSPort > 65535 {
		return nil, fmt.Errorf("tls_port: %d is not a port", cfg.TLSPort)
	}
	if cfg.TLSAnnouncePort < -1 || cfg.TLSAnnouncePort > 65535 {
		return nil, fmt.Errorf("tls_announce_port: %d is not a port (-1 announces none)", cfg.TLSAnnouncePort)
	}

	if cfg.ProxyDialTimeout == 0 {
		cfg.ProxyDialTimeout = 120
	}
	for name, p := range map[string]string{"tor_proxy": cfg.TorProxy, "i2p_proxy": cfg.I2PProxy} {
		if p == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(p); err != nil {
			return nil, fmt.Errorf("%s: %q is not host:port", name, p)
		}
	}

	if cfg.MaxDialAttempts == 0 {
		cfg.MaxDialAttempts = 3
	}

	if cfg.HoldTime == 0 {
		cfg.HoldTime = 60
	}

	if cfg.StaleBusyTimeout == 0 {
		cfg.StaleBusyTimeout = 24
	}

	if cfg.StalePartialTimeout == 0 {
		cfg.StalePartialTimeout = 72
	}

	if cfg.LogMaxSize < 0 {
		cfg.LogMaxSize = 0
	}

	// The primary address for the mailer must contain a zone.
	if !strings.Contains(cfg.Address, ":") {
		return nil, fmt.Errorf("config 'address' must include a zone")
	}
	addr, err := ftn.ParseFidoAddress(cfg.Address, 0)
	if err != nil {
		return nil, fmt.Errorf("could not parse 'address' in config: %w", err)
	}
	cfg.ParsedAddress = addr

	if cfg.DefaultZone == 0 {
		cfg.DefaultZone = cfg.ParsedAddress.Zone
	}

	for i := range cfg.Links {
		// The default zone for a link address should be our own zone.
		addr, err := ftn.ParseFidoAddress(cfg.Links[i].Address, cfg.ParsedAddress.Zone)
		if err != nil {
			return nil, fmt.Errorf("could not parse address for link %s: %w", cfg.Links[i].Address, err)
		}
		cfg.Links[i].ParsedAddress = addr
		if err := cfg.checkProxy(&cfg.Links[i]); err != nil {
			return nil, fmt.Errorf("link %s: %w", cfg.Links[i].Address, err)
		}
		switch strings.ToLower(cfg.Links[i].TLS) {
		case "", "off", "pinned", "verified":
			cfg.Links[i].TLS = strings.ToLower(cfg.Links[i].TLS)
		case "auto":
			cfg.Links[i].TLS = ""
		default:
			return nil, fmt.Errorf("link %s: tls: %q is not pinned, verified, off or auto", cfg.Links[i].Address, cfg.Links[i].TLS)
		}
		if p := cfg.Links[i].TLSPort; p < 0 || p > 65535 {
			return nil, fmt.Errorf("link %s: tls_port: %d is not a port", cfg.Links[i].Address, p)
		}
	}

	if err := cfg.checkJobs(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// checkProxy checks a link's proxy setting, and that a .onion or .i2p host
// has its proxy.
func (cfg *Config) checkProxy(l *Link) error {
	kind := strings.ToLower(l.Proxy)
	host := strings.ToLower(l.Host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(host, ".")
	if kind == "" {
		switch {
		case strings.HasSuffix(host, ".onion"):
			kind = "tor"
		case strings.HasSuffix(host, ".i2p"):
			kind = "i2p"
		}
	}
	switch kind {
	case "", "none":
	case "tor":
		if cfg.TorProxy == "" {
			return fmt.Errorf("calls go through Tor: set tor_proxy (Tor's SOCKS port, e.g. 127.0.0.1:9050)")
		}
	case "i2p":
		if cfg.I2PProxy == "" {
			return fmt.Errorf("calls go through I2P: set i2p_proxy (i2pd's SOCKS proxy, e.g. 127.0.0.1:4447)")
		}
	default:
		if _, _, err := net.SplitHostPort(strings.TrimPrefix(l.Proxy, "socks5://")); err != nil {
			return fmt.Errorf("proxy: %q is not tor, i2p, none or a SOCKS5 proxy's host:port", l.Proxy)
		}
	}
	return nil
}

// checkJobs folds the tosser into the jobs (as "toss"), and checks that
// every semaphore, task and trigger does one thing that exists.
func (cfg *Config) checkJobs() error {
	if cfg.Tosser != nil {
		if cfg.Tosser.Command == "" {
			return fmt.Errorf("tosser needs a 'command'")
		}
		if _, ok := cfg.Jobs[TossJob]; ok {
			return fmt.Errorf("both 'tosser' and 'jobs.%s' are set: give one", TossJob)
		}
		if cfg.Jobs == nil {
			cfg.Jobs = map[string]*Job{}
		}
		cfg.Jobs[TossJob] = &Job{Command: cfg.Tosser.Command, AfterSession: cfg.Tosser.AfterSession}
	}
	for name, j := range cfg.Jobs {
		switch {
		case name == "" || strings.ContainsAny(name, " \t/"):
			return fmt.Errorf("job %q: a job's name is one word", name)
		case j == nil || j.Command == "":
			return fmt.Errorf("job %q needs a 'command'", name)
		}
	}
	zone := uint16(0)
	if cfg.ParsedAddress != nil {
		zone = cfg.ParsedAddress.Zone
	}
	// one checks that exactly one of command, run (or toss) and action is
	// given, and that a job or action named exists.
	one := func(what string, command, run, action string, toss bool) error {
		if toss {
			if run != "" && run != TossJob {
				return fmt.Errorf("%s has both 'toss: true' and 'run'", what)
			}
			run = TossJob
		}
		n := 0
		for _, v := range []string{command, run, action} {
			if v != "" {
				n++
			}
		}
		if n != 1 {
			return fmt.Errorf("%s needs one of 'command', 'run' (or 'toss: true') and 'action'", what)
		}
		if run != "" {
			if _, ok := cfg.Jobs[run]; !ok {
				if run == TossJob {
					return fmt.Errorf("%s runs the tosser, but no tosser is configured ('tosser' or 'jobs.%s')", what, TossJob)
				}
				return fmt.Errorf("%s runs job %q, which is not in 'jobs'", what, run)
			}
		}
		if action != "" {
			if _, err := ParseAction(action, zone); err != nil {
				return fmt.Errorf("%s: %v", what, err)
			}
		}
		return nil
	}
	for i := range cfg.Semaphores {
		s := &cfg.Semaphores[i]
		if s.Path == "" {
			return fmt.Errorf("semaphore %d needs a 'path'", i+1)
		}
		if err := one(fmt.Sprintf("semaphore %d", i+1), s.Command, s.Run, s.Action, s.Toss); err != nil {
			return err
		}
		if s.Toss {
			s.Run = TossJob
		}
	}
	for i := range cfg.Tasks {
		t := &cfg.Tasks[i]
		if err := one(fmt.Sprintf("task %d", i+1), t.Command, t.Run, t.Action, t.Toss); err != nil {
			return err
		}
		if t.Toss {
			t.Run = TossJob
		}
	}
	for i, t := range cfg.Triggers {
		if err := one(fmt.Sprintf("trigger %d", i+1), t.Command, t.Run, t.Action, false); err != nil {
			return err
		}
	}
	return nil
}
