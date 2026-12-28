package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/service"
)

func TestWireGuard(t *testing.T) {
	dir := t.TempDir()
	c := consoleOn(t, config.Config{DBDriver: "sqlite", DataDir: dir})
	d := &double{wireguard: agent.WireGuardStatus{Running: true, PublicKey: "SERVER"}}
	c.s.Agent = d
	if err := c.s.Start(); err != nil {
		t.Fatal(err)
	}
	c.signIn("ana", password, 200)
	account := func(name string, vpn bool, role string) (a struct{ ID uint }) {
		t.Helper()
		w := c.want(200, "POST", "/api/accounts", fmt.Sprintf(`{"username":%q,"role":%q,"enabled":true,"vpn":%v,"password":%q}`, name, role, vpn, password))
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		return
	}
	bia := account("bia", true, "none").ID
	caio := account("caio", false, "auditor").ID
	add := func(code int, account uint, name string) (f service.DeviceFile) {
		t.Helper()
		w := c.want(code, "POST", "/api/wireguard/devices", fmt.Sprintf(`{"account_id":%d,"name":%q}`, account, name))
		_ = json.Unmarshal(w.Body.Bytes(), &f)
		return
	}
	list := func() (st service.WireGuardStatus) {
		t.Helper()
		if err := json.Unmarshal(c.want(200, "GET", "/api/wireguard", "").Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		return
	}
	versionOf := func(id string) uint64 {
		now, _, err := c.s.Store.Current()
		if err != nil {
			t.Fatal(err)
		}
		return uint64(now.Index()[model.ID(id)].Version)
	}
	add(409, bia, "telephone") // off
	settings := `{"kind":"wireguard","name":"WireGuard","version":%d,"data":{"enabled":true%s,"public_host":"vpn.example","port":51820,"pool_ipv4":"10.242.3.0/%d","pool_ipv6":"fd00:9::/64"}}`
	const one = `,"address":"lan:address"`
	if _, err := c.s.Change("ana", "", func(d *model.Document) error {
		d.Objects = append(d.Objects, model.Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &model.Interface{Device: "eth7", Enabled: true,
			IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix("10.0.0.1/24")}}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c.want(422, "PUT", "/api/objects/wireguard", fmt.Sprintf(settings, 0, "", 29)) // every address
	c.want(200, "PUT", "/api/objects/wireguard", fmt.Sprintf(settings, 0, one, 29))
	add(422, bia, "telephone") // no profile
	w := c.want(200, "POST", "/api/objects", fmt.Sprintf(`{"kind":"vpn_profile","name":"P","data":{"accounts":["account:%d"],"networks":["net:any"],"enabled":true}}`, bia))
	var profile struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &profile)
	add(422, bia, " ")
	add(404, caio, "telephone") // no access to the VPN
	first := add(200, bia, "Telephone of Bia")
	private := regexp.MustCompile(`PrivateKey = (\S+)\n`).FindStringSubmatch(first.Text)
	if private == nil || first.Name != "bia-telephone-o.conf" || !strings.Contains(first.Text, "PublicKey = SERVER") || !strings.Contains(first.Text, "10.242.3.2/32, fd00:9::2/128") {
		t.Fatalf("file: %+v", first)
	}
	add(422, bia, "Telephone of Bia")
	if len(d.list.Devices) != 1 || d.list.Devices[0].Key != first.Device.PublicKey || d.list.Devices[0].Slot != 0 {
		t.Errorf("the agent got %+v", d.list.Devices)
	}

	// the private key is in no file of this process, nor in what it answers later
	if text := c.want(200, "GET", "/api/wireguard", "").Body.String() + c.want(200, "GET", "/api/events", "").Body.String(); strings.Contains(text, private[1]) || !strings.Contains(text, "WireGuard device Telephone of Bia of bia") {
		t.Errorf("answers: %s", text)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range files {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), private[1]) {
			t.Errorf("%s has the private key", f)
		}
	}
	if len(files) == 0 {
		t.Error("no database was looked at")
	}

	c.want(200, "POST", "/api/backups", `{"comment":"one device"}`)
	copied := c.want(200, "POST", "/api/backups/1/file", `{"passphrase":"a long passphrase"}`).Body.Bytes()

	// another file: another key, the same place
	path := fmt.Sprintf("/api/wireguard/devices/%d", first.Device.ID)
	c.want(200, "POST", path+"/file", "")
	if k := d.list.Devices[0]; k.Key == first.Device.PublicKey || k.Slot != 0 {
		t.Errorf("the key of before still works: %+v", k)
	}

	// heard
	heard := time.Now().Add(-time.Minute).Truncate(time.Second)
	d.wireguard.Peers = map[string]agent.Peer{d.list.Devices[0].Key: {Source: "198.51.100.7:4000", Heard: heard, Received: 5}}
	if x := list().Devices[0]; x.HeardAt != heard.UnixMilli() || x.HeardFrom != "198.51.100.7:4000" || x.Received != 5 || x.Forgotten || x.Closed != "" || x.Username != "bia" {
		t.Errorf("state: %+v", x)
	}
	now := c.s.Now
	c.s.Now = func() time.Time { return now().Add(91 * 24 * time.Hour) }
	c.signIn("ana", password, 200)
	if x := list(); !x.Devices[0].Forgotten {
		t.Errorf("a device that was silent for 90 days: %+v", x)
	}
	c.s.Now = now
	c.signIn("ana", password, 200)

	// through the device itself it is not removed
	c.from = "10.242.3.2"
	c.want(409, "DELETE", path, "")
	c.want(409, "PUT", fmt.Sprintf("/api/accounts/%d", bia), `{"username":"bia","role":"none","vpn":true,"enabled":false}`)
	c.from = "192.0.2.9"

	// roles: an auditor looks and changes nothing
	mine := c.cookie
	c.signIn("caio", password, 200)
	list()
	add(403, bia, "mine")
	c.want(403, "POST", path+"/file", "")
	c.want(403, "DELETE", path, "")
	c.cookie = mine

	// a full pool, one that is too small, and an account that goes with its devices
	for i := range 4 {
		add(200, bia, fmt.Sprint("n", i))
	}
	add(422, bia, "full")
	c.want(422, "PUT", "/api/objects/wireguard", fmt.Sprintf(settings, versionOf("wireguard"), one, 30))
	c.want(204, "DELETE", path, "")
	if x := add(200, bia, "again"); x.Device.Slot != 0 {
		t.Errorf("the place that got free: %+v", x.Device)
	}
	c.want(200, "PUT", "/api/accounts/"+fmt.Sprint(bia), `{"username":"bia","role":"none","vpn":true,"enabled":false}`)
	if x := list().Devices[0]; x.Closed != "account" {
		t.Errorf("a device of an account that is off: %+v", x)
	}
	c.want(200, "DELETE", "/api/objects/"+fmt.Sprintf("%s?version=%d", profile.ID, versionOf(profile.ID)), "")
	c.want(204, "DELETE", fmt.Sprintf("/api/accounts/%d", bia), "")
	if len(list().Devices) != 0 || len(d.list.Devices) != 0 {
		t.Error("the devices outlive their account")
	}

	// a backup brings them back; with another key of the server their files are of no use, and that is said
	restore := func(more string) (p plan) {
		t.Helper()
		w := c.want(200, "POST", "/api/restore", fmt.Sprintf(`{"file":%q,"passphrase":"a long passphrase","cards":{"eth7":"eth0"}%s}`, base64.StdEncoding.EncodeToString(copied), more))
		_ = json.Unmarshal(w.Body.Bytes(), &p)
		return
	}
	if restore("").Plan.NewFiles {
		t.Error("new files are asked for without a need")
	}
	d.wireguard.PublicKey = "ANOTHER"
	if !restore("").Plan.NewFiles {
		t.Error("nothing says that the files are of another server")
	}
	restore(`,"apply":true`)
	if list, err := c.s.Store.Devices(); err != nil || len(list) != 1 || list[0].PublicKey != first.Device.PublicKey || list[0].Slot != 0 {
		t.Errorf("after the restore: %+v %v", list, err)
	}
}
