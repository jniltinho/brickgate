package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"brickgate/internal/model"
)

// The largest configuration that is accepted: the size target of the design is under 2 MiB.
const maxBody = 32 << 20

// The largest set of rules, as JSON.
const maxRules = 96 << 20

type request struct {
	Revision uint64          `json:"revision"`
	Document *model.Document `json:"document,omitempty"`
	Held     bool            `json:"held,omitempty"` // the change waits for a confirmation in any case
	Members  *Members        `json:"members,omitempty"`
	Capture  *Capture        `json:"capture,omitempty"`
	Update   *Update         `json:"update,omitempty"`
	Rules    *IPSFile        `json:"rules,omitempty"`
	After    int64           `json:"after,omitempty"`    // a place in the output of an update
	Account  model.ID        `json:"account,omitempty"`  // to issue a client file for
	Text     string          `json:"text,omitempty"`     // the file of the other end of a tunnel, its key, or a password
	User     string          `json:"user,omitempty"`     // of the machine, whose password it is
	Networks []netip.Prefix  `json:"networks,omitempty"` // of the published list whose address is the text
	ID       uint64          `json:"id,omitempty"`       // of a connection to end, or of the last event seen
}

type answer struct {
	Status    Status           `json:"status"`
	Error     string           `json:"error,omitempty"`
	Issues    model.Issues     `json:"issues,omitempty"`
	Links     []Link           `json:"links,omitempty"`
	VPN       *VPNStatus       `json:"vpn,omitempty"`
	WireGuard *WireGuardStatus `json:"wireguard,omitempty"`
	Traffic   *Traffic         `json:"traffic,omitempty"`
	Sites     []SiteStatus     `json:"sites,omitempty"`
	Names     map[string]Name  `json:"names,omitempty"`
	File      *ClientFile      `json:"file,omitempty"`
	Shell     *ShellStatus     `json:"shell,omitempty"`
	Usage     *UsageStatus     `json:"usage,omitempty"`
	Uplinks   *UplinksStatus   `json:"uplinks,omitempty"`
	IPS       *IPSStatus       `json:"ips,omitempty"`
	Lists     map[string]List  `json:"lists,omitempty"`
	Leases    []Lease          `json:"leases,omitempty"`
	Capture   *CaptureStatus   `json:"capture,omitempty"`
	Updates   *UpdateStatus    `json:"updates,omitempty"`
	Text      string           `json:"text,omitempty"`
}

// refusals are answers, not failures: the client gives them back as they are.
var refusals = []error{ErrWaiting, ErrNotWaiting, ErrOldAccounts, ErrVPNOff, ErrNoConnection, ErrNoSite, ErrNoShellUser, ErrShellPassword, ErrCapturing, ErrNoCapture, ErrUpdating, ErrNoUpdate, ErrNoHeld, ErrNoList, ErrListed}

// Handler is the fixed set of operations. None of them carries a command, a path or the content of a file.
func (a *Agent) Handler() http.Handler {
	mux := http.NewServeMux()
	reply := func(pattern string, do func(request, *answer) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			var in request
			if r.Method != http.MethodGet {
				most := int64(maxBody)
				if r.URL.Path == "/ips/rules" {
					most = maxRules
				}
				d := json.NewDecoder(http.MaxBytesReader(w, r.Body, most))
				d.DisallowUnknownFields()
				if err := d.Decode(&in); err != nil {
					write(w, answer{Status: a.Status(), Error: "not a valid request: " + err.Error()}, http.StatusBadRequest)
					return
				}
			}
			out, code := answer{}, http.StatusOK
			err := do(in, &out)
			switch {
			case err == nil:
			case errors.As(err, &out.Issues):
				code = http.StatusUnprocessableEntity
			case slices.ContainsFunc(refusals, func(known error) bool { return errors.Is(err, known) }):
				out.Error, code = err.Error(), http.StatusConflict
			default:
				slog.Error("operation failed", "operation", pattern, "revision", in.Revision, "err", err)
				out.Error, code = err.Error(), http.StatusInternalServerError
			}
			write(w, out, code)
		})
	}
	handle := func(pattern string, do func(request) (Status, error)) {
		reply(pattern, func(in request, out *answer) (err error) {
			out.Status, err = do(in)
			return err
		})
	}
	reply("POST /members", func(in request, _ *answer) error {
		if in.Members == nil {
			return model.Issues{{Message: "a list of accounts is needed"}}
		}
		return a.SetMembers(*in.Members)
	})
	reply("POST /vpn", func(in request, out *answer) error { // a POST, because it forgets the events that were seen
		st := a.openvpn.status(in.ID)
		out.VPN = &st
		return nil
	})
	reply("GET /wireguard", func(_ request, out *answer) error {
		st, err := a.wireguard.status()
		out.WireGuard = &st
		return err
	})
	reply("GET /traffic", func(_ request, out *answer) error {
		t := a.Traffic()
		out.Traffic = &t
		return nil
	})
	reply("GET /names", func(_ request, out *answer) error {
		out.Names = a.Names()
		return nil
	})
	reply("GET /usage", func(_ request, out *answer) error {
		st := a.usage.status()
		out.Usage = &st
		return nil
	})
	reply("GET /uplinks", func(_ request, out *answer) error {
		st := a.uplinks.status()
		out.Uplinks = &st
		return nil
	})
	reply("POST /ips", func(in request, out *answer) error { // a POST, because it forgets the events that were seen
		st := a.inspection.status(in.ID)
		out.IPS = &st
		return nil
	})
	reply("POST /ips/rules", func(in request, _ *answer) error {
		if in.Rules == nil {
			return model.Issues{{Message: "a set of rules is needed"}}
		}
		return a.inspection.setRules(*in.Rules)
	})
	reply("POST /ips/accept", func(request, *answer) error { return a.inspection.accept() })
	reply("POST /ips/retry", func(request, *answer) error { a.inspection.retry(); return nil })
	reply("GET /lists", func(_ request, out *answer) error {
		out.Lists = a.Lists()
		return nil
	})
	reply("POST /lists", func(in request, out *answer) error {
		x, err := a.SetList(in.Text, in.Networks)
		out.Lists = map[string]List{in.Text: x}
		return err
	})
	reply("GET /leases", func(_ request, out *answer) (err error) {
		out.Leases, err = a.sys.Leases()
		return err
	})
	reply("POST /names/forget", func(request, *answer) error { return a.sys.ForgetNames() })
	capture := func(pattern string, do func(request) (CaptureStatus, error)) {
		reply(pattern, func(in request, out *answer) error {
			st, err := do(in)
			out.Capture = &st
			return err
		})
	}
	capture("GET /capture", func(request) (CaptureStatus, error) { return a.captures.status(), nil })
	capture("POST /capture", func(in request) (CaptureStatus, error) {
		if in.Capture == nil {
			return CaptureStatus{}, model.Issues{{Message: "what to capture is needed"}}
		}
		return a.captures.start(*in.Capture)
	})
	capture("POST /capture/stop", func(request) (CaptureStatus, error) { return a.captures.end() })
	mux.HandleFunc("GET /capture/file", a.captures.serve)
	reply("GET /updates", func(_ request, out *answer) error {
		st := a.updates.status()
		out.Updates = &st
		return nil
	})
	reply("POST /updates", func(in request, out *answer) error {
		if in.Update == nil {
			return model.Issues{{Message: "what to update is needed"}}
		}
		if !in.Update.Check && a.Status().Waiting {
			return ErrWaiting
		}
		st, err := a.updates.start(*in.Update)
		out.Updates = &st
		return err
	})
	reply("POST /updates/output", func(in request, out *answer) (err error) {
		out.Text, err = a.updates.output(in.After)
		return err
	})
	reply("GET /shell", func(_ request, out *answer) error {
		st, err := a.sys.Shell()
		out.Shell = &st
		return err
	})
	reply("POST /shell/password", func(in request, _ *answer) error { return a.setShellPassword(in.User, in.Text) })
	reply("GET /sites", func(_ request, out *answer) error {
		out.Sites = slices.Concat(a.sites.status(), a.ipsec.status(), a.wgSites.status())
		return nil
	})
	reply("POST /sites/issue", func(in request, out *answer) error {
		text, err := a.sites.issue(in.Account)
		out.File = &ClientFile{Text: text}
		return err
	})
	reply("POST /sites/key", func(in request, _ *answer) error { return a.ipsec.setKey(in.Account, in.Text) })
	reply("POST /sites/restart", func(in request, _ *answer) error {
		if a.ipsec.has(in.Account) {
			return a.ipsec.restart(in.Account)
		}
		if a.wgSites.has(in.Account) {
			return a.wgSites.restart(in.Account)
		}
		return a.sites.restart(in.Account)
	})
	reply("POST /sites/install", func(in request, _ *answer) error { return a.sites.install(in.Account, in.Text) })
	reply("POST /vpn/end", func(in request, _ *answer) error { return a.openvpn.end(in.ID) })
	reply("POST /vpn/issue", func(in request, out *answer) (err error) {
		out.File, err = a.openvpn.issue(in.Account)
		return err
	})
	handle("GET /status", func(request) (Status, error) { return a.Status(), nil })
	handle("POST /apply", func(in request) (Status, error) {
		if in.Document == nil || in.Revision == 0 {
			return a.Status(), model.Issues{{Message: "a revision with its document is needed"}}
		}
		return a.apply(in.Revision, in.Document, in.Held)
	})
	handle("POST /confirm", func(in request) (Status, error) { return a.Confirm(in.Revision) })
	handle("POST /undo", func(in request) (Status, error) { return a.Undo(in.Revision) })
	mux.HandleFunc("GET /links", func(w http.ResponseWriter, _ *http.Request) {
		links, err := a.sys.Links()
		if err != nil {
			slog.Error("operation failed", "operation", "links", "err", err)
			write(w, answer{Error: "the network devices could not be read"}, http.StatusInternalServerError)
			return
		}
		write(w, answer{Links: links}, http.StatusOK)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		slog.Warn("unknown operation refused", "method", r.Method, "path", r.URL.Path)
		write(w, answer{Error: "unknown operation"}, http.StatusNotFound)
	})
	return mux
}

func write(w http.ResponseWriter, out answer, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(out)
}

// peers accepts only connections of processes of the given users.
type peers struct {
	*net.UnixListener
	users []uint32
}

func (p peers) Accept() (net.Conn, error) {
	for {
		c, err := p.AcceptUnix()
		if err != nil {
			return nil, err
		}
		var cred *unix.Ucred
		raw, err := c.SyscallConn()
		if err == nil {
			if e := raw.Control(func(fd uintptr) { cred, err = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); e != nil {
				err = e
			}
		}
		if err == nil && slices.Contains(p.users, cred.Uid) {
			return c, nil
		}
		slog.Warn("connection of another user refused", "peer", cred, "err", err)
		c.Close()
	}
}

// Serve answers on a socket that belongs to a group, for processes of the given users, until the context ends.
func (a *Agent) Serve(ctx context.Context, socket string, group int, users ...uint32) error {
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err // left by an agent that was killed
	}
	old := unix.Umask(0o177) // never open to others, not even for an instant
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket})
	unix.Umask(old)
	if err != nil {
		return err
	}
	if err := errors.Join(os.Chown(socket, -1, group), os.Chmod(socket, 0o660)); err != nil {
		l.Close()
		return err
	}
	s := &http.Server{Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second}
	stop := context.AfterFunc(ctx, func() {
		end, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = s.Shutdown(end)
	})
	defer stop()
	if err := s.Serve(peers{l, users}); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

var (
	// ErrAbsent means that the agent was not reached: nothing was done.
	ErrAbsent = errors.New("the agent does not answer: nothing was changed")
	// ErrLost means that the connection ended before the answer: what was done is not known.
	ErrLost = errors.New("the agent stopped answering: its result is not known yet")
)

// Client calls the agent from the web process.
type Client struct {
	http   http.Client
	socket string
}

// NewClient makes a client of the socket.
func NewClient(socket string) *Client {
	return &Client{socket: socket, http: http.Client{Timeout: time.Minute, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", socket)
			if err != nil {
				return nil, fmt.Errorf("%w (%w)", ErrAbsent, err)
			}
			return c, nil
		},
	}}}
}

func (c *Client) call(method, operation string, in request) (Status, error) {
	out, err := c.send(method, operation, in)
	return out.Status, err
}

func (c *Client) send(method, operation string, in request) (out answer, _ error) {
	b, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	r, err := http.NewRequest(method, "http://agent/"+operation, bytes.NewReader(b))
	if err != nil {
		return out, err
	}
	res, err := c.http.Do(r)
	if errors.Is(err, ErrAbsent) {
		slog.Error("agent", "err", err)
		return out, ErrAbsent
	}
	if err == nil {
		defer res.Body.Close()
		err = json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&out)
	}
	if err != nil {
		slog.Error("agent", "err", err)
		return out, ErrLost
	}
	if out.Issues != nil {
		return out, out.Issues
	}
	for _, known := range refusals {
		if out.Error == known.Error() {
			return out, known
		}
	}
	if out.Error != "" {
		return out, Failure(out.Error)
	}
	return out, nil
}

// Failure is why the agent could not apply a configuration.
type Failure string

func (f Failure) Error() string {
	return "the configuration could not be applied: " + strings.Join(strings.Fields(string(f)), " ")
}

// Status asks what is in use.
func (c *Client) Status() (Status, error) { return c.call("GET", "status", request{}) }

// Apply sends a configuration.
func (c *Client) Apply(revision uint64, d *model.Document) (Status, error) {
	return c.call("POST", "apply", request{Revision: revision, Document: d})
}

// ApplyHeld sends a configuration that waits for a confirmation in any case.
func (c *Client) ApplyHeld(revision uint64, d *model.Document) (Status, error) {
	return c.call("POST", "apply", request{Revision: revision, Document: d, Held: true})
}

// Confirm makes a waiting change final.
func (c *Client) Confirm(revision uint64) (Status, error) {
	return c.call("POST", "confirm", request{Revision: revision})
}

// Undo takes back a waiting change.
func (c *Client) Undo(revision uint64) (Status, error) {
	return c.call("POST", "undo", request{Revision: revision})
}

// Links asks for the network devices.
func (c *Client) Links() ([]Link, error) {
	out, err := c.send("GET", "links", request{})
	return out.Links, err
}

// Traffic asks what the packet filter decided.
func (c *Client) Traffic() (Traffic, error) {
	out, err := c.send("GET", "traffic", request{})
	if err != nil || out.Traffic == nil {
		return Traffic{}, err
	}
	return *out.Traffic, nil
}

// Names asks what is known of the names that definitions use.
func (c *Client) Names() (map[string]Name, error) {
	out, err := c.send("GET", "names", request{})
	return out.Names, err
}

// Leases asks which addresses the DHCP server gave.
func (c *Client) Leases() ([]Lease, error) {
	out, err := c.send("GET", "leases", request{})
	return out.Leases, err
}

// ForgetNames empties the cache of the resolver.
func (c *Client) ForgetNames() error {
	_, err := c.send("POST", "names/forget", request{})
	return err
}

func (c *Client) capture(method, operation string, in request) (CaptureStatus, error) {
	out, err := c.send(method, operation, in)
	if out.Capture == nil {
		return CaptureStatus{}, err
	}
	return *out.Capture, err
}

// Captured asks for the state of the last capture.
func (c *Client) Captured() (CaptureStatus, error) { return c.capture("GET", "capture", request{}) }

// StartCapture begins one, in place of the last.
func (c *Client) StartCapture(want Capture) (CaptureStatus, error) {
	return c.capture("POST", "capture", request{Capture: &want})
}

// StopCapture ends the one that runs.
func (c *Client) StopCapture() (CaptureStatus, error) {
	return c.capture("POST", "capture/stop", request{})
}

// CaptureFile reads the file from one byte to before another, or all of it, and tells how many they are.
func (c *Client) CaptureFile(from, to int64) (io.ReadCloser, int64, error) {
	r, err := http.NewRequest("GET", "http://agent/capture/file", nil)
	if err != nil {
		return nil, 0, err
	}
	if to > 0 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to-1))
	}
	res, err := (&http.Client{Transport: c.http.Transport}).Do(r) // no limit of time: whoever downloads it may be slow
	if err != nil {
		slog.Error("agent", "err", err)
		return nil, 0, ErrAbsent
	}
	if res.StatusCode/100 != 2 {
		res.Body.Close()
		return nil, 0, ErrNoCapture
	}
	return res.Body, res.ContentLength, nil
}

func (c *Client) updates(method string, in request) (UpdateStatus, error) {
	out, err := c.send(method, "updates", in)
	if out.Updates == nil {
		return UpdateStatus{Packages: []Package{}, Restart: []string{}}, err
	}
	return *out.Updates, err
}

// Updates tells which packages have a newer version, and how the last job went.
func (c *Client) Updates() (UpdateStatus, error) { return c.updates("GET", request{}) }

// StartUpdate looks for newer versions, or installs them.
func (c *Client) StartUpdate(want Update) (UpdateStatus, error) {
	return c.updates("POST", request{Update: &want})
}

// UpdateOutput gives what apt wrote after a place.
func (c *Client) UpdateOutput(after int64) (string, error) {
	out, err := c.send("POST", "updates/output", request{After: after})
	return out.Text, err
}

// Sites asks for the state of the tunnels to other firewalls.
func (c *Client) Sites() ([]SiteStatus, error) {
	out, err := c.send("GET", "sites", request{})
	return out.Sites, err
}

// IssueSite makes the file of the other end of a tunnel.
func (c *Client) IssueSite(id model.ID) (string, error) {
	out, err := c.send("POST", "sites/issue", request{Account: id})
	if err != nil || out.File == nil {
		return "", err
	}
	return out.File.Text, nil
}

// SetSiteKey stores the preshared key of an IPsec connection.
func (c *Client) SetSiteKey(id model.ID, key string) error {
	_, err := c.send("POST", "sites/key", request{Account: id, Text: key})
	return err
}

// RestartSite ends a tunnel, which then starts again.
func (c *Client) RestartSite(id model.ID) error {
	_, err := c.send("POST", "sites/restart", request{Account: id})
	return err
}

// InstallSite puts the file that the other end made in use.
func (c *Client) InstallSite(id model.ID, text string) error {
	_, err := c.send("POST", "sites/install", request{Account: id, Text: text})
	return err
}

// Lists tells what the agent has of each published address list, by its address.
func (c *Client) Lists() (map[string]List, error) {
	out, err := c.send("GET", "lists", request{})
	return out.Lists, err
}

// SetList replaces the networks of a published list.
func (c *Client) SetList(url string, networks []netip.Prefix) (List, error) {
	out, err := c.send("POST", "lists", request{Text: url, Networks: networks})
	return out.Lists[url], err
}

// Uplinks tells how the ways to the Internet are, and the last switches between them.
func (c *Client) Uplinks() (UplinksStatus, error) {
	out, err := c.send("GET", "uplinks", request{})
	if err != nil || out.Uplinks == nil {
		return UplinksStatus{}, err
	}
	return *out.Uplinks, nil
}

// IPS tells how the intrusion prevention is, and says up to which event is already stored.
func (c *Client) IPS(seen uint64) (IPSStatus, error) {
	out, err := c.send("POST", "ips", request{ID: seen})
	if err != nil || out.IPS == nil {
		return IPSStatus{}, errors.Join(err, errors.New("the agent gave no state of the intrusion prevention"))
	}
	return *out.IPS, nil
}

// SetIPSRules sends a new set of rules, which is used once an engine works with it.
func (c *Client) SetIPSRules(f IPSFile) error {
	_, err := c.send("POST", "ips/rules", request{Rules: &f})
	return err
}

// AcceptIPSRules lets a set that is much smaller than the one of before come into use.
func (c *Client) AcceptIPSRules() error {
	_, err := c.send("POST", "ips/accept", request{})
	return err
}

// RetryIPS starts the engine again after it failed too often.
func (c *Client) RetryIPS() error {
	_, err := c.send("POST", "ips/retry", request{})
	return err
}

// Usage tells how ntopng is, with the token that it accepts.
func (c *Client) Usage() (UsageStatus, error) {
	out, err := c.send("GET", "usage", request{})
	if err != nil || out.Usage == nil {
		return UsageStatus{}, errors.Join(err, errors.New("the agent gave no state of ntopng"))
	}
	return *out.Usage, nil
}

// Shell tells what the SSH server does, and its users.
func (c *Client) Shell() (ShellStatus, error) {
	out, err := c.send("GET", "shell", request{})
	if out.Shell == nil {
		return ShellStatus{Users: []ShellUser{}}, err
	}
	return *out.Shell, err
}

// SetShellPassword gives a user of the machine another password.
func (c *Client) SetShellPassword(user, password string) error {
	_, err := c.send("POST", "shell/password", request{User: user, Text: password})
	return err
}

// SetMembers sends the VPN accounts.
func (c *Client) SetMembers(m Members) error {
	_, err := c.send("POST", "members", request{Members: &m})
	return err
}

// VPN asks what happens in the VPN, and says up to which event is already recorded.
func (c *Client) VPN(seen uint64) (VPNStatus, error) {
	out, err := c.send("POST", "vpn", request{ID: seen})
	if err != nil || out.VPN == nil {
		return VPNStatus{}, err
	}
	return *out.VPN, nil
}

// WireGuard tells whether it runs, and when each device was heard.
func (c *Client) WireGuard() (WireGuardStatus, error) {
	out, err := c.send("GET", "wireguard", request{})
	if err != nil || out.WireGuard == nil {
		return WireGuardStatus{}, err
	}
	return *out.WireGuard, nil
}

// EndConnection closes a connection of the VPN.
func (c *Client) EndConnection(id uint64) error {
	_, err := c.send("POST", "vpn/end", request{ID: id})
	return err
}

// IssueClientFile makes a new certificate for an account.
func (c *Client) IssueClientFile(account model.ID) (*ClientFile, error) {
	out, err := c.send("POST", "vpn/issue", request{Account: account})
	return out.File, err
}
