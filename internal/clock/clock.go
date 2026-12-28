// Package clock reads the time zone of the machine. Go reads its own once, when a process starts, and the zone of a
// firewall may change while it runs.
package clock

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const zones = "/usr/share/zoneinfo/"

// Zone loads a time zone; without a name, that of the machine.
func Zone(name string) (*time.Location, error) {
	file := filepath.Join(zones, name)
	if name == "" {
		file = "/etc/localtime"
		target, err := os.Readlink(file)
		if os.IsNotExist(err) {
			return time.UTC, nil // what libc does too
		}
		if _, after, ok := strings.Cut(target, "zoneinfo/"); err == nil && ok {
			name = after
		}
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return time.LoadLocationFromTZData(name, b)
}
