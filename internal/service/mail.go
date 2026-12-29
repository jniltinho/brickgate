package service

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"brickgate/internal/model"
	"brickgate/internal/store"
)

const mailTimeout = 30 * time.Second // for one message, all together

var (
	// ErrMailTLS refuses to go on without the protection that was chosen.
	ErrMailTLS = errors.New("the mail server offers no STARTTLS: nothing was sent")
	// ErrMailPlain is a port that begins without protection, where TLS from the start was chosen.
	ErrMailPlain = errors.New("the mail server does not begin with TLS on this port: choose STARTTLS, or the port 465")
	// ErrMailPassword is a user without a password, or with one that was typed for another server.
	ErrMailPassword = errors.New("the password for this mail server and user is missing: type it again")
	// ErrMailSettings refuses a test before the settings are complete.
	ErrMailSettings = errors.New("fill in the mail server, the sender and the recipients, and apply them first")
	// ErrMailUser refuses a password without the user that it is for.
	ErrMailUser = errors.New("fill in the mail server and the user, and apply them first")
)

// MailFailure is why a message could not be delivered, with the answer of the mail server.
type MailFailure struct{ error }

func passwordFor(x *model.Notifications, a store.MailAccount) string {
	if x.Username == "" || a.Server != x.Server || a.Username != x.Username {
		return ""
	}
	return a.Password
}

// SetMailPassword keeps the password for the server and the user of the settings; an empty one removes it.
func (s *Service) SetMailPassword(password string) error {
	if len(password) > 400 || strings.ContainsFunc(password, unicode.IsControl) {
		return model.Issues{{Field: "password", Message: "one line of at most 400 bytes"}}
	}
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	x := d.Index()["notifications"].Data.(*model.Notifications)
	if password != "" && (x.Server == "" || x.Username == "") {
		return ErrMailUser
	}
	return s.Store.PutMailAccount(store.MailAccount{Server: x.Server, Username: x.Username, Password: password})
}

// TestMail sends a message now and gives the answer of the server.
func (s *Service) TestMail(ctx context.Context) error {
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	x := d.Index()["notifications"].Data.(*model.Notifications)
	if x.Server == "" || x.From == "" || len(x.To) == 0 {
		return ErrMailSettings
	}
	now := s.Now()
	m := compose(d, []notice{{topic: "test", page: "/management/notifications", moment: true, at: now.UnixMilli(),
		text: "this is a test: messages of this firewall arrive"}}, 0, now)
	refused, err := s.deliver(ctx, d, *m)
	s.tried(refused, err)
	if err == nil && refused != "" {
		err = MailFailure{errors.New(refused)}
	}
	return err
}

// deliver hands a message to the mail server. refused has the recipients that it did not take while it took others.
func (s *Service) deliver(ctx context.Context, d *model.Document, m store.Mail) (refused string, err error) {
	x := d.Index()["notifications"].Data.(*model.Notifications)
	host := d.Index()["system"].Data.(*model.System).Hostname
	account, err := s.Store.MailAccount()
	if err != nil {
		return "", err
	}
	password := passwordFor(x, account)
	if x.Username != "" && password == "" {
		return "", ErrMailPassword
	}
	ctx, cancel := context.WithTimeout(ctx, mailTimeout)
	defer cancel()
	if refused, err = send(ctx, x, password, host, m, s.mailTLS); err != nil && !errors.Is(err, ErrMailTLS) && !errors.Is(err, ErrMailPlain) {
		if ctx.Err() != nil {
			err = errors.New("the mail server does not answer")
		}
		err = MailFailure{err}
	}
	return refused, err
}

func send(ctx context.Context, x *model.Notifications, password, host string, m store.Mail, base *tls.Config) (refused string, err error) {
	conf := &tls.Config{}
	if base != nil {
		conf = base.Clone()
	}
	conf.ServerName, conf.MinVersion = x.Server, tls.VersionTLS12
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(x.Server, strconv.Itoa(int(x.Port))))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })() // whatever it waits for
	if x.Security == model.MailTLS {
		conn = tls.Client(conn, conf)
	}
	c, err := smtp.NewClient(conn, x.Server)
	if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
		return "", ErrMailPlain
	}
	if err != nil {
		return "", err
	}
	if err := c.Hello(host); err != nil {
		return "", err
	}
	if x.Security == model.MailSTARTTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return "", ErrMailTLS
		}
		if err := c.StartTLS(conf); err != nil {
			return "", err
		}
	}
	if password != "" {
		if _, ok := c.TLSConnectionState(); !ok { // the validation refuses it too
			return "", ErrMailTLS
		}
		if err := c.Auth(smtp.PlainAuth("", x.Username, password, x.Server)); err != nil {
			return "", err
		}
	}
	if err := c.Mail(x.From); err != nil {
		return "", err
	}
	var bad []error
	for _, to := range x.To {
		if err := c.Rcpt(to); err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", to, err))
		}
	}
	if len(bad) == len(x.To) {
		return "", errors.Join(bad...)
	}
	w, err := c.Data()
	if err != nil {
		return "", err
	}
	if _, err := w.Write(letter(x, host, m)); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	_ = c.Quit() // it was taken already
	if bad != nil {
		return errors.Join(bad...).Error(), nil
	}
	return "", nil
}

// letter is the message with its headers. Every value of them is one line.
func letter(x *model.Notifications, host string, m store.Mail) []byte {
	var b strings.Builder
	line := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, s)
	}
	for _, h := range [][2]string{
		{"From", x.From}, {"To", strings.Join(x.To, ", ")}, {"Subject", mime.QEncoding.Encode("utf-8", line(m.Subject))},
		{"Date", time.UnixMilli(m.At).Format(time.RFC1123Z)}, {"Message-ID", "<" + rand.Text() + "@" + host + ">"},
		{"MIME-Version", "1.0"}, {"Content-Type", "text/plain; charset=utf-8"}, {"Content-Transfer-Encoding", "quoted-printable"},
		{"Auto-Submitted", "auto-generated"},
	} {
		b.WriteString(h[0] + ": " + line(h[1]) + "\r\n")
	}
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	_, _ = q.Write([]byte(m.Body)) // into memory
	_ = q.Close()
	return []byte(b.String())
}

var placeholder = regexp.MustCompile(`\\\{(\w+)\\\}`)

// translateWith finds the text in a catalog whose keys may have {places} for values, as serverText of the console does.
func translateWith(catalog map[string]string, text string) string {
	if t, ok := catalog[text]; ok {
		return t
	}
	keys := make([]string, 0, len(catalog))
	for en := range catalog {
		if strings.Contains(en, "{") {
			keys = append(keys, en)
		}
	}
	slices.SortFunc(keys, func(a, b string) int { return len(b) - len(a) }) // the one that says most
	for _, en := range keys {
		quoted := regexp.QuoteMeta(en)
		m := regexp.MustCompile("^" + placeholder.ReplaceAllString(quoted, "(.+)") + "$").FindStringSubmatch(text)
		if m == nil {
			continue
		}
		var pairs []string
		for i, name := range placeholder.FindAllStringSubmatch(quoted, -1) {
			pairs = append(pairs, "{"+name[1]+"}", m[i+1])
		}
		return strings.NewReplacer(pairs...).Replace(catalog[en])
	}
	return text
}
