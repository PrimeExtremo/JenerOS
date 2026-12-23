package files

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fixture struct {
	*testing.T
	dir string
	h   http.Handler
}

func setupFiles(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"Files", "Media", "Photos", "Backups", ".trash", "Apps", ".jeneros"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	return fixture{t, dir, &service{places: func() ([]Place, error) {
		return []Place{{ID: "home", Name: "This box", Path: dir}}, nil
	}}}
}

func (f fixture) send(r *http.Request, code int) *httptest.ResponseRecorder {
	f.Helper()
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != code {
		f.Fatalf("%s %s: got %d, want %d: %s", r.Method, r.URL, w.Code, code, w.Body.String())
	}
	return w
}

func (f fixture) request(method, route, name, body string, code int) *httptest.ResponseRecorder {
	f.Helper()
	return f.send(httptest.NewRequest(method, "/api/files/"+route+"?place=home&path="+url.QueryEscape(name), strings.NewReader(body)), code)
}

func (f fixture) post(route, fields string, code int) {
	f.Helper()
	f.request("POST", route, "", `{"place":"home",`+fields+`}`, code)
}

func TestPaths(t *testing.T) {
	f := setupFiles(t)
	for _, name := range []string{"", "Files", "Apps/x", ".trash/x", ".jeneros/x", "/Files/x", "Files//x",
		"Files/../Apps/x", "Files/./x", "Files/x/", "Files/a\\b", "Files/\x00", "Files/\u0085",
		"Files/.trash/x", "Photos/.jeneros-upload-x", "Media/" + strings.Repeat("a", 256), "Files/" + strings.Repeat("a/", 2048) + "x"} {
		f.request("PUT", "content", name, "", 400)
	}
	f.post("folder", `"path":"New"`, 400)
	f.post("trash", `"path":"Photos"`, 400)
	f.post("move", `"from":"Files","to":"Photos/x"`, 400)
	f.post("move", `"from":"Files/x","to":"Media"`, 400)
	f.post("folder", `"path":"Files/test"`, 201)
	f.post("folder", `"path":"Files/test"`, 409)
	f.post("move", `"from":"Files/test","to":"Files/test/sub"`, 400)
	for _, body := range []string{`{"place":"home","path":"Files/a","extra":1}`, `{"place":"home","path":"Files/a"} {}`,
		`{"place":"home","path":"Files/a"}` + strings.Repeat(" ", 16384)} {
		f.request("POST", "folder", "", body, 400)
	}
	w := f.request("GET", "list", "", "", 200)
	var result listing
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Entries) != 4 || strings.Contains(w.Body.String(), "Apps") {
		t.Fatal(w.Body.String(), err)
	}
	if strings.Contains(f.request("GET", "places", "", "", 200).Body.String(), f.dir) {
		t.Fatal("place leaked its path")
	}
}

func TestLinksAndSpecialFiles(t *testing.T) {
	f := setupFiles(t)
	for name, target := range map[string]string{"inside": "../Apps", "outside": t.TempDir(), "local": "file2"} {
		if err := os.Symlink(target, filepath.Join(f.dir, "Files", name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(f.dir, "Files/pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"file2", "File10", ".jeneros-private", ".trash", ".jeneros-upload-old"} {
		p := filepath.Join(f.dir, "Files", name)
		if err := os.WriteFile(p, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		if name == ".jeneros-upload-old" {
			old := time.Now().Add(-25 * time.Hour)
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range []string{"inside", "outside", "local", "pipe"} {
		f.request("GET", "content", "Files/"+name, "", 400)
		f.request("GET", "list", "Files/"+name, "", 400)
		f.request("PUT", "content", "Files/"+name+"/x", "", 400)
	}
	f.post("folder", `"path":"Files/z"`, 201)
	w := f.request("GET", "list", "Files", "", 200)
	var result listing
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Entries) != 7 ||
		result.Entries[0].Name != "z" || result.Entries[1].Name != "file2" || result.Entries[2].Name != "File10" ||
		strings.Count(w.Body.String(), `"kind":"other"`) != 4 {
		t.Fatal(w.Body.String(), err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "Files/.jeneros-upload-old")); !os.IsNotExist(err) {
		t.Fatal("stale upload remains", err)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestUpload(t *testing.T) {
	f := setupFiles(t)
	const target = "/api/files/content?place=home&path=Files/a&replace=1"
	f.request("PUT", "content", "Files/a", "first", 201)
	f.request("PUT", "content", "Files/a", "lost", 409)
	if got := f.request("GET", "content", "Files/a", "", 200).Body.String(); got != "first" {
		t.Fatal(got)
	}
	f.send(httptest.NewRequest("PUT", target, strings.NewReader("second")), 201)
	for _, tc := range []struct {
		reader io.Reader
		size   int64
		code   int
	}{
		{strings.NewReader("short"), 20, 400},
		{io.MultiReader(strings.NewReader("cut"), brokenReader{}), -1, 400},
		{strings.NewReader(""), 1 << 62, 507},
	} {
		r := httptest.NewRequest("PUT", target, tc.reader)
		r.ContentLength = tc.size
		f.send(r, tc.code)
	}
	if names, err := os.ReadDir(filepath.Join(f.dir, "Files")); err != nil || len(names) != 1 {
		t.Fatal("upload debris", names, err)
	}
	f.request("PUT", "content", "Media/a", "other", 201)
	f.post("move", `"from":"Files/a","to":"Media/a"`, 409)
	f.post("move", `"from":"Files/a","to":"Media/b"`, 200)
	if got := f.request("GET", "content", "Media/b", "", 200).Body.String(); got != "second" {
		t.Fatal(got)
	}
}

func (f fixture) bin() []trashed {
	f.Helper()
	var items []trashed
	w := f.request("GET", "trash", "", "", 200)
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		f.Fatal(err)
	}
	return items
}

func TestTrash(t *testing.T) {
	f := setupFiles(t)
	f.post("folder", `"path":"Files/sub"`, 201)
	f.request("PUT", "content", "Files/sub/a", "hello", 201)
	f.post("trash", `"path":"Files/sub/a"`, 200)
	items := f.bin()
	if len(items) != 1 || items[0].Name != "a" || items[0].Path != "Files/sub/a" || !validID(items[0].ID) {
		t.Fatal(items)
	}
	id := `"id":"` + items[0].ID + `"`
	f.request("PUT", "content", "Files/sub/a", "new", 201)
	f.post("restore", id, 409)
	f.post("trash", `"path":"Files/sub"`, 200)
	f.post("restore", id, 200)
	if got := f.request("GET", "content", "Files/sub/a", "", 200).Body.String(); got != "hello" {
		t.Fatal(got)
	}
	out := filepath.Join(t.TempDir(), "safe")
	if err := os.WriteFile(out, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(out), filepath.Join(f.dir, "Files/sub/link")); err != nil {
		t.Fatal(err)
	}
	f.post("trash", `"path":"Files/sub"`, 200)
	f.post("empty", `"id":null`, 400)
	f.post("empty", `"id":"../Files"`, 400)
	items = f.bin()
	if len(items) != 2 {
		t.Fatal(items)
	}
	f.post("empty", `"id":"`+items[0].ID+`"`, 200)
	if len(f.bin()) != 1 {
		t.Fatal("wrong number of items left")
	}
	f.request("POST", "empty", "", `{"place":"home"}`, 200)
	if _, err := os.Stat(out); err != nil || len(f.bin()) != 0 {
		t.Fatal("unsafe or incomplete cleanup", err)
	}
}

func TestContent(t *testing.T) {
	f := setupFiles(t)
	for _, ext := range []string{"html", "SVG", "txt", "pdf", "mp4"} {
		name := "Files/example." + ext
		f.request("PUT", "content", name, "0123456789", 201)
		r := httptest.NewRequest("GET", "/api/files/content?place=home&path="+name, nil)
		r.Header.Set("Range", "bytes=2-4")
		w := f.send(r, 206)
		h := w.Header()
		if w.Body.String() != "234" || h.Get("Cache-Control") != "private, no-store" || h.Get("X-Content-Type-Options") != "nosniff" ||
			strings.HasPrefix(h.Get("Content-Security-Policy"), "sandbox") != (ext != "pdf") {
			t.Fatal(h, w.Body.String())
		}
		if ext == "html" || ext == "SVG" {
			if h.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment; filename*=") {
				t.Fatal(h)
			}
		} else if h.Get("Content-Disposition") != "" || h.Get("Content-Type") != inline["."+ext] {
			t.Fatal(h)
		}
	}
	r := httptest.NewRequest("GET", "/api/files/content?place=home&path=Files/example.txt&download=1", nil)
	if h := f.send(r, 200).Header(); h.Get("Content-Type") != "application/octet-stream" {
		t.Fatal(h)
	}
	r.Header.Set("Range", "bytes=100-")
	w := f.send(r, 416)
	if w.Header().Get("Cache-Control") != "private, no-store" || !json.Valid(w.Body.Bytes()) {
		t.Fatal(w.Header(), w.Body.String())
	}
}
