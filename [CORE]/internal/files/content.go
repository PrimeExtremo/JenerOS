package files

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"syscall"
)

const uploadPrefix = ".jeneros-upload-"
const textType = "text/plain; charset=utf-8"

var inline = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif",
	".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".m4v": "video/mp4",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".ogg": "audio/ogg",
	".wav": "audio/wav", ".flac": "audio/flac", ".pdf": "application/pdf",
	".txt": textType, ".md": textType, ".log": textType, ".csv": textType,
}

func contentHeaders(w http.ResponseWriter, typ string) {
	policy := "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; media-src 'self'"
	if typ != "application/pdf" {
		policy = "sandbox; " + policy
	}
	w.Header().Set("Content-Security-Policy", policy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
}

// ServeContent strips cache headers and writes plain text on range errors.
type contentWriter struct {
	http.ResponseWriter
	failed bool
}

func (w *contentWriter) WriteHeader(code int) {
	if code >= 400 {
		w.failed = true
		w.Header().Del("Content-Disposition")
		w.Header().Del("Content-Length")
		contentHeaders(w, "")
		reply(w.ResponseWriter, code, map[string]string{"error": "Could not send that part of the file. Try downloading it again."})
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *contentWriter) Write(p []byte) (int, error) {
	if w.failed {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

func (s *service) download(w http.ResponseWriter, r *http.Request, root *os.Root, name string) error {
	dir, err := directory(root, path.Dir(name), false)
	if err != nil {
		return err
	}
	defer dir.Close()
	base := path.Base(name)
	// Don't let a concurrent move swap in a special file during inspection.
	s.mu.Lock()
	f, err := regular(dir, base)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	typ := inline[strings.ToLower(path.Ext(base))]
	if typ == "" || r.URL.Query().Get("download") == "1" {
		typ = "application/octet-stream"
		filename := strings.ReplaceAll(url.QueryEscape(base), "+", "%20")
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+filename)
	}
	contentHeaders(w, typ)
	w.Header().Set("Content-Type", typ)
	http.ServeContent(&contentWriter{ResponseWriter: w}, r, base, st.ModTime(), f)
	return nil
}

func randomID() string {
	var b [10]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func space(dir *os.File, place Place, need int64) error {
	var stat syscall.Statfs_t
	if err := syscall.Fstatfs(int(dir.Fd()), &stat); err != nil {
		return err
	}
	reserve := uint64(256 << 20)
	if place.ID == "home" {
		reserve = 1 << 30
	}
	free := stat.Bavail * uint64(stat.Bsize)
	if free < reserve || uint64(max(need, 0)) > free-reserve {
		return full
	}
	return nil
}

func target(dir *os.File, base string, replace bool) (bool, error) {
	st, err := inspect(dir, base)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !replace || !st.Mode().IsRegular() {
		return false, os.ErrExist
	}
	return true, nil
}

func (s *service) upload(root *os.Root, place Place, name string, r *http.Request) error {
	parent, base := path.Dir(name), path.Base(name)
	dir, err := directory(root, parent, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	replace := r.URL.Query().Get("replace") == "1"
	if _, err := target(dir, base, replace); err != nil {
		return err
	}
	if err := space(dir, place, r.ContentLength); err != nil {
		return err
	}
	tmp := uploadPrefix + randomID()
	f, err := openAt(dir, tmp, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			syscall.Unlinkat(int(dir.Fd()), tmp)
		}
	}()
	err = s.copyUpload(f, place, r)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// A long upload may have outlived its destination folder.
	current, err := directory(root, parent, false)
	if err != nil {
		return err
	}
	defer current.Close()
	a, err := dir.Stat()
	if err != nil {
		return err
	}
	b, err := current.Stat()
	if err != nil || !os.SameFile(a, b) {
		return invalid
	}
	overwrite, err := target(dir, base, replace)
	if err != nil {
		return err
	}
	if err := rename(dir, tmp, dir, base, overwrite); err != nil {
		return err
	}
	published = true
	return dir.Sync()
}

func (s *service) copyUpload(f *os.File, p Place, r *http.Request) error {
	buf := make([]byte, 128<<10)
	var total int64
	for {
		n, err := r.Body.Read(buf)
		if err != nil && err != io.EOF {
			return cut
		}
		total += int64(n)
		if r.ContentLength >= 0 && (total > r.ContentLength || (err == io.EOF && total != r.ContentLength)) {
			return cut
		}
		if n > 0 {
			// Concurrent writers must not all spend the same free space.
			s.mu.Lock()
			e := space(f, p, int64(n))
			if e == nil {
				_, e = f.Write(buf[:n])
			}
			s.mu.Unlock()
			if e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
	}
}
