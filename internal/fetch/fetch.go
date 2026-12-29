// Package fetch gets a public file for the console process: only by HTTPS, with a limit, and never from a machine inside.
package fetch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"syscall"
	"time"
)

// Client has the exceptions of a test; the zero value is for use.
type Client struct {
	Transport *http.Transport // whose certificates count
	Inside    bool            // private addresses may be asked
	Hosts     []string        // the only ones that are asked, also when another sends there; none: any
	Timeout   time.Duration   // 0: 30 seconds
}

// Address tells whether a text is an address that may be fetched.
func Address(text string) bool { return len(text) <= 500 && https(text) }

func https(text string) bool {
	u, err := url.Parse(text)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}

// ErrMissing is a file that the server does not have.
var ErrMissing = errors.New("the server has no such file")

// Status is the answer of a server that does not give the file.
type Status int

func (s Status) Error() string { return fmt.Sprintf("the server answers %d", int(s)) }

var errInside = errors.New("the address leads to this firewall or to a private network")

// private are the networks that no public server is in; of IPv6 only 2000::/3 is public.
var private = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("224.0.0.0/3"),
	netip.MustParsePrefix("::/3"), netip.MustParsePrefix("4000::/2"), netip.MustParsePrefix("8000::/1"),
}

// Private are the networks that never belong to somebody on the Internet.
func Private() []netip.Prefix { return slices.Clone(private) }

func inside(a netip.Addr) (bool, error) {
	a = a.Unmap()
	if slices.ContainsFunc(private, func(p netip.Prefix) bool { return p.Contains(a) }) {
		return true, nil
	}
	return own(a)
}

// own tells whether an address is of this machine: the kernel then answers from the same one. Nothing is sent. The service
// of the console may not ask for the list of addresses, which needs AF_NETLINK.
func own(a netip.Addr) (bool, error) {
	c, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(a, 443)))
	if err != nil {
		return false, err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap() == a, nil
}

func (c Client) asks(address string) bool {
	u, err := url.Parse(address)
	return len(c.Hosts) == 0 || err == nil && slices.Contains(c.Hosts, u.Host)
}

// Get returns the file, which is at most limit bytes.
func (c Client) Get(ctx context.Context, address string, limit int64) ([]byte, error) {
	if !Address(address) || !c.asks(address) {
		return nil, errors.New("only an address with https:// is fetched")
	}
	ctx, stop := context.WithTimeout(ctx, cmp.Or(c.Timeout, 30*time.Second))
	defer stop()
	t := &http.Transport{}
	if c.Transport != nil {
		t = c.Transport.Clone()
	}
	t.Proxy, t.DisableKeepAlives = nil, true
	t.DialContext = (&net.Dialer{Timeout: 10 * time.Second, ControlContext: func(_ context.Context, _, to string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(to) // the one that is connected to, whatever the name said before
		if err != nil || c.Inside {
			return err
		}
		if in, err := inside(a.Addr()); in || err != nil {
			return cmp.Or(err, errInside)
		}
		return nil
	}}).DialContext
	client := http.Client{Transport: t, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !https(r.URL.String()) || len(r.URL.String()) > 5000 /* a storage signs them */ || !c.asks(r.URL.String()) {
			return fmt.Errorf("it sends to %s, which is not fetched", r.URL.Host)
		}
		r.Header.Del("Referer") // the address may have a code in it
		return nil
	}}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "BrickGate")
	w, err := client.Do(r)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) { // without the address, which may be long
			err = u.Err
		}
		return nil, err
	}
	defer w.Body.Close()
	if w.StatusCode == http.StatusNotFound {
		return nil, ErrMissing
	}
	if w.StatusCode != http.StatusOK {
		return nil, Status(w.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(w.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("it is larger than %d MB", limit>>20)
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}
