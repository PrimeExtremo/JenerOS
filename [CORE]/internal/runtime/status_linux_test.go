package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PrimeExtremo/JenerOS/core/internal/catalog"
)

// At boot, one app that never becomes ready must not hold up the others.
func TestRestoreAllDoesNotWaitForABrokenApp(t *testing.T) {
	p := testPaths(t)
	if err := safeDir(p.Private, 0o700); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load(p.Catalog)
	if err != nil {
		t.Fatal(err)
	}
	// Folder order puts the broken app first.
	for _, id := range []string{"music", "news", "notes"} {
		m, _ := cat.Get(id)
		rec := testRecord(t, p)
		rec.Manifest, rec.Hosts = m, map[string]string{}
		for _, s := range m.Services {
			rec.Hosts[s.Name] = id
		}
		if id == "news" {
			rec.State = "removed"
		}
		if err := saveRecord(p, rec); err != nil {
			t.Fatal(err)
		}
	}
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Query().Get("project"), "jener-")
		json.NewEncoder(w).Encode(map[string]any{"type": "sync", "metadata": map[string]any{
			"status": "Running", "config": map[string]string{"user.jeneros.app": id, "security.idmap.isolated": "true", "limits.processes": "4096"},
		}})
	})
	ready := make(chan struct{})
	w := worker{p: p, c: c, health: func(_ context.Context, host string, _ catalog.Health) error {
		if host == "notes" {
			close(ready)
			return nil
		}
		select {
		case <-ready:
			return errors.New("not ready")
		case <-time.After(10 * time.Second):
			t.Error("the broken app held up the next one")
			return errors.New("not ready")
		}
	}}
	if err := w.restoreAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Private, "recipes.json"), []byte("{damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.refresh(context.Background()); err != nil {
		t.Fatalf("one damaged record hid every app: %v", err)
	}
	shown := map[string]App{}
	for _, a := range w.snap.Apps {
		shown[a.ID] = a
	}
	if shown["notes"].State != Running || shown["recipes"].State != "error" || shown["recipes"].Message == "" {
		t.Fatalf("wrong app list: %+v", shown)
	}
	good, _ := readRecord(p, "notes")
	bad, _ := readRecord(p, "music")
	if good.Message != "" || bad.Message == "" {
		t.Fatalf("wrong result saved: %q %q", good.Message, bad.Message)
	}
	if w.snap.Progress.App != "music" || w.snap.Progress.Stage != "failed" {
		t.Fatalf("failure hidden: %+v", w.snap.Progress)
	}
}

func TestAppReadingsAndDurableHealthFailure(t *testing.T) {
	p := testPaths(t)
	if err := safeDir(p.Private, 0o700); err != nil {
		t.Fatal(err)
	}
	rec := testRecord(t, p)
	if err := saveRecord(p, rec); err != nil {
		t.Fatal(err)
	}
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"type": "sync", "metadata": map[string]any{
			"status": "Running", "started_at": time.Now().Add(-time.Hour),
			"cpu": map[string]uint64{"usage": 1000000000}, "memory": map[string]uint64{"usage": 104857600},
		}})
	})
	w := worker{p: p, c: c, snap: Snapshot{
		Sampled: time.Now().Add(-10 * time.Second),
		Apps:    []App{{ID: "tv", State: Running, CPUTime: 500000000, Uptime: 3500}},
	}}
	if err := w.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	a := w.snap.Apps[0]
	if a.State != Running || a.Memory != 104857600 || a.Uptime < 3590 || a.CPU == nil || *a.CPU < 4 || *a.CPU > 6 {
		t.Fatalf("incorrect live readings: %+v", a)
	}
	rec.Message = "server did not become ready."
	if err := saveRecord(p, rec); err != nil {
		t.Fatal(err)
	}
	w.snap.Progress = Progress{App: "photos", Stage: "done"}
	if err := w.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	a = w.snap.Apps[0]
	if a.State != "error" || a.Message != rec.Message || a.URL != "" || a.CPU != nil {
		t.Fatalf("another app's job hid a health failure: %+v", a)
	}
}
