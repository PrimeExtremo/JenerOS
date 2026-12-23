package system

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFirewallStatus(t *testing.T) {
	for _, tc := range []struct {
		out  string
		err  error
		want string
	}{
		{"active\n", nil, "on"},
		{"failed\n", nil, "off"},
		{"inactive\n", nil, "off"},
		{"activating\n", nil, "unknown"},
		{"", nil, "unknown"},
		{"active\n", errors.New("no answer"), "unknown"},
	} {
		f := FirewallCheck{read: func(context.Context) ([]byte, error) { return []byte(tc.out), tc.err }}
		if got := f.Status(); got != tc.want {
			t.Errorf("%q, %v: got %q, want %q", tc.out, tc.err, got, tc.want)
		}
	}
}

func TestFirewallStatusRefreshes(t *testing.T) {
	calls, out := 0, "active"
	f := FirewallCheck{read: func(context.Context) ([]byte, error) { calls++; return []byte(out), nil }}
	f.Status()
	out = "failed"
	if got := f.Status(); got != "on" || calls != 1 {
		t.Fatalf("a fresh answer was not reused: %q after %d calls", got, calls)
	}
	f.at = time.Now().Add(-time.Minute)
	if got := f.Status(); got != "off" || calls != 2 {
		t.Fatalf("an old answer was kept: %q after %d calls", got, calls)
	}
}
