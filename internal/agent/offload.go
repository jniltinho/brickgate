package agent

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/unix"
)

// What joins packets into larger ones than those of the wire, as pairs of the commands to read and to write
// it: TSO, GSO, GRO.
var joins = [][2]uint32{{unix.ETHTOOL_GTSO, unix.ETHTOOL_STSO}, {unix.ETHTOOL_GGSO, unix.ETHTOOL_SGSO}, {unix.ETHTOOL_GGRO, unix.ETHTOOL_SGRO}}

// Offload turns the joining of packets of a device on or off, and gives those that it changed.
func (Linux) Offload(device string, which []int, on bool) (changed []int, _ error) {
	s, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(s)
	call := func(command, value uint32) (uint32, error) {
		data := struct{ command, value uint32 }{command, value}
		var r struct {
			name [unix.IFNAMSIZ]byte
			data unsafe.Pointer
			_    [16]byte // the rest of an ifreq
		}
		copy(r.name[:unix.IFNAMSIZ-1], device)
		r.data = unsafe.Pointer(&data)
		if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(s), unix.SIOCETHTOOL, uintptr(unsafe.Pointer(&r))); e != 0 {
			return 0, e
		}
		return data.value, nil
	}
	want := uint32(0)
	if on {
		want = 1
	}
	var problem error
	for _, i := range which {
		have, err := call(joins[i][0], 0)
		if errors.Is(err, unix.EOPNOTSUPP) {
			continue
		}
		if err == nil && have != want {
			if _, err = call(joins[i][1], want); err == nil {
				changed = append(changed, i)
			}
		}
		if err != nil && !errors.Is(err, unix.EOPNOTSUPP) {
			problem = errors.Join(problem, err)
		}
	}
	return changed, problem
}
