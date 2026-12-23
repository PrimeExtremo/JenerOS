package api

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"time"
)

type uploadReader struct {
	io.ReadCloser
	control *http.ResponseController
}

func (b *uploadReader) Read(p []byte) (int, error) {
	// The reply also has to wait for the entire request body.
	until := time.Now().Add(time.Minute)
	if err := b.control.SetReadDeadline(until); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	if err := b.control.SetWriteDeadline(until); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	return b.ReadCloser.Read(p)
}

// Informational replies arrive before ReverseProxy calls ModifyResponse.
type fileResponse struct{ http.ResponseWriter }

func (w fileResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w fileResponse) WriteHeader(code int) {
	w.Header().Del("Set-Cookie")
	w.ResponseWriter.WriteHeader(code)
}

type downloadWriter struct {
	http.ResponseWriter
	control *http.ResponseController
}

func (w downloadWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w downloadWriter) Write(p []byte) (int, error) {
	if err := w.control.SetWriteDeadline(time.Now().Add(time.Minute)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	return w.ResponseWriter.Write(p)
}

// OwnerOnly checks the session before any request reaches this socket.
func RegisterFiles(mux *http.ServeMux, socketPath string) {
	uploads := make(chan struct{}, 6)
	dialer := net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socketPath)
		},
		DisableCompression: true,
		IdleConnTimeout:    time.Minute,
	}
	forward := func(w http.ResponseWriter, r *http.Request) {
		w = fileResponse{w}
		// The transport can populate trailers as the body reaches EOF.
		defer w.Header().Del(http.TrailerPrefix + "Set-Cookie")
		defer w.Header().Del("Set-Cookie")
		if r.URL.Path == "/api/files/content" {
			control := http.NewResponseController(w)
			if r.Method == "PUT" {
				select {
				case uploads <- struct{}{}:
					defer func() { <-uploads }()
				default:
					writeError(w, 429, errors.New("Six files are uploading. Wait for one to finish."))
					return
				}
				r = r.WithContext(r.Context())
				r.Body = &uploadReader{r.Body, control}
			} else {
				w = downloadWriter{w, control}
			}
			if err := control.SetWriteDeadline(time.Now().Add(time.Minute)); err != nil && !errors.Is(err, http.ErrNotSupported) {
				writeError(w, 503, errors.New("Could not start the transfer. Try again."))
				return
			}
		}
		proxy := httputil.ReverseProxy{
			Transport: transport,
			Rewrite: func(p *httputil.ProxyRequest) {
				out := p.Out
				out.URL.Scheme, out.URL.Host, out.Host = "http", "files", "files"
				out.URL.User = nil
				out.Trailer = nil
				// ReverseProxy already stripped Connection-nominated headers.
				// Only file validators and ranges need to cross this boundary.
				h := make(http.Header)
				for _, key := range []string{"Range", "If-Range", "If-Modified-Since", "If-Unmodified-Since", "If-Match", "If-None-Match"} {
					if v := out.Header.Values(key); len(v) > 0 {
						h[key] = v
					}
				}
				out.Header = h
			},
			ModifyResponse: func(res *http.Response) error {
				res.Header.Del("Set-Cookie")
				res.Trailer = nil
				// ReverseProxy adds headers. Replace the dashboard defaults first.
				for _, key := range []string{"Content-Security-Policy", "Cache-Control", "X-Content-Type-Options"} {
					if res.Header.Get(key) != "" {
						w.Header().Del(key)
					}
				}
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				writeError(w, 503, errors.New("Files is starting. Try again in a moment."))
			},
		}
		proxy.ServeHTTP(w, r)
	}
	mux.HandleFunc("GET /api/files/places", forward)
	mux.HandleFunc("GET /api/files/list", forward)
	mux.HandleFunc("GET /api/files/content", forward)
	mux.HandleFunc("GET /api/files/trash", forward)
	mux.HandleFunc("PUT /api/files/content", sameSite(forward))
	mux.HandleFunc("POST /api/files/folder", sameSite(forward))
	mux.HandleFunc("POST /api/files/move", sameSite(forward))
	mux.HandleFunc("POST /api/files/trash", sameSite(forward))
	mux.HandleFunc("POST /api/files/restore", sameSite(forward))
	mux.HandleFunc("POST /api/files/empty", sameSite(forward))
}
