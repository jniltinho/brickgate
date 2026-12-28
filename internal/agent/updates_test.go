package agent

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// as apt 3.0 of Debian 13 wrote it
const plan = `Reading package lists...
Calculating upgrade...
The following packages will be upgraded:
  libssl3t64 linux-image-amd64 tzdata
3 upgraded, 1 newly installed, 0 to remove and 2 not upgraded.
Inst libssl3t64 [3.5.9-1~deb13u1] (3.5.10-1~deb13u1 Debian-Security:13/stable-security [amd64])
Conf libssl3t64 (3.5.10-1~deb13u1 Debian-Security:13/stable-security [amd64])
Inst linux-image-6.12.122+deb13-amd64 (6.12.122-1 Debian:13.8/stable, Debian-Security:13/stable-security [amd64])
Inst linux-image-amd64 [6.12.48-1] (6.12.122-1 Debian:13.8/stable, Debian-Security:13/stable-security [amd64])
Inst tzdata [2026e-0+deb13u1] (2026f-0+deb13u1 Debian:13.8/stable, Debian:13-updates/stable-updates [all])
`

func TestUpdatePlan(t *testing.T) {
	p := parsePlan(plan)
	parseShow("Package: tzdata\nSize: 260000\nDescription-en: time zone data\n more of it: here\nSection: localization\n\nPackage: libssl3t64\nSize: 2472404\nDescription-en: Secure Sockets Layer toolkit - shared libraries\n", p.List)
	want := []Package{
		{Name: "libssl3t64", Summary: "Secure Sockets Layer toolkit - shared libraries", From: "3.5.9-1~deb13u1", To: "3.5.10-1~deb13u1", Origin: "Debian-Security", Security: true, Size: 2472404},
		{Name: "linux-image-6.12.122+deb13-amd64", To: "6.12.122-1", Origin: "Debian-Security", Security: true},
		{Name: "linux-image-amd64", From: "6.12.48-1", To: "6.12.122-1", Origin: "Debian-Security", Security: true},
		{Name: "tzdata", Summary: "time zone data", From: "2026e-0+deb13u1", To: "2026f-0+deb13u1", Origin: "Debian", Size: 260000},
	}
	if !reflect.DeepEqual(p.List, want) || p.Held != 2 {
		t.Errorf("%+v", p)
	}
	for _, names := range [][]string{nil, {"tzdata"}} {
		if !slices.Contains(planArgs(names), "--no-remove") {
			t.Error("packages may be removed")
		}
	}
}

func TestUpdateProgress(t *testing.T) {
	j := UpdateJob{Packages: []Package{{Name: "libssl3t64:amd64"}, {Name: "sudo"}, {Name: "openssl"}}}
	j.follow("dlstatus:1:50.0000:Retrieving file 1 of 2\n")
	if j.Step != "download" || j.Percent != 15 || j.Packages[0].State != "waiting" {
		t.Errorf("%+v", j)
	}
	j.follow(`dlstatus:2:100.0000:Retrieving file 2 of 2
pmstatus:dpkg-exec:0.0000:Running dpkg
pmstatus:libssl3t64:35.2941:Installing libssl3t64 (amd64)
pmstatus:libssl3t64:47.0588:Installed libssl3t64 (amd64)
pmstatus:sudo:70.5882:Preparing to configure sudo (amd64)
pmstatus:openssl:80.0000:Unpacking openssl (amd64)
pmstatus:open`) // the last line is being written
	if j.Step != "install" || j.Percent != 86 || j.Packages[0].State != "done" || j.Packages[1].State != "configuring" || j.Packages[2].State != "unpacking" {
		t.Errorf("%+v", j)
	}
}

func TestUpdateOutputCut(t *testing.T) {
	for in, want := range map[string]string{"": "", "abc": "abc", "aé": "aé", "a\xc3": "a", "a\xe2\x82": "a", "\xffb": "?b", "é€": "é€"} {
		if got := plain([]byte(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestRestarts(t *testing.T) {
	proc := t.TempDir()
	put := func(name, text string) {
		path := filepath.Join(proc, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	put("sys/kernel/osrelease", "6.12.48+deb13-amd64\n")
	put("10/comm", "sshd\n")
	put("10/maps", "7f00-7f01 r--p 00000000 08:01 42 /usr/lib/x86_64-linux-gnu/libc.so.6\n7f01-7f02 r-xp 00000000 08:01 42 /usr/lib/x86_64-linux-gnu/libcrypto.so.3 (deleted)\n")
	put("11/comm", "cron\n") // only data
	put("11/maps", "7f01-7f02 r--p 00000000 08:01 42 /usr/lib/locale/locale-archive (deleted)\n7f01-7f02 r-xp 00000000 00:01 42 /memfd:x (deleted)\n")
	link := filepath.Join(proc, "vmlinuz")
	if err := os.Symlink("boot/vmlinuz-6.12.122+deb13-amd64", link); err != nil {
		t.Fatal(err)
	}
	if got := restarts(proc, link); !slices.Equal(got, []string{"kernel", "sshd"}) {
		t.Error(got)
	}
	put("sys/kernel/osrelease", "6.12.122+deb13-amd64\n")
	if got := restarts(proc, link); !slices.Equal(got, []string{"sshd"}) {
		t.Error(got)
	}
}

func TestUpdates(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		m := &machine{changed: time.Now(), checked: time.Now(), packages: []Package{{Name: "bash", From: "1", To: "2"}, {Name: "linux-new", To: "2"}, {Name: "openssl", From: "1", To: "2", Security: true}}}
		u := newUpdates(m, dir)
		if u.status().Ready {
			t.Error("nothing was read yet")
		}
		u.look()
		u.look()
		if st := u.status(); !st.Ready || st.Packages[0].Name != "openssl" || st.Job != nil || st.Checked.IsZero() || m.asks != 1 {
			t.Errorf("%+v, asked %d times", st, m.asks)
		}
		for _, x := range []Update{{}, {Names: []string{"-o Dpkg::Pre-Invoke=reboot"}}, {Names: []string{"bash", "vim"}}, {Names: []string{"linux-new"}}, {All: true, Names: []string{"bash"}}} {
			if _, err := u.start(x); err != ErrNoUpdate || m.update != nil {
				t.Errorf("%+v: %v", x, err)
			}
		}
		if st, err := u.start(Update{Names: []string{"bash"}}); err != nil || !st.Job.Running || len(st.Job.Packages) != 1 || st.Job.Packages[0].State != "waiting" {
			t.Errorf("%+v %v", st.Job, err)
		}
		if _, err := u.start(Update{All: true}); err != ErrUpdating {
			t.Error("two at a time: ", err)
		}
		put := func(name, text string) {
			t.Helper()
			if err := os.WriteFile(u.file(name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			_ = os.Chtimes(u.file(name), time.Now(), time.Now())
		}
		put("log", "Setting up bash (2) ...\n")

		// the agent starts again, and the job goes on
		u = newUpdates(m, dir)
		if st := u.status(); st.Job == nil || !st.Job.Running || st.Job.Size != 24 {
			t.Errorf("%+v", st.Job)
		}
		if text, err := u.output(11); text != "bash (2) ...\n" || err != nil {
			t.Errorf("%q %v", text, err)
		}
		time.Sleep(time.Minute)
		put("result", "0\n")
		m.updating, m.packages = false, m.packages[1:]
		if st := u.status(); st.Ready || st.Job.Running || st.Job.Code != 0 {
			t.Errorf("the list is of before the job: %+v", st)
		}
		u.look()
		if st := u.status(); !st.Ready || len(st.Packages) != 2 || !slices.Equal(st.Restart, []string{"sshd"}) {
			t.Errorf("%+v", st)
		}

		// it failed, and the reason is in what apt wrote
		if _, err := u.start(Update{All: true}); err != nil {
			t.Fatal(err)
		}
		put("log", "Err:1 x\nE: Unable to fetch some archives\nE: more\n")
		put("result", "100\n")
		m.updating = false
		if st := u.status(); st.Job.Code != 100 || st.Job.Problem != "Unable to fetch some archives" {
			t.Errorf("%+v", st.Job)
		}

		// the power went away: no code
		if _, err := u.start(Update{All: true}); err != nil {
			t.Fatal(err)
		}
		m.updating = false
		if st := newUpdates(m, dir).status(); st.Job.Running || st.Job.Code != -1 {
			t.Errorf("%+v", st.Job)
		}

		m.fail = "update"
		if _, err := u.start(Update{Check: true}); err == nil || u.status().Job != nil {
			t.Error("a job that did not start is there")
		}
		m.fail = ""

		// nobody else looks: the agent does, and not again at once when it fails
		m.update = nil
		time.Sleep(updateDaily)
		u.look()
		if m.update == nil || !m.update.Check {
			t.Fatal("the daily check was not made")
		}
		m.updating, m.update = false, nil
		u.look()
		if m.update != nil {
			t.Error("it asks without a pause")
		}
		time.Sleep(updateRetry + time.Second)
		u.look()
		put("result", "0\n")
		m.updating, m.update = false, nil
		time.Sleep(2 * updateRetry)
		u.look()
		if m.update != nil || time.Since(u.status().Checked) > 3*updateRetry {
			t.Errorf("a check that worked does not count: %v", u.status().Checked)
		}
	})
}
