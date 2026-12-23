package setup

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestCardCode(t *testing.T) {
	for _, value := range []string{"", "12345x", "123456\n", "001234"} {
		dir := t.TempDir()
		p := Paths{Done: filepath.Join(dir, "done"), CardCode: filepath.Join(dir, "code")}
		if value != "" {
			if err := os.WriteFile(p.CardCode, []byte(value), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		m, err := New(p)
		if err != nil || !regexp.MustCompile("^[0-9]{6}$").MatchString(m.code) {
			t.Fatal("expected a six digit initial code", err)
		}
		if got, err := m.LocalCode(); err != nil || got != "" {
			t.Fatal("Green exposed the code to the kiosk")
		}
		if value != "001234" {
			continue
		}
		for i := 0; i < 10; i++ {
			if m.code != value || !errors.Is(m.Submit(Request{Code: "wrong"}), ErrCode) {
				t.Fatal("unexpected initial code or early rotation")
			}
		}
		if m.code == value || len(m.code) != 6 {
			t.Fatal("expected rotation")
		}
		m, err = New(p)
		if err != nil || m.code != value {
			t.Fatal("restart did not restore card code")
		}
	}
}
