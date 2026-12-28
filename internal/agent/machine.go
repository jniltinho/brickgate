package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"

	"go-astaro/internal/model"
	"go-astaro/internal/render"
)

const (
	sshFile          = "/etc/ssh/sshd_config.d/00-go-astaro.conf" // the first one that sets a value wins
	sshd             = "/usr/sbin/sshd"
	sshStopped       = "/run/go-astaro-ssh-stopped" // by the agent; after a boot it runs until it is stopped again
	timeFile         = "/etc/systemd/timesyncd.conf.d/go-astaro.conf"
	minShellPassword = 10
)

// ShellStatus is what the SSH server of the machine does now, whoever configured it.
type ShellStatus struct {
	Installed bool        `json:"installed"`
	Running   bool        `json:"running"`
	Passwords bool        `json:"passwords"`
	Keys      bool        `json:"keys"`
	Root      string      `json:"root"` // no, keys, yes
	Users     []ShellUser `json:"users"`
}

// ShellUser is a user of the machine that can have a shell.
type ShellUser struct {
	Name     string `json:"name"`
	Password bool   `json:"password"` // it has one
}

var (
	// ErrNoShellUser refuses a password for a user that does not exist, or that has no shell.
	ErrNoShellUser = errors.New("this machine has no such shell user")
	// ErrShellPassword refuses a password for a shell user.
	ErrShellPassword = errors.New("the password needs 10 to 256 characters, in one line")
)

// file puts a file as it should be: absent when it has no text. It tells whether that changed something.
func file(path, text string) (bool, error) {
	have, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if string(have) == text && (err == nil || text == "") {
		return false, nil
	}
	if text == "" {
		return true, os.Remove(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, replace(path, []byte(text), 0o644)
}

// Settings implements System.
func (l Linux) Settings(m render.Machine) error {
	if len(l.Prefix) > 0 {
		return nil // a test in a network namespace: these belong to the whole machine
	}
	return errors.Join(l.hostname(m.Hostname), l.clock(m.TimeZone, m.Time), l.shell(m))
}

var ownHost = regexp.MustCompile(`(?m)^127\.0\.1\.1\s.*$`)

func (l Linux) hostname(name string) error {
	now, err := os.Hostname()
	if err != nil || name == "" || name == now {
		return err
	}
	// sudo and others look for the address of the own name
	hosts, err := os.ReadFile("/etc/hosts")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	line, text := "127.0.1.1\t"+name, string(hosts)
	if short, _, long := strings.Cut(name, "."); long {
		line += " " + short
	}
	if ownHost.MatchString(text) {
		text = ownHost.ReplaceAllString(text, line)
	} else {
		text = line + "\n" + text
	}
	return errors.Join(replace("/etc/hosts", []byte(text), 0o644), replace("/etc/hostname", []byte(name+"\n"), 0o644), syscall.Sethostname([]byte(name)))
}

var unknownZone = model.Issues{{Object: "system", Field: "time_zone", Message: "this machine does not know this time zone"}}

func (l Linux) clock(zone, servers string) error {
	target := filepath.Join("/usr/share/zoneinfo", zone)
	if now, _ := os.Readlink("/etc/localtime"); zone != "" && now != target {
		if st, err := os.Stat(target); err != nil || !st.Mode().IsRegular() {
			return unknownZone
		}
		const next = "/etc/.localtime-go-astaro"
		_ = os.Remove(next)
		if err := errors.Join(os.Symlink(target, next), os.Rename(next, "/etc/localtime"), replace("/etc/timezone", []byte(zone+"\n"), 0o644)); err != nil {
			return err
		}
	}
	changed, err := file(timeFile, servers)
	if err == nil && changed {
		_, err = l.run("", "systemctl", "try-restart", "systemd-timesyncd.service")
	}
	return err
}

// Synchronised implements System.
func (l Linux) Synchronised() (bool, error) {
	out, err := l.run("", "timedatectl", "show", "--property=NTPSynchronized", "--value")
	return strings.TrimSpace(out) == "yes", err
}

// shell gives the SSH server its settings: all of them, or those that it had.
func (l Linux) shell(m render.Machine) error {
	if _, err := os.Stat(sshd); err != nil {
		if m.SSH != "" {
			return model.Issues{{Object: "shell", Field: "root", Message: "the SSH server is not installed on this machine: install the package openssh-server"}}
		}
		return nil
	}
	before, err := os.ReadFile(sshFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for user, text := range m.Keys { // before the file that names them
		if _, err := file(filepath.Join(render.KeysDir, user), text); err != nil {
			return err
		}
	}
	changed, err := file(sshFile, m.SSH)
	if err != nil {
		return err
	}
	if changed {
		if err := l.sshFollows(m.SSHWants); err != nil {
			_, back := file(sshFile, string(before))
			return errors.Join(err, back)
		}
		if err := l.sshReload(); err != nil {
			return err
		}
	}
	keys, err := os.ReadDir(render.KeysDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, k := range keys {
		if _, stays := m.Keys[k.Name()]; !stays {
			if err := os.Remove(filepath.Join(render.KeysDir, k.Name())); err != nil {
				return err
			}
		}
	}
	if len(m.Keys) == 0 {
		_ = os.Remove(render.KeysDir) // empty, or not there
	}
	return l.sshRuns(!m.SSHOff)
}

func (l Linux) active(unit string) bool {
	out, _ := l.run("", "systemctl", "is-active", unit)
	return strings.TrimSpace(out) == "active"
}

// sshReload keeps who is signed in. The socket, where it is used, has the port.
func (l Linux) sshReload() error {
	if !l.active("ssh.socket") {
		_, err := l.run("", "systemctl", "try-reload-or-restart", "ssh.service")
		return err
	}
	if _, err := l.run("", "systemctl", "daemon-reload"); err != nil {
		return err
	}
	_, err := l.run("", "systemctl", "restart", "ssh.socket")
	return err
}

// sshRuns stops the SSH server, or starts it when it was stopped here. Who is signed in stays.
func (l Linux) sshRuns(on bool) error {
	_, err := os.Stat(sshStopped)
	stopped := err == nil
	switch {
	case on && stopped:
		if _, err := l.run("", "systemctl", "start", "ssh.service"); err != nil {
			return err
		}
		return os.Remove(sshStopped)
	case !on && !stopped:
		if err := os.WriteFile(sshStopped, nil, 0o600); err != nil {
			return err
		}
		_, err := l.run("", "systemctl", "stop", "ssh.socket", "ssh.service")
		return err
	}
	return nil
}

// sshFollows asks the SSH server what it understood: a file that it does not read must not look like protection.
func (l Linux) sshFollows(want map[string]string) error {
	got, err := l.sshSettings()
	if err != nil {
		return err
	}
	for key, value := range want {
		if got[key] != value {
			return fmt.Errorf("the SSH server of this machine does not follow %s: %s is %q and not %q", sshFile, key, got[key], value)
		}
	}
	return nil
}

func (l Linux) sshSettings() (map[string]string, error) {
	if err := os.MkdirAll("/run/sshd", 0o755); err != nil { // there only while the server runs, which does not answer without it
		return nil, err
	}
	out, err := l.run("", sshd, "-T")
	said := map[string]string{}
	for line := range strings.Lines(out) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		said[key] = value
	}
	return said, err
}

// Shell implements System.
func (l Linux) Shell() (ShellStatus, error) {
	st := ShellStatus{}
	passwd, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return st, err
	}
	shadow, err := os.ReadFile("/etc/shadow")
	if err != nil {
		return st, err
	}
	st.Users = shellUsers(string(passwd), string(shadow))
	if _, err := os.Stat(sshd); err != nil {
		return st, nil
	}
	said, err := l.sshSettings()
	st.Installed, st.Running = true, l.active("ssh.service") || l.active("ssh.socket")
	st.Passwords, st.Keys, st.Root = said["passwordauthentication"] == "yes", said["pubkeyauthentication"] == "yes", said["permitrootlogin"]
	if st.Root != "no" && st.Root != "yes" { // without-password, forced-commands-only
		st.Root = "keys"
	}
	return st, err
}

// shellUsers are root and the people: those with a number of a person and a shell that lets them in.
func shellUsers(passwd, shadow string) []ShellUser {
	hash := map[string]string{}
	for line := range strings.Lines(shadow) {
		if f := strings.Split(line, ":"); len(f) > 1 {
			hash[f[0]] = f[1]
		}
	}
	out := []ShellUser{}
	for line := range strings.Lines(passwd) {
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) != 7 || !model.ShellUser(f[0]) || strings.HasSuffix(f[6], "/nologin") || strings.HasSuffix(f[6], "/false") {
			continue
		}
		if n, err := strconv.Atoi(f[2]); err == nil && (n == 0 || n >= 1000 && n < 60000) {
			h := hash[f[0]]
			out = append(out, ShellUser{f[0], h != "" && h[0] != '!' && h[0] != '*'})
		}
	}
	// the one that the package made for this comes first, and the console offers it
	if i := slices.IndexFunc(out, func(u ShellUser) bool { return u.Name == "loginuser" }); i > 0 {
		u := out[i]
		out = slices.Insert(slices.Delete(out, i, i+1), 0, u)
	}
	return out
}

// SetShellPassword implements System. The password goes by the standard input, and nowhere else.
func (l Linux) SetShellPassword(user, password string) error {
	c := exec.Command("chpasswd")
	c.Stdin = strings.NewReader(user + ":" + password + "\n")
	if err := c.Run(); err != nil { // without what it says, which may repeat its input
		return fmt.Errorf("the password could not be set: %w", err)
	}
	return nil
}

// setShellPassword gives a user of the machine another password.
func (a *Agent) setShellPassword(user, password string) error {
	if len([]rune(password)) < minShellPassword || len(password) > 256 || strings.ContainsFunc(password, unicode.IsControl) {
		return ErrShellPassword
	}
	st, err := a.sys.Shell()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(st.Users, func(u ShellUser) bool { return u.Name == user }) {
		return ErrNoShellUser
	}
	if err := a.sys.SetShellPassword(user, password); err != nil {
		return err
	}
	slog.Info("the password of a shell user was changed", "user", user)
	return nil
}
