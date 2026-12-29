package agent

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/florianl/go-nflog/v2"

	"brickgate/internal/fwlog"
	"brickgate/internal/render"
)

// Traffic is what the packet filter decided since the agent started.
type Traffic struct {
	Allowed    uint64   `json:"allowed"`
	Blocked    uint64   `json:"blocked"`
	LogProblem string   `json:"log_problem,omitempty"` // the firewall log cannot be written
	Adrift     bool     `json:"adrift,omitempty"`      // no time server keeps the clock right
	Idle       []string `json:"idle,omitempty"`        // services that should run and do not
}

// counts adds up the counters of the ruleset, which begin at zero with each one that is loaded.
type counts struct {
	mu         sync.Mutex
	now, total map[string]uint64
}

// Counters implements System.
func (l Linux) Counters() (map[string]uint64, error) {
	text, err := l.run("", "nft", "-j", "list", "counters", "table", "inet", render.Table)
	if err != nil {
		return nil, err
	}
	var in struct {
		Nftables []struct {
			Counter struct {
				Name    string `json:"name"`
				Packets uint64 `json:"packets"`
			} `json:"counter"`
		} `json:"nftables"`
	}
	if err := json.Unmarshal([]byte(text), &in); err != nil {
		return nil, err
	}
	out := map[string]uint64{}
	for _, x := range in.Nftables {
		out[x.Counter.Name] = x.Counter.Packets
	}
	return out, nil
}

// swap loads a ruleset and keeps what the one before had counted.
func (a *Agent) swap(ruleset string) error {
	a.counts.mu.Lock()
	defer a.counts.mu.Unlock()
	a.collect()
	err := a.sys.Load(ruleset + a.lists.fill(ruleset))
	if err == nil {
		a.counts.now = nil
	}
	return err
}

func (a *Agent) collect() {
	now, err := a.sys.Counters()
	if err != nil {
		return // there is no ruleset yet
	}
	if a.counts.total == nil {
		a.counts.total = map[string]uint64{}
		a.counts.now = now // what was counted before the start is not ours
	}
	for name, n := range now {
		if last := a.counts.now[name]; n >= last {
			a.counts.total[name] += n - last
		} else {
			a.counts.total[name] += n
		}
	}
	a.counts.now = now
}

func (a *Agent) counted(name string) uint64 {
	a.counts.mu.Lock()
	defer a.counts.mu.Unlock()
	a.collect()
	return a.counts.total[name]
}

// Traffic tells what was decided.
func (a *Agent) Traffic() Traffic {
	t := Traffic{Allowed: a.counted(render.CountAllowed), Blocked: a.counted(render.CountBlocked), Adrift: a.adrift.Load()}
	if idle := a.idle.Load(); idle != nil {
		t.Idle = *idle
	}
	if a.Log != nil {
		if err := a.Log.Problem(); err != nil {
			t.LogProblem = err.Error()
		}
	}
	return t
}

// FollowLog writes the packets that the ruleset logs until the context ends. The namespace is that of the process, or
// the one of a file descriptor in the tests.
func (a *Agent) FollowLog(ctx context.Context, namespace int) error {
	nf, err := nflog.Open(&nflog.Config{Group: render.LogGroup, Copymode: nflog.CopyPacket, Bufsize: 128, QThresh: 32, Timeout: 20, NetNS: namespace})
	if err != nil {
		return err
	}
	defer nf.Close()
	names := map[uint32]string{} // asked again every few seconds: cards come and go
	name := func(index *uint32) string {
		if index == nil {
			return ""
		}
		s, ok := names[*index]
		if !ok {
			if i, err := net.InterfaceByIndex(int(*index)); err == nil {
				s = i.Name
			}
			names[*index] = s
		}
		return s
	}
	fresh := time.Now()
	err = nf.RegisterWithErrorFunc(ctx, func(p nflog.Attribute) int {
		if time.Since(fresh) > 5*time.Second {
			clear(names)
			fresh = time.Now()
		}
		var prefix string
		var packet []byte
		if p.Prefix != nil {
			prefix = *p.Prefix
		}
		if p.Payload != nil {
			packet = *p.Payload
		}
		e := fwlog.Parse(prefix, packet)
		e.At, e.In, e.Out = time.Now().UnixMilli(), name(p.InDev), name(p.OutDev)
		a.Log.Add(e)
		return 0
	}, func(err error) int {
		if ctx.Err() != nil {
			return 1
		}
		slog.Warn("firewall log: packets were lost", "err", err) // more than the socket holds; the next ones arrive
		return 0
	})
	if err != nil {
		return err
	}
	// what was over the rate
	last := a.counted(render.CountLogged) - a.counted(render.CountWritten)
	for tick := time.NewTicker(10 * time.Second); ; {
		select {
		case <-ctx.Done():
			tick.Stop()
			return nil
		case <-tick.C:
		}
		// written first: a packet between the two reads would otherwise be a negative number
		written := a.counted(render.CountWritten)
		if now := a.counted(render.CountLogged) - written; now > last+32 { // some are only between the two reads
			a.Log.Add(fwlog.Entry{At: time.Now().UnixMilli(), Suppressed: now - last})
			last = now
		}
	}
}
