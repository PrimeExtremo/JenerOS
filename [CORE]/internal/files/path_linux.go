package files

import (
	"errors"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/PrimeExtremo/JenerOS/core/internal/filedirs"
)

var invalid = errors.New("Choose a file or folder inside Photos, Files, Media or Backups.")

func validName(s string) bool {
	return s != "" && s != "." && s != ".." && s != ".trash" && len(s) <= 255 &&
		!strings.HasPrefix(s, ".jeneros") && !strings.ContainsAny(s, `/\`) &&
		utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func valid(s string, listing bool) bool {
	if s == "" {
		return listing
	}
	first, _, nested := strings.Cut(s, "/")
	if len(s) > 4096 || !slices.Contains(filedirs.Visible, first) || (!listing && !nested) {
		return false
	}
	for _, name := range strings.Split(s, "/") {
		if !validName(name) {
			return false
		}
	}
	return true
}

// Each *at operation takes one name under a pinned directory. Root by
// itself allows links within the place, including links to private folders.
func openAt(dir *os.File, name string, flags int, mode uint32) (*os.File, error) {
	fd, err := syscall.Openat(int(dir.Fd()), name, flags|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, mode)
	runtime.KeepAlive(dir)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func directory(root *os.Root, s string, create bool) (*os.File, error) {
	dir, err := root.Open(".")
	if err != nil || s == "" {
		return dir, err
	}
	for i, name := range strings.Split(s, "/") {
		next, err := openAt(dir, name, syscall.O_DIRECTORY, 0)
		if create && i > 0 && errors.Is(err, os.ErrNotExist) {
			err = syscall.Mkdirat(int(dir.Fd()), name, 0o750)
			if err == nil || err == syscall.EEXIST {
				next, err = openAt(dir, name, syscall.O_DIRECTORY, 0)
			}
		}
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = next
	}
	return dir, nil
}

// O_PATH lets us inspect even a device or FIFO without opening it for I/O.
func inspect(dir *os.File, name string) (os.FileInfo, error) {
	const oPath = 0x200000
	f, err := openAt(dir, name, oPath, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

func regular(dir *os.File, name string) (*os.File, error) {
	st, err := inspect(dir, name)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, invalid
	}
	f, err := openAt(dir, name, syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	current, err := f.Stat()
	if err != nil || !os.SameFile(st, current) {
		f.Close()
		return nil, invalid
	}
	return f, nil
}

func rename(src *os.File, from string, dst *os.File, to string, replace bool) error {
	a, err := syscall.BytePtrFromString(from)
	if err != nil {
		return err
	}
	b, err := syscall.BytePtrFromString(to)
	if err != nil {
		return err
	}
	flags := uintptr(1) // RENAME_NOREPLACE
	if replace {
		flags = 0
	}
	_, _, errno := syscall.Syscall6(renameat2, src.Fd(), uintptr(unsafe.Pointer(a)), dst.Fd(), uintptr(unsafe.Pointer(b)), flags, 0)
	runtime.KeepAlive(src)
	runtime.KeepAlive(dst)
	if errno != 0 {
		return errno
	}
	return nil
}

func move(root *os.Root, from, to string) error {
	if !valid(from, false) || !valid(to, false) || strings.HasPrefix(to, from+"/") {
		return invalid
	}
	src, err := directory(root, path.Dir(from), false)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := directory(root, path.Dir(to), false)
	if err != nil {
		return err
	}
	defer dst.Close()
	return rename(src, path.Base(from), dst, path.Base(to), false)
}
