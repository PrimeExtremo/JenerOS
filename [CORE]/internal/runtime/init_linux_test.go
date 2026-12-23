package runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckUnused(t *testing.T) {
	for _, tc := range []struct {
		name          string
		pool          string // source of an existing pool, or none
		bridge        bool
		resumed, want bool
	}{
		{"fresh", "", false, false, true},
		{"someone else's pool", "/other", false, false, false},
		{"someone else's bridge", "", true, false, false},
		{"cut after the bridge", "", true, true, true},
		{"cut after the pool", "/ours", true, true, true},
		{"cut, but another pool", "/other", true, true, false},
	} {
		c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
			config := map[string]string{}
			found := tc.bridge
			if r.URL.Path == "/1.0/storage-pools/jeneros" {
				config["source"], found = tc.pool, tc.pool != ""
			}
			if !found {
				w.WriteHeader(404)
				json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": "not found", "error_code": 404})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"type": "sync", "metadata": map[string]any{"config": config}})
		})
		if err := checkUnused(context.Background(), c, "/ours", tc.resumed); (err == nil) != tc.want {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

func TestAtomicFileReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "incus-pool")
	for _, text := range []string{"system\n", "other\n"} {
		if err := atomicFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != text {
			t.Fatalf("read %q, %v", b, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".apps-*")); len(left) != 0 {
		t.Fatal("temporary file left behind")
	}
}
