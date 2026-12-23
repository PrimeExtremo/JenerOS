//go:build linux

package files

import (
	"errors"
	"os"

	"github.com/PrimeExtremo/JenerOS/core/internal/filedirs"
)

func Prepare() error {
	if os.Geteuid() != 0 {
		return errors.New("files-prepare requires root")
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	if err := filedirs.Prepare(home); err != nil {
		return err
	}
	pools, err := poolPlaces()
	if err != nil {
		return err
	}
	for _, p := range pools {
		if err := filedirs.Prepare(p.Path); err != nil {
			return err
		}
	}
	return nil
}
