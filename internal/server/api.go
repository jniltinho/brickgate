package server

import (
	"crypto/rand"
	"database/sql/driver"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/labstack/echo/v5"

	"go-astaro/internal/agent"
	"go-astaro/internal/backup"
	"go-astaro/internal/model"
	"go-astaro/internal/ntopng"
	"go-astaro/internal/render"
	"go-astaro/internal/service"
	"go-astaro/internal/store"
)

const cookieName = "go-astaro"

//go:embed openapi.yaml
var openapi []byte

// Who may call a route.
type access int

const (
	open    access = iota // no session: sign-in only
	reader                // any signed-in account
	changer               // administrators
)

type route struct {
	method, path string
	access       access
	handler      echo.HandlerFunc
}

type api struct {
	s *service.Service
}

func (a *api) routes() []route {
	return []route{
		{"POST", "/api/session", open, a.signIn},
		{"GET", "/api/session", reader, a.session},
		{"DELETE", "/api/session", reader, a.signOut},
		{"GET", "/api/openapi.yaml", reader, func(c *echo.Context) error { return c.Blob(200, "application/yaml", openapi) }},
		{"GET", "/api/config", reader, a.config},
		{"GET", "/api/links", reader, a.links},
		{"POST", "/api/objects", changer, a.putObject},
		{"POST", "/api/objects/batch", changer, a.batch},
		{"PUT", "/api/objects/:id", changer, a.putObject},
		{"DELETE", "/api/objects/:id", changer, a.deleteObject},
		{"POST", "/api/objects/:id/position", changer, a.moveObject},
		{"GET", "/api/objects/:id/uses", reader, a.uses},
		{"GET", "/api/revisions", reader, a.revisions},
		{"GET", "/api/revisions/:number", reader, a.revision},
		{"POST", "/api/revisions/:number/restore", changer, a.restore},
		{"POST", "/api/revisions/:number/confirm", changer, a.confirm},
		{"POST", "/api/revisions/:number/undo", changer, a.undo},
		{"GET", "/api/accounts", reader, a.accounts},
		{"POST", "/api/accounts", changer, a.saveAccount},
		{"PUT", "/api/accounts/:id", changer, a.saveAccount},
		{"DELETE", "/api/accounts/:id", changer, a.deleteAccount},
		{"POST", "/api/accounts/:id/vpn-file", changer, a.issueFile},
		{"DELETE", "/api/accounts/:id/vpn-file", changer, a.revokeFile},
		{"GET", "/api/vpn", reader, a.vpn},
		{"DELETE", "/api/vpn/connections/:id", changer, a.endConnection},
		{"GET", "/api/sites", reader, a.sites},
		{"POST", "/api/sites/:id/file", changer, a.issueSite},
		{"PUT", "/api/sites/:id/file", changer, a.installSite},
		{"PUT", "/api/sites/:id/key", changer, a.setSiteKey},
		{"POST", "/api/sites/:id/restart", changer, a.restartSite},
		{"GET", "/api/shell", reader, a.shell},
		{"PUT", "/api/shell/users/:name/password", changer, a.setShellPassword},
		{"GET", "/api/dhcp/leases", reader, a.leases},
		{"GET", "/api/capture", changer, a.capture}, // it may have what others said: not for auditors
		{"POST", "/api/capture", changer, a.startCapture},
		{"DELETE", "/api/capture", changer, a.stopCapture},
		{"GET", "/api/capture/packets", changer, a.packets},
		{"GET", "/api/capture/file", changer, a.captureFile},
		{"DELETE", "/api/dns/cache", changer, a.forgetNames},
		{"GET", "/api/events", reader, a.events},
		{"GET", "/api/backups", reader, a.backups},
		{"POST", "/api/backups", changer, a.createBackup},
		{"DELETE", "/api/backups/:id", changer, a.deleteBackup},
		{"POST", "/api/backups/:id/file", changer, a.backupFile},
		{"POST", "/api/restore", changer, a.restoreBackup},
		{"POST", "/api/import", changer, a.importUTM},
		{"GET", "/api/certificate", reader, a.certificate},
		{"PUT", "/api/certificate", changer, a.putCertificate},
		{"DELETE", "/api/certificate", changer, a.deleteCertificate},
		{"GET", "/api/status", reader, a.status},
		{"GET", "/api/charts/:period", reader, a.chart},
		{"GET", "/api/usage", reader, a.usage},
		{"GET", "/api/usage/:interface/now", reader, a.usageNow},
		{"GET", "/api/usage/:interface/flows", reader, a.usageFlows},
		{"GET", "/api/usage/:interface/hosts/:address", reader, a.usageOne},
		{"GET", "/api/usage/:interface/history", reader, a.usageHistory},
		{"DELETE", "/api/usage/hosts/:address", changer, a.forgetUsage},
		{"GET", "/api/log", reader, a.searchLog},
		{"GET", "/api/log/live", reader, a.followLog},
	}
}

// guard is the one place where a request is judged: its origin, then its session, then its role.
func (a *api) guard(r route) echo.HandlerFunc {
	return func(c *echo.Context) error {
		req := c.Request()
		c.Response().Header().Set("Cache-Control", "no-store")
		if req.Method != "GET" {
			// a page of another site cannot add this header without a preflight, which this API never grants
			if req.Header.Get("X-Requested-With") == "" {
				return refusal{403, "the X-Requested-With header is missing"}
			}
			if o := req.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || u.Host != req.Host {
					return refusal{403, "the request comes from another site"}
				}
			}
		}
		if r.access == open {
			return r.handler(c)
		}
		account, err := a.s.Session(token(c), req.Header.Get("X-Background") == "")
		if err != nil {
			return err
		}
		c.Set("account", account)
		if r.access == changer && account.Role != store.Admin {
			a.s.Record(account.Username, source(c), req.Method+" "+req.URL.Path, "refused: the role "+account.Role+" changes nothing")
			return refusal{403, "your role changes nothing"}
		}
		return r.handler(c)
	}
}

func token(c *echo.Context) string {
	if k, err := c.Cookie(cookieName); err == nil {
		return k.Value
	}
	return ""
}

func source(c *echo.Context) string {
	host, _, err := net.SplitHostPort(c.Request().RemoteAddr)
	if err != nil {
		return c.Request().RemoteAddr
	}
	return host
}

func who(c *echo.Context) string { return c.Get("account").(*store.Account).Username }

// refusal is an answer with its status.
type refusal struct {
	status int
	text   string
}

func (r refusal) Error() string { return r.text }

// problem is an RFC 9457 body.
type problem struct {
	Title  string       `json:"title"`
	Status int          `json:"status"`
	Detail string       `json:"detail,omitempty"`
	Issues model.Issues `json:"issues,omitempty"`
}

func errorHandler(c *echo.Context, err error) {
	if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
		return
	}
	p := problem{Status: 500, Detail: "internal error: see the log of the server"}
	var rf refusal
	var coder echo.HTTPStatusCoder
	var failure agent.Failure
	var network *net.OpError
	var sqlite interface{ Code() int }
	switch {
	case errors.As(err, &p.Issues):
		p.Status, p.Detail = 422, "the configuration is not valid"
	case errors.As(err, &rf):
		p.Status, p.Detail = rf.status, rf.text
	case errors.Is(err, service.ErrSignIn), errors.Is(err, service.ErrNoSession):
		p.Status, p.Detail = 401, err.Error()
	case errors.Is(err, service.ErrThrottled):
		p.Status, p.Detail = 429, err.Error()
	case errors.Is(err, model.ErrNotFound), errors.Is(err, store.ErrNotFound):
		p.Status, p.Detail = 404, err.Error()
	case errors.Is(err, model.ErrStale), errors.Is(err, model.ErrFixed), errors.Is(err, store.ErrConflict),
		errors.Is(err, store.ErrPending), errors.Is(err, store.ErrLastAdmin), errors.Is(err, agent.ErrWaiting), errors.Is(err, agent.ErrNotWaiting),
		errors.Is(err, agent.ErrVPNOff), errors.Is(err, agent.ErrNoConnection), errors.Is(err, agent.ErrNoSite), errors.Is(err, agent.ErrNoShellUser), errors.Is(err, agent.ErrShellPassword), errors.Is(err, agent.ErrCapturing), errors.Is(err, agent.ErrNoCapture), errors.Is(err, service.ErrOwnAccess), errors.Is(err, service.ErrNoAgent),
		errors.Is(err, service.ErrCertificateFile):
		p.Status, p.Detail = 409, err.Error()
	case errors.Is(err, backup.ErrNewer), errors.Is(err, backup.ErrFormat), errors.Is(err, backup.ErrPassphrase):
		p.Status, p.Detail = 422, err.Error()
	case errors.Is(err, service.ErrOldConnection):
		p.Status, p.Detail = http.StatusMisdirectedRequest, err.Error()
		c.Response().Header().Set("Connection", "close") // the next request makes a new one
	case errors.Is(err, service.ErrUsagePeriod):
		p.Status, p.Detail = 400, err.Error()
	case errors.Is(err, service.ErrUsage), errors.Is(err, ntopng.ErrSilent), errors.Is(err, ntopng.ErrNotUnderstood):
		p.Status, p.Detail = 503, err.Error()
	case errors.Is(err, agent.ErrAbsent), errors.Is(err, agent.ErrLost):
		p.Status, p.Detail = 503, err.Error()
	case errors.Is(err, driver.ErrBadConn), errors.Is(err, mysql.ErrInvalidConn), errors.As(err, &network):
		p.Status, p.Detail = 503, "the database does not answer"
		slog.Error("database", "err", err)
	case errors.As(err, &sqlite) && sqlite.Code()&0xff == 13: // SQLITE_FULL
		p.Status, p.Detail = http.StatusInsufficientStorage, "the disk of the firewall is full: nothing was saved"
		slog.Error("database", "err", err)
	case errors.As(err, &failure):
		p.Status, p.Detail = 502, failure.Error()
	case errors.As(err, &coder) && coder.StatusCode() >= 400:
		p.Status, p.Detail = coder.StatusCode(), ""
	default:
		slog.Error("request failed", "method", c.Request().Method, "path", c.Request().URL.Path, "err", err)
	}
	p.Title = http.StatusText(p.Status)
	c.Response().Header().Set("Content-Type", "application/problem+json")
	_ = c.JSON(p.Status, p)
}

// read decodes a body of at most 1 MiB; an unknown key is refused.
func read(c *echo.Context, to any) error { return readUpTo(c, to, 1<<20) }

func readUpTo(c *echo.Context, to any, most int64) error {
	d := json.NewDecoder(io.LimitReader(c.Request().Body, most))
	d.DisallowUnknownFields()
	err := d.Decode(to)
	var issues model.Issues
	if err == nil || errors.As(err, &issues) {
		return err
	}
	return refusal{400, "the body is not what this route expects"}
}

func (a *api) signIn(c *echo.Context) error {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	tok, account, err := a.s.SignIn(in.Username, in.Password, source(c))
	if err != nil {
		return err
	}
	c.SetCookie(&http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	return c.JSON(200, account)
}

func (a *api) session(c *echo.Context) error {
	return c.JSON(200, struct {
		*store.Account
		Version string `json:"version"`
	}{c.Get("account").(*store.Account), Version})
}

func (a *api) signOut(c *echo.Context) error {
	if err := a.s.SignOut(token(c)); err != nil {
		return err
	}
	c.SetCookie(&http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	return c.NoContent(204)
}

// config is everything the lists and forms of the console need, in one answer.
func (a *api) config(c *echo.Context) error {
	d, r, waiting, err := a.s.Current()
	if err != nil {
		return err
	}
	accounts, err := a.s.VPNDefinitions()
	if err != nil {
		return err
	}
	changed, err := a.s.Store.Origins(d)
	if err != nil {
		return err
	}
	zone, periods := a.s.Periods(d)
	return c.JSON(200, map[string]any{"time_zone": zone, "periods": periods, "changed": changed, "revision": r, "waiting": waiting, "objects": d.Objects, "automatic": append(d.Automatics(), accounts...), "predefined": model.Predefined(),
		"warnings": a.s.Warnings(d), "applied": a.s.Agent != nil})
}

func (a *api) links(c *echo.Context) error {
	links, err := a.s.Links()
	if err != nil {
		return err
	}
	return c.JSON(200, links)
}

func (a *api) putObject(c *echo.Context) error {
	var o model.Object
	if err := read(c, &o); err != nil {
		return err
	}
	edit := c.Param("id") != ""
	if edit {
		o.ID = model.ID(c.Param("id"))
	} else {
		o.ID, o.Version = model.ID(strings.ToLower(rand.Text())), 0
	}
	r, err := a.s.Change(who(c), source(c), func(d *model.Document) error {
		if edit && d.Index()[o.ID] == nil {
			return model.ErrStale // deleted meanwhile: an edit never creates
		}
		before := render.Links(d)
		if err := d.Put(o); err != nil {
			return err
		}
		if at := c.QueryParam("position"); !edit && at != "" {
			n, err := strconv.Atoi(at)
			if err != nil {
				return refusal{400, "the position is not a number"}
			}
			if err := d.Move(o.ID, n); err != nil {
				return err
			}
		}
		return a.reached(c, before, d)
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"id": o.ID, "revision": r})
}

// reached refuses a change after which who asks for it would not reach the console, unless that is wanted.
func (a *api) reached(c *echo.Context, before []render.Link, d *model.Document) error {
	if c.QueryParam("leave") != "" {
		return nil
	}
	if err := d.Validate(); err != nil {
		return err
	}
	if from, err := netip.ParseAddr(source(c)); err == nil {
		if ok, err := a.s.AllowedBy(d, from); err == nil && !ok {
			address := from.String()
			return refusal{428, "your address " + address + " would no longer reach the console"}
		}
	}
	return moved(before, d, c.Request())
}

// batch does one thing with several objects, in one revision: all of them, or none.
func (a *api) batch(c *echo.Context) error {
	var in struct {
		Action  string         `json:"action"`
		Objects []model.Chosen `json:"objects"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	r, err := a.s.Change(who(c), source(c), func(d *model.Document) error {
		before := render.Links(d)
		var err error
		switch in.Action {
		case "enable", "disable":
			err = d.Enable(in.Action == "enable", in.Objects)
		case "delete":
			err = d.DeleteAll(in.Objects)
		default:
			err = refusal{400, "the body is not what this route expects"}
		}
		if err != nil {
			return err
		}
		return a.reached(c, before, d)
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"revision": r})
}

func (a *api) deleteObject(c *echo.Context) error {
	version, err := strconv.ParseUint(c.QueryParam("version"), 10, 64)
	if err != nil {
		return refusal{400, "the version of the object is missing"}
	}
	r, err := a.s.Change(who(c), source(c), func(d *model.Document) error { return d.Delete(model.ID(c.Param("id")), version) })
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"revision": r})
}

func (a *api) moveObject(c *echo.Context) error {
	var in struct {
		Position int `json:"position"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	r, err := a.s.Change(who(c), source(c), func(d *model.Document) error { return d.Move(model.ID(c.Param("id")), in.Position) })
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"revision": r})
}

func (a *api) uses(c *echo.Context) error {
	d, _, err := a.s.Store.Current()
	if err != nil {
		return err
	}
	uses := d.UsedBy(model.ID(c.Param("id")))
	if uses == nil {
		uses = []model.Use{}
	}
	return c.JSON(200, uses)
}

func (a *api) revisions(c *echo.Context) error {
	before, _ := strconv.ParseUint(c.QueryParam("before"), 10, 64) // absent: from the last
	limit, err := strconv.Atoi(c.QueryParam("limit"))
	if err != nil || limit < 1 || limit > 500 {
		limit = 50
	}
	list, err := a.s.Store.Revisions(before, limit)
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}

func number(c *echo.Context, name string) (uint64, error) {
	n, err := strconv.ParseUint(c.Param(name), 10, 32)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return n, nil
}

func (a *api) revision(c *echo.Context) error {
	n, err := number(c, "number")
	if err != nil {
		return err
	}
	d, err := a.s.Store.Document(n)
	if err != nil {
		return err
	}
	return c.JSON(200, d)
}

func (a *api) restore(c *echo.Context) error {
	n, err := number(c, "number")
	if err != nil {
		return err
	}
	r, err := a.s.Restore(who(c), source(c), n)
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"revision": r})
}

func (a *api) confirm(c *echo.Context) error {
	n, err := number(c, "number")
	if err != nil {
		return err
	}
	accepted, _ := c.Request().Context().Value(acceptedKey{}).(time.Time)
	if err := a.s.Confirm(n, accepted); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "confirm revision "+c.Param("number"), "accepted")
	return c.NoContent(204)
}

func (a *api) undo(c *echo.Context) error {
	n, err := number(c, "number")
	if err != nil {
		return err
	}
	if err := a.s.Undo(n); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "undo revision "+c.Param("number"), "accepted")
	return c.NoContent(204)
}

func (a *api) accounts(c *echo.Context) error {
	list, err := a.s.Store.Accounts()
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}

func (a *api) saveAccount(c *echo.Context) error {
	var in service.AccountInput
	if err := read(c, &in); err != nil {
		return err
	}
	var id uint64
	if c.Param("id") != "" {
		var err error
		if id, err = number(c, "id"); err != nil {
			return err
		}
		if id == 0 {
			return store.ErrNotFound
		}
	}
	account, err := a.s.SaveAccount(uint(id), in, source(c))
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "save account "+account.Username, "accepted")
	return c.JSON(200, account)
}

func (a *api) deleteAccount(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	if err := a.s.DeleteAccount(uint(id), source(c)); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "delete account "+c.Param("id"), "accepted")
	return c.NoContent(204)
}

// issueFile answers with the client file. It is the only time that its key is seen.
func (a *api) issueFile(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	name, text, err := a.s.IssueFile(uint(id))
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "VPN client file of "+name, "issued")
	c.Response().Header().Set("Content-Disposition", `attachment; filename="`+name+`.ovpn"`)
	return c.Blob(200, "application/x-openvpn-profile", []byte(text))
}

func (a *api) revokeFile(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	if err := a.s.RevokeFile(uint(id)); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "VPN client file of account "+c.Param("id"), "revoked")
	return c.NoContent(204)
}

func (a *api) sites(c *echo.Context) error {
	list, err := a.s.Sites()
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}

// issueSite gives the file of the other end once: it has a key.
func (a *api) issueSite(c *echo.Context) error {
	name, text, err := a.s.IssueSite(model.ID(c.Param("id")))
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "file of the site-to-site connection "+name, "issued")
	c.Response().Header().Set("Content-Disposition", `attachment; filename="site-to-site.ovpn"`)
	return c.Blob(200, "application/x-openvpn-profile", []byte(text))
}

func (a *api) installSite(c *echo.Context) error {
	var in struct {
		Text string `json:"text"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	name, err := a.s.InstallSite(model.ID(c.Param("id")), in.Text)
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "file of the site-to-site connection "+name, "accepted")
	return c.NoContent(204)
}

func (a *api) setSiteKey(c *echo.Context) error {
	var in struct {
		Key string `json:"key"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	name, err := a.s.SetSiteKey(model.ID(c.Param("id")), in.Key)
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "key of the site-to-site connection "+name, "changed")
	return c.NoContent(204)
}

func (a *api) restartSite(c *echo.Context) error {
	name, err := a.s.RestartSite(model.ID(c.Param("id")))
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "site-to-site connection "+name, "restarted")
	return c.NoContent(204)
}

func (a *api) shell(c *echo.Context) error {
	st, err := a.s.Shell()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

func (a *api) setShellPassword(c *echo.Context) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	name := c.Param("name")
	if !model.ShellUser(name) {
		return agent.ErrNoShellUser
	}
	if err := a.s.SetShellPassword(name, in.Password); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "password of the shell user "+name, "changed")
	return c.NoContent(204)
}

func (a *api) vpn(c *echo.Context) error {
	st, err := a.s.VPNStatus()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

func (a *api) endConnection(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	name, err := a.s.EndConnection(id)
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "end the VPN connection of "+name, "accepted")
	return c.NoContent(204)
}

func (a *api) events(c *echo.Context) error {
	list, err := a.s.Store.Events(5000)
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}

// moved refuses a change that takes the address of this very request away from the firewall, and says the new one.
func moved(before []render.Link, d *model.Document, r *http.Request) error {
	local, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if local == nil {
		return nil
	}
	here := local.AddrPort()
	has := func(p netip.Prefix) bool { return p.Addr() == here.Addr().Unmap() }
	after := render.Links(d)
	for _, l := range after {
		if slices.ContainsFunc(l.Addresses, has) {
			return nil
		}
	}
	for _, l := range before {
		if !slices.ContainsFunc(l.Addresses, has) {
			continue
		}
		for _, now := range after {
			for _, p := range now.Addresses {
				if now.Name == l.Name && p.Addr().Is4() == here.Addr().Unmap().Is4() {
					address := netip.AddrPortFrom(p.Addr(), here.Port()).String()
					return refusal{428, "the console moves to https://" + address + " and the change has to be confirmed there"}
				}
			}
		}
		return refusal{428, "the address that this console was opened with goes away"}
	}
	return nil
}
