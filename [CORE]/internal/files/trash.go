package files

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type metadata struct {
	Path    string    `json:"path"`
	Deleted time.Time `json:"deleted"`
}

type trashed struct {
	metadata
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func validID(id string) bool {
	return len(id) == 20 && strings.Trim(id, "0123456789abcdef") == ""
}

func removeDir(dir *os.File, name string) error {
	p, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	const atRemovedir = 0x200
	_, _, errno := syscall.Syscall(syscall.SYS_UNLINKAT, dir.Fd(), uintptr(unsafe.Pointer(p)), atRemovedir)
	runtime.KeepAlive(dir)
	if errno != 0 {
		return errno
	}
	return nil
}

func trash(root *os.Root, name string) error {
	src, err := directory(root, path.Dir(name), false)
	if err != nil {
		return err
	}
	defer src.Close()
	bin, err := directory(root, ".trash", false)
	if err != nil {
		return err
	}
	defer bin.Close()
	id := randomID()
	if err := syscall.Mkdirat(int(bin.Fd()), id, 0o700); err != nil {
		return err
	}
	slot, err := openAt(bin, id, syscall.O_DIRECTORY, 0)
	if err != nil {
		return errors.Join(err, removeDir(bin, id))
	}
	defer slot.Close()
	info, err := openAt(slot, "info.json", syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0o600)
	if err != nil {
		return errors.Join(err, removeDir(bin, id))
	}
	// Keep the way back on disk before taking the item out of view.
	err = json.NewEncoder(info).Encode(metadata{name, time.Now().UTC()})
	if err == nil {
		err = info.Sync()
	}
	err = errors.Join(err, info.Close())
	if err == nil {
		err = slot.Sync()
	}
	if err == nil {
		err = bin.Sync()
	}
	if err == nil {
		err = rename(src, path.Base(name), slot, "item", false)
	}
	if err != nil {
		return errors.Join(err, syscall.Unlinkat(int(slot.Fd()), "info.json"), removeDir(bin, id))
	}
	return errors.Join(slot.Sync(), src.Sync())
}

func readItem(slot *os.File, id string) (trashed, error) {
	var item trashed
	f, err := regular(slot, "info.json")
	if err != nil {
		return item, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 32769))
	if err != nil || len(b) > 32768 || json.Unmarshal(b, &item.metadata) != nil ||
		!valid(item.Path, false) || item.Deleted.IsZero() {
		return item, invalid
	}
	st, err := inspect(slot, "item")
	if err != nil {
		return item, err
	}
	item.ID, item.Name, item.Kind = id, path.Base(item.Path), kind(st)
	return item, nil
}

func trashList(root *os.Root) ([]trashed, error) {
	bin, err := directory(root, ".trash", false)
	if err != nil {
		return nil, err
	}
	defer bin.Close()
	items := []trashed{}
	err = eachName(bin, func(id string) error {
		if !validID(id) {
			return nil
		}
		slot, err := openAt(bin, id, syscall.O_DIRECTORY, 0)
		if err != nil {
			return nil
		}
		defer slot.Close()
		if item, err := readItem(slot, id); err == nil {
			items = append(items, item)
		}
		return nil
	})
	slices.SortFunc(items, func(a, b trashed) int { return b.Deleted.Compare(a.Deleted) })
	return items, err
}

func restore(root *os.Root, id string) error {
	bin, err := directory(root, ".trash", false)
	if err != nil {
		return err
	}
	defer bin.Close()
	slot, err := openAt(bin, id, syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer slot.Close()
	item, err := readItem(slot, id)
	if err != nil {
		return err
	}
	dst, err := directory(root, path.Dir(item.Path), true)
	if err != nil {
		if errors.Is(err, syscall.ENOTDIR) {
			return os.ErrExist
		}
		return err
	}
	defer dst.Close()
	if err := rename(slot, "item", dst, item.Name, false); err != nil {
		return err
	}
	if err := dst.Sync(); err != nil {
		return err
	}
	if err := syscall.Unlinkat(int(slot.Fd()), "info.json"); err != nil {
		return err
	}
	return removeDir(bin, id)
}

func empty(root *os.Root, id string) error {
	st, err := root.Stat(".")
	if err != nil {
		return err
	}
	dev := st.Sys().(*syscall.Stat_t).Dev
	bin, err := directory(root, ".trash", false)
	if err != nil {
		return err
	}
	defer bin.Close()
	if err := sameDevice(bin, dev); err != nil {
		return err
	}
	if id != "" {
		return removeTree(bin, id, dev)
	}
	return eachName(bin, func(name string) error {
		if !validID(name) {
			return nil
		}
		return removeTree(bin, name, dev)
	})
}

func sameDevice(dir *os.File, dev uint64) error {
	st, err := dir.Stat()
	if err != nil {
		return err
	}
	if st.Sys().(*syscall.Stat_t).Dev != dev {
		return syscall.EXDEV
	}
	return nil
}

func removeTree(dir *os.File, name string, dev uint64) error {
	st, err := inspect(dir, name)
	if err != nil {
		return err
	}
	if st.Sys().(*syscall.Stat_t).Dev != dev {
		return syscall.EXDEV
	}
	if !st.IsDir() {
		return syscall.Unlinkat(int(dir.Fd()), name)
	}
	child, err := openAt(dir, name, syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer child.Close()
	if err := sameDevice(child, dev); err != nil {
		return err
	}
	if err := eachName(child, func(entry string) error {
		return removeTree(child, entry, dev)
	}); err != nil {
		return err
	}
	return removeDir(dir, name)
}
