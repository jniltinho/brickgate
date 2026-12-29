package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/web"
)

// follow runs the decision every five seconds, as Notify does, and gives what was told with its minute. Each step goes
// through the database form.
func follow(t *testing.T, minutes float64, there func(minute float64) []Warning, more ...moment) (out []string, all []notice) {
	t.Helper()
	start := time.Date(2026, 3, 1, 22, 0, 0, 0, time.UTC)
	chosen := map[string]bool{"services": true, "disk": true, "sign_ins": true}
	state := []byte("{}")
	for now := start; now.Sub(start).Minutes() < minutes; now = now.Add(5 * time.Second) {
		st := alertState{}
		if err := json.Unmarshal(state, &st); err != nil {
			t.Fatal(err)
		}
		var moments []moment
		for _, m := range more {
			if !m.at.Before(now) && m.at.Before(now.Add(5*time.Second)) {
				moments = append(moments, m)
			}
		}
		list := there(now.Sub(start).Minutes())
		partial := len(list) > 0 && list[0].Message == "partial"
		st.see(now, list, partial, moments, chosen)
		for _, n := range st.due(now) {
			out = append(out, map[bool]string{false: "began ", true: "over "}[n.over]+n.text)
			all = append(all, n)
		}
		state, _ = json.Marshal(st)
	}
	return
}

func TestAlerts(t *testing.T) {
	disk, tunnel := Warning{Message: "full", Event: "disk /"}, Warning{Message: "down", Event: "services t1"}
	for _, c := range []struct {
		name    string
		minutes float64
		there   func(m float64) []Warning
		want    string
		times   int // of the last one
	}{
		{"a day", 25 * 60, func(m float64) []Warning {
			if m >= 5 && m < 24*60 {
				return []Warning{disk}
			}
			return nil
		}, "began full, over full", 1},
		{"a moment is not told", 90, func(m float64) []Warning {
			if m >= 5 && m < 5.5 {
				return []Warning{disk}
			}
			return nil
		}, "", 0},
		// 90 seconds down and 90 up, twenty times: four messages, and the rest in one after the hour
		{"comes and goes", 60, func(m float64) []Warning {
			if int(m/1.5)%2 == 0 {
				return []Warning{tunnel}
			}
			return nil
		}, "began down, over down, began down, over down", 1},
		{"comes, goes and is counted", 90, func(m float64) []Warning {
			if m < 60 && int(m/1.5)%2 == 0 {
				return []Warning{tunnel}
			}
			return nil
		}, "began down, over down, began down, over down, over down", 18},
		// ten seconds of each: it never stays away, so it lasts
		{"flutters", 40, func(m float64) []Warning {
			if m < 30 && int(m*6)%2 == 0 {
				return []Warning{tunnel}
			}
			return nil
		}, "began down, over down", 1},
		{"fails shortly, often", 60, func(m float64) []Warning {
			if int(m*2)%6 == 0 {
				return []Warning{tunnel}
			}
			return nil
		}, "over down, over down, over down, over down", 3},
		// the agent does not answer: what it would tell may still be true
		{"unknown", 60, func(m float64) []Warning {
			if m < 10 || m > 30 {
				return []Warning{tunnel}
			}
			return []Warning{{Message: "partial"}}
		}, "began down", 1},
		{"not chosen", 60, func(float64) []Warning {
			return []Warning{{Message: "x", Event: "links eth0"}, {Message: "only on the dashboard"}}
		}, "", 0},
	} {
		got, all := follow(t, c.minutes, c.there)
		if s := strings.Join(got, ", "); s != c.want {
			t.Errorf("%s: %s", c.name, s)
		} else if len(all) > 0 && all[len(all)-1].times != c.times {
			t.Errorf("%s: %d times", c.name, all[len(all)-1].times)
		}
	}

	// ten refusals in half an hour are four messages, and one more after the hour
	var refused []moment
	for i := range 10 {
		refused = append(refused, moment{topic: "sign_ins", text: "refused", at: time.Date(2026, 3, 1, 22, 3*i, 0, 0, time.UTC)})
	}
	if got, all := follow(t, 120, func(float64) []Warning { return nil }, refused...); len(got) != 5 || all[4].times != 6 {
		t.Errorf("%v %+v", got, all)
	}
}

func TestCompose(t *testing.T) {
	d := model.NewDocument()
	d.Index()["system"].Data.(*model.System).Hostname = "fw.example"
	d.Index()["system"].Data.(*model.System).TimeZone = "America/Sao_Paulo"
	at := time.Date(2026, 3, 1, 22, 0, 0, 0, time.UTC)
	one := notice{topic: "services", page: "/site-to-site/ipsec", text: "the tunnel X is down", at: at.UnixMilli(), times: 3}
	m := compose(d, []notice{one}, 2, at.Add(time.Hour))
	for _, want := range []string{"Began, 2026-03-01 19:00:00 -03\nthe tunnel X is down\n", "It happened 3 times", "https://fw.example:4444/site-to-site/ipsec", "could not be delivered: 2"} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("%q is missing in\n%s", want, m.Body)
		}
	}
	if m.Subject != "[fw.example] Problem: Services and tunnels" {
		t.Error(m.Subject)
	}
	one.over = true
	if m := compose(d, []notice{one, one}, 0, at); m.Subject != "[fw.example] 2 notices" || strings.Count(m.Body, "Over, ") != 2 {
		t.Errorf("%+v", m)
	}
}

// Every language that a form of the console offers has its catalog, once the console is built.
func TestCatalogs(t *testing.T) {
	for language := range catalogs {
		b, err := web.Messages(language)
		if err != nil {
			t.Skip("the console is not built")
		}
		if !strings.Contains(string(b), `"Began":"`) || translated(language, "Began") == "Began" {
			t.Error(language)
		}
	}
}

func TestTranslated(t *testing.T) {
	c := map[string]string{"Over": "Fim", "the tunnel {name} is down": "o túnel {name} caiu", "{a} is down": "?", "less than 10% of {a} (disk)": "menos de 10% de {a}"}
	for text, want := range map[string]string{"Over": "Fim", "the tunnel a {b} is down": "o túnel a {b} caiu", "less than 10% of /x (disk)": "menos de 10% de /x", "new": "new"} {
		if got := translateWith(c, text); got != want {
			t.Errorf("%s: %s", text, got)
		}
	}
}
