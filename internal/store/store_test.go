package store

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"

	"brickgate/internal/config"
	"brickgate/internal/model"
)

// The same behaviour in both databases. MariaDB runs when BRICKGATE_TEST_MARIADB has a DSN (make test-mariadb).
func TestSQLite(t *testing.T) {
	cfg := config.Config{DBDriver: "sqlite", DataDir: filepath.Join(t.TempDir(), "data")}
	behaviour(t, cfg)
	restore(t, cfg)
	logPlace(t, cfg)
	if st, err := os.Stat(filepath.Join(cfg.DataDir, "brickgate.db")); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("the database is for its owner only: %v %v", st.Mode(), err)
	}
}

// A link in the directory of the web process does not make root create a file somewhere else.
func TestLinkedDatabase(t *testing.T) {
	dir, target := t.TempDir(), filepath.Join(t.TempDir(), "nologin")
	if err := os.Symlink(target, filepath.Join(dir, "brickgate.db")); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(config.Config{DBDriver: "sqlite", DataDir: dir}); err == nil {
		s.Close()
		t.Error("opened")
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("the target exists")
	}
}

func TestMariaDB(t *testing.T) {
	dsn := os.Getenv("BRICKGATE_TEST_MARIADB")
	if dsn == "" {
		t.Skip("BRICKGATE_TEST_MARIADB is not set")
	}
	cfg := config.Config{DBDriver: "mariadb", DBDSN: dsn}
	behaviour(t, cfg)
	restore(t, cfg)
	logPlace(t, cfg)
}

func logPlace(t *testing.T, cfg config.Config) {
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	want := func(target, place string) {
		t.Helper()
		if p, err := s.LogPlace(); err != nil || p.Target != target || p.Place != place {
			t.Errorf("%+v %v", p, err)
		}
	}
	want("", "")
	for _, p := range []LogPlace{{Target: "tls a:1", Place: "x:1"}, {Target: "tcp b:2", Place: "y:2"}} {
		if err := s.PutLogPlace(p); err != nil {
			t.Fatal(err)
		}
	}
	s.Close() // it is there after a restart
	if s, err = Open(cfg); err != nil {
		t.Fatal(err)
	}
	want("tcp b:2", "y:2")
	if err := s.PutLogPlace(LogPlace{}); err != nil {
		t.Fatal(err)
	}
	want("", "")
}

func host(id, ip string, version uint64) model.Object {
	return model.Object{ID: model.ID(id), Kind: "host", Name: "Host " + id, Version: version, Data: &model.Host{IPv4: netip.MustParseAddr(ip)}}
}

func find(t *testing.T, s *Store, id model.ID) (model.Object, bool) {
	t.Helper()
	d, _, err := s.Current()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(d.Objects, func(o model.Object) bool { return o.ID == id })
	if i < 0 {
		return model.Object{}, false
	}
	return d.Objects[i], true
}

func behaviour(t *testing.T, cfg config.Config) {
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	change := func(want error, edit func(*model.Document) error) Revision {
		t.Helper()
		r, err := s.Change("ana", "192.0.2.9", edit)
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
		if err == nil && r.State == Pending {
			if err := s.Finish(r.Number, Active); err != nil {
				t.Fatal(err)
			}
		}
		return r
	}
	usage(t, s)
	intrusions(t, s)
	put := func(o model.Object) func(*model.Document) error {
		return func(d *model.Document) error { return d.Put(o) }
	}

	// an invalid result writes nothing
	var issues model.Issues
	if _, err := s.Change("ana", "", put(host("a", "192.0.2.1", 0))); !errors.As(err, &issues) {
		t.Fatalf("without networks for the console the configuration is invalid: %v", err)
	}
	if _, r, _ := s.Current(); r.Number != 0 {
		t.Fatalf("nothing should be written: %+v", r)
	}

	first := change(nil, func(d *model.Document) error {
		if err := d.Put(host("a", "192.0.2.1", 0)); err != nil {
			return err
		}
		for _, o := range d.Objects {
			if c, ok := o.Data.(*model.Console); ok {
				c.Networks = []model.ID{"a"}
			}
		}
		return nil
	})
	if first.Number != 1 || first.Author != "ana" || first.Source != "192.0.2.9" ||
		!slices.Contains(first.Changes, Change{"add", "host", "a", "Host a"}) || !slices.Contains(first.Changes, Change{"change", "console", "console", "Console access"}) {
		t.Fatalf("first revision: %+v", first)
	}

	// two administrators open the same object and both save
	read, _ := find(t, s, "a")
	mine, theirs := host("a", "192.0.2.2", read.Version), host("a", "192.0.2.3", read.Version)
	change(nil, put(mine))
	change(model.ErrStale, put(theirs))
	if o, _ := find(t, s, "a"); o.Version != 2 || o.Data.(*model.Host).IPv4.String() != "192.0.2.2" {
		t.Fatalf("the first save stays: %+v", o)
	}

	// saving without a change is not a revision
	if r := change(nil, func(*model.Document) error { return nil }); r.Number != 2 {
		t.Fatalf("no change, no revision: %d", r.Number)
	}

	// deleting an object in use is refused
	if _, err := s.Change("ana", "", func(d *model.Document) error { return d.Delete("a", 2) }); !errors.As(err, &issues) || issues[0].Object != "console" {
		t.Fatalf("in use: %v", err)
	}

	// a change that waits blocks the others, and once undone it leaves no trace but its number
	r, err := s.Change("ana", "", put(host("b", "192.0.2.20", 0)))
	if err != nil || r.Number != 3 {
		t.Fatal(r, err)
	}
	change(ErrPending, put(host("c", "192.0.2.30", 0)))
	if err := s.Finish(3, Undone); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(3, Active); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an undone revision does not come back: %v", err)
	}
	// the last change of an object is not the undone one, and what came with the system has none
	d, _, err := s.Current()
	if err != nil {
		t.Fatal(err)
	}
	origins, err := s.Origins(d)
	if by := origins[2]; err != nil || len(origins) != 2 || by.Author != "ana" || by.Source != "192.0.2.9" || by.At == 0 {
		t.Fatalf("the changes of revisions 1 and 2 are the last ones: %+v %v", origins, err)
	}
	if _, there := find(t, s, "b"); there {
		t.Fatal("undone")
	}
	if r := change(nil, put(host("c", "192.0.2.30", 0))); r.Number != 4 {
		t.Fatalf("numbers are not reused: %d", r.Number)
	}

	// return to the first revision: a new one, with the history kept
	back, err := s.Restore("bruno", "command line", 1)
	if err != nil || back.Number != 5 || !slices.Contains(back.Changes, Change{"delete", "host", "c", "Host c"}) || !slices.Contains(back.Changes, Change{"change", "host", "a", "Host a"}) {
		t.Fatalf("restore: %+v %v", back, err)
	}
	if err := s.Finish(5, Active); err != nil {
		t.Fatal(err)
	}
	if o, _ := find(t, s, "a"); o.Version != 5 || o.Data.(*model.Host).IPv4.String() != "192.0.2.1" {
		t.Fatalf("old content, new version: %+v", o)
	}
	list, err := s.Revisions(0, 2)
	if err != nil || len(list) != 2 || list[0].Number != 5 || list[0].Document != nil || list[0].Author != "bruno" {
		t.Fatalf("changelog: %+v %v", list, err)
	}
	if list, _ = s.Revisions(4, 10); len(list) != 3 || list[0].State != Undone {
		t.Fatalf("changelog before 4: %+v", list)
	}
	if _, err := s.Document(99); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}

	// order
	change(nil, func(d *model.Document) error {
		return errors.Join(d.Put(host("x", "192.0.2.40", 0)), d.Put(host("y", "192.0.2.41", 0)))
	})
	if r := change(nil, func(d *model.Document) error { return d.Move("y", 0) }); len(r.Changes) != 1 || r.Changes[0] != (Change{Op: "reorder", Kind: "host"}) {
		t.Fatalf("a move is one line: %+v", r.Changes)
	}

	// processes that write at the same time: each number is written once, and nobody's change is lost
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Go(func() {
			other, err := Open(cfg)
			if err != nil {
				results[i] = err
				return
			}
			defer other.Close()
			_, results[i] = other.Change("p", "", put(host(fmt.Sprintf("p%d", i), fmt.Sprintf("198.51.100.%d", i+1), 0)))
		})
	}
	wg.Wait()
	written := 0
	for _, err := range results {
		if err == nil {
			written++
		} else if !errors.Is(err, ErrConflict) && !errors.Is(err, ErrPending) {
			t.Error(err)
		}
	}
	if written != 1 {
		t.Errorf("%d changes written at the same time, want 1", written)
	}
}

// A restore replaces accounts and certificate with the configuration, and its undo brings them back.
func restore(t *testing.T, cfg config.Config) {
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d, r, err := s.Current()
	if err != nil {
		t.Fatal(err)
	}
	if r.State == Pending {
		if err := s.Finish(r.Number, Active); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveAccount(&Account{Username: "before", Role: Admin, Enabled: true}, false, 10); err != nil {
		t.Fatal(err)
	}
	was, err := s.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveToken(&Token{Name: "job", Hash: "secret hash", AccountID: was[0].ID, Networks: "192.0.2.0/24", Change: true}); err != nil {
		t.Fatal(err)
	}
	zero := uint32(0)
	in := []Account{{ID: 70, Username: "restored", Role: Admin, Enabled: true, PasswordHash: "h", VPN: true, VPNSlot: &zero}}
	devices := []Device{{ID: 5, AccountID: 70, Name: "telephone", PublicKey: "restored key", Slot: 3}}
	if err := s.AddDevice(&Device{AccountID: was[0].ID, Name: "phone", PublicKey: "k"}, 10); !errors.Is(err, ErrNotFound) {
		t.Errorf("a device of an account without the VPN: %v", err)
	}
	try := func(state string) {
		t.Helper()
		r, err := s.RestoreBackup("ana", "", d, in, devices, Certificate{Chain: "chain", Key: "key"}, MailAccount{Server: "mail.example", Password: "restored"}, IPSAccount{Code: "restored"})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SaveAccount(&Account{Username: "late", Role: Admin, Enabled: true}, false, 10); !errors.Is(err, ErrPending) {
			t.Errorf("an account while a restore waits: %v", err)
		}
		if err := s.SaveToken(&Token{Name: "late", AccountID: 70}); !errors.Is(err, ErrPending) {
			t.Errorf("a token while a restore waits: %v", err)
		}
		if err := s.Finish(r.Number, state); err != nil {
			t.Fatal(err)
		}
	}
	try(Undone)
	now, err := s.Accounts()
	if c, _ := s.Certificate(); err != nil || !reflect.DeepEqual(now, was) || c.Chain != "" {
		t.Errorf("after the undo: %+v, want %+v, %v", now, was, err)
	}
	if x, err := s.TokenByHash("secret hash"); err != nil || x == nil || x.Name != "job" || x.AccountID != was[0].ID || !x.Change {
		t.Errorf("the token after the undo: %+v %v", x, err)
	}
	if list, err := s.Devices(); err != nil || len(list) != 0 {
		t.Errorf("devices after the undo: %+v %v", list, err)
	}
	try(Active)
	if list, err := s.Devices(); err != nil || !reflect.DeepEqual(list, devices) {
		t.Errorf("devices after the confirmation: %+v %v", list, err)
	}
	if r, err := s.Revisions(0, 1); err != nil || r[0].Changes == nil {
		t.Errorf("a revision without changes is an empty list: %v", err)
	}
	now, _ = s.Accounts()
	if c, _ := s.Certificate(); !reflect.DeepEqual(now, in) || c.Key != "key" {
		t.Errorf("after the confirmation: %+v", now)
	}
	if list, err := s.Tokens(); err != nil || len(list) != 0 {
		t.Errorf("tokens of accounts that are gone: %+v %v", list, err)
	}
	if _, err := s.RestoreBackup("ana", "", d, nil, nil, Certificate{}, MailAccount{}, IPSAccount{}); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("a backup without an administrator: %v", err)
	}
	if err := s.AddBackup(&Backup{Content: bytes.Repeat([]byte{0, 1}, 1<<20)}, 1); err != nil {
		t.Error(err)
	}
	if b, err := s.Backup(1); err != nil || len(b.Content) != 2<<20 {
		t.Errorf("a large copy: %v", err)
	}
}
