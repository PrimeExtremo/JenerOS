package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PrimeExtremo/JenerOS/core/internal/catalog"
	"github.com/PrimeExtremo/JenerOS/core/internal/runtime"
	"github.com/PrimeExtremo/JenerOS/core/internal/update"
)

type powerRuntime struct {
	runtime.Runtime
	snap runtime.Snapshot
}

func (p *powerRuntime) Read() (runtime.Snapshot, error) { return p.snap, nil }

func TestPower(t *testing.T) {
	dir := t.TempDir()
	cat, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := update.Paths{StatusDir: dir, Request: filepath.Join(dir, "update.request"),
		Rollback: filepath.Join(dir, "rollback.request"), Power: filepath.Join(dir, "power.request")}
	rt := &powerRuntime{}
	s := New(cat, rt, p)
	storageBusy := false
	s.StorageBusy = func() bool { return storageBusy }
	mux := http.NewServeMux()
	s.Register(mux)
	post := func(path, header string) int {
		req := httptest.NewRequest("POST", path, nil)
		req.Header.Set("X-JenerOS", header)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res.Code
	}
	want := func(what string, got, code int) {
		t.Helper()
		if got != code {
			t.Fatalf("%s: got %d, want %d", what, got, code)
		}
		if _, err := os.Stat(p.Power); (err == nil) != (code == 202) {
			t.Fatalf("%s: request file does not match the answer", what)
		}
	}
	want("missing header", post("/api/power/restart", ""), 403)
	rt.snap = runtime.Snapshot{Updated: time.Now(), Progress: runtime.Progress{Stage: "downloading"}}
	want("app job", post("/api/power/shutdown", "1"), 409)
	for _, path := range []string{"/api/update", "/api/update/rollback"} {
		if got := post(path, "1"); got != 409 {
			t.Fatalf("%s during an app job: %d", path, got)
		}
	}
	rt.snap.Progress.Stage = "done"
	storageBusy = true
	want("storage job", post("/api/power/restart", "1"), 409)
	for _, path := range []string{"/api/update", "/api/update/rollback"} {
		if got := post(path, "1"); got != 409 {
			t.Fatalf("%s while disks are formatted: %d", path, got)
		}
	}
	storageBusy = false
	if err := os.WriteFile(p.Request, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	want("update", post("/api/power/restart", "1"), 409)
	started := false
	res := httptest.NewRecorder()
	s.Steady(func(http.ResponseWriter, *http.Request) { started = true })(res, httptest.NewRequest("POST", "/api/storage/create", nil))
	if res.Code != 409 || started {
		t.Fatalf("storage change during an update: %d", res.Code)
	}
	os.Remove(p.Request)
	want("unknown action", post("/api/power/halt", "1"), 404)
	for _, action := range []string{"restart", "shutdown"} {
		want(action, post("/api/power/"+action, "1"), 202)
		if b, err := os.ReadFile(p.Power); err != nil || string(b) != action {
			t.Fatalf("%s wrote %q, %v", action, b, err)
		}
		if got := post("/api/power/restart", "1"); got != 409 {
			t.Fatalf("second request: %d", got)
		}
		if got := post("/api/update/rollback", "1"); got != 409 {
			t.Fatalf("rollback during %s: %d", action, got)
		}
		// The helper removes the request first. Nothing new may start in that moment.
		os.Remove(p.Power)
		want("second tab", post("/api/power/shutdown", "1"), 409)
		if got := post("/api/apps/notes/install", "1"); got != 409 {
			t.Fatalf("app install during %s: %d", action, got)
		}
		s.powerAt = time.Now().Add(-3 * time.Minute)
	}
	rt.snap = runtime.Snapshot{Updated: time.Now().Add(-time.Hour), Progress: runtime.Progress{Stage: "downloading"}}
	want("abandoned app job", post("/api/power/restart", "1"), 202)
	if left, _ := filepath.Glob(filepath.Join(dir, ".power-*")); len(left) != 0 {
		t.Fatal("temporary request left behind")
	}
}
