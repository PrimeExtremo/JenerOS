package files

import (
	"cmp"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/PrimeExtremo/JenerOS/core/internal/filedirs"
)

type entry struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type listing struct {
	Entries   []entry `json:"entries"`
	Truncated bool    `json:"truncated"`
}

func kind(st os.FileInfo) string {
	if st.IsDir() {
		return "folder"
	}
	if st.Mode().IsRegular() {
		return "file"
	}
	return "other"
}

func digits(s string) (string, string) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return strings.TrimLeft(s[:i], "0"), s[i:]
}

// Compare digit runs without overflowing on long names.
func natural(x, y string) int {
	a, b := strings.ToLower(x), strings.ToLower(y)
	for a != "" && b != "" {
		if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			var l, r string
			l, a = digits(a)
			r, b = digits(b)
			if n := cmp.Or(cmp.Compare(len(l), len(r)), strings.Compare(l, r)); n != 0 {
				return n
			}
		} else {
			if a[0] != b[0] {
				return cmp.Compare(a[0], b[0])
			}
			a, b = a[1:], b[1:]
		}
	}
	return cmp.Or(strings.Compare(a, b), strings.Compare(x, y))
}

func eachName(dir *os.File, fn func(string) error) error {
	for {
		names, err := dir.Readdirnames(128)
		for _, name := range names {
			if e := fn(name); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func list(root *os.Root, folder string) (listing, error) {
	out := listing{Entries: []entry{}}
	if !valid(folder, true) {
		return out, invalid
	}
	dir, err := directory(root, folder, false)
	if err != nil {
		return out, err
	}
	defer dir.Close()
	cutoff := time.Now().Add(-24 * time.Hour)
	err = eachName(dir, func(name string) error {
		if folder == "" && !slices.Contains(filedirs.Visible, name) {
			return nil
		}
		stale := strings.HasPrefix(name, uploadPrefix)
		if !stale && (!validName(name) || len(folder)+1+len(name) > 4096) {
			return nil
		}
		if !stale && len(out.Entries) == 5000 {
			out.Truncated = true
			return nil
		}
		st, err := inspect(dir, name)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if stale {
			if st.Mode().IsRegular() && st.ModTime().Before(cutoff) {
				return syscall.Unlinkat(int(dir.Fd()), name)
			}
			return nil
		}
		out.Entries = append(out.Entries, entry{name, kind(st), st.Size(), st.ModTime().UTC()})
		return nil
	})
	slices.SortFunc(out.Entries, func(a, b entry) int {
		if (a.Kind == "folder") != (b.Kind == "folder") {
			if a.Kind == "folder" {
				return -1
			}
			return 1
		}
		return natural(a.Name, b.Name)
	})
	return out, err
}
