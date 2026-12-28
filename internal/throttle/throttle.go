// Package throttle slows down whoever guesses passwords, at the console and at the VPN.
package throttle

import (
	"net/netip"
	"sync"
	"time"
)

// Failures that are accepted in the window.
const (
	window    = 10 * time.Minute
	byAccount = 5 // of an account from one address: nobody can lock a person out from somewhere else
	byAddress = 20
)

type record struct {
	fails []time.Time
	told  time.Time // of the last refusal that was reported
}

// Throttle counts recent failures.
type Throttle struct {
	mu    sync.Mutex
	seen  map[string]*record
	swept time.Time
}

// keys of an attempt. Whoever has an IPv6 address has the whole /64 to choose others from.
func keys(account, address string) [2]string {
	if a, err := netip.ParseAddr(address); err == nil {
		if a = a.Unmap().WithZone(""); a.Is6() {
			p, _ := a.Prefix(64)
			address = p.String()
		}
	}
	return [2]string{account + " " + address, " " + address}
}

// Try counts an attempt as a failure until Passed takes it back: of many at the same time, no more than the limit are
// looked at. An attempt over the limit has to be refused; only one in each window has to be reported.
func (t *Throttle) Try(account, address string, now time.Time) (ok, report bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seen == nil {
		t.seen = map[string]*record{}
	}
	if now.Sub(t.swept) > window {
		t.swept = now
		for k, r := range t.seen {
			if now.Sub(r.fails[len(r.fails)-1]) >= window {
				delete(t.seen, k)
			}
		}
	}
	ks := keys(account, address)
	for i, k := range ks {
		r := t.seen[k]
		if r == nil {
			continue
		}
		for len(r.fails) > 0 && now.Sub(r.fails[0]) >= window {
			r.fails = r.fails[1:]
		}
		if len(r.fails) == 0 {
			delete(t.seen, k)
		} else if len(r.fails) >= [2]int{byAccount, byAddress}[i] {
			report = now.Sub(r.told) >= window
			if report {
				r.told = now
			}
			return false, report
		}
	}
	for _, k := range ks {
		if t.seen[k] == nil {
			t.seen[k] = &record{}
		}
		t.seen[k].fails = append(t.seen[k].fails, now)
	}
	return true, false
}

// Passed takes back an attempt that was no guess.
func (t *Throttle) Passed(account, address string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, k := range keys(account, address) {
		if r := t.seen[k]; r != nil {
			if r.fails = r.fails[:len(r.fails)-1]; len(r.fails) == 0 {
				delete(t.seen, k)
			}
		}
	}
}
