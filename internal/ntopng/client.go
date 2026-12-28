// Package ntopng asks the ntopng of this machine a fixed list of questions, and keeps of its answers only what the
// console shows.
package ntopng

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	// ErrNotFound is a host that is not active now.
	ErrNotFound = errors.New("ntopng does not know it now")
	// ErrNotUnderstood is an answer of another shape than the version that this one was written for gives.
	ErrNotUnderstood = errors.New("the answer of ntopng is not understood")
	// ErrSilent is no answer, or not in time.
	ErrSilent = errors.New("ntopng does not answer")
)

const (
	maxAnswer = 32 << 20
	maxName   = 100
	patience  = 10 * time.Second
)

// Client asks one ntopng. The zero Token is refused by it.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// New gives a client of the ntopng at an address of this machine.
func New(address, token string) *Client {
	return &Client{base: "http://" + address + "/lua/rest/v2/get/", token: token, http: &http.Client{
		Timeout:   patience,
		Transport: &http.Transport{Proxy: nil, MaxIdleConns: 4, IdleConnTimeout: time.Minute},
		// a wrong token is answered with the way to the page of the password
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ask fills out with the part "rsp" of an answer. No error carries the token, or text of the answer.
func (c *Client) ask(ctx context.Context, operation string, q url.Values, out any) error {
	r, err := http.NewRequestWithContext(ctx, "GET", c.base+operation+".lua?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Token "+c.token)
	res, err := c.http.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrSilent
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w (status %d)", ErrNotUnderstood, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	switch {
	case err != nil:
		return ErrSilent
	case len(b) > maxAnswer:
		return fmt.Errorf("%w: it is too large", ErrNotUnderstood)
	}
	var in struct {
		RC   *int            `json:"rc"`
		Name string          `json:"rc_str"`
		Rsp  json.RawMessage `json:"rsp"`
	}
	if json.Unmarshal(b, &in) != nil || in.RC == nil {
		return ErrNotUnderstood
	}
	switch {
	case in.Name == "NOT_FOUND":
		return ErrNotFound
	case *in.RC != 0:
		return fmt.Errorf("%w (code %d)", ErrNotUnderstood, *in.RC)
	case string(in.Rsp) == "{}" || string(in.Rsp) == "[]":
		return nil // Lua writes an empty list either way
	}
	if json.Unmarshal(in.Rsp, out) != nil {
		return ErrNotUnderstood
	}
	return nil
}

// Interface is a watched device.
type Interface struct {
	ID   int
	Name string
}

// Interfaces lists the watched devices.
func (c *Client) Interfaces(ctx context.Context) (out []Interface, _ error) {
	var in []struct {
		ID   *int   `json:"ifid"`
		Name string `json:"ifname"`
	}
	if err := c.ask(ctx, "ntopng/interfaces", nil, &in); err != nil {
		return nil, err
	}
	for _, x := range in {
		if x.ID == nil || x.Name == "" {
			return nil, ErrNotUnderstood
		}
		if *x.ID >= 0 { // the machine itself is -1
			out = append(out, Interface{*x.ID, x.Name})
		}
	}
	return out, nil
}

// Total is what an interface had since ntopng started.
type Total struct {
	Bytes, Dropped uint64
	Hosts, Flows   int
}

// Total gives the counters of an interface.
func (c *Client) Total(ctx context.Context, id int) (Total, error) {
	var in struct {
		Bytes *uint64 `json:"bytes"`
		Drops uint64  `json:"drops"`
		Hosts *int    `json:"num_hosts"`
		Flows *int    `json:"num_flows"`
	}
	if err := c.ask(ctx, "interface/data", at(id), &in); err != nil {
		return Total{}, err
	}
	if in.Bytes == nil || in.Hosts == nil || in.Flows == nil {
		return Total{}, ErrNotUnderstood
	}
	return Total{*in.Bytes, in.Drops, *in.Hosts, *in.Flows}, nil
}

// Applications gives the bytes of each application of an interface since ntopng started.
func (c *Client) Applications(ctx context.Context, id int) (map[string]uint64, error) {
	q := at(id)
	q.Set("ndpistats_mode", "sinceStartup")
	q.Set("collapse_stats", "false") // or the small ones are one
	var in []struct {
		Label string  `json:"label"`
		Value *uint64 `json:"value"`
	}
	if err := c.ask(ctx, "interface/l7/stats", q, &in); err != nil {
		return nil, err
	}
	out := map[string]uint64{}
	for _, x := range in {
		if x.Value == nil || x.Label == "" {
			return nil, ErrNotUnderstood
		}
		out[clean(x.Label)] += *x.Value
	}
	return out, nil
}

// Counters is what a host sent and received since ntopng knows it.
type Counters struct {
	Address      netip.Addr
	Name         string
	Local        bool
	First        int64                // seconds; another one than before is a host that was forgotten and came back
	Bytes        [2]uint64            // sent, received
	Applications map[string][2]uint64 // the same
	Country      string               // only of one host that is asked for
}

// Counters gives those of every host of an interface.
func (c *Client) Counters(ctx context.Context, id int) ([]Counters, error) {
	q := at(id)
	q.Set("field_alias", "ip,name,localhost,seen.first,bytes.sent,bytes.rcvd,ndpi")
	var in []struct {
		IP    string          `json:"ip"`
		Name  string          `json:"name"`
		Local *bool           `json:"localhost"`
		First int64           `json:"seen.first"`
		Sent  *uint64         `json:"bytes.sent"`
		Rcvd  *uint64         `json:"bytes.rcvd"`
		NDPI  json.RawMessage `json:"ndpi"`
	}
	if err := c.ask(ctx, "host/custom_data", q, &in); err != nil {
		return nil, err
	}
	out := make([]Counters, 0, len(in))
	for _, x := range in {
		a, err := netip.ParseAddr(x.IP)
		apps, ok := applications(x.NDPI)
		if err != nil || !ok || x.Local == nil || x.Sent == nil || x.Rcvd == nil {
			return nil, ErrNotUnderstood
		}
		out = append(out, Counters{a, clean(x.Name), *x.Local, x.First, [2]uint64{*x.Sent, *x.Rcvd}, apps, ""})
	}
	return out, nil
}

// applications reads the counters by application; Lua writes none as a list.
func applications(b json.RawMessage) (map[string][2]uint64, bool) {
	out := map[string][2]uint64{}
	if s := strings.TrimSpace(string(b)); s == "" || s == "[]" || s == "null" {
		return out, true
	}
	var in map[string]struct {
		Sent *uint64 `json:"bytes.sent"`
		Rcvd *uint64 `json:"bytes.rcvd"`
	}
	if json.Unmarshal(b, &in) != nil {
		return nil, false
	}
	for name, x := range in {
		if x.Sent == nil || x.Rcvd == nil {
			return nil, false
		}
		name = clean(name)
		out[name] = [2]uint64{out[name][0] + *x.Sent, out[name][1] + *x.Rcvd}
	}
	return out, true
}

// Host is a host that is active now.
type Host struct {
	Address netip.Addr
	Name    string
	Local   bool
	Rate    float64   // bits per second
	Bytes   [2]uint64 // sent, received
	Flows   int
	Country string // two capital letters, or empty: an address inside, or one that is not in the list of ntopng
}

// Page is a part of a list, the most traffic first.
type Page struct{ Number, Size int }

func (p Page) put(q url.Values) {
	q.Set("sortColumn", "thpt")
	q.Set("sortOrder", "desc")
	q.Set("currentPage", strconv.Itoa(p.Number))
	q.Set("perPage", strconv.Itoa(p.Size))
}

// Hosts lists those of an interface with most traffic now.
func (c *Client) Hosts(ctx context.Context, id int, local bool, p Page) ([]Host, error) {
	q := at(id)
	p.put(q)
	if local {
		q.Set("mode", "local")
	}
	var in struct {
		Data []struct {
			IP    string `json:"ip"`
			Name  string `json:"name"`
			Local bool   `json:"is_localhost"`
			Thpt  rate   `json:"thpt"`
			Bytes *struct {
				Sent uint64 `json:"sent"`
				Rcvd uint64 `json:"recvd"`
			} `json:"bytes"`
			Flows struct {
				Total int `json:"total"`
			} `json:"num_flows"`
			Country string `json:"country"`
		} `json:"data"`
	}
	if err := c.ask(ctx, "host/active", q, &in); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var out []Host
	for _, x := range in.Data {
		a, err := netip.ParseAddr(x.IP)
		if err != nil || x.Thpt.Bits == nil || x.Bytes == nil {
			return nil, ErrNotUnderstood
		}
		out = append(out, Host{a, clean(x.Name), x.Local, *x.Thpt.Bits, [2]uint64{x.Bytes.Sent, x.Bytes.Rcvd}, x.Flows.Total, country(x.Country)})
	}
	return out, nil
}

// rate of hosts and flows is in bits; that of an interface is in bytes, under the same name.
type rate struct {
	Bits *float64 `json:"bps"`
}

// End is a side of a flow.
type End struct {
	Address netip.Addr
	Name    string
	Port    uint16
	Country string // as of Host
}

// Flow is an open connection, or packets that belong together.
type Flow struct {
	Client, Server End
	Protocol       string // tcp, udp, icmp...
	Application    string
	Rate           float64 // bits per second
	Bytes          uint64
	Sent           float64 // the part of the client, from 0 to 1
	First, Last    int64   // seconds
}

// Filter chooses flows. The empty one gives all.
type Filter struct {
	Host        netip.Addr
	Application string
	Direction   string // of the hosts: local (both), remote (neither), out (from local to remote), in
}

// Directions are those of Filter, as ntopng names them.
var Directions = map[string]string{"local": "local_only", "remote": "remote_only", "out": "local_origin_remote_target", "in": "remote_origin_local_target"}

// Flows lists those of an interface with most traffic now, and how many there are.
func (c *Client) Flows(ctx context.Context, id int, f Filter, p Page) ([]Flow, int, error) {
	q := at(id)
	p.put(q)
	if f.Host.IsValid() {
		q.Set("host", f.Host.String())
	}
	if f.Application != "" {
		q.Set("application", f.Application)
	}
	if f.Direction != "" {
		q.Set("flowhosts_type", Directions[f.Direction])
	}
	type end struct {
		IP      string `json:"ip"`
		Name    string `json:"name"`
		Port    uint16 `json:"port"`
		Country string `json:"country"`
	}
	var in struct {
		Total *int `json:"totalRows"`
		Data  []struct {
			Client   end `json:"client"`
			Server   end `json:"server"`
			Protocol struct {
				L4 string `json:"l4"`
				L7 string `json:"l7"`
			} `json:"protocol"`
			Thpt      rate    `json:"thpt"`
			Bytes     *uint64 `json:"bytes"`
			Breakdown struct {
				Client float64 `json:"cli2srv"`
			} `json:"breakdown"`
			First int64 `json:"first_seen"`
			Last  int64 `json:"last_seen"`
		} `json:"data"`
	}
	if err := c.ask(ctx, "flow/active", q, &in); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	var out []Flow
	for _, x := range in.Data {
		a, err1 := netip.ParseAddr(x.Client.IP)
		b, err2 := netip.ParseAddr(x.Server.IP)
		if err1 != nil || err2 != nil || x.Thpt.Bits == nil || x.Bytes == nil {
			return nil, 0, ErrNotUnderstood
		}
		out = append(out, Flow{End{a, clean(x.Client.Name), x.Client.Port, country(x.Client.Country)}, End{b, clean(x.Server.Name), x.Server.Port, country(x.Server.Country)},
			strings.ToLower(clean(x.Protocol.L4)), clean(x.Protocol.L7), *x.Thpt.Bits, *x.Bytes, x.Breakdown.Client / 100, x.First, x.Last})
	}
	if in.Total == nil {
		return nil, 0, ErrNotUnderstood
	}
	return out, *in.Total, nil
}

// Host gives the counters of one host, or ErrNotFound when it is not active.
func (c *Client) Host(ctx context.Context, id int, a netip.Addr) (Counters, error) {
	q := at(id)
	q.Set("host", a.String())
	var in struct {
		IP      string          `json:"ip"`
		Name    string          `json:"name"`
		Local   bool            `json:"localhost"`
		First   int64           `json:"seen.first"`
		Sent    *uint64         `json:"bytes.sent"`
		Rcvd    *uint64         `json:"bytes.rcvd"`
		NDPI    json.RawMessage `json:"ndpi"`
		Country string          `json:"country"`
	}
	if err := c.ask(ctx, "host/data", q, &in); err != nil {
		return Counters{}, err
	}
	apps, ok := applications(in.NDPI)
	if b, err := netip.ParseAddr(in.IP); err != nil || b != a || !ok || in.Sent == nil || in.Rcvd == nil {
		return Counters{}, ErrNotUnderstood
	}
	return Counters{a, clean(in.Name), in.Local, in.First, [2]uint64{*in.Sent, *in.Rcvd}, apps, country(in.Country)}, nil
}

func at(id int) url.Values { return url.Values{"ifid": {strconv.Itoa(id)}} }

// country keeps nothing but a code of ISO 3166.
func country(s string) string {
	if len(s) != 2 || s[0] < 'A' || s[0] > 'Z' || s[1] < 'A' || s[1] > 'Z' {
		return ""
	}
	return s
}

// clean makes one short line of a text that may come from a stranger.
func clean(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
	if r := []rune(s); len(r) > maxName {
		return string(r[:maxName]) + "…"
	}
	return s
}
