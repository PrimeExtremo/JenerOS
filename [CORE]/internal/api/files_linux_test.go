package api

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PrimeExtremo/JenerOS/core/internal/auth"
	"github.com/PrimeExtremo/JenerOS/core/internal/transport"
)

func fileSocket(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "files.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	s := &http.Server{Handler: handler}
	go s.Serve(l)
	t.Cleanup(func() { s.Close() })
	return path
}

func TestFilesProxy(t *testing.T) {
	const policy = "sandbox; default-src 'none'"
	socket := fileSocket(t, func(w http.ResponseWriter, r *http.Request) {
		for _, key := range []string{"Cookie", "Authorization", "Connection", "X-Private"} {
			if r.Header.Get(key) != "" {
				t.Errorf("forwarded %s", key)
			}
		}
		w.Header().Set("Set-Cookie", "bad=1")
		w.Header().Set("Content-Security-Policy", policy)
		w.WriteHeader(200)
	})
	m := auth.New()
	mux := http.NewServeMux()
	RegisterFiles(mux, socket)
	h := transport.Headers(OwnerOnly(m, mux))
	const url = "/api/files/content?place=home&path=Files/a"
	const peer = "127.0.0.1:1234"
	w := httptest.NewRecorder()
	if err := m.Issue(w, httptest.NewRequest("GET", url, nil), "owner"); err != nil {
		t.Fatal(err)
	}
	cookie := w.Result().Cookies()[0]
	if got := authRequest(h, "GET", url, "", peer, nil, false); got.Code != 401 {
		t.Fatal(got.Code)
	}
	for _, handler := range []http.Handler{h, mux} {
		if got := authRequest(handler, "PUT", url, "file", peer, cookie, false); got.Code != 403 {
			t.Fatal(got.Code)
		}
	}
	r := httptest.NewRequest("GET", url, nil)
	r.AddCookie(cookie)
	r.Header.Set("Authorization", "Bearer private")
	r.Header.Set("Connection", "X-Private")
	r.Header.Set("X-Private", "secret")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	csp := w.Header().Values("Content-Security-Policy")
	if w.Code != 200 || len(csp) != 1 || csp[0] != policy || w.Header().Get("Set-Cookie") != "" {
		t.Fatal(w.Code, w.Header())
	}
	down := http.NewServeMux()
	RegisterFiles(down, filepath.Join(t.TempDir(), "absent"))
	got := authRequest(down, "GET", url, "", peer, cookie, false)
	if got.Code != 503 || !strings.Contains(got.Body.String(), "Files is starting. Try again in a moment.") {
		t.Fatal(got.Code, got.Body.String())
	}
}

func TestFilesUploadLimit(t *testing.T) {
	started := make(chan struct{}, 7)
	release := make(chan struct{})
	socket := fileSocket(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		<-release
		w.WriteHeader(201)
	})
	mux := http.NewServeMux()
	RegisterFiles(mux, socket)
	result := make(chan int, 7)
	send := func() {
		result <- authRequest(mux, "PUT", "/api/files/content", "file", "127.0.0.1:1234", nil, true).Code
	}
	defer close(release)
	for range 6 {
		go send()
		select {
		case <-started:
		case code := <-result:
			t.Fatal("upload rejected early", code)
		case <-time.After(3 * time.Second):
			t.Fatal("upload did not reach helper")
		}
	}
	go send()
	select {
	case code := <-result:
		if code != 429 {
			t.Fatal(code)
		}
	case <-started:
		t.Fatal("seventh upload reached helper")
	case <-time.After(3 * time.Second):
		t.Fatal("seventh upload stalled")
	}
}

func TestFilesSlowTransfers(t *testing.T) {
	const chunk = 32 << 10
	const timeout = 250 * time.Millisecond
	data := strings.Repeat("a", chunk)
	socket := fileSocket(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			n, err := io.Copy(io.Discard, r.Body)
			if err != nil || n != 2*chunk {
				t.Errorf("upload: %d bytes, %v", n, err)
			}
			w.WriteHeader(201)
			return
		}
		io.WriteString(w, data)
		w.(http.Flusher).Flush()
		time.Sleep(2 * timeout)
		io.WriteString(w, data)
	})
	mux := http.NewServeMux()
	RegisterFiles(mux, socket)
	for _, proto := range []string{"HTTP/1.1", "HTTP/2.0"} {
		t.Run(proto, func(t *testing.T) {
			server := httptest.NewUnstartedServer(transport.Headers(mux))
			server.Config.ReadTimeout = timeout
			server.Config.WriteTimeout = timeout
			server.EnableHTTP2 = proto == "HTTP/2.0"
			server.StartTLS()
			defer server.Close()
			client := server.Client()
			client.Timeout = 5 * time.Second
			url := server.URL + "/api/files/content?place=home&path=Files/a"
			reader, writer := io.Pipe()
			go func() {
				defer writer.Close()
				io.WriteString(writer, data)
				time.Sleep(2 * timeout)
				io.WriteString(writer, data)
			}()
			req, err := http.NewRequest("PUT", url, reader)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-JenerOS", "1")
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.Proto != proto || res.StatusCode != 201 {
				t.Fatal(res.Proto, res.Status)
			}
			res, err = client.Get(url)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			n, err := io.Copy(io.Discard, res.Body)
			if err != nil || res.Proto != proto || res.StatusCode != 200 || n != 2*chunk {
				t.Fatal(res.Proto, res.Status, n, err)
			}
		})
	}
}
