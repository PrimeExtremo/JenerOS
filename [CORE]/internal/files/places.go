// Package files serves the owner's folders over a private socket.
package files

import (
	"os"
	"syscall"

	"github.com/PrimeExtremo/JenerOS/core/internal/storage"
)

const home = "/var/lib/jeneros/files"

type Place struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
	Path  string `json:"-"`
}

func poolPlaces() ([]Place, error) {
	pools, err := storage.Pools(storage.DefaultPaths)
	if err != nil {
		return nil, err
	}
	var places []Place
	for _, p := range pools {
		if p.Mounted && p.State == "ready" {
			places = append(places, Place{"pool-" + p.Name, p.Name, p.Free, p.Total, p.Path})
		}
	}
	return places, nil
}

func places() ([]Place, error) {
	p := Place{ID: "home", Name: "This box", Path: home}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var stat syscall.Statfs_t
	if err := syscall.Fstatfs(int(dir.Fd()), &stat); err != nil {
		return nil, err
	}
	p.Free = stat.Bavail * uint64(stat.Bsize)
	p.Total = stat.Blocks * uint64(stat.Bsize)
	pools, err := poolPlaces()
	return append([]Place{p}, pools...), err
}
