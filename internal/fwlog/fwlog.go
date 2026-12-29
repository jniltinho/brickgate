// Package fwlog keeps the firewall log: the agent writes files of JSON lines, the web process reads them.
package fwlog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Entry is one packet, or how many were not written.
type Entry struct {
	At         int64  `json:"at"` // milliseconds
	Action     string `json:"action,omitempty"`
	Rule       string `json:"rule,omitempty"` // ID of an object, or default, spoofed, invalid
	In         string `json:"in,omitempty"`
	Out        string `json:"out,omitempty"`
	Protocol   string `json:"protocol,omitempty"`
	Source     string `json:"source,omitempty"`
	SourcePort uint16 `json:"source_port,omitempty"`
	Target     string `json:"target,omitempty"`
	TargetPort uint16 `json:"target_port,omitempty"`
	Length     int    `json:"length,omitempty"`
	Suppressed uint64 `json:"suppressed,omitempty"`
}

var protocols = map[byte]string{1: "ICMP", 6: "TCP", 17: "UDP", 41: "IPv6", 47: "GRE", 50: "ESP", 51: "AH", 58: "ICMPv6", 89: "OSPF", 132: "SCTP"}

// Parse reads the prefix that the ruleset gives ("drop rule ID") and the start of a packet. What it cannot read stays
// empty: the packet comes from anybody.
func Parse(prefix string, packet []byte) Entry {
	w := strings.Fields(strings.TrimRight(prefix, "\x00"))
	var e Entry
	if len(w) > 1 {
		e.Action, e.Rule = w[0], w[len(w)-1]
	}
	if len(packet) == 0 {
		return e
	}
	var next byte
	var body []byte
	switch packet[0] >> 4 {
	case 4:
		head := int(packet[0]&15) * 4
		if len(packet) < 20 || head < 20 {
			return e
		}
		e.Source, e.Target = netip.AddrFrom4([4]byte(packet[12:16])).String(), netip.AddrFrom4([4]byte(packet[16:20])).String()
		e.Length, next = int(packet[2])<<8|int(packet[3]), packet[9]
		if first := packet[6]&0x1f == 0 && packet[7] == 0; first && len(packet) >= head {
			body = packet[head:]
		}
	case 6:
		if len(packet) < 40 {
			return e
		}
		e.Source, e.Target = netip.AddrFrom16([16]byte(packet[8:24])).String(), netip.AddrFrom16([16]byte(packet[24:40])).String()
		e.Length, next, body = 40+(int(packet[4])<<8|int(packet[5])), packet[6], packet[40:]
		for (next == 0 || next == 43 || next == 60 || next == 44) && len(body) >= 8 { // extension headers
			size := 8
			if next != 44 {
				size += int(body[1]) * 8
			} else if body[2] != 0 || body[3]&0xf8 != 0 {
				next, body = body[0], nil // not the first fragment: no ports
				break
			}
			if len(body) < size {
				next, body = body[0], nil
				break
			}
			next, body = body[0], body[size:]
		}
	default:
		return e
	}
	if e.Protocol = protocols[next]; e.Protocol == "" {
		e.Protocol = strconv.Itoa(int(next))
	}
	if (next == 6 || next == 17 || next == 132) && len(body) >= 4 {
		e.SourcePort, e.TargetPort = uint16(body[0])<<8|uint16(body[1]), uint16(body[2])<<8|uint16(body[3])
	}
	return e
}

// Writer appends to the newest file. A file ends with its day (UTC) or with a tenth of the space, so that the oldest
// part can be removed.
type Writer struct {
	Dir   string
	Group int // that may read it
	Days  int
	Size  int64

	mu      sync.Mutex
	file    *os.File
	day     string
	written int64
	problem error
}

const (
	pattern = "firewall-*.log"
	stamp   = "20060102T150405.000000"
)

func files(dir string) []string {
	list, _ := filepath.Glob(filepath.Join(dir, pattern)) // sorted, and the names are times
	return list
}

// Add writes an entry. A full disk loses entries, never the filter: the problem is told by Problem.
func (w *Writer) Add(e Entry) {
	w.mu.Lock()
	defer w.mu.Unlock()
	b, err := json.Marshal(e)
	if err == nil {
		b = append(b, '\n')
		now := time.UnixMilli(e.At).UTC()
		if w.file == nil || w.day != now.Format(time.DateOnly) || w.written+int64(len(b)) > max(w.Size/10, 4096) {
			err = w.next(now)
		}
		if err == nil {
			var n int
			n, err = w.file.Write(b)
			w.written += int64(n)
			if err != nil {
				_ = w.file.Truncate(w.written - int64(n)) // no half line
				w.written -= int64(n)
			}
		}
	}
	w.problem = err
}

// Problem is why the last entry was not written.
func (w *Writer) Problem() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.problem
}

func (w *Writer) next(now time.Time) error {
	if w.file != nil {
		w.file.Close()
		w.file = nil
	}
	if err := errors.Join(os.MkdirAll(w.Dir, 0o750), os.Chown(w.Dir, -1, w.Group), os.Chmod(w.Dir, 0o750)); err != nil {
		return err
	}
	w.clean(now)
	f, err := os.OpenFile(filepath.Join(w.Dir, "firewall-"+now.Format(stamp)+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err = errors.Join(err, f.Chown(-1, w.Group), f.Chmod(0o640)); err != nil {
		f.Close()
		return err
	}
	w.file, w.day, w.written = f, now.Format(time.DateOnly), st.Size()
	return nil
}

// clean removes the oldest files until what is left, with a new one, respects both limits.
func (w *Writer) clean(now time.Time) {
	list := files(w.Dir)
	sizes, total := make([]int64, len(list)), int64(0)
	for i, f := range list {
		if st, err := os.Stat(f); err == nil {
			sizes[i] = st.Size()
			total += sizes[i]
		}
	}
	oldest := "firewall-" + now.AddDate(0, 0, -w.Days).Format("20060102")
	for i, f := range list {
		if total+w.Size/10 <= w.Size && filepath.Base(f) >= oldest {
			return
		}
		if os.Remove(f) == nil {
			total -= sizes[i]
		}
	}
}

// Filter says which entries are wanted; an empty field wants all.
type Filter struct {
	From, To     int64
	Action, Rule string
	Address      netip.Prefix
	Port         uint16
	Words        []string // found in the entry; with a leading dash, not found
}

func (f Filter) match(e Entry) bool {
	if e.Suppressed > 0 { // says that something is missing, whatever is searched
		return e.At >= f.From && (f.To == 0 || e.At <= f.To)
	}
	if e.At < f.From || f.To != 0 && e.At > f.To || f.Action != "" && e.Action != f.Action || f.Rule != "" && e.Rule != f.Rule ||
		f.Port != 0 && e.SourcePort != f.Port && e.TargetPort != f.Port {
		return false
	}
	if f.Address.IsValid() {
		in := func(s string) bool { a, err := netip.ParseAddr(s); return err == nil && f.Address.Contains(a) }
		if !in(e.Source) && !in(e.Target) {
			return false
		}
	}
	if len(f.Words) > 0 {
		text := strings.ToLower(fmt.Sprintf("%s %s %s %s %s %s:%d %s:%d", e.Action, e.Rule, e.In, e.Out, e.Protocol, e.Source, e.SourcePort, e.Target, e.TargetPort))
		for _, word := range f.Words {
			word, not := strings.CutPrefix(strings.ToLower(word), "-")
			if word != "" && strings.Contains(text, word) == not {
				return false
			}
		}
	}
	return true
}

// Page is a part of an answer. Next continues it; empty at the end.
type Page struct {
	Entries []Entry `json:"entries"`
	Next    string  `json:"next"`
}

// ErrPlace is a place in the log that this package did not give.
var ErrPlace = errors.New("not a valid place in the log")

func place(file string, offset int64) string {
	return filepath.Base(file) + ":" + strconv.FormatInt(offset, 10)
}

func parsePlace(s string) (string, int64, error) {
	name, n, _ := strings.Cut(s, ":")
	offset, err := strconv.ParseInt(n, 10, 64)
	if ok, _ := filepath.Match(pattern, name); !ok || err != nil || offset < 0 || name != filepath.Base(name) {
		return "", 0, ErrPlace
	}
	return name, offset, nil
}

// A search reads at most this much for one page, and then gives what it found with the place to go on.
const budget = 48 << 20

// Search reads from the newest entry, or from a place, backwards.
func Search(dir string, f Filter, before string, limit int) (Page, error) {
	page, list := Page{Entries: []Entry{}}, files(dir)
	offset := int64(-1)
	if before != "" {
		name, n, err := parsePlace(before)
		if err != nil {
			return page, err
		}
		list = slices.DeleteFunc(list, func(p string) bool { return filepath.Base(p) > name })
		if len(list) > 0 && filepath.Base(list[len(list)-1]) == name {
			offset = n
		}
	}
	read := int64(0)
	for _, name := range slices.Backward(list) {
		h, err := os.Open(name)
		if errors.Is(err, os.ErrNotExist) {
			continue // removed meanwhile
		}
		if err != nil {
			return page, err
		}
		done, err := backwards(h, offset, func(line []byte, start int64) bool {
			read += int64(len(line)) + 1
			var e Entry
			if json.Unmarshal(line, &e) == nil {
				if e.At < f.From {
					return true
				}
				if f.match(e) {
					page.Entries = append(page.Entries, e)
				}
			}
			if len(page.Entries) == limit || read > budget {
				page.Next = place(name, start)
				return true
			}
			return false
		})
		h.Close()
		if done || err != nil {
			return page, err
		}
		offset = -1
	}
	return page, nil
}

// backwards gives the complete lines before an offset (-1: the end), the last first, until the function says enough.
func backwards(h *os.File, offset int64, do func(line []byte, start int64) bool) (bool, error) {
	st, err := h.Stat()
	if err != nil {
		return false, err
	}
	if offset < 0 || offset > st.Size() {
		offset = st.Size()
	}
	var rest []byte // the end of a line whose start is before
	first := true
	for offset > 0 {
		n := min(offset, 64<<10)
		offset -= n
		b := make([]byte, n, int(n)+len(rest))
		if _, err := h.ReadAt(b, offset); err != nil {
			return false, err
		}
		b = append(b, rest...)
		for {
			i := bytes.LastIndexByte(b, '\n')
			if i < 0 {
				break
			}
			line := b[i+1:]
			if !first && do(line, offset+int64(i)+1) { // what follows the last end of line is being written
				return true, nil
			}
			first = false
			b = b[:i]
		}
		rest = b
	}
	return !first && do(rest, 0), nil
}

// PageSize is the most entries of one answer of Follow; fewer are the end of the log.
const PageSize = 1000

// Beginning is a place before every entry: also before the first file, when there is none yet.
const Beginning = "firewall-.log:0"

// Follow gives what was written after a place, and the place that follows it. Without a place it gives only the end.
func Follow(dir, after string) (Page, error) {
	page, list := Page{Entries: []Entry{}}, files(dir)
	if len(list) == 0 {
		return page, nil
	}
	if after == "" {
		last := list[len(list)-1]
		st, err := os.Stat(last)
		if err != nil {
			return page, err
		}
		page.Next = place(last, st.Size())
		return page, nil
	}
	name, offset, err := parsePlace(after)
	if err != nil {
		return page, err
	}
	for i, file := range list {
		if filepath.Base(file) < name {
			continue
		}
		if filepath.Base(file) > name {
			offset = 0
		}
		h, err := os.Open(file)
		if err != nil {
			return page, err
		}
		_, err = h.Seek(offset, io.SeekStart)
		r := bufio.NewReader(h)
		for err == nil && len(page.Entries) < PageSize {
			var line []byte
			if line, err = r.ReadBytes('\n'); err == nil {
				offset += int64(len(line))
				var e Entry
				if json.Unmarshal(line, &e) == nil {
					page.Entries = append(page.Entries, e)
				}
			}
		}
		h.Close()
		page.Next = place(file, offset)
		if len(page.Entries) >= PageSize || i == len(list)-1 {
			break
		}
	}
	return page, nil
}
