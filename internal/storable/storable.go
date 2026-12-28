// Package storable reads what the module Storable of Perl wrote, as data and nothing else: the names of classes are
// skipped, and code, hooks and ties are refused.
package storable

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// Limits of one file.
const (
	MaxSize  = 20 << 20
	maxDepth = 100
	maxItems = 1_000_000
)

// List is an array. It is a pointer because a value may be in more than one place, also inside itself.
type List = *[]any

// Hash is a hash table, with the same warning.
type Hash = map[string]any

// ErrFormat is a file that is not a value of Storable, or a damaged one.
var ErrFormat = errors.New("this is not a backup without encryption, or it is damaged")

type reader struct {
	b       []byte
	order   binary.ByteOrder
	integer int // size of an integer of the machine that wrote it
	seen    []any
	items   int
}

// Read gives nil, bool, int64, float64, string, List or Hash. It never keeps a part of b.
func Read(b []byte) (value any, err error) {
	if len(b) > MaxSize {
		return nil, fmt.Errorf("the file is larger than %d MB", MaxSize>>20)
	}
	defer func() {
		if x := recover(); x != nil {
			e, ok := x.(error)
			if !ok || !errors.Is(e, ErrFormat) {
				panic(x)
			}
			value, err = nil, e
		}
	}()
	r := &reader{b: b, order: binary.BigEndian, integer: 4}
	if strings.HasPrefix(string(b), "pst0") { // written to a file, and not made in memory
		r.b = b[4:]
	}
	head := r.take(2)
	if head[0]>>1 != 2 {
		r.fail("version")
	}
	if head[0]&1 == 0 { // in the order of its machine
		switch string(r.take(int(r.byte()))) {
		case "1234", "12345678":
			r.order = binary.LittleEndian
		case "4321", "87654321":
		default:
			r.fail("order of bytes")
		}
		sizes := r.take(4) // int, long, pointer, number
		r.integer = int(sizes[1])
		if sizes[0] != 4 || sizes[1] != 4 && sizes[1] != 8 || sizes[3] != 8 {
			r.fail("sizes")
		}
	}
	value = r.value(0)
	if len(r.b) != 0 {
		r.fail("something follows its end")
	}
	return value, nil
}

func (r *reader) fail(what string) { panic(fmt.Errorf("%w (%s)", ErrFormat, what)) }

func (r *reader) take(n int) []byte {
	if n < 0 || n > len(r.b) {
		r.fail("cut")
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) byte() byte { return r.take(1)[0] }

// count is the number of what follows; each takes at least one byte.
func (r *reader) count() int {
	n := int(r.order.Uint32(r.take(4)))
	if n > len(r.b) || r.items+n > maxItems {
		r.fail("length")
	}
	return n
}

func (r *reader) text(n int) string {
	return strings.ToValidUTF8(string(r.take(n)), string(utf8.RuneError))
}

func (r *reader) value(depth int) any {
	if r.items++; r.items > maxItems || depth > maxDepth {
		r.fail("too deep or too long")
	}
	code := r.byte()
	switch code {
	case 0: // a value of before
		n := binary.BigEndian.Uint32(r.take(4))
		if uint64(n) >= uint64(len(r.seen)) {
			r.fail("reference")
		}
		return r.seen[n]
	case 17: // a class: its name, then the value
		n := int(r.byte())
		if n&0x80 != 0 {
			n = r.count()
		}
		r.take(n)
		return r.value(depth + 1)
	case 18: // a class of before, by its number
		if r.byte()&0x80 != 0 {
			r.take(4)
		}
		return r.value(depth + 1)
	}
	at := len(r.seen)
	r.seen = append(r.seen, nil)
	var v any
	switch code {
	case 2:
		list := &[]any{}
		r.seen[at] = list
		for range r.count() {
			*list = append(*list, r.value(depth+1))
		}
		return list
	case 3, 25: // 25 has flags, of itself and of each key
		if code == 25 {
			r.byte()
		}
		hash := Hash{}
		r.seen[at] = hash
		for range r.count() {
			x := r.value(depth + 1)
			if code == 25 {
				r.byte()
			}
			hash[r.text(r.count())] = x
		}
		return hash
	case 4, 20, 27, 28: // a reference is what it leads to
		v = r.value(depth + 1)
	case 1, 24:
		v = r.text(r.count())
	case 10, 23:
		v = r.text(int(r.byte()))
	case 5, 14, 31:
	case 6:
		if r.integer == 8 {
			v = int64(r.order.Uint64(r.take(8)))
		} else {
			v = int64(int32(r.order.Uint32(r.take(4))))
		}
	case 7:
		v = math.Float64frombits(r.order.Uint64(r.take(8)))
	case 8:
		v = int64(r.byte()) - 128
	case 9:
		v = int64(int32(binary.BigEndian.Uint32(r.take(4))))
	case 15, 34:
		v = true
	case 16, 35:
		v = false
	default:
		r.fail(fmt.Sprintf("kind of value %d", code))
	}
	r.seen[at] = v
	return v
}
