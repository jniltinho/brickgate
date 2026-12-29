//go:build integration

package render

import (
	"embed"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// While the ruleset is replaced again and again, nothing blocked passes and an open connection goes on.
func TestLabReplace(t *testing.T) {
	l := newLab(t)
	l.rule("allow", "lanhost", "p80", "wanhost")
	l.load()

	var passed atomic.Int64
	for _, addr := range []string{netlab.WAN4, netlab.WAN6} {
		in := netlab.Conn(t, netlab.WAN, func() (net.Conn, error) {
			return net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.AddrPortFrom(netip.MustParseAddr(addr), 9999)))
		})
		go func() {
			b := make([]byte, 10)
			for {
				if _, err := in.Read(b); err != nil {
					return
				}
				passed.Add(1)
			}
		}()
	}
	var sent atomic.Int64
	stop := make(chan struct{})
	flood := func(addr string) {
		out := netlab.Conn(t, netlab.LAN, func() (net.Conn, error) { return net.Dial("udp", net.JoinHostPort(addr, "9999")) })
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
					if _, err := out.Write([]byte("x")); err == nil {
						sent.Add(1)
					}
				}
			}
		}()
	}
	flood(netlab.WAN4)
	flood(netlab.WAN6)

	server := netlab.Listener(t, netlab.WAN, ":8000")
	l.add("p8000", "service", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 8000, To: 8000}})
	open := l.rule("allow", "lanhost", "p8000", "wanhost")
	l.load()
	client := netlab.Conn(t, netlab.LAN, func() (net.Conn, error) {
		return net.DialTimeout("tcp", net.JoinHostPort(netlab.WAN4, "8000"), 2*time.Second)
	})
	far, err := server.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer far.Close()

	open.Enabled = false // the connection it let in stays
	for i := range 40 {
		l.rule("allow", "lanhost", "p81", "wanhost")
		l.load()
		b := make([]byte, 1)
		_ = far.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := client.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(far, b); err != nil {
			t.Fatalf("the open connection stopped at replacement %d: %v", i, err)
		}
	}
	close(stop)
	if n := passed.Load(); n > 0 || sent.Load() < 1000 {
		t.Errorf("%d blocked packets passed, of %d", n, sent.Load())
	}
	t.Logf("%d blocked packets sent during 40 replacements", sent.Load())

	// closed: only the console
	text := Ruleset(l.doc, Facts{Counter: 8}, true)
	if out, failed := netlab.Run(netlab.FW, text, "nft", "-f", "-"); failed {
		t.Fatal(out)
	}
	l.see("closed", netlab.LAN, netlab.WAN4, "80", "")
	l.see("closed", netlab.LAN, fwLAN4, "4444", "fw "+netlab.LAN4)
}

// The size target of the design: 1000 rules, all with a time period and a limit, over 5000 definitions, in use within 5 seconds.
func TestLabSize(t *testing.T) {
	l := newLab(t)
	all := &model.NetworkGroup{}
	for i := range 5000 {
		id := model.ID(fmt.Sprintf("h%d", i))
		l.host(id, fmt.Sprintf("172.16.%d.%d", i>>7, i&127*2), "")
		all.Members = append(all.Members, id)
	}
	l.add("all", "network_group", all)
	l.now = time.Now()
	l.add("work", "time_period", &model.TimePeriod{Type: model.PeriodRecurring, Weekdays: model.Weekdays, From: "08:00", To: "18:00"})
	for i := range 1000 {
		from := model.ID(fmt.Sprintf("h%d", i))
		if i%2 == 0 {
			from = "all"
		}
		x := l.rule("allow", from, "p80", "wanhost")
		x.Log, x.Period, x.Limit = i%3 == 0, "work", 10
	}
	l.rule("allow", "lanhost", "p81", "wanhost")
	start := time.Now()
	l.load()
	took := time.Since(start)
	t.Logf("validated, rendered and loaded in %v", took)
	if took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
	l.see("the last rule", netlab.LAN, netlab.WAN4, "81", "wan "+netlab.LAN4)
}

// In active FTP the server opens the data connection to the port that the client names.
func TestLabFTP(t *testing.T) {
	l := newLab(t)
	advanced := l.settings("advanced").(*model.Advanced)
	l.rule("allow", "lanhost", "svc:ftp", "wanhost")
	server := netlab.Listener(t, netlab.WAN, ":21")
	netlab.Listen(t, netlab.LAN, "8")
	for _, on := range []bool{false, true} {
		advanced.FTPHelper = on
		l.load()
		data := netlab.Listener(t, netlab.LAN, netlab.LAN4+":0")
		port := data.Addr().(*net.TCPAddr).Port
		client := netlab.Conn(t, netlab.LAN, func() (net.Conn, error) { return net.DialTimeout("tcp", netlab.WAN4+":21", 2*time.Second) })
		far, err := server.Accept()
		if err != nil {
			t.Fatal(err)
		}
		// the kernel follows the commands from the second line on; a client begins with its name
		fmt.Fprint(client, "USER anonymous\r\n")
		if _, err := far.Read(make([]byte, 100)); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(client, "PORT %s,%d,%d\r\n", strings.ReplaceAll(netlab.LAN4, ".", ","), port>>8, port&255)
		_ = far.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := far.Read(make([]byte, 100)); err != nil {
			t.Fatal(err)
		}
		if got := netlab.Reaches(t, netlab.WAN, netlab.LAN4, fmt.Sprint(port)); got != on {
			t.Errorf("helper %v: data connection %v", on, got)
		}
		if netlab.Reaches(t, netlab.WAN, netlab.LAN4, "8") {
			t.Error("another port is open")
		}
		far.Close()
	}
}

//go:embed testdata/*.nft
var golden embed.FS

func TestLabGolden(t *testing.T) {
	netlab.New(t)
	for _, f := range []string{"open", "closed", "limits"} {
		text, err := golden.ReadFile("testdata/" + f + ".nft")
		if err != nil {
			t.Fatal(err)
		}
		if out, failed := netlab.Run(netlab.FW, string(text), "nft", "-c", "-f", "-"); failed {
			t.Errorf("%s: %s", f, out)
		}
	}
}
