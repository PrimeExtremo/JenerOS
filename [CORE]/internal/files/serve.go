package files

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"sync"
	"syscall"
	"time"
)

func ServeHelper() error {
	if os.Geteuid() == 0 || os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return errors.New("files-serve requires a non-root user and one systemd socket")
	}
	f := os.NewFile(3, "files-socket")
	listener, err := net.FileListener(f)
	f.Close()
	if err != nil {
		return err
	}
	defer listener.Close()
	server := http.Server{Handler: Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	return server.Serve(listener)
}

type service struct {
	places func() ([]Place, error)
	// Keep multi-step changes together. Never hold this while streaming.
	mu sync.Mutex
}

func Handler() http.Handler {
	return &service{places: places}
}

func reply(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if value != nil {
		json.NewEncoder(w).Encode(value)
	}
}

var (
	badBody = errors.New("Send one valid Files request.")
	cut     = errors.New("The upload stopped early. Try again.")
	full    = errors.New("There isn't enough space to save this file and keep storage running.")
)

func (s *service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := s.handle(w, r); err != nil {
		code, message := 500, "Could not finish that change. Try again."
		switch {
		case errors.Is(err, os.ErrExist):
			code, message = 409, "There is already an item with that name. Rename it and try again."
		case errors.Is(err, os.ErrNotExist):
			code, message = 404, "That file or folder could not be found."
		case errors.Is(err, full), errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
			code, message = 507, full.Error()
		case errors.Is(err, invalid), errors.Is(err, syscall.ENOTDIR), errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.EINVAL):
			code, message = 400, invalid.Error()
		case err == badBody || err == cut:
			code, message = 400, err.Error()
		case errors.Is(err, os.ErrPermission):
			code, message = 403, "Files does not have access to that item."
		}
		reply(w, code, map[string]string{"error": message})
	}
}

type itemRequest struct {
	Place string `json:"place"`
	Path  string `json:"path"`
}

type moveRequest struct {
	Place string `json:"place"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type trashRequest struct {
	Place string          `json:"place"`
	ID    json.RawMessage `json:"id"`
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return badBody
	}
	return nil
}

func (s *service) handle(w http.ResponseWriter, r *http.Request) error {
	method := r.Method
	if method == "HEAD" {
		method = "GET"
	}
	route := method + " " + r.URL.Path
	q := r.URL.Query()
	place, name := q.Get("place"), q.Get("path")
	var mv moveRequest
	var id string
	switch route {
	case "GET /api/files/places", "GET /api/files/list", "GET /api/files/trash":
	case "GET /api/files/content", "PUT /api/files/content":
		contentHeaders(w, "")
	case "POST /api/files/folder", "POST /api/files/trash":
		var req itemRequest
		if decode(w, r, &req) != nil || !valid(req.Path, false) {
			return badBody
		}
		place, name = req.Place, req.Path
	case "POST /api/files/move":
		if decode(w, r, &mv) != nil {
			return badBody
		}
		place = mv.Place
	case "POST /api/files/empty", "POST /api/files/restore":
		var req trashRequest
		if decode(w, r, &req) != nil {
			return badBody
		}
		// Only an omitted ID means empty everything.
		if req.ID != nil || route == "POST /api/files/restore" {
			if json.Unmarshal(req.ID, &id) != nil || !validID(id) {
				return badBody
			}
		}
		place = req.Place
	default:
		return os.ErrNotExist
	}
	all, err := s.places()
	if err != nil {
		return err
	}
	if route == "GET /api/files/places" {
		reply(w, 200, all)
		return nil
	}
	for _, p := range all {
		if p.ID != place {
			continue
		}
		root, err := os.OpenRoot(p.Path)
		if err != nil {
			return err
		}
		defer root.Close()
		if route == "GET /api/files/content" || route == "PUT /api/files/content" {
			if !valid(name, false) {
				return invalid
			}
			if method == "GET" {
				return s.download(w, r, root, name)
			}
			if err := s.upload(root, p, name, r); err != nil {
				return err
			}
			reply(w, 201, nil)
			return nil
		}
		value, err := s.change(root, route, name, mv, id)
		if err != nil {
			return err
		}
		code := 200
		if route == "POST /api/files/folder" {
			code = 201
		}
		reply(w, code, value)
		return nil
	}
	return os.ErrNotExist
}

func (s *service) change(root *os.Root, route, name string, mv moveRequest, id string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch route {
	case "GET /api/files/list":
		return list(root, name)
	case "POST /api/files/folder":
		dir, err := directory(root, path.Dir(name), false)
		if err != nil {
			return nil, err
		}
		defer dir.Close()
		return nil, syscall.Mkdirat(int(dir.Fd()), path.Base(name), 0o750)
	case "POST /api/files/move":
		return nil, move(root, mv.From, mv.To)
	case "POST /api/files/trash":
		return nil, trash(root, name)
	case "GET /api/files/trash":
		return trashList(root)
	case "POST /api/files/restore":
		return nil, restore(root, id)
	case "POST /api/files/empty":
		return nil, empty(root, id)
	}
	return nil, invalid
}
