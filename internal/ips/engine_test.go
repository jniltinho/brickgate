package ips

import (
	"encoding/json"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func take(t *testing.T, socket string) (b Batch) {
	t.Helper()
	var c net.Conn
	var err error
	for range 100 {
		if c, err = net.Dial("unix", socket); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := json.NewDecoder(c).Decode(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

// What is written goes on although nobody reads it, the oldest is thrown away, and nothing but whole lines is kept.
func TestReader(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "s")
	done := make(chan error)
	go func() {
		done <- run(exec.Command("sh", "-c", `echo hello; yes '{"n":1}' | head -n 25000; head -c 20000 /dev/zero | tr '\0' '{'; echo; echo '{"last":1}'; read x; printf '{"broken'`), socket, func() error { return nil })
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "ended") { // its input is empty: it reads to the end and stops
			t.Error(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the writer waits for a reader")
	}
	e := &events{}
	e.fill(strings.NewReader("x\n" + strings.Repeat("{}\n", MaxEvents+1) + strings.Repeat("{", 20000) + "\n{\"last\":1}\n{\"bro"))
	if b := e.take(); b.Lost != MaxEvents/10 || len(b.Events) != MaxEvents+2-b.Lost || b.Events[len(b.Events)-1] != `{"last":1}` {
		t.Errorf("%d events, %d lost", len(b.Events), b.Lost)
	}
}

func TestSocket(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "s")
	c := exec.Command("sh", "-c", `echo '{"a":1}'; exec sleep 20`)
	done := make(chan error, 1)
	go func() { done <- run(c, socket, func() error { return nil }) }()
	var got []string
	for start := time.Now(); len(got) == 0 && time.Since(start) < 5*time.Second; time.Sleep(20 * time.Millisecond) {
		got = take(t, socket).Events
	}
	if len(got) != 1 || len(take(t, socket).Events) != 0 {
		t.Error(got)
	}
	_ = c.Process.Kill()
	if err := <-done; err == nil {
		t.Error("the end of the engine is not told")
	}
}
