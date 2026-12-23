package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Init applies the shipped preseed once. The selected source is persisted before
// creating the pool, so a missing disk after reboot never switches to the root disk.
func Init(p Paths) error {
	if os.Geteuid() != 0 {
		return errors.New("App initialization requires root.")
	}
	lock, err := lockWorker(p, true)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := os.Remove(p.Ready); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	selection := filepath.Join(p.Private, "incus-pool")
	b, err := os.ReadFile(selection)
	pool := strings.TrimSpace(string(b))
	// The file is written before anything is made, so finding it means an earlier
	// start got this far. Older versions could leave it empty after a power cut.
	resumed := err == nil
	if errors.Is(err, os.ErrNotExist) || err == nil && pool == "" {
		pool, err = choosePool(p, "")
		if err != nil {
			return err
		}
		if err := atomicFile(selection, []byte(pool+"\n"), 0o600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	base, err := poolBase(p, pool)
	if err != nil {
		return err
	}
	source := filepath.Join(base, ".jeneros", "incus")
	if err := safeDir(source, 0o700); err != nil {
		return err
	}
	// Unprivileged containers run as a mapped root that must traverse the pool
	// path to reach their rootfs, like Incus's own 0711 storage-pools directory.
	// Set it explicitly: the unit's umask strips bits at creation, and older
	// boxes created both directories as 0700.
	for _, dir := range []string{filepath.Dir(source), source} {
		if err := os.Chmod(dir, 0o711); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c := newClient(p.Socket)
	marker := filepath.Join(p.Private, "incus-initialized")
	if _, err := os.Stat(marker); err == nil {
		var existing struct {
			Config map[string]string `json:"config"`
		}
		if err := c.call(ctx, "GET", "/1.0/storage-pools/jeneros", nil, &existing); err != nil {
			return err
		}
		if existing.Config["source"] != source {
			return errors.New("The app engine storage has changed. Check its saved source.")
		}
		return os.WriteFile(p.Ready, []byte("ready\n"), 0o644)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := checkUnused(ctx, c, source, resumed); err != nil {
		return err
	}
	preseed, err := os.ReadFile("/usr/lib/jeneros/incus-preseed.json")
	if err != nil {
		return err
	}
	var config struct {
		Config       map[string]string `json:"config"`
		Networks     []map[string]any  `json:"networks"`
		StoragePools []map[string]any  `json:"storage_pools"`
		Profiles     []map[string]any  `json:"profiles"`
	}
	if err := json.Unmarshal(preseed, &config); err != nil {
		return err
	}
	if len(config.StoragePools) != 1 {
		return errors.New("Invalid app engine preseed.")
	}
	config.StoragePools[0]["config"] = map[string]string{"source": source}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	// The unit's ProtectHome makes /root read-only, and the incus client writes
	// its config directory on start. Give it a private one that is removed after.
	clientConf, err := os.MkdirTemp("", "incus-client-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(clientConf)
	// JSON is valid YAML. A fixed executable and fixed argv receive stdin only.
	cmd := exec.CommandContext(ctx, "/usr/bin/incus", "admin", "init", "--preseed")
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin", "HOME=" + clientConf, "INCUS_CONF=" + clientConf, "LC_ALL=C"}
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		// The preseed holds no secrets, so Incus's own reason is safe to log.
		reason := strings.TrimSpace(stderr.String())
		if len(reason) > 300 {
			reason = reason[:300]
		}
		log.Printf("incus admin init failed: %v: %s", err, reason)
		return errors.New("Could not prepare the app engine. Check Incus and storage.")
	}
	if err := atomicFile(marker, []byte("initialized\n"), 0o600); err != nil {
		return err
	}
	return os.WriteFile(p.Ready, []byte("ready\n"), 0o644)
}

// checkUnused refuses an app engine that someone else set up. After a first start
// that was cut short (resumed), it accepts what that start had already made, and
// the preseed runs again.
func checkUnused(ctx context.Context, c *client, source string, resumed bool) error {
	for _, path := range []string{"/1.0/storage-pools/jeneros", "/1.0/networks/incusbr0"} {
		var found struct {
			Config map[string]string `json:"config"`
		}
		err := c.call(ctx, "GET", path, nil, &found)
		if missing(err) {
			continue
		}
		if err != nil {
			return err
		}
		pool := strings.Contains(path, "storage-pools")
		if !resumed || pool && found.Config["source"] != source {
			return errors.New("The app engine already has storage or a bridge. Review it before initializing JenerOS apps.")
		}
	}
	return nil
}
