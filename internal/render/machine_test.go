package render

import (
	"strings"
	"testing"

	"go-astaro/internal/model"
)

func TestSettings(t *testing.T) {
	d := model.NewDocument()
	if m := Settings(d); m.SSH != "" || m.Time != "" || m.SSHOff || len(m.Keys) > 0 {
		t.Errorf("a configuration of before these settings changes nothing: %+v", m)
	}
	shell, system := d.Index()["shell"].Data.(*model.Shell), d.Index()["system"].Data.(*model.System)
	*shell = model.Shell{Port: 2222, Root: "keys", Keys: true, Authorized: []model.AuthorizedKey{
		{User: "ana", Key: "ssh-ed25519 AAAA one"}, {User: "root", Key: "ssh-rsa BBBB"}, {User: "ana", Key: "ssh-rsa CCCC"}}}
	system.TimeServers = []string{"ntp.example.com", "192.0.2.1"}
	m := Settings(d)
	for _, line := range []string{"Port 2222", "PasswordAuthentication no", "KbdInteractiveAuthentication no", "PubkeyAuthentication yes",
		"PermitRootLogin prohibit-password", "AuthorizedKeysFile .ssh/authorized_keys /etc/ssh/go-astaro/%u"} {
		if !strings.Contains(m.SSH, "\n"+line+"\n") {
			t.Errorf("%q is missing in:\n%s", line, m.SSH)
		}
	}
	if m.Keys["ana"] != "ssh-ed25519 AAAA one\nssh-rsa CCCC\n" || m.Keys["root"] != "ssh-rsa BBBB\n" || !strings.Contains(m.Time, "NTP=ntp.example.com 192.0.2.1\n") {
		t.Errorf("%+v", m)
	}
	shell.Networks = []model.ID{model.Any}
	if open := Ruleset(d, Facts{Counter: 1}, false); !strings.Contains(open, "tcp dport 2222") {
		t.Error("SSH is open for its networks")
	}
	shell.Off = true
	if off := Ruleset(d, Facts{Counter: 1}, false); strings.Contains(off, "tcp dport 2222") {
		t.Error("off closes the port also for its networks")
	}
}
