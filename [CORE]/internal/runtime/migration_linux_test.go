package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/PrimeExtremo/JenerOS/core/internal/catalog"
)

func TestRestoreApp(t *testing.T) {
	for _, mode := range []string{"running", "stopped", "health", "patch", "foreign", "unsafe"} {
		t.Run(mode, func(t *testing.T) {
			p := testPaths(t)
			rec := testRecord(t, p)
			service := rec.Manifest.Services[0]
			service.Name = "db"
			rec.Manifest.Services = append(rec.Manifest.Services[:1], service)
			rec.Manifest.Services[1].Name = "web"
			rec.Manifest.Services[0].Name = "db"
			rec.Hosts["db"], rec.Hosts["web"] = "db", "web"
			run := mode != "stopped"
			if !run {
				rec.State = "stopped"
			}
			status := map[string]string{}
			config := map[string]map[string]string{}
			devices := map[string]map[string]string{}
			for _, m := range service.Mounts {
				devices[m.Path] = map[string]string{"type": "disk", "path": m.Path, "source": "/shared", "shift": "true"}
			}
			if mode == "unsafe" {
				devices["extra"] = map[string]string{"type": "disk", "path": "/other", "source": "/other"}
			}
			for _, name := range []string{"db", "web"} {
				status[name] = "Stopped"
				if run {
					status[name] = "Running"
				}
				config[name] = map[string]string{"user.jeneros.app": "tv", "limits.processes": "512"}
			}
			if mode == "foreign" {
				config["web"]["user.jeneros.app"] = "other"
			}
			var events []string
			c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
				name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/1.0/instances/"), "/state")
				if r.URL.Query().Get("project") != "jener-tv" || config[name] == nil {
					t.Error(r.URL)
					return
				}
				meta := map[string]any{"status": status[name], "config": config[name], "expanded_devices": devices}
				switch r.Method {
				case "GET":
				case "PUT":
					var body struct{ Action string }
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					events = append(events, body.Action+name)
					status[name] = map[string]string{"start": "Running", "stop": "Stopped"}[body.Action]
				case "PATCH":
					var body struct{ Config map[string]string }
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Config) != 2 || status[name] != "Stopped" {
						t.Error("invalid patch")
					}
					events = append(events, "patch"+name)
					for k, v := range body.Config {
						config[name][k] = v
					}
					if mode == "patch" && name == "web" && body.Config["limits.processes"] == "4096" {
						w.WriteHeader(500)
					}
				default:
					t.Error(r.Method)
				}
				json.NewEncoder(w).Encode(map[string]any{"type": "sync", "metadata": meta})
			})
			w := worker{p: p, c: c, health: func(_ context.Context, host string, _ catalog.Health) error {
				events = append(events, "check"+host)
				if mode == "health" && host == "web" && config[host]["limits.processes"] == "4096" {
					return errors.New("not ready")
				}
				return nil
			}}
			err := w.restoreApp(context.Background(), &rec, run)
			got := strings.Join(events, " ")
			if mode == "foreign" {
				if err == nil || got != "" {
					t.Fatal(err, got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if mode == "health" || mode == "patch" || mode == "unsafe" {
				for name, cfg := range config {
					if cfg["security.idmap.isolated"] != "" || cfg["limits.processes"] != "512" || status[name] != "Running" || rec.Message != migrationWarning {
						t.Fatal(name, cfg, got, rec.Message)
					}
				}
				if !strings.HasSuffix(got, "checkweb") || (mode == "unsafe" && got != "checkdb checkweb") {
					t.Fatal(got)
				}
				return
			}
			want := "patchdb patchweb"
			if run {
				want = "stopweb stopdb " + want + " startdb checkdb startweb checkweb"
			}
			if got != want {
				t.Fatal(got)
			}
			events = nil
			if err := w.restoreApp(context.Background(), &rec, run); err != nil || len(events) != map[bool]int{true: 2}[run] {
				t.Fatal(err, events)
			}
		})
	}
}
