package system

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// FirewallCheck reports "on", "off" or "unknown" from the unit that loads the
// firewall rules. nft loads them all or not at all, and any user may read a
// unit's state, so jenerd needs no network privileges for this. Rules removed
// by hand later are not noticed.
type FirewallCheck struct {
	mu    sync.Mutex
	at    time.Time
	state string
	read  func(context.Context) ([]byte, error) // nil asks systemd
}

// Status asks at most once every 20 seconds; the dashboard polls more often.
func (f *FirewallCheck) Status() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state != "" && time.Since(f.at) < 20*time.Second {
		return f.state
	}
	read := f.read
	if read == nil {
		read = firewallUnit
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := read(ctx)
	f.state, f.at = firewallState(out, err), time.Now()
	return f.state
}

func firewallUnit(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "/usr/bin/systemctl", "show", "--property=ActiveState", "--value", "jeneros-firewall.service").Output()
}

// Anything but a clear answer is "unknown", never "on".
func firewallState(out []byte, err error) string {
	if err != nil {
		return "unknown"
	}
	switch strings.TrimSpace(string(out)) {
	case "active":
		return "on"
	case "failed", "inactive":
		return "off"
	}
	return "unknown"
}
