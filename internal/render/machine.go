package render

import (
	"fmt"
	"strings"

	"go-astaro/internal/model"
)

// Machine is what a configuration says of the machine itself, besides its network. What is empty stays as it is.
type Machine struct {
	Hostname string
	TimeZone string
	Time     string            // a file of systemd-timesyncd
	SSH      string            // a file of sshd_config.d
	SSHWants map[string]string // what the SSH server has to say of itself with that file
	Keys     map[string]string // the authorized keys of each user
	SSHOff   bool
}

const heading = "# Written by go-astaro: a change made here is lost.\n"

// KeysDir has a file of authorized keys for each user.
const KeysDir = "/etc/ssh/go-astaro"

// Settings renders the settings of the machine.
func Settings(d *model.Document) Machine {
	i := d.Index()
	system, shell := i["system"].Data.(*model.System), i["shell"].Data.(*model.Shell)
	m := Machine{Hostname: system.Hostname, TimeZone: system.TimeZone, Keys: map[string]string{}, SSHWants: map[string]string{}, SSHOff: shell.Off}
	if len(system.TimeServers) > 0 {
		m.Time = heading + "[Time]\nNTP=" + strings.Join(system.TimeServers, " ") + "\n"
	}
	var b strings.Builder
	set := func(key, value, said string) {
		fmt.Fprintf(&b, "%s %s\n", key, value)
		m.SSHWants[strings.ToLower(key)] = said
	}
	yes := map[bool]string{true: "yes", false: "no"}
	if shell.Root != "" {
		fmt.Fprintf(&b, "Port %d\n", shell.Port)
		set("PasswordAuthentication", yes[shell.Passwords], yes[shell.Passwords])
		set("KbdInteractiveAuthentication", "no", "no") // another way to ask for the password
		set("PubkeyAuthentication", yes[shell.Keys], yes[shell.Keys])
		root := map[string][2]string{"no": {"no", "no"}, "keys": {"prohibit-password", "without-password"}, "yes": {"yes", "yes"}}[shell.Root]
		set("PermitRootLogin", root[0], root[1])
	}
	for _, k := range shell.Authorized {
		m.Keys[k.User] += strings.TrimSpace(k.Key) + "\n"
	}
	if len(m.Keys) > 0 {
		files := ".ssh/authorized_keys " + KeysDir + "/%u"
		set("AuthorizedKeysFile", files, files)
	}
	if b.Len() > 0 {
		m.SSH = heading + b.String()
	}
	return m
}
