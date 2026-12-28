package throttle

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestThrottle(t *testing.T) {
	var x Throttle
	now := time.Now()
	var looked, reported atomic.Int32
	var wait sync.WaitGroup
	for range 300 {
		wait.Go(func() {
			ok, report := x.Try("ana", "192.0.2.1", now)
			if ok {
				looked.Add(1)
			}
			if report {
				reported.Add(1)
			}
		})
	}
	wait.Wait()
	if looked.Load() != byAccount || reported.Load() != 1 {
		t.Errorf("at the same time: %d looked at, %d reported", looked.Load(), reported.Load())
	}
	if ok, _ := x.Try("ana", "192.0.2.2", now); !ok {
		t.Error("ana is locked out from another address")
	}
	if ok, _ := x.Try("ana", "192.0.2.1", now.Add(window)); !ok {
		t.Error("the window does not end")
	}

	// another address of the same /64 is the same person
	n := 0
	for i := range 100 {
		if ok, _ := x.Try(fmt.Sprint("u", i), fmt.Sprintf("2001:db8::%x", i+1), now); ok {
			n++
		}
	}
	if n != byAddress {
		t.Errorf("%d attempts from one /64", n)
	}

	for range 50 { // who knows the password is never slowed down
		if ok, _ := x.Try("bia", "198.51.100.1", now); !ok {
			t.Fatal("refused after good passwords")
		}
		x.Passed("bia", "198.51.100.1")
	}
	x.Try("x", "198.51.100.9", now.Add(3*window))
	if len(x.seen) != 2 {
		t.Errorf("%d keys stay after their window", len(x.seen))
	}
}
