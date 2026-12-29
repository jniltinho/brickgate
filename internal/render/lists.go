package render

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"brickgate/internal/fetch"
	"brickgate/internal/model"
)

// SetName is the set of a published list in one family. The ruleset only declares it: what is in it changes alone.
func SetName(url string, v6 bool) string {
	h := sha256.Sum256([]byte(url))
	return "list" + map[bool]string{false: "4", true: "6"}[v6] + "_" + hex.EncodeToString(h[:8])
}

// Guard are the networks of which no address list may have a part, in order and apart from each other.
type Guard []span

// GuardOf are the private networks, the addresses of the firewall and who reaches the console.
func GuardOf(d *model.Document, f Facts) Guard {
	r := &renderer{facts: f, index: d.Index(), gateway: gateways(d)}
	return r.guard()
}

func (r *renderer) guard() Guard {
	var out []span
	for _, p := range fetch.Private() {
		out = append(out, prefixSpan(p))
	}
	own := func(a netip.Addr) {
		if a.IsValid() {
			out = append(out, span{a, a})
		}
	}
	for _, list := range r.facts.Addresses {
		for _, p := range list {
			own(p.Addr().Unmap())
		}
	}
	for _, o := range r.index {
		if n, ok := o.Data.(*model.Interface); ok {
			own(n.IPv4.Address.Addr())
			own(n.IPv6.Address.Addr())
			for _, x := range n.Additional {
				own(x.Address.Addr())
			}
		}
	}
	for _, p := range r.places(r.index["console"].Data.(*model.Console).Networks...) {
		for _, s := range p.spans {
			if s != everything[p.v6] { // a console that is open to everybody protects nobody
				out = append(out, s)
			}
		}
	}
	return merge(out)
}

// split takes out the networks that have a part of the guard.
func split(in []netip.Prefix, g Guard) (kept []span, refused []netip.Prefix) {
	for _, p := range in {
		s := prefixSpan(p)
		// the first of the guard that ends at the start of the network or after it
		i, _ := slices.BinarySearchFunc(g, s.from, func(x span, a netip.Addr) int { return x.to.Compare(a) })
		if i < len(g) && g[i].from.Compare(s.to) <= 0 {
			refused = append(refused, p)
		} else {
			kept = append(kept, s)
		}
	}
	return kept, refused
}

// Elements puts networks in the sets of a list that the ruleset declares, and tells which it left out. It is loaded in one
// transaction with the ruleset: a set that is emptied and filled in one lets packets through on Linux 6.12.
func Elements(ruleset, url string, in []netip.Prefix, g Guard) (text string, refused []netip.Prefix) {
	kept, refused := split(in, g)
	kept = merge(kept)
	var b strings.Builder
	for _, v6 := range []bool{false, true} {
		name := SetName(url, v6)
		if !strings.Contains(ruleset, "\tset "+name+" {") {
			continue
		}
		first := true
		for _, s := range kept {
			if s.from.Is6() != v6 {
				continue
			}
			if first {
				fmt.Fprintf(&b, "add element inet %s %s { ", Table, name)
				first = false
			} else {
				b.WriteString(", ")
			}
			b.WriteString(s.from.String())
			if s.to != s.from {
				b.WriteString("-" + s.to.String())
			}
		}
		if !first {
			b.WriteString(" }\n")
		}
	}
	return b.String(), refused
}
