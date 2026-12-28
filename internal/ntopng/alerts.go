package ntopng

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Alert is something about a host that ntopng found worth telling.
type Alert struct {
	At          int64 // seconds
	Name        string
	Text        string
	Severity    string
	Application string
	Client      netip.Addr // of the flow; none when it is about the host alone
	Server      netip.Addr
	Count       int
}

// text is a value that ntopng writes alone, or with its label.
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	var in struct {
		Label string `json:"label"`
	}
	if json.Unmarshal(b, &in) == nil {
		*t = text(clean(in.Label))
		return nil
	}
	var s string
	err := json.Unmarshal(b, &s)
	*t = text(clean(s))
	return err
}

// Alerts gives those of a host since a time, at most this many of its flows and as many of itself.
func (c *Client) Alerts(ctx context.Context, id int, a netip.Addr, from, to time.Time, most int) (out []Alert, _ error) {
	for _, about := range []string{"host", "flow"} {
		q := at(id)
		q.Set("ip", a.String())
		q.Set("epoch_begin", strconv.FormatInt(from.Unix(), 10))
		q.Set("epoch_end", strconv.FormatInt(to.Unix(), 10))
		q.Set("length", strconv.Itoa(most))
		q.Set("format", "json")
		type end struct {
			IP string `json:"ip"`
		}
		var in struct {
			Records []struct {
				At struct {
					Value *int64 `json:"value"`
				} `json:"tstamp"`
				Message struct {
					Name string `json:"name"`
					Text string `json:"description"`
				} `json:"msg"`
				Severity    text `json:"severity"`
				Application struct {
					Name string `json:"l7_label"`
				} `json:"l7_proto"`
				Client end `json:"cli_ip"`
				Server end `json:"srv_ip"`
				Count  int `json:"count"`
			} `json:"records"`
		}
		if err := c.ask(ctx, about+"/alert/list", q, &in); errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		for _, x := range in.Records {
			if x.At.Value == nil || x.Message.Name == "" {
				return nil, ErrNotUnderstood
			}
			n := Alert{At: *x.At.Value, Name: clean(x.Message.Name), Text: clean(x.Message.Text), Severity: strings.ToLower(string(x.Severity)),
				Application: clean(x.Application.Name), Count: max(1, x.Count)}
			n.Client, _ = netip.ParseAddr(x.Client.IP)
			n.Server, _ = netip.ParseAddr(x.Server.IP)
			out = append(out, n)
		}
	}
	return out, nil
}
