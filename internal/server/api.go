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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/labstack/echo/v5"

	"brickgate/internal/agent"
	"brickgate/internal/backup"
	"brickgate/internal/model"
	"brickgate/internal/ntopng"
	"brickgate/internal/render"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

const cookieName = "brickgate"

//go:embed openapi.yaml
var openapi []byte

// Who may call a route.
type access int

const (
	open      access = iota // no session: sign-in only
	entering                // any signed-in account, also before it has the second factor that is demanded
	reader                  // any signed-in account
	changer                 // administrators
	setupCode               // nobody yet: whoever has the code on the screen of a new machine
	setupOnly               // who gave it
)

// Whether a token may call a route: none may take secrets away, or give access that outlives it. A new route has to say it.
type caller int

const (
	unsaid caller = iota
	browser
	program // and a browser
)

type route struct {
	method, path string
	access       access
	caller       caller
	handler      echo.HandlerFunc
}

type api struct {
	s *service.Service
}

func (a *api) routes() []route {
	return []route{
		{"POST", "/api/setup/session", setupCode, browser, a.openSetup},
		{"GET", "/api/setup", setupOnly, browser, a.setup},
		{"POST", "/api/setup/check", setupOnly, browser, a.checkSetup},
		{"POST", "/api/setup/apply", setupOnly, browser, a.applySetup},
		{"POST", "/api/setup/confirm", setupOnly, browser, a.confirmSetup},
		{"POST", "/api/session", open, browser, a.signIn},
		{"GET", "/api/session", entering, program, a.session},
		{"DELETE", "/api/session", entering, browser, a.signOut},
		{"POST", "/api/second-factor", entering, browser, a.startFactor},
		{"PUT", "/api/second-factor", entering, browser, a.finishFactor},
		{"DELETE", "/api/second-factor", reader, browser, a.endFactor},
		{"DELETE", "/api/accounts/:id/second-factor", changer, browser, a.removeFactor},
		{"GET", "/api/openapi.yaml", reader, program, func(c *echo.Context) error { return c.Blob(200, "application/yaml", openapi) }},
		{"GET", "/api/config", reader, program, a.config},
		{"GET", "/api/links", reader, program, a.links},
		{"POST", "/api/objects", changer, program, a.putObject},
		{"POST", "/api/objects/batch", changer, program, a.batch},
		{"PUT", "/api/objects/:id", changer, program, a.putObject},
		{"DELETE", "/api/objects/:id", changer, program, a.deleteObject},
		{"POST", "/api/objects/:id/position", changer, program, a.moveObject},
		{"GET", "/api/objects/:id/uses", reader, program, a.uses},
		{"GET", "/api/revisions", reader, program, a.revisions},
		{"GET", "/api/revisions/:number", reader, program, a.revision},
		{"POST", "/api/revisions/:number/restore", changer, program, a.restore},
		{"POST", "/api/revisions/:number/confirm", changer, program, a.confirm},
		{"POST", "/api/revisions/:number/undo", changer, program, a.undo},
		{"GET", "/api/accounts", reader, browser, a.accounts},
		{"POST", "/api/accounts", changer, browser, a.saveAccount},
		{"PUT", "/api/accounts/:id", changer, browser, a.saveAccount},
		{"DELETE", "/api/accounts/:id", changer, browser, a.deleteAccount},
		{"POST", "/api/accounts/:id/vpn-file", changer, browser, a.issueFile},
		{"DELETE", "/api/accounts/:id/vpn-file", changer, browser, a.revokeFile},
		{"GET", "/api/tokens", reader, browser, a.tokens},
		{"POST", "/api/tokens", changer, browser, a.saveToken},
		{"PUT", "/api/tokens/:id", changer, browser, a.saveToken},
		{"DELETE", "/api/tokens/:id", changer, browser, a.deleteToken},
		{"GET", "/api/vpn", reader, program, a.vpn},
		{"DELETE", "/api/vpn/connections/:id", changer, program, a.endConnection},
		{"GET", "/api/wireguard", reader, program, a.wireGuard},
		{"POST", "/api/wireguard/devices", changer, browser, a.addDevice},
		{"POST", "/api/wireguard/devices/:id/file", changer, browser, a.renewDevice},
		{"DELETE", "/api/wireguard/devices/:id", changer, browser, a.deleteDevice},
		{"GET", "/api/sites", reader, program, a.sites},
		{"POST", "/api/sites/:id/file", changer, browser, a.issueSite},
		{"PUT", "/api/sites/:id/file", changer, browser, a.installSite},
		{"PUT", "/api/sites/:id/key", changer, browser, a.setSiteKey},
		{"POST", "/api/sites/:id/restart", changer, program, a.restartSite},
		{"GET", "/api/shell", reader, program, a.shell},
		{"PUT", "/api/shell/users/:name/password", changer, browser, a.setShellPassword},
		{"GET", "/api/dhcp/leases", reader, program, a.leases},
		{"GET", "/api/capture", changer, browser, a.capture}, // it may have what others said: not for auditors
		{"POST", "/api/capture", changer, browser, a.startCapture},
		{"DELETE", "/api/capture", changer, browser, a.stopCapture},
		{"GET", "/api/capture/packets", changer, browser, a.packets},
		{"GET", "/api/capture/file", changer, browser, a.captureFile},
		{"GET", "/api/updates", reader, program, a.updates},
		{"POST", "/api/updates/check", changer, browser, a.checkUpdates},
		{"POST", "/api/updates/install", changer, browser, a.installUpdates},
		{"GET", "/api/updates/output", reader, browser, a.updateOutput},
		{"DELETE", "/api/dns/cache", changer, program, a.forgetNames},
		{"GET", "/api/events", reader, program, a.events},
		{"GET", "/api/backups", reader, browser, a.backups},
		{"POST", "/api/backups", changer, browser, a.createBackup},
		{"DELETE", "/api/backups/:id", changer, browser, a.deleteBackup},
		{"POST", "/api/backups/:id/file", changer, browser, a.backupFile},
		{"POST", "/api/restore", changer, browser, a.restoreBackup},
		{"POST", "/api/import", changer, browser, a.importUTM},
		{"GET", "/api/certificate", reader, browser, a.certificate},
		{"PUT", "/api/certificate", changer, browser, a.putCertificate},
		{"DELETE", "/api/certificate", changer, browser, a.deleteCertificate},
		{"GET", "/api/notifications", reader, program, a.notifications},
		{"PUT", "/api/notifications/password", changer, browser, a.setMailPassword},
		{"POST", "/api/notifications/test", changer, program, a.testMail},
		{"GET", "/api/status", reader, program, a.status},
		{"GET", "/api/metrics", reader, program, a.metrics},
		{"GET", "/api/charts/:period", reader, program, a.chart},
		{"GET", "/api/uplinks", reader, program, a.uplinks},
		{"GET", "/api/lists", reader, program, a.lists},
		{"POST", "/api/lists/:id/fetch", changer, program, a.fetchList},
		{"GET", "/api/ips", reader, program, a.ips},
		{"GET", "/api/ips/events", reader, program, a.ipsEvents},
		{"GET", "/api/ips/rules", reader, program, a.ipsRules},
		{"POST", "/api/ips/rules/fetch", changer, program, a.fetchIPSRules},
		{"POST", "/api/ips/rules/accept", changer, program, a.acceptIPSRules},
		{"PUT", "/api/ips/code", changer, browser, a.setIPSCode},
		{"POST", "/api/ips/retry", changer, program, a.retryIPS},
		{"GET", "/api/usage", reader, program, a.usage},
		{"GET", "/api/usage/:interface/now", reader, program, a.usageNow},
		{"GET", "/api/usage/:interface/flows", reader, program, a.usageFlows},
		{"GET", "/api/usage/:interface/hosts/:address", reader, program, a.usageOne},
		{"GET", "/api/usage/:interface/history", reader, program, a.usageHistory},
		{"DELETE", "/api/usage/hosts/:address", changer, program, a.forgetUsage},
		{"GET", "/api/remote-log", reader, program, func(c *echo.Context) error { return c.JSON(200, a.s.RemoteLog()) }},
		{"POST", "/api/remote-log/test", changer, program, a.testRemoteLog},
		{"GET", "/api/log", reader, program, a.searchLog},
		{"GET", "/api/log/live", reader, program, a.followLog},
	}
}

// guard is the one place where a request is judged: its origin, then its session, then its role.
func (a *api) guard(r route) echo.HandlerFunc {
	return func(c *echo.Context) error {
		req := c.Request()
		c.Response().Header().Set("Cache-Control", "no-store")
		setup, err := a.s.SettingUp()
		if err != nil {
			return err
		}
		ofSetup := r.access == setupCode || r.access == setupOnly
		if ofSetup && setup == nil {
			return echo.ErrNotFound
		}
		if !ofSetup && setup != nil {
			return service.ErrSetup
		}
		if h := req.Header.Get("Authorization"); h != "" && r.access != open && !ofSetup {
			return a.program(c, r, h)
		}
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
		if r.access == open || r.access == setupCode {
			return r.handler(c)
		}
		if r.access == setupOnly {
			k, err := c.Cookie(setupCookie)
			if err != nil || !setup.Opened(k.Value) {
				return service.ErrNoSession
			}
			c.Set("setup", setup)
			return r.handler(c)
		}
		account, err := a.s.Session(token(c), req.Header.Get("X-Background") == "")
		if err != nil {
			return err
		}
		c.Set("account", account)
		if r.access != entering {
			if must, err := a.s.MustSetUp(account); err != nil {
				return err
			} else if must {
				return refusal{403, "set up the second factor first"}
			}
		}
		if r.access == changer && account.Role != store.Admin {
			a.s.Record(account.Username, source(c), req.Method+" "+req.URL.Path, "refused: the role "+account.Role+" changes nothing")
			return refusal{403, "your role changes nothing"}
		}
		return r.handler(c)
	}
}

// program judges a request with a token. Its cookie does not count, and no page of another site can send the header.
func (a *api) program(c *echo.Context, r route, header string) error {
	scheme, secret, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return service.ErrToken
	}
	x, account, err := a.s.UseToken(strings.TrimSpace(secret), source(c))
	if err != nil {
		return err
	}
	c.Set("account", account)
	c.Set("token", x)
	var why string
	switch {
	case r.caller != program:
		why = "no token may do this"
	case r.access == changer && account.Role != store.Admin:
		why = "your role changes nothing"
	case r.access == changer && !x.Change:
		why = "this token only reads"
	default:
		return r.handler(c)
	}
	a.record(c, c.Request().Method+" "+c.Request().URL.Path, "refused: "+why)
	return refusal{403, why}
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

// author is who made a change, for the changelog: with the name of the token that asked for it.
func author(c *echo.Context) string {
	if x, ok := c.Get("token").(*store.Token); ok {
		return who(c) + " (token " + x.Name + ")"
	}
	return who(c)
}

// record writes to the access log what somebody did, or the token that acts for them.
func (a *api) record(c *echo.Context, action, result string) {
	if x, ok := c.Get("token").(*store.Token); ok {
		result += ", with the token " + x.Name
	}
	a.s.Record(who(c), source(c), action, result)
}

// change edits the configuration, within the limits of a token.
func (a *api) change(c *echo.Context, edit func(*model.Document) error) (store.Revision, error) {
	return a.s.Change(author(c), source(c), func(d *model.Document) error {
		before := d.Clone()
		if err := edit(d); err != nil {
			return err
		}
		demanded := func(d *model.Document) bool { return d.Index()["console"].Data.(*model.Console).SecondFactor }
		if demanded(d) && !demanded(before) && !c.Get("account").(*store.Account).SecondFactor {
			return refusal{409, "set up your own second factor before you demand it from everybody"}
		}
		return a.mayToken(c, before, d)
	})
}

// mayToken keeps a token from what would let somebody in after its end: a key of the shell, or a certificate that a
// tunnel trusts. The token is asked again: the request may have waited since it was judged.
func (a *api) mayToken(c *echo.Context, before, after *model.Document) error {
	x, ok := c.Get("token").(*store.Token)
	if !ok {
		return nil
	}
	if err := a.s.TokenChanges(x.ID, source(c)); err != nil {
		return err
	}
	was := before.Index()
	if !reflect.DeepEqual(was["shell"].Data, after.Index()["shell"].Data) {
		return refusal{403, "no token may change the access to the shell"}
	}
	if was["console"].Data.(*model.Console).SecondFactor != after.Index()["console"].Data.(*model.Console).SecondFactor {
		return refusal{403, "no token may decide about the second factor"}
	}
	for _, o := range after.Objects {
		if n, ok := o.Data.(*model.IPsec); ok && n.ByCertificate() {
			old := &model.IPsec{}
			if w := was[o.ID]; w != nil {
				old, _ = w.Data.(*model.IPsec)
			}
			if old == nil || old.Auth != n.Auth || old.Certificate != n.Certificate {
				return refusal{403, "no token may choose the certificate of a tunnel"}
			}
		}
		if n, ok := o.Data.(*model.WireGuardSite); ok {
			old := &model.WireGuardSite{}
			if w := was[o.ID]; w != nil {
				old, _ = w.Data.(*model.WireGuardSite)
			}
			if old == nil || old.Key != n.Key {
				return refusal{403, "no token may choose the key of a tunnel"}
			}
		}
	}
	return nil
}

// ofToken lets a token confirm and undo only what it changed itself: the change of a person may be about access.
func (a *api) ofToken(c *echo.Context, number uint64) error {
	if c.Get("token") == nil {
		return nil
	}
	r, err := a.s.Store.Revisions(number+1, 1)
	if err == nil && (len(r) == 0 || r[0].Number != number || r[0].Author != author(c)) {
		err = refusal{403, "a token confirms and undoes only its own changes"}
	}
	return err
}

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
	Need   string       `json:"need,omitempty"` // "code": the password is right; "setup": of this machine; "lease": or a confirmation without it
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
	var mail service.MailFailure
	var remote service.LogFailure
	var list service.ListFailure
	var rules service.IPSFailure
	switch {
	case errors.As(err, &mail): // before the network of the database
		p.Status, p.Detail = 502, mail.Error()
	case errors.As(err, &remote):
		p.Status, p.Detail = 502, remote.Error()
	case errors.As(err, &list):
		p.Status, p.Detail = 502, "the list was not fetched: "+list.Error()
	case errors.As(err, &rules):
		p.Status, p.Detail = 502, "the rules were not fetched: "+rules.Error()
	case errors.As(err, &p.Issues):
		p.Status, p.Detail = 422, "the configuration is not valid"
	case errors.As(err, &rf):
		p.Status, p.Detail = rf.status, rf.text
	case errors.Is(err, service.ErrCodeNeeded), errors.Is(err, service.ErrCode):
		p.Status, p.Detail, p.Need = 401, err.Error(), "code"
	case errors.Is(err, service.ErrSetup):
		p.Status, p.Detail, p.Need = 401, err.Error(), "setup"
	case errors.Is(err, service.ErrNoLease):
		p.Status, p.Detail, p.Need = 409, err.Error(), "lease"
	case errors.Is(err, service.ErrSetupCode), errors.Is(err, service.ErrSignIn), errors.Is(err, service.ErrNoSession), errors.Is(err, service.ErrToken):
		p.Status, p.Detail = 401, err.Error()
	case errors.Is(err, service.ErrThrottled):
		p.Status, p.Detail = 429, err.Error()
	case errors.Is(err, model.ErrNotFound), errors.Is(err, service.ErrNoList), errors.Is(err, store.ErrNotFound):
		p.Status, p.Detail = 404, err.Error()
	case errors.Is(err, model.ErrStale), errors.Is(err, model.ErrFixed), errors.Is(err, store.ErrConflict),
		errors.Is(err, store.ErrPending), errors.Is(err, store.ErrLastAdmin), errors.Is(err, agent.ErrWaiting), errors.Is(err, agent.ErrNotWaiting),
		errors.Is(err, agent.ErrVPNOff), errors.Is(err, agent.ErrNoConnection), errors.Is(err, agent.ErrNoSite), errors.Is(err, agent.ErrNoShellUser), errors.Is(err, agent.ErrShellPassword), errors.Is(err, agent.ErrCapturing), errors.Is(err, agent.ErrNoCapture), errors.Is(err, agent.ErrUpdating), errors.Is(err, agent.ErrNoUpdate), errors.Is(err, agent.ErrNoList), errors.Is(err, agent.ErrListed), errors.Is(err, service.ErrOwnAccess), errors.Is(err, service.ErrNoAgent), errors.Is(err, service.ErrIPSOff), errors.Is(err, service.ErrIPSCode), errors.Is(err, agent.ErrNoHeld),
		errors.Is(err, service.ErrCertificateFile), errors.Is(err, service.ErrFactorOn), errors.Is(err, service.ErrFactorOff), errors.Is(err, service.ErrFactorStart),
		errors.Is(err, service.ErrLogServer), errors.Is(err, service.ErrMailTLS), errors.Is(err, service.ErrMailPlain), errors.Is(err, service.ErrMailPassword), errors.Is(err, service.ErrMailSettings), errors.Is(err, service.ErrMailUser):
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
		Code     string `json:"code"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	tok, account, err := a.s.SignIn(in.Username, in.Password, in.Code, source(c))
	if err != nil {
		return err
	}
	c.SetCookie(&http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	return c.JSON(200, account)
}

func (a *api) session(c *echo.Context) error {
	account := c.Get("account").(*store.Account)
	must, err := a.s.MustSetUp(account)
	if err != nil {
		return err
	}
	return c.JSON(200, struct {
		*store.Account
		Version   string `json:"version"`
		MustSetUp bool   `json:"must_set_up"`
	}{account, Version, must && c.Get("token") == nil})
}

func (a *api) startFactor(c *echo.Context) error {
	secret, uri, err := a.s.StartFactor(c.Get("account").(*store.Account))
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]string{"secret": secret, "uri": uri})
}

func readCode(c *echo.Context) (string, error) {
	var in struct {
		Code string `json:"code"`
	}
	err := read(c, &in)
	return in.Code, err
}

func (a *api) finishFactor(c *echo.Context) error {
	code, err := readCode(c)
	if err != nil {
		return err
	}
	codes, err := a.s.FinishFactor(c.Get("account").(*store.Account), code, source(c))
	if err != nil {
		return err
	}
	return c.JSON(200, map[string][]string{"recovery_codes": codes})
}

func (a *api) endFactor(c *echo.Context) error {
	code, err := readCode(c)
	if err != nil {
		return err
	}
	if err := a.s.EndFactor(c.Get("account").(*store.Account), code, source(c)); err != nil {
		return err
	}
	return c.NoContent(204)
}

// removeFactor is for somebody else: one's own needs a code.
func (a *api) removeFactor(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	if uint(id) == c.Get("account").(*store.Account).ID {
		return refusal{409, "turn off your own second factor with a code"}
	}
	account, err := a.s.Store.Account(uint(id))
	if err != nil {
		return err
	}
	if account == nil {
		return store.ErrNotFound
	}
	if err := a.s.RemoveFactor(account, who(c), source(c)); err != nil {
		return err
	}
	return c.NoContent(204)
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
	r, err := a.change(c, func(d *model.Document) error {
		if edit && d.Index()[o.ID] == nil {
			return model.ErrStale // deleted meanwhile: an edit never creates
		}
		before := render.Links(d)
		if err := d.Put(o); err != nil {
			return err
		}
		if o.Everywhere() { // one from before goes on until it is changed
			return model.Issues{{Object: o.ID, Name: o.Name, Field: "address", Message: "choose the address of the firewall where the port opens"}}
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
	r, err := a.change(c, func(d *model.Document) error {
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
	r, err := a.change(c, func(d *model.Document) error { return d.Delete(model.ID(c.Param("id")), version) })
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
	r, err := a.change(c, func(d *model.Document) error { return d.Move(model.ID(c.Param("id")), in.Position) })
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
	r, err := a.change(c, func(d *model.Document) error {
		old, err := a.s.Store.Document(n)
		if err == nil {
			*d = *old
		}
		return err
	})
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
	if err := a.ofToken(c, n); err != nil {
		return err
	}
	if err := a.s.Confirm(n, acceptedAt(c)); err != nil {
		return err
	}
	a.record(c, "confirm revision "+c.Param("number"), "accepted")
	return c.NoContent(204)
}

// acceptedAt is when the connection of the request was made.
func acceptedAt(c *echo.Context) time.Time {
	at, _ := c.Request().Context().Value(acceptedKey{}).(time.Time)
	return at
}

func (a *api) undo(c *echo.Context) error {
	n, err := number(c, "number")
	if err != nil {
		return err
	}
	if err := a.ofToken(c, n); err != nil {
		return err
	}
	if err := a.s.Undo(n); err != nil {
		return err
	}
	a.record(c, "undo revision "+c.Param("number"), "accepted")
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
	a.record(c, "save account "+account.Username, "accepted")
	return c.JSON(200, account)
}

func (a *api) tokens(c *echo.Context) error {
	list, err := a.s.Store.Tokens()
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}

func (a *api) saveToken(c *echo.Context) error {
	var in service.TokenInput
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
	x, secret, err := a.s.SaveToken(uint(id), in)
	if err != nil {
		return err
	}
	a.record(c, "save API token "+x.Name, "accepted")
	return c.JSON(200, map[string]any{"id": x.ID, "secret": secret})
}

func (a *api) deleteToken(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	x, err := a.s.Store.Token(uint(id))
	if err != nil {
		return err
	}
	if x == nil {
		return store.ErrNotFound
	}
	if err := a.s.Store.DeleteToken(uint(id)); err != nil {
		return err
	}
	a.record(c, "delete API token "+x.Name, "accepted")
	return c.NoContent(204)
}

func (a *api) deleteAccount(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	if err := a.s.DeleteAccount(uint(id), source(c)); err != nil {
		return err
	}
	a.record(c, "delete account "+c.Param("id"), "accepted")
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
	a.record(c, "VPN client file of "+name, "issued")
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
	a.record(c, "VPN client file of account "+c.Param("id"), "revoked")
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
	a.record(c, "file of the site-to-site connection "+name, "issued")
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
	a.record(c, "file of the site-to-site connection "+name, "accepted")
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
	a.record(c, "key of the site-to-site connection "+name, "changed")
	return c.NoContent(204)
}

func (a *api) restartSite(c *echo.Context) error {
	name, err := a.s.RestartSite(model.ID(c.Param("id")))
	if err != nil {
		return err
	}
	a.record(c, "site-to-site connection "+name, "restarted")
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
	a.record(c, "password of the shell user "+name, "changed")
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
	a.record(c, "end the VPN connection of "+name, "accepted")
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
