package binkp

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/uncleeugene/momail/config"
	"golang.org/x/net/proxy"
)

// route is how a call reaches its host: directly, or through a SOCKS5
// proxy (Tor, i2pd, or one named in the link's config).
type route struct {
	proxy   string // the proxy's host:port; "" for a direct call
	label   string // for the log: "Tor 127.0.0.1:9050"
	timeout time.Duration
}

func (r route) String() string {
	if r.proxy == "" {
		return "direct"
	}
	return "via " + r.label
}

// routeFor decides how to reach host (host:port) for link: the link's
// proxy setting, else Tor for .onion hosts and I2P for .i2p hosts, else
// directly.
func routeFor(cfg *config.Config, link *config.Link, host string) (route, error) {
	direct := route{timeout: time.Duration(cfg.DialTimeout) * time.Second}
	via := func(addr, label string) route {
		return route{proxy: addr, label: label + " " + addr, timeout: time.Duration(cfg.ProxyDialTimeout) * time.Second}
	}
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	kind := ""
	if link != nil {
		kind = strings.ToLower(link.Proxy)
	}
	if kind == "" {
		switch {
		case strings.HasSuffix(name, ".onion"):
			kind = "tor"
		case strings.HasSuffix(name, ".i2p"):
			kind = "i2p"
		default:
			return direct, nil
		}
	}
	switch kind {
	case "none":
		return direct, nil
	case "tor":
		if cfg.TorProxy == "" {
			return route{}, fmt.Errorf("%s needs Tor: set tor_proxy (Tor's SOCKS port, e.g. 127.0.0.1:9050)", host)
		}
		return via(cfg.TorProxy, "Tor"), nil
	case "i2p":
		if cfg.I2PProxy == "" {
			return route{}, fmt.Errorf("%s needs I2P: set i2p_proxy (i2pd's SOCKS proxy, e.g. 127.0.0.1:4447)", host)
		}
		return via(cfg.I2PProxy, "I2P"), nil
	}
	return via(strings.TrimPrefix(link.Proxy, "socks5://"), "SOCKS5"), nil
}

// dial connects to host by the route. Through a proxy the host name goes
// to the proxy as it is: momail never looks it up itself, which a .onion
// or .i2p name would not survive, and which would tell the local resolver
// whom it calls.
func dial(r route, host string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	if r.proxy == "" {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", host)
	}
	p, err := proxy.SOCKS5("tcp", r.proxy, nil, &net.Dialer{})
	if err != nil {
		return nil, err
	}
	conn, err := p.(proxy.ContextDialer).DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", r.label, err)
	}
	return conn, nil
}
