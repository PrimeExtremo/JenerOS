package update

import (
	"errors"
	"os"
	"path/filepath"
)

// RequestPower queues one of two fixed words for the root helper. It works on
// every board and shares its busy check with updates and rollback.
func RequestPower(p Paths, action string) error {
	if action != "restart" && action != "shutdown" {
		return errors.New("Choose restart or shut down.")
	}
	if err := actionAvailable(p); err != nil {
		return err
	}
	// The link appears with its content complete, and only one can exist.
	f, err := os.CreateTemp(filepath.Dir(p.Power), ".power-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(action)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Link(f.Name(), p.Power)
	}
	if errors.Is(err, os.ErrExist) {
		return ErrBusy
	}
	return err
}
