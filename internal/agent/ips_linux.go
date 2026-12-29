package agent

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"brickgate/internal/ips"
	"brickgate/internal/render"
)

// EngineUser is who the engine runs as.
const EngineUser = "brickgate-ips"

// EngineDir has the files of the engine of these queues, and EngineSocket gives its events.
func EngineDir(first int) string { return fmt.Sprintf("/run/brickgate-ips/%d", first) }

// EngineSocket is in the directory that systemd makes for the service.
func EngineSocket(first int) string { return fmt.Sprintf("/run/brickgate-ips-%d/events.sock", first) }

func engineUnit(first int) string { return fmt.Sprintf("brickgate-ips@%d.service", first) }

// EngineVersion implements System.
func (l Linux) EngineVersion() (string, error) {
	if _, err := os.Stat(ips.Home + "/bin/snort"); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	out, err := l.run("", "dpkg-query", "-W", "-f", "${db:Status-Status} ${Version}", "brickgate-snort")
	version, ok := strings.CutPrefix(strings.TrimSpace(out), "installed ")
	if err != nil || !ok {
		return "", errors.New("brickgate-snort is not completely installed")
	}
	return version, nil
}

// Engine implements System.
func (l Linux) Engine(first int) EngineState {
	p, err := ips.ReadPlan(EngineDir(first))
	if err != nil {
		return EngineState{}
	}
	s := EngineState{Plan: p}
	out, err := l.run("", "systemctl", "show", "-p", "ActiveState,Result", engineUnit(first))
	switch {
	case err != nil:
		s.Problem = err.Error()
	case strings.Contains(out, "ActiveState=active"):
		s.Active = true
	case strings.Contains(out, "ActiveState=activating"):
		s.Starting = true
	case strings.Contains(out, "Result=oom-kill"):
		s.Problem = "the memory for Snort is not enough"
	case strings.Contains(out, "Result=timeout"):
		s.Problem = "Snort took too long to read its rules"
	default:
		last, _ := l.run("", "journalctl", "-u", engineUnit(first), "-n", "1", "-o", "cat", "--no-pager", "SYSLOG_IDENTIFIER=brickgate")
		s.Problem = strings.TrimPrefix(strings.TrimSpace(strings.ToValidUTF8(last, "?")), "error: ")
	}
	return s
}

// StartEngine implements System.
func (l Linux) StartEngine(first int, files map[string]string) error {
	u, err := user.Lookup(EngineUser)
	if err != nil {
		return err
	}
	group, err := strconv.Atoi(u.Gid)
	if err != nil {
		return err
	}
	dir := EngineDir(first)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, text := range files { // it may read them, and nothing else may
		path := filepath.Join(dir, name)
		if err := errors.Join(os.WriteFile(path, []byte(text), 0o600), os.Chown(path, 0, group), os.Chmod(path, 0o640)); err != nil {
			return err
		}
	}
	_, err = l.run("", "systemctl", "start", "--no-block", engineUnit(first))
	return err
}

// StopEngine implements System. The service ends with SIGKILL: an engine that hangs listens to nothing else.
func (l Linux) StopEngine(first int) error {
	if _, err := os.Stat(EngineDir(first)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, err := l.run("", "systemctl", "stop", engineUnit(first)); err != nil {
		return err
	}
	_, _ = l.run("", "systemctl", "reset-failed", engineUnit(first)) // fails when there is nothing to forget
	return os.RemoveAll(EngineDir(first))
}

// EngineEvents implements System.
func (l Linux) EngineEvents(first int) (b ips.Batch, err error) {
	c, err := net.DialTimeout("unix", EngineSocket(first), time.Second)
	if err != nil {
		return b, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	return b, json.NewDecoder(io.LimitReader(c, 64<<20)).Decode(&b)
}

// Queues implements System.
func (l Linux) Queues() (map[int]Queue, error) {
	const file = "/proc/net/netfilter/nfnetlink_queue"
	var text string
	if len(l.Prefix) > 0 {
		text, _ = l.run("", "cat", file) // of the network namespace of the test
	} else if b, err := os.ReadFile(file); err == nil {
		text = string(b)
	} else if !errors.Is(err, fs.ErrNotExist) { // else no queue was ever used
		return nil, err
	}
	return readQueues(text)
}

func readQueues(text string) (map[int]Queue, error) {
	out := map[int]Queue{}
	for line := range strings.Lines(text) {
		var number, owner, mode, size int
		var q Queue
		if _, err := fmt.Sscan(line, &number, &owner, &q.Waiting, &mode, &size, &q.Full, &q.Refused, &q.Last); err != nil {
			return nil, fmt.Errorf("the list of queues is not understood: %q", strings.TrimSpace(line))
		}
		out[number] = q
	}
	return out, nil
}

// Generation implements System.
func (l Linux) Generation() (n uint32, err error) {
	ask := func() error {
		s, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.NETLINK_NETFILTER)
		if err != nil {
			return err
		}
		defer unix.Close(s)
		if err := unix.SetsockoptTimeval(s, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 1}); err != nil {
			return err
		}
		b := make([]byte, 20) // a head, and nfgenmsg with zeros
		binary.NativeEndian.PutUint32(b, 20)
		binary.NativeEndian.PutUint16(b[4:], unix.NFNL_SUBSYS_NFTABLES<<8|unix.NFT_MSG_GETGEN)
		binary.NativeEndian.PutUint16(b[6:], unix.NLM_F_REQUEST)
		if err := unix.Sendto(s, b, 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
			return err
		}
		in := make([]byte, 4096)
		size, _, err := unix.Recvfrom(s, in, 0)
		if err != nil {
			return err
		}
		all, err := syscall.ParseNetlinkMessage(in[:size])
		if err != nil || len(all) == 0 || all[0].Header.Type != unix.NFNL_SUBSYS_NFTABLES<<8|unix.NFT_MSG_NEWGEN || len(all[0].Data) < 12 || binary.NativeEndian.Uint16(all[0].Data[6:]) != unix.NFTA_GEN_ID {
			return errors.New("the generation of nftables is not understood")
		}
		n = binary.BigEndian.Uint32(all[0].Data[8:])
		return nil
	}
	if l.Inside != nil {
		err = l.Inside(ask)
		return n, err
	}
	err = ask()
	return n, err
}

// Inspect implements System.
func (l Linux) Inspect(ruleset string) error {
	_, err := l.run(ruleset, "nft", "-f", "-")
	return err
}

// probes are test packets of UDP from this machine to itself. Good and bad ones have sockets of their own, because an
// engine that blocks one packet blocks what follows it too.
type probes struct {
	in      *net.UDPConn
	out     map[probe]*net.UDPConn // the number is 0
	senders map[netip.AddrPort]probe
}

// Probes implements System.
func (l Linux) Probes(arrived func(queue int, bad bool, number uint16)) (Probes, error) {
	p := &probes{out: map[probe]*net.UDPConn{}, senders: map[netip.AddrPort]probe{}}
	open := func() (err error) {
		home := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
		if p.in, err = net.ListenUDP("udp4", home); err != nil {
			return err
		}
		for q := range 8 {
			for _, bad := range []bool{false, true} {
				d := net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
					var marked error
					err := c.Control(func(fd uintptr) {
						marked = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_MARK, render.ProbeMark+q)
					})
					return errors.Join(err, marked)
				}}
				c, err := d.DialContext(context.Background(), "udp4", p.in.LocalAddr().String())
				if err != nil {
					return err
				}
				u := c.(*net.UDPConn)
				p.out[probe{queue: q, bad: bad}] = u
				p.senders[u.LocalAddr().(*net.UDPAddr).AddrPort()] = probe{queue: q, bad: bad}
			}
		}
		return nil
	}
	if l.Inside != nil {
		inner := open
		open = func() error { return l.Inside(inner) }
	}
	if err := open(); err != nil {
		p.Close()
		return nil, err
	}
	go func() {
		b := make([]byte, 100)
		for {
			n, from, err := p.in.ReadFromUDPAddrPort(b)
			if err != nil {
				return
			}
			text := string(b[:n])
			number, err := strconv.ParseUint(text[strings.LastIndexByte(text, ' ')+1:], 10, 16)
			if x, ours := p.senders[from]; ours && err == nil {
				arrived(x.queue, x.bad, uint16(number))
			}
		}
	}()
	return p, nil
}

func (p *probes) Send(queue int, bad bool, number uint16) error {
	text := "brickgate"
	if bad {
		text = ips.TestText
	}
	_, err := fmt.Fprintf(p.out[probe{queue: queue, bad: bad}], "%s %d", text, number)
	return err
}

func (p *probes) Close() error {
	var err error
	if p.in != nil {
		err = p.in.Close()
	}
	for _, c := range p.out {
		err = errors.Join(err, c.Close())
	}
	return err
}
