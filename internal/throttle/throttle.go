// Package throttle slows down whoever guesses passwords, at the console and at the VPN.
package throttle

import (
	"sync"
	"time"
)

// Failures that are accepted in the window.
const (
	window    = 10 * time.Minute
	byAccount = 5 // of an account from one address: nobody can lock a person out from somewhere else
	byAddress = 20
)

// Throttle counts recent failures.
type Throttle struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func keys(account, address string) [2]string {
	return [2]string{account + " " + address, " " + address}
}

// Blocked tells whether an attempt has to be refused without looking at it.
func (t *Throttle) Blocked(account, address string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	blocked := false
	for i, k := range keys(account, address) {
		recent := t.fails[k][:0]
		for _, at := range t.fails[k] {
			if now.Sub(at) < window {
				recent = append(recent, at)
			}
		}
		if len(recent) == 0 {
			delete(t.fails, k)
			continue
		}
		t.fails[k] = recent
		blocked = blocked || len(recent) >= [2]int{byAccount, byAddress}[i]
	}
	return blocked
}

// Failed counts a failure.
func (t *Throttle) Failed(account, address string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fails == nil {
		t.fails = map[string][]time.Time{}
	}
	for _, k := range keys(account, address) {
		t.fails[k] = append(t.fails[k], now)
	}
}
