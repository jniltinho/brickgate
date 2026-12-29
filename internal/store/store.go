// Package store keeps the revisions of the configuration in SQLite or MariaDB.
package store

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/libtnb/sqlite" // GORM dialect over modernc.org/sqlite: pure Go, no C compiler
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"brickgate/internal/config"
	"brickgate/internal/model"
)

// States of a revision. A revision is pending from its writing until the agent has it in use.
const (
	Pending = "pending"
	Active  = "active"
	Undone  = "undone"
)

var (
	// ErrConflict means another process wrote a revision at the same time.
	ErrConflict = errors.New("the configuration was changed at the same time: try again")
	// ErrPending refuses a change while another waits.
	ErrPending = errors.New("another change is waiting for confirmation")
	// ErrNotFound is a revision that does not exist.
	ErrNotFound = errors.New("no such revision")
)

// Revision is one change of the configuration. Document is the whole result, as compressed JSON: undo, changelog and
// backup need nothing else, and a revision can never disagree with its objects.
type Revision struct {
	Number  uint64   `gorm:"primaryKey;autoIncrement:false" json:"number"`
	At      int64    `json:"at"` // milliseconds since 1970
	Author  string   `gorm:"size:100" json:"author"`
	Source  string   `gorm:"size:100" json:"source"` // address of the browser, or "command line"
	State   string   `gorm:"size:10" json:"state"`
	Changes []Change `gorm:"serializer:json;type:longtext" json:"changes"`
	// Document stays out of the lists: read it with Store.Document.
	Document []byte `gorm:"type:longblob" json:"-"`
}

// Change is one line of the changelog.
type Change struct {
	Op     string     `json:"op"` // add, change, delete, reorder
	Kind   model.Kind `json:"kind"`
	Object model.ID   `json:"object,omitempty"`
	Name   string     `json:"name,omitempty"`
}

// Store is the database.
type Store struct{ db *gorm.DB }

// Open connects to the database of the settings and creates or upgrades its tables.
func Open(cfg config.Config) (*Store, error) {
	var dialect gorm.Dialector
	file := filepath.Join(cfg.DataDir, "brickgate.db")
	if cfg.DBDriver == "mariadb" {
		dialect = mysql.Open(cfg.DBDSN)
	} else {
		if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
			return nil, err
		}
		// created here so that it is never readable by others, not even for an instant. The directory belongs to the web
		// process: a link in it must not make a command of root create a file somewhere else
		f, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return nil, err
		}
		f.Close()
		dialect = sqlite.Open("file:" + file + "?mode=rw&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_txlock=immediate")
	}
	db, err := gorm.Open(dialect, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), TranslateError: true})
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if err := db.AutoMigrate(&Revision{}, &Account{}, &Session{}, &Token{}, &Device{}, &Event{}, &VPNState{}, &Sample{}, &Backup{}, &Certificate{}, &Held{}, &Usage{}, &Setup{}, &MailAccount{}, &Mail{}, &AlertState{}, &IPSEvent{}, &IPSSeen{}, &IPSAccount{}, &IPSQuiet{}, &LogPlace{}); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	return &Store{db}, nil
}

// Close ends the connections.
func (s *Store) Close() error {
	db, err := s.db.DB()
	if err != nil {
		return err
	}
	return db.Close()
}

// Current is the configuration in use, or waiting for its confirmation, and its revision. A database without
// revisions gives the document of a new firewall and revision 0.
func (s *Store) Current() (*model.Document, Revision, error) {
	var r []Revision
	if err := s.db.Where("state <> ?", Undone).Order("number DESC").Limit(1).Find(&r).Error; err != nil {
		return nil, Revision{}, err
	}
	if len(r) == 0 {
		return model.NewDocument(), Revision{}, nil
	}
	d, err := decode(r[0].Document)
	return d, r[0], err
}

// Document is the configuration of a revision.
func (s *Store) Document(number uint64) (*model.Document, error) {
	var r []Revision
	if err := s.db.Where("number = ?", number).Find(&r).Error; err != nil {
		return nil, err
	}
	if len(r) == 0 {
		return nil, ErrNotFound
	}
	return decode(r[0].Document)
}

// Revisions lists the changelog, newest first, before a revision (0: from the last).
func (s *Store) Revisions(before uint64, limit int) ([]Revision, error) {
	q := s.db.Omit("document").Order("number DESC").Limit(limit)
	if before > 0 {
		q = q.Where("number < ?", before)
	}
	var r []Revision
	err := q.Find(&r).Error
	for i := range r {
		if r[i].Changes == nil { // a restore of what was in use already
			r[i].Changes = []Change{}
		}
	}
	return r, err
}

// Origin is who made a revision, when and from where.
type Origin struct {
	Number uint64 `json:"-"`
	At     int64  `json:"at"`
	Author string `json:"author"`
	Source string `json:"source"`
}

// Origins gives, by its number, each revision that is the last change of an object. What came with the system has none.
func (s *Store) Origins(d *model.Document) (map[uint64]Origin, error) {
	out := map[uint64]Origin{}
	for _, o := range d.Objects {
		if o.Version > 0 {
			out[o.Version] = Origin{}
		}
	}
	for some := range slices.Chunk(slices.Collect(maps.Keys(out)), 500) {
		var list []Origin
		if err := s.db.Model(&Revision{}).Where("number IN ?", some).Find(&list).Error; err != nil {
			return nil, err
		}
		for _, x := range list {
			out[x.Number] = x
		}
	}
	return out, nil
}

// Change edits a copy of the current configuration, validates the result and writes it as a pending revision. An edit
// that changes nothing writes nothing and returns the current revision.
func (s *Store) Change(author, source string, edit func(*model.Document) error) (Revision, error) {
	return s.change(author, source, edit, nil)
}

// change also does what belongs to the revision, in the same transaction; with it a revision is always written.
func (s *Store) change(author, source string, edit func(*model.Document) error, with func(tx *gorm.DB, number uint64) error) (Revision, error) {
	// read before the configuration: whatever is written after this line takes the number and makes this change fail
	var last uint64 // undone revisions keep theirs
	if err := s.db.Model(&Revision{}).Select("COALESCE(MAX(number), 0)").Scan(&last).Error; err != nil {
		return Revision{}, err
	}
	old, current, err := s.Current()
	if err != nil {
		return Revision{}, err
	}
	if current.State == Pending {
		return current, ErrPending
	}
	d := old.Clone()
	if err := edit(d); err != nil {
		return Revision{}, err
	}
	if err := d.Validate(); err != nil {
		return Revision{}, err
	}
	r := Revision{Number: last + 1, At: time.Now().UnixMilli(), Author: author, Source: source, State: Pending}
	if r.Changes, err = compare(old, d, r.Number); err != nil {
		return Revision{}, err
	}
	if len(r.Changes) == 0 && current.Number > 0 && with == nil {
		return current, nil
	}
	if r.Document, err = encode(d); err != nil {
		return Revision{}, err
	}
	// the number is the lock: of two processes that started from the same revision, one gets it
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&r).Error; errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrConflict
		} else if err != nil || with == nil {
			return err
		}
		return with(tx, r.Number)
	})
	if err != nil {
		return Revision{}, err
	}
	return r, nil
}

// Restore writes the configuration of an earlier revision as a new one.
func (s *Store) Restore(author, source string, number uint64) (Revision, error) {
	old, err := s.Document(number)
	if err != nil {
		return Revision{}, err
	}
	return s.Change(author, source, func(d *model.Document) error {
		*d = *old
		return nil
	})
}

// Finish records what became of a pending revision: Active or Undone.
func (s *Store) Finish(number uint64, state string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&Revision{}).Where("number = ? AND state = ?", number, Pending).Update("state", state)
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrNotFound
		}
		return errors.Join(res.Error, release(tx, number, state), releaseSetup(tx, number, state))
	})
}

// Compare lists what a configuration would change in the current one.
func (s *Store) Compare(d *model.Document) ([]Change, error) {
	now, _, err := s.Current()
	if err != nil {
		return nil, err
	}
	return compare(now, d.Clone(), 0)
}

// compare lists the differences and gives the changed objects of the new document its revision as version.
func compare(from, to *model.Document, number uint64) ([]Change, error) {
	content := func(o model.Object) ([]byte, error) {
		o.Version = 0
		return json.Marshal(o)
	}
	was := map[model.ID]model.Object{}
	for _, o := range from.Objects {
		was[o.ID] = o
	}
	var out []Change
	is := map[model.ID]bool{}
	for i := range to.Objects {
		o := &to.Objects[i]
		is[o.ID] = true
		before, existed := was[o.ID]
		a, err := content(before)
		if err != nil {
			return nil, err
		}
		b, err := content(*o)
		if err != nil {
			return nil, err
		}
		switch {
		case !existed:
			out = append(out, Change{"add", o.Kind, o.ID, to.Label(*o)})
		case !bytes.Equal(a, b):
			out = append(out, Change{"change", o.Kind, o.ID, to.Label(*o)})
		default:
			o.Version = before.Version
			continue
		}
		o.Version = number
	}
	for _, o := range from.Objects {
		if !is[o.ID] {
			out = append(out, Change{"delete", o.Kind, o.ID, from.Label(o)})
		}
	}
	// the order of the objects that both have
	order := func(d *model.Document) map[model.Kind][]model.ID {
		m := map[model.Kind][]model.ID{}
		for _, o := range d.Objects {
			if _, both := was[o.ID]; both && is[o.ID] {
				m[o.Kind] = append(m[o.Kind], o.ID)
			}
		}
		return m
	}
	after := order(to)
	for kind, ids := range order(from) {
		if !slices.Equal(ids, after[kind]) {
			out = append(out, Change{Op: "reorder", Kind: kind})
		}
	}
	return out, nil
}

func encode(d *model.Document) ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if err := json.NewEncoder(z).Encode(d); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func decode(b []byte) (*model.Document, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("stored revision: %w", err)
	}
	d := &model.Document{}
	if err := json.NewDecoder(z).Decode(d); err != nil {
		return nil, fmt.Errorf("stored revision: %w", err)
	}
	return d, nil
}
