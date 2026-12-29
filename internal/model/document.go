// Package model is the configuration of the firewall as one typed document: data, references and validation. It does
// no I/O; the web process and the agent both use it, so neither trusts the other.
package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// ID names an object. References are by ID, so a rename changes nothing else. IDs with a colon are automatic.
type ID string

// Object is one thing the administrator configures. Data is a pointer to the struct of its Kind.
type Object struct {
	ID      ID     `json:"id"`
	Kind    Kind   `json:"kind"`
	Name    string `json:"name,omitempty"`
	Comment string `json:"comment,omitempty"`
	// Version is the revision that last changed the object: an edit based on another one is refused.
	Version uint64 `json:"version"`
	Data    any    `json:"data"`
}

// Document is the whole configuration. The order of the objects of a kind is their position.
type Document struct {
	Objects []Object `json:"objects"`
}

// UnmarshalJSON adds the settings that a document of an older version does not have, turned off: stored revisions,
// backups and the last configuration of the agent all pass here.
func (d *Document) UnmarshalJSON(b []byte) error {
	type plain Document
	if err := strict(b, (*plain)(d)); err != nil {
		return err
	}
	if d.index("console") >= 0 {
		clients := Pool{}
		if i := d.index("vpn"); i >= 0 {
			if x, ok := d.Objects[i].Data.(*VPN); ok {
				clients = x.Pool
			}
		}
		for _, o := range later(clients) {
			if d.index(o.ID) < 0 {
				d.Objects = append(d.Objects, o)
			}
		}
	}
	return nil
}

// Issue is a problem tied to an object and a field.
type Issue struct {
	Object  ID     `json:"object,omitempty"`
	Name    string `json:"name,omitempty"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// Issues is the error of a refused configuration.
type Issues []Issue

func (is Issues) Error() string {
	s := make([]string, len(is))
	for i, x := range is {
		s[i] = strings.TrimSpace(x.Name+" "+x.Field) + ": " + x.Message
	}
	return strings.Join(s, "; ")
}

var (
	// ErrStale refuses an edit of an object that changed since it was read.
	ErrStale = errors.New("the object was changed by someone else since it was read")
	// ErrNotFound is an ID that is not in the document.
	ErrNotFound = errors.New("no such object")
	// ErrFixed refuses the edit of an automatic object, or the removal of a settings object.
	ErrFixed = errors.New("this object cannot be edited or deleted")
)

// UnmarshalJSON decodes field by field, so that a wrong value is reported on its field and an unknown key is refused.
func (o *Object) UnmarshalJSON(b []byte) error {
	var raw struct {
		ID      ID                         `json:"id"`
		Kind    Kind                       `json:"kind"`
		Name    string                     `json:"name"`
		Comment string                     `json:"comment"`
		Version uint64                     `json:"version"`
		Data    map[string]json.RawMessage `json:"data"`
	}
	if err := strict(b, &raw); err != nil {
		return err
	}
	k, ok := kinds[raw.Kind]
	if !ok {
		return Issues{{Object: raw.ID, Name: raw.Name, Field: "kind", Message: "unknown kind"}}
	}
	*o = Object{ID: raw.ID, Kind: raw.Kind, Name: raw.Name, Comment: raw.Comment, Version: raw.Version, Data: k.make()}
	var issues Issues
	v := reflect.ValueOf(o.Data).Elem()
	for _, f := range reflect.VisibleFields(v.Type()) {
		if f.Anonymous {
			continue // its fields come one by one
		}
		name := jsonName(f)
		if r, ok := raw.Data[name]; ok {
			if err := strict(r, v.FieldByIndex(f.Index).Addr().Interface()); err != nil {
				message := "invalid value"
				var own Issues // of a type that knows better
				if errors.As(err, &own) {
					message = own[0].Message
				}
				issues = append(issues, Issue{o.ID, o.Name, name, message})
			}
			delete(raw.Data, name)
		}
	}
	for name := range raw.Data {
		issues = append(issues, Issue{o.ID, o.Name, name, "unknown field"})
	}
	if issues != nil {
		return issues
	}
	return nil
}

func strict(b []byte, to any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(to)
}

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

// Clone copies the document; no data is shared.
func (d *Document) Clone() *Document {
	b, err := json.Marshal(d)
	c := &Document{}
	if err == nil {
		err = json.Unmarshal(b, c)
	}
	if err != nil {
		panic(fmt.Sprintf("model: a document always survives its own encoding: %v", err))
	}
	return c
}

func (d *Document) index(id ID) int {
	return slices.IndexFunc(d.Objects, func(o Object) bool { return o.ID == id })
}

// Put adds an object, or replaces the one with its ID when its version is still the current one.
func (d *Document) Put(o Object) error {
	i := d.index(o.ID)
	if x, ok := o.Data.(Tunnel); ok {
		d.slot(o.Kind, x.slot(), i)
	}
	switch {
	case i < 0 && o.Version != 0:
		return ErrStale // deleted meanwhile
	case i < 0 && kinds[o.Kind].class == classSettings:
		return ErrFixed
	case i < 0:
		d.Objects = append(d.Objects, o)
	case d.Objects[i].Version != o.Version:
		return ErrStale
	case d.Objects[i].Kind != o.Kind:
		return Issues{{o.ID, o.Name, "kind", "the kind of an object cannot change"}}
	default:
		d.Objects[i] = o
	}
	return nil
}

// slot gives a tunnel the number of its device: the one it had, or the first that is free.
func (d *Document) slot(kind Kind, slot *uint8, old int) {
	if old >= 0 {
		if was, ok := d.Objects[old].Data.(Tunnel); ok && d.Objects[old].Kind == kind {
			*slot = *was.slot()
			return
		}
	}
	for *slot = 1; *slot < 255 && slices.ContainsFunc(d.Objects, func(o Object) bool { return o.Kind == kind && *o.Data.(Tunnel).slot() == *slot }); {
		*slot++
	}
}

// Chosen is an object of a list, as it was when somebody chose it.
type Chosen struct {
	ID      ID     `json:"id"`
	Version uint64 `json:"version"`
}

// chosen finds an object that is not a setting and did not change meanwhile.
func (d *Document) chosen(c Chosen) (int, error) {
	i := d.index(c.ID)
	switch {
	case i < 0:
		return i, ErrNotFound
	case kinds[d.Objects[i].Kind].class == classSettings:
		return i, ErrFixed
	case d.Objects[i].Version != c.Version:
		return i, ErrStale
	}
	return i, nil
}

// Delete removes an object that nothing uses.
func (d *Document) Delete(id ID, version uint64) error { return d.DeleteAll([]Chosen{{id, version}}) }

// DeleteAll removes objects that nothing uses, apart from each other: all of them, or none.
func (d *Document) DeleteAll(list []Chosen) error {
	gone := map[ID]bool{}
	for _, c := range list {
		if _, err := d.chosen(c); err != nil {
			return err
		}
		gone[c.ID] = true
	}
	var issues Issues
	for _, c := range list {
		for _, u := range d.UsedBy(c.ID) {
			if !gone[u.Object] {
				issues = append(issues, Issue{u.Object, u.Name, u.Field, "uses " + d.Objects[d.index(c.ID)].Name})
			}
		}
	}
	if issues != nil {
		return issues
	}
	d.Objects = slices.DeleteFunc(d.Objects, func(o Object) bool { return gone[o.ID] })
	return nil
}

// Enable turns objects on or off.
func (d *Document) Enable(on bool, list []Chosen) error {
	for _, c := range list {
		i, err := d.chosen(c)
		if err != nil {
			return err
		}
		f := reflect.ValueOf(d.Objects[i].Data).Elem().FieldByName("Enabled")
		if !f.IsValid() {
			return ErrFixed
		}
		f.SetBool(on)
	}
	return nil
}

// Move puts an object at a position (from 0) among those of its kind.
func (d *Document) Move(id ID, position int) error {
	i := d.index(id)
	if i < 0 {
		return ErrNotFound
	}
	o := d.Objects[i]
	rest := slices.Delete(slices.Clone(d.Objects), i, i+1)
	at := len(rest)
	for j, x := range rest {
		if x.Kind == o.Kind {
			if position <= 0 {
				at = j
				break
			}
			position--
			at = j + 1
		}
	}
	d.Objects = slices.Insert(rest, at, o)
	return nil
}

// Use is one reference to an object.
type Use struct {
	Object ID     `json:"object"`
	Kind   Kind   `json:"kind"`
	Name   string `json:"name"`
	Field  string `json:"field"`
}

// UsedBy lists the direct references to an object, and to its automatic definitions.
func (d *Document) UsedBy(id ID) []Use {
	var uses []Use
	for _, o := range d.Objects {
		for _, r := range refs(o) {
			if r.to == id || r.to.owner() == id {
				uses = append(uses, Use{o.ID, o.Kind, d.Label(o), r.field})
				break
			}
		}
	}
	return uses
}

// Label names an object in a message; rules have no name of their own, so they are counted.
func (d *Document) Label(o Object) string {
	if o.Name != "" {
		return o.Name
	}
	n := 0
	for _, x := range d.Objects {
		if x.Kind == o.Kind {
			n++
		}
		if x.ID == o.ID {
			break
		}
	}
	return fmt.Sprintf("%s %d", kinds[o.Kind].label, n)
}

// AccountUses lists every use of an account of the VPN.
func (d *Document) AccountUses() map[ID][]Use {
	uses := map[ID][]Use{}
	for _, o := range d.Objects {
		for _, r := range refs(o) {
			if r.to.IsAccount() {
				uses[r.to] = append(uses[r.to], Use{o.ID, o.Kind, d.Label(o), r.field})
			}
		}
	}
	return uses
}

// Reach lists what uses an object, also through groups; the groups are left out.
func (d *Document) Reach(id ID) (out []Object) {
	from := map[ID]bool{id: true}
	for grew := true; grew; {
		grew = false
		for _, o := range d.Objects {
			if from[o.ID] || !slices.ContainsFunc(refs(o), func(r ref) bool { return from[r.to] }) {
				continue
			}
			from[o.ID] = true
			if o.Kind == "network_group" {
				grew = true
			} else {
				out = append(out, o)
			}
		}
	}
	return out
}

type ref struct {
	field string
	class class
	to    ID
}

// refs finds the references of an object through the `ref` tags of its fields.
func refs(o Object) []ref {
	var out []ref
	v := reflect.ValueOf(o.Data).Elem()
	for i := range v.NumField() {
		f := v.Type().Field(i)
		c := class(f.Tag.Get("ref"))
		if c == "" {
			continue
		}
		switch x := v.Field(i).Interface().(type) {
		case ID:
			if x != "" {
				out = append(out, ref{jsonName(f), c, x})
			}
		case []ID:
			for _, id := range x {
				out = append(out, ref{jsonName(f), c, id})
			}
		}
	}
	return out
}

// Index finds the objects of a document, and the predefined services, by ID.
type Index map[ID]*Object

// Index is made once for many lookups; it is of no use after a change of the document.
func (d *Document) Index() Index {
	x := Index{}
	for i := range predefined {
		x[predefined[i].ID] = &predefined[i]
	}
	for i := range d.Objects {
		x[d.Objects[i].ID] = &d.Objects[i]
	}
	return x
}

func (x Index) members(id ID) []ID {
	if o := x[id]; o != nil {
		switch g := o.Data.(type) {
		case *NetworkGroup:
			return g.Members
		case *ServiceGroup:
			return g.Members
		}
	}
	return nil
}

// Flatten opens the groups; an empty group gives nothing.
func (x Index) Flatten(ids ...ID) []ID {
	var out []ID
	seen := map[ID]bool{}
	var add func(ids []ID)
	add = func(ids []ID) {
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			if o := x[id]; o != nil && (o.Kind == "network_group" || o.Kind == "service_group") {
				add(x.members(id))
			} else {
				out = append(out, id)
			}
		}
	}
	add(ids)
	return out
}

// Uplinks are the interfaces that lead to the Internet by the administrator's order; none when there is only one.
func (d *Document) Uplinks() []ID {
	for _, o := range d.Objects {
		if x, ok := o.Data.(*Uplinks); ok {
			return x.Interfaces
		}
	}
	return nil
}
