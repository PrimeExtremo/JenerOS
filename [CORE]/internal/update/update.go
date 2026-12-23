// Package update reports the installed JenerOS version and asks the system to
// update itself. jenerd never runs the update: it creates a request file that a
// root-owned systemd path unit (jeneros-update.path) acts on, and reads the
// status files that /usr/lib/jeneros/update writes.
package update

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Paths are overridable for tests.
type Paths struct {
	OSRelease string // /usr/lib/os-release
	StatusDir string // /run/jeneros-update (written by the update script)
	Request   string // /run/jeneros/update.request (watched by jeneros-update.path)
	Check     string // /run/jeneros/check.request (watched by jeneros-update-check.path)
	Rollback  string // /run/jeneros/rollback.request (root selects the other UKI)
	Power     string // /run/jeneros/power.request (watched by jeneros-power.path)
}

var DefaultPaths = Paths{
	OSRelease: "/usr/lib/os-release",
	StatusDir: "/run/jeneros-update",
	Request:   "/run/jeneros/update.request",
	Check:     "/run/jeneros/check.request",
	Rollback:  "/run/jeneros/rollback.request",
	Power:     "/run/jeneros/power.request",
}

// Set at link time by build.sh.
var board = "pc"

func IsGreen() bool { return board == "green" }

var ErrDisabled = errors.New("Updates and rollback are off on Home Assistant Green. Safe switching between versions is still untested.")

type Info struct {
	Board             string          `json:"board"`
	Disabled          string          `json:"disabled,omitempty"`
	Current           string          `json:"current"`
	Available         json.RawMessage `json:"available,omitempty"`
	Status            json.RawMessage `json:"status,omitempty"`
	Requested         bool            `json:"requested"`
	RollbackRequested bool            `json:"rollbackRequested"`
	Rollback          json.RawMessage `json:"rollback,omitempty"`
}

func Read(p Paths) (Info, error) {
	cur, err := imageVersion(p.OSRelease)
	if err != nil {
		return Info{}, err
	}
	info := Info{Board: board, Current: cur}
	if board == "green" {
		info.Disabled = ErrDisabled.Error()
		return info, nil
	}
	if info.Available, err = readJSON(filepath.Join(p.StatusDir, "available.json")); err != nil {
		return Info{}, err
	}
	if info.Status, err = readJSON(filepath.Join(p.StatusDir, "status.json")); err != nil {
		return Info{}, err
	}
	_, err = os.Stat(p.Request)
	info.Requested = err == nil
	if info.Rollback, err = readJSON(filepath.Join(p.StatusDir, "rollback.json")); err != nil {
		return Info{}, err
	}
	_, err = os.Stat(p.Rollback)
	info.RollbackRequested = err == nil
	return info, nil
}

// Request asks the system to download and install the newest version.
func Request(p Paths) error {
	if board == "green" {
		return ErrDisabled
	}
	if err := actionAvailable(p); err != nil {
		return err
	}
	return os.WriteFile(p.Request, nil, 0o644)
}

// RequestCheck asks the system to look for a new version now.
func RequestCheck(p Paths) error {
	if board == "green" {
		return ErrDisabled
	}
	return os.WriteFile(p.Check, nil, 0o644)
}

func imageVersion(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "IMAGE_VERSION="); ok {
			return strings.Trim(v, `"`), nil
		}
	}
	return "", s.Err()
}

// readJSON returns nil when the file doesn't exist yet or isn't valid JSON.
func readJSON(path string) (json.RawMessage, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, nil
	}
	return json.RawMessage(b), nil
}
