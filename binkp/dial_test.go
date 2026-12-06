package binkp

import (
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/uncleeugene/momail/config"
)

// fakeSOCKS is a SOCKS5 proxy that records the address it is asked to
// connect to and, instead of connecting, answers "hello" itself.
func fakeSOCKS(t *testing.T) (addr string, asked chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	asked = make(chan string, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 262)
				// Greeting: VER, NMETHODS, METHODS.
				if _, err := io.ReadFull(c, buf[:2]); err != nil {
					return
				}
				io.ReadFull(c, buf[:buf[1]])
				c.Write([]byte{5, 0}) // no authentication
				// Request: VER CMD RSV ATYP ADDR PORT.
				if _, err := io.ReadFull(c, buf[:4]); err != nil {
					return
				}
				var host string
				switch buf[3] {
				case 3: // a name, as momail must send it
					io.ReadFull(c, buf[:1])
					n := int(buf[0])
					io.ReadFull(c, buf[:n])
					host = "name " + string(buf[:n])
				case 1:
					io.ReadFull(c, buf[:4])
					host = "ip " + net.IP(buf[:4]).String()
				default:
					return
				}
				io.ReadFull(c, buf[:2])
				asked <- host + ":" + itoa(binary.BigEndian.Uint16(buf[:2]))
				c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				c.Write([]byte("hello"))
			}(c)
		}
	}()
	return ln.Addr().String(), asked
}

func itoa(n uint16) string {
	s := ""
	for {
		s = string(rune('0'+n%10)) + s
		n /= 10
		if n == 0 {
			return s
		}
	}
}

func TestRouteFor(t *testing.T) {
	cfg := &config.Config{DialTimeout: 20, ProxyDialTimeout: 120, TorProxy: "127.0.0.1:9050", I2PProxy: "127.0.0.1:4447"}
	cases := []struct {
		proxy, host, want string
	}{
		{"", "example.org:24554", "direct"},
		{"", "abcdefghijklmnop.onion:24554", "via Tor 127.0.0.1:9050"},
		{"", "ABCD.ONION.:24554", "via Tor 127.0.0.1:9050"},
		{"", "node.b32.i2p:24554", "via I2P 127.0.0.1:4447"},
		{"tor", "example.org:24554", "via Tor 127.0.0.1:9050"},
		{"none", "abcd.onion:24554", "direct"},
		{"socks5://10.0.0.1:1080", "example.org:24554", "via SOCKS5 10.0.0.1:1080"},
	}
	for _, c := range cases {
		r, err := routeFor(cfg, &config.Link{Proxy: c.proxy}, c.host)
		if err != nil || r.String() != c.want {
			t.Errorf("%q %q: %s, %v; want %s", c.proxy, c.host, r, err, c.want)
		}
	}
	r, _ := routeFor(cfg, &config.Link{}, "abcd.onion:24554")
	if r.timeout != 120*time.Second {
		t.Errorf("timeout through Tor: %s", r.timeout)
	}
	if _, err := routeFor(&config.Config{}, &config.Link{}, "abcd.onion:24554"); err == nil || !strings.Contains(err.Error(), "tor_proxy") {
		t.Errorf("a .onion host without tor_proxy: %v", err)
	}
}

func TestDialThroughProxy(t *testing.T) {
	addr, asked := fakeSOCKS(t)
	cfg := &config.Config{DialTimeout: 5, ProxyDialTimeout: 5, TorProxy: addr}
	host := "abcdefghijklmnopqrstuvwxyz234567abcdefghijklmnopqrstuvwx.onion:24554"
	r, err := routeFor(cfg, &config.Link{}, host)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dial(r, host)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// The proxy got the name, not an address looked up here.
	if got := <-asked; got != "name "+host {
		t.Errorf("the proxy was asked for %q", got)
	}
	b := make([]byte, 5)
	if _, err := io.ReadFull(conn, b); err != nil || string(b) != "hello" {
		t.Errorf("through the proxy: %q, %v", b, err)
	}

	// A proxy that is not there: the error says which.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := ln.Addr().String()
	ln.Close()
	cfg.TorProxy = dead
	r, _ = routeFor(cfg, &config.Link{}, host)
	if _, err := dial(r, host); err == nil || !strings.Contains(err.Error(), "Tor "+dead) {
		t.Errorf("a proxy that is not there: %v", err)
	}
}
