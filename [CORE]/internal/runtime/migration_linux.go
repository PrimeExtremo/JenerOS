package runtime

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

const migrationWarning = "We couldn't update this app's safety settings. It still uses its previous settings. Try Start again later."

// Shifted host directories (our installer default) and shifted custom
// volumes use per-mount mappings even when services share a source.
// Never toggle shifting or rewrite ownership on populated storage.
func (w *worker) shiftedDisk(ctx context.Context, id string, disk map[string]string) bool {
	if disk["pool"] == "" {
		return disk["shift"] == "true" && strings.HasPrefix(disk["source"], "/")
	}
	source := strings.TrimPrefix(disk["source"], "custom/")
	if source == "" || source == "." || source == ".." || strings.Contains(source, "/") {
		return false
	}
	path := "/1.0/storage-pools/" + url.PathEscape(disk["pool"]) + "/volumes/custom/" + url.PathEscape(source) + "?project=" + project(id)
	var volume struct {
		Config map[string]string `json:"config"`
	}
	return w.c.call(ctx, "GET", path, nil, &volume) == nil && volume.Config["security.shifted"] == "true"
}

func (w *worker) restoreApp(ctx context.Context, rec *record, run bool) error {
	if !rec.OwnProject || !rec.OwnNetwork {
		return errors.New("This app install is incomplete.")
	}
	id := rec.Manifest.ID
	type change struct {
		path string
		old  map[string]string
	}
	var changes []change
	safe := true
	for _, service := range rec.Manifest.Services {
		path := instancePath(id, service.Name)
		var inst struct {
			Config  map[string]string            `json:"config"`
			Devices map[string]map[string]string `json:"expanded_devices"`
		}
		if err := w.c.call(ctx, "GET", path, nil, &inst); err != nil {
			return errors.New("Could not check this app's safety settings. Try Start again.")
		}
		if inst.Config["user.jeneros.app"] != id {
			return errors.New("Could not confirm that every part belongs to this app. Nothing was changed.")
		}
		isolated, limit := inst.Config["security.idmap.isolated"], inst.Config["limits.processes"]
		if isolated == "true" && limit == "4096" {
			continue
		}
		if isolated != "true" {
			found := map[string]bool{}
			for _, disk := range inst.Devices {
				if disk["type"] == "disk" && disk["path"] != "/" {
					found[disk["path"]] = true
					if !w.shiftedDisk(ctx, id, disk) {
						safe = false
					}
				}
			}
			for _, mount := range service.Mounts {
				if !found[mount.Path] {
					safe = false
				}
			}
		}
		changes = append(changes, change{path, map[string]string{
			"security.idmap.isolated": isolated, "limits.processes": limit,
		}})
	}

	rec.Message = ""
	start := func(ctx context.Context) error {
		if run {
			return w.start(ctx, *rec)
		}
		return nil
	}
	if len(changes) == 0 && safe {
		return start(ctx)
	}
	patch := func(ctx context.Context, path string, config map[string]string) error {
		return w.c.call(ctx, "PATCH", path, map[string]any{"config": config}, nil)
	}
	attempted := 0
	if safe && w.stop(ctx, *rec) == nil {
		for _, c := range changes {
			attempted++ // A failed operation may already have applied.
			if err := patch(ctx, c.path, map[string]string{"security.idmap.isolated": "true", "limits.processes": "4096"}); err != nil {
				break
			}
			if attempted == len(changes) && start(ctx) == nil {
				return nil
			}
		}
	}

	// Allow recovery after a health timeout. Empty PATCH values clear
	// absent keys without replaying Incus-managed volatile IDs.
	recovery, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if attempted > 0 {
		if err := w.stop(recovery, *rec); err != nil {
			return errors.New("Could not stop the app to restore its previous safety settings. Check the app before retrying.")
		}
		var rollback error
		for i := attempted - 1; i >= 0; i-- {
			c := changes[i]
			rollback = errors.Join(rollback, patch(recovery, c.path, c.old))
		}
		if rollback != nil {
			return errors.New("Could not restore all previous safety settings. The app was left stopped.")
		}
	}
	rec.Message = migrationWarning
	if err := start(recovery); err != nil {
		return errors.Join(errors.New(migrationWarning), err)
	}
	return nil
}
