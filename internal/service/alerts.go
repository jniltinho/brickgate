package service

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"brickgate/internal/clock"
	"brickgate/internal/model"
	"brickgate/internal/store"
	"brickgate/web"
)

const (
	alertHold    = time.Minute    // a warning has to stay, or to stay away, for this long
	alertLimit   = 4              // messages in an hour about the same thing
	alertBlips   = 3              // short failures that are told although none stayed
	mailsKept    = 200            // that wait
	mailLifetime = 24 * time.Hour // of one that nobody takes
	mailPause    = 15 * time.Minute

	undoneText  = "a change of the configuration was not confirmed in time and was undone"
	guessText   = "many sign-ins were refused: somebody may be guessing passwords"
	restartText = "the machine started again"
)

// alerts tells by mail what the monitor warns about. The state that lasts is in the database.
type alerts struct {
	mu      sync.Mutex
	moments []moment // that nobody has told yet
	problem string   // of the last try to deliver
	at      time.Time
	sent    time.Time

	// only the loop uses what follows
	next  time.Time
	pause time.Duration
	used  model.Notifications
}

type moment struct {
	topic, page, text string
	at                time.Time
}

// happened notes what is no state but a moment. It may be called with any lock held.
func (s *Service) happened(topic, page, text string) {
	s.alerts.mu.Lock()
	defer s.alerts.mu.Unlock()
	if len(s.alerts.moments) < 100 {
		s.alerts.moments = append(s.alerts.moments, moment{topic, page, text, s.Now()})
	}
}

// guessing looks at a refusal of the access log. The throttle tells once in each window that it refuses.
func (s *Service) guessing(result string) {
	if strings.HasPrefix(result, "refused: too many failures") {
		s.happened("sign_ins", "/management/access-log", guessText)
	}
}

// alert is one thing that is, or was, wrong.
type alert struct {
	Text, Page string
	Since      int64   // when it began
	Gone       int64   // since when it is away; 0 while it is there
	Times      int     // that it began since the last message
	Real       bool    // it stayed once since the last message
	Told       bool    // the last message says that it lasts
	Moment     bool    // it has no end
	Sent       []int64 // messages of the last hour
}

// alertState is what was seen and told. The key of an alert begins with its topic.
type alertState struct {
	Boot  string
	Lost  int // messages that could not be delivered, and nobody knows yet
	Known map[string]*alert
}

// notice is one paragraph of a message.
type notice struct {
	topic, page, text string
	over              bool
	moment            bool
	at                int64
	times             int
}

// see compares the warnings of now with what is known. With partial, one that is missing may still be there.
func (a *alertState) see(now time.Time, warnings []Warning, partial bool, moments []moment, chosen map[string]bool) {
	ms, hold := now.UnixMilli(), alertHold.Milliseconds()
	topic := func(key string) string { t, _, _ := strings.Cut(key, " "); return t }
	if a.Known == nil {
		a.Known = map[string]*alert{}
	}
	maps.DeleteFunc(a.Known, func(key string, _ *alert) bool { return !chosen[topic(key)] })
	here := map[string]bool{}
	for _, w := range warnings {
		if w.Event == "" || !chosen[topic(w.Event)] {
			continue
		}
		here[w.Event] = true
		x := a.Known[w.Event]
		switch {
		case x == nil:
			x = &alert{Since: ms, Times: 1}
			a.Known[w.Event] = x
		case x.Gone != 0:
			if ms-x.Gone >= hold {
				x.Since = ms
				x.Times++
			} else if !x.Told { // else it never was away for who reads
				x.Times++
			}
			x.Gone = 0
		}
		x.Text, x.Page = w.Message, w.Page
	}
	for _, m := range moments {
		if chosen[m.topic] {
			key := m.topic + " moment"
			x := a.Known[key]
			if x == nil {
				x = &alert{Moment: true}
				a.Known[key] = x
			}
			x.Text, x.Page, x.Since = m.text, m.page, m.at.UnixMilli()
			x.Times++
		}
	}
	for key, x := range a.Known {
		if !x.Moment && !here[key] && x.Gone == 0 && !partial {
			x.Gone = ms
		}
		x.Real = x.Real || !x.Moment && x.Gone == 0 && ms-x.Since >= hold
		x.Sent = slices.DeleteFunc(x.Sent, func(at int64) bool { return ms-at >= time.Hour.Milliseconds() })
		quiet := x.Moment && x.Times == 0 || x.Gone != 0 && !x.Told && !x.Real && (x.Times == 0 || ms-x.Gone >= time.Hour.Milliseconds())
		if quiet && len(x.Sent) == 0 {
			delete(a.Known, key)
		}
	}
}

// due gives what has to be told now, and notes that it was.
func (a *alertState) due(now time.Time) (out []notice) {
	ms, hold := now.UnixMilli(), alertHold.Milliseconds()
	for _, key := range slices.Sorted(maps.Keys(a.Known)) {
		x := a.Known[key]
		if len(x.Sent) >= alertLimit {
			continue
		}
		topic, _, _ := strings.Cut(key, " ")
		n := notice{topic: topic, page: x.Page, text: x.Text, moment: x.Moment, at: x.Since, times: x.Times}
		stays, away := !x.Moment && x.Gone == 0 && ms-x.Since >= hold, x.Gone != 0 && ms-x.Gone >= hold
		switch {
		case x.Moment && x.Times > 0:
		case stays && (!x.Told || x.Times > 0):
			x.Told = true
		case away && (x.Told || x.Real || x.Times >= alertBlips):
			n.over, n.at = true, x.Gone
			if x.Told {
				n.times++ // with the one that the message before told
			}
			x.Told = false
		default:
			continue
		}
		x.Times, x.Real = 0, false
		x.Sent = append(x.Sent, ms)
		out = append(out, n)
	}
	return out
}

// Notify tells by mail, until the context ends.
func (s *Service) Notify(ctx context.Context) {
	said := ""
	for tick := time.NewTicker(every); ; {
		text := ""
		if err := s.notify(ctx, s.Now()); err != nil {
			text = err.Error()
		}
		if text != "" && text != said {
			slog.Error("messages by mail", "err", text)
		}
		said = text
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
	}
}

func (s *Service) notify(ctx context.Context, now time.Time) error {
	l := s.Load()
	if l.At == 0 {
		return nil // nothing was measured yet
	}
	d, r, err := s.Store.Current()
	if err != nil || r.Number == 0 {
		return err
	}
	x := *d.Index()["notifications"].Data.(*model.Notifications)
	before, err := s.Store.Alerts()
	if err != nil {
		return err
	}
	st := alertState{}
	if before != "" {
		if err := json.Unmarshal([]byte(before), &st); err != nil {
			slog.Error("what was told by mail is not readable: it begins again", "err", err)
			st = alertState{}
		}
	}

	s.alerts.mu.Lock()
	moments := s.alerts.moments
	s.alerts.mu.Unlock()
	taken := len(moments)
	if boot := strings.TrimSpace(read("/proc/sys/kernel/random/boot_id")); boot != st.Boot {
		if st.Boot != "" {
			at := now.Add(-time.Duration(l.Uptime * float64(time.Second)))
			moments = append(slices.Clone(moments), moment{"restart", "", restartText, at})
		}
		st.Boot = boot
	}
	chosen := map[string]bool{"services": x.Services, "links": x.Links, "disk": x.Disk, "certificates": x.Certificates,
		"restart": x.Restart, "undone": x.Undone, "sign_ins": x.SignIns}
	if !x.Enabled {
		chosen, st.Lost = nil, 0
	}
	st.see(now, l.Warnings, l.partial, moments, chosen)
	var m *store.Mail
	if list := st.due(now); len(list) > 0 {
		m = compose(d, list, st.Lost, now)
		st.Lost = 0
	}

	waiting, err := s.Store.Mails()
	if err != nil {
		return err
	}
	drop := func() error {
		err := s.Store.DeleteMail(waiting[0].ID)
		if err == nil {
			waiting = waiting[1:]
		}
		return err
	}
	for len(waiting) > 0 && (!x.Enabled || len(waiting) >= mailsKept || now.Sub(time.UnixMilli(waiting[0].At)) > mailLifetime) {
		if err := drop(); err != nil {
			return err
		}
		if x.Enabled {
			st.Lost++
		}
	}
	after, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if m != nil || string(after) != before {
		if err := s.Store.SaveAlerts(string(after), m); err != nil {
			return err
		}
	}
	s.alerts.mu.Lock()
	s.alerts.moments = s.alerts.moments[taken:]
	s.alerts.mu.Unlock()
	if m != nil {
		waiting = append(waiting, *m)
	}

	if !reflect.DeepEqual(x, s.alerts.used) { // other settings may work at once
		s.alerts.used, s.alerts.pause, s.alerts.next = x, 0, time.Time{}
	}
	for len(waiting) > 0 && !now.Before(s.alerts.next) {
		refused, err := s.deliver(ctx, d, waiting[0])
		s.tried(refused, err)
		if err != nil {
			s.alerts.pause = min(max(2*s.alerts.pause, time.Minute), mailPause)
			s.alerts.next = s.Now().Add(s.alerts.pause)
			return nil // the page tells the problem
		}
		s.alerts.pause = 0
		if err := drop(); err != nil {
			return err
		}
	}
	return nil
}

// tried notes how the last try ended: refused are recipients that the server did not take while it took others.
func (s *Service) tried(refused string, err error) {
	s.alerts.mu.Lock()
	defer s.alerts.mu.Unlock()
	s.alerts.at, s.alerts.problem = s.Now(), refused
	if err != nil {
		s.alerts.problem = err.Error()
		return
	}
	s.alerts.sent = s.alerts.at
}

// NotificationState is what the page shows besides the settings.
type NotificationState struct {
	Password bool   `json:"password"` // there is one for this server and this user
	Waiting  int    `json:"waiting"`
	Problem  string `json:"problem,omitempty"`
	At       int64  `json:"at,omitempty"`   // of the last try since the console started
	Sent     int64  `json:"sent,omitempty"` // of the last message that was delivered since then
}

// Notifications tells whether messages get through.
func (s *Service) Notifications() (NotificationState, error) {
	d, _, err := s.Store.Current()
	if err != nil {
		return NotificationState{}, err
	}
	account, err := s.Store.MailAccount()
	if err != nil {
		return NotificationState{}, err
	}
	list, err := s.Store.Mails()
	x := d.Index()["notifications"].Data.(*model.Notifications)
	s.alerts.mu.Lock()
	defer s.alerts.mu.Unlock()
	st := NotificationState{Password: passwordFor(x, account) != "", Waiting: len(list), Problem: s.alerts.problem}
	if !s.alerts.at.IsZero() {
		st.At = s.alerts.at.UnixMilli()
	}
	if !s.alerts.sent.IsZero() {
		st.Sent = s.alerts.sent.UnixMilli()
	}
	return st, err
}

var topics = map[string]string{
	"services":     "Services and tunnels",
	"links":        "Interfaces and cables",
	"disk":         "Space on the disk",
	"certificates": "Certificates that end",
	"restart":      "Restart of the machine",
	"undone":       "Changes that were undone",
	"sign_ins":     "Refused sign-ins",
	"test":         "Test message",
}

// compose writes a message. Its subject has only the name of the firewall and our own words.
func compose(d *model.Document, list []notice, lost int, now time.Time) *store.Mail {
	i := d.Index()
	system, language := i["system"].Data.(*model.System), i["notifications"].Data.(*model.Notifications).Language
	say := func(text string, values ...any) string { return translated(language, fmt.Sprintf(text, values...)) }
	zone, err := clock.Zone(system.TimeZone)
	if err != nil {
		zone = time.UTC
	}
	layout := map[string]string{"pt-BR": "02/01/2006 15:04:05 MST", "es": "02/01/2006 15:04:05 MST"}[language]
	when := func(ms int64) string {
		return time.UnixMilli(ms).In(zone).Format(cmp.Or(layout, "2006-01-02 15:04:05 MST"))
	}
	name := system.Hostname

	subject := say("%d notices", len(list))
	if n := list[0]; len(list) == 1 {
		subject = translated(language, topics[n.topic])
		if !n.moment {
			begins := say("Problem")
			if n.over {
				begins = say("Over")
			}
			subject = begins + ": " + subject
		}
	}
	var b strings.Builder
	for _, n := range list {
		label := say("Began")
		if n.over {
			label = say("Over")
		}
		if n.moment {
			label = say("Notice")
		}
		fmt.Fprintf(&b, "%s, %s\n%s\n", label, when(n.at), translated(language, n.text))
		if n.times > 1 {
			b.WriteString(say("It happened %d times since the last message about it.", n.times) + "\n")
		}
		if n.page != "" {
			host := net.JoinHostPort(name, strconv.Itoa(int(i["console"].Data.(*model.Console).Port)))
			fmt.Fprintf(&b, "https://%s%s\n", host, n.page)
		}
		b.WriteString("\n")
	}
	if lost > 0 {
		b.WriteString(say("Messages before this one that could not be delivered: %d", lost) + "\n\n")
	}
	b.WriteString("-- \nBrickGate, " + name + "\n")
	return &store.Mail{At: now.UnixMilli(), Subject: "[" + name + "] " + subject, Body: b.String()}
}

// catalogs of the languages that the model takes, each read when it is first needed.
var catalogs = map[string]func() map[string]string{"pt-BR": catalog("pt-BR"), "es": catalog("es")}

func catalog(language string) func() map[string]string {
	return sync.OnceValue(func() map[string]string {
		out := map[string]string{}
		b, err := web.Messages(language)
		if err == nil {
			err = json.Unmarshal(b, &out)
		}
		if err != nil {
			slog.Warn("messages by mail stay in English", "language", language, "err", err)
		}
		return out
	})
}

// translated does what serverText of the console does, with the same catalog.
func translated(language, text string) string {
	read := catalogs[language]
	if read == nil {
		return text
	}
	return translateWith(read(), text)
}
