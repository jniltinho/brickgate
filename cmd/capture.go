package cmd

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/service"
)

func init() {
	var hosts []string
	var want agent.Capture
	var minutes int
	c := local("capture [INTERFACE]", "Show the packets of an interface in termshark or, without one, the last capture of the console", cobra.MaximumNArgs(1), func(s *service.Service, args []string) error {
		termshark, err := exec.LookPath("termshark")
		if err != nil {
			return errors.New("termshark is not installed: sudo apt install termshark")
		}
		if s.Agent == nil {
			return service.ErrNoAgent
		}
		st, err := s.Agent.Captured()
		if err != nil {
			return err
		}
		if len(args) > 0 {
			d, _, err := s.Store.Current()
			if err != nil {
				return err
			}
			if want.Hosts, err = networks(hosts); err != nil {
				return err
			}
			want.Device, want.Seconds = deviceOf(d, args[0]), minutes*60
			// what this terminal and the console say would fill it, unless it is what was asked for
			i := d.Index()
			for _, port := range []uint16{i["console"].Data.(*model.Console).Port, shellPort(d)} {
				if port != want.Port {
					want.Except = append(want.Except, port)
				}
			}
			if st, err = s.Agent.StartCapture(want); err != nil {
				return err
			}
			s.Record("root", "command line", "capture", "started on "+want.Device)
			defer func() {
				if now, err := s.Agent.Captured(); err == nil && now.ID == st.ID && now.Running {
					_, _ = s.Agent.StopCapture()
				}
			}()
		}
		if st.ID == 0 {
			return errors.New("the console has no capture: make one there, or give an interface")
		}
		return show(s.Agent, st.ID, termshark)
	})
	c.Long = "Shows packets in termshark, which runs as the user who called sudo and never as root.\nLeave it with q: a capture that this command started ends with it."
	c.Flags().StringArrayVar(&hosts, "host", nil, "address or network that the packets come from or go to; twice, for both ends")
	c.Flags().StringVar(&want.Protocol, "protocol", "", "tcp, udp, icmp or esp")
	c.Flags().Uint16Var(&want.Port, "port", 0, "port of TCP or UDP")
	c.Flags().BoolVar(&want.Whole, "whole", false, "keep whole packets, and not only their headers")
	c.Flags().IntVar(&minutes, "minutes", 10, "end by itself after this time, at most 10")
	root.AddCommand(c)
}

func shellPort(d *model.Document) uint16 {
	if x, ok := d.Index()["shell"]; ok && x.Data.(*model.Shell).Port != 0 {
		return x.Data.(*model.Shell).Port
	}
	return 22
}

func networks(list []string) (out []netip.Prefix, _ error) {
	for _, text := range list {
		p, err := netip.ParsePrefix(text)
		if one, e := netip.ParseAddr(text); e == nil && one.Zone() == "" {
			p, err = one.Prefix(one.BitLen())
		}
		if err != nil {
			return nil, fmt.Errorf("%q is not an address or a network", text)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// deviceOf finds an interface by its name in the console. Anything else is a device, which the agent knows or refuses.
func deviceOf(d *model.Document, name string) string {
	if i := slices.IndexFunc(d.Objects, func(o model.Object) bool { return o.Kind == "interface" && o.Name == name }); i >= 0 {
		return d.Objects[i].Data.(*model.Interface).Link()
	}
	return name
}

// show gives the packets of a capture to termshark, as they come.
func show(a service.Agent, id int64, termshark string) error {
	c := exec.Command(termshark, "-i", "-")
	at, credential, err := ordinary()
	defer at.clean()
	if err != nil {
		return err
	}
	c.Dir, c.SysProcAttr = at.cache, &syscall.SysProcAttr{Credential: credential}
	c.Env = []string{"HOME=" + at.home, "XDG_CACHE_HOME=" + at.cache, "TMPDIR=" + at.cache, "PATH=/usr/bin:/bin"}
	for _, name := range []string{"TERM", "COLORTERM", "LANG", "LC_ALL"} {
		if v, ok := os.LookupEnv(name); ok {
			c.Env = append(c.Env, name+"="+v)
		}
	}
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	to, err := c.StdinPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	go func() {
		defer to.Close()
		if err := follow(a, id, to); err != nil && !errors.Is(err, syscall.EPIPE) {
			slog.Error("the capture could not be read", "err", err)
		}
	}()
	return c.Wait()
}

// follow writes the file until the capture has ended and all of it was written.
func follow(a service.Agent, id int64, to io.Writer) error {
	for at := int64(0); ; time.Sleep(500 * time.Millisecond) {
		st, err := a.Captured()
		if err != nil || st.ID != id {
			return err
		}
		if at < st.Size {
			r, _, err := a.CaptureFile(at, st.Size)
			if err != nil {
				return err
			}
			n, err := io.Copy(to, r)
			r.Close()
			if at += n; err != nil {
				return err
			}
		}
		if !st.Running && at >= st.Size {
			return nil
		}
	}
}

// place is where termshark works: its copy of the packets goes away with it.
type place struct{ home, cache string }

func (p place) clean() { _ = os.RemoveAll(p.cache) }

// ordinary is the user who called sudo or, for root itself, the one of tcpdump.
func ordinary() (place, *syscall.Credential, error) {
	u, err := user.LookupId(os.Getenv("SUDO_UID"))
	own := err == nil && u.Uid != "0"
	if !own {
		if u, err = user.Lookup("tcpdump"); err != nil {
			return place{}, nil, err
		}
	}
	uid, err1 := strconv.ParseUint(u.Uid, 10, 32)
	gid, err2 := strconv.ParseUint(u.Gid, 10, 32)
	if err := errors.Join(err1, err2); err != nil {
		return place{}, nil, err
	}
	dir, err := os.MkdirTemp("", "brickgate-capture-")
	if err != nil {
		return place{}, nil, err
	}
	p := place{dir, dir}
	if own {
		p.home = u.HomeDir
	}
	return p, &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}}, os.Chown(dir, int(uid), int(gid))
}
