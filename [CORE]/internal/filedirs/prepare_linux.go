// Package filedirs keeps pool creation and first boot in sync.
package filedirs

import (
	"errors"
	"os"
	"os/user"
	"strconv"
	"syscall"
)

var Visible = []string{"Photos", "Files", "Media", "Backups"}

func Prepare(path string) error {
	if os.Geteuid() != 0 {
		return errors.New("Preparing folders requires root.")
	}
	u, err := user.Lookup("jeneros-files")
	if err != nil {
		return err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return err
	}
	dir, err := os.OpenFile(path, syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer dir.Close()
	for _, name := range append(Visible, ".trash") {
		mode := uint32(0o750)
		if name == ".trash" {
			mode = 0o700
		}
		if err := prepare(int(dir.Fd()), name, mode, uid, gid); err != nil {
			return err
		}
	}
	return nil
}

func prepare(parent int, name string, mode uint32, uid, gid int) error {
	if err := syscall.Mkdirat(parent, name, mode); err != nil && err != syscall.EEXIST {
		return err
	}
	// Only change the directory we opened, never its contents.
	fd, err := syscall.Openat(parent, name, syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	if err := syscall.Fchown(fd, uid, gid); err != nil {
		return err
	}
	return syscall.Fchmod(fd, mode)
}
