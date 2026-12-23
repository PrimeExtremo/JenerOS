package storage

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/PrimeExtremo/JenerOS/core/internal/filedirs"
)

func atomicJSON(path string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".storage-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

// A new or renamed file survives a power cut only once its folder is on disk.
func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func mountedIn(mounts, path string) bool {
	for _, line := range strings.Split(mounts, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 5 && fields[4] == path && strings.Contains(line, " - btrfs ") {
			return true
		}
	}
	return false
}

func isMounted(path string) (bool, error) {
	b, err := os.ReadFile("/proc/self/mountinfo")
	return mountedIn(string(b), path), err
}

// readPools counts only mounted filesystems. An unmounted directory must never
// look like a healthy pool by reporting the system disk's free space.
func readPools(p Paths) ([]Pool, error) {
	pools := []Pool{}
	entries, err := os.ReadDir(p.Records)
	if errors.Is(err, os.ErrNotExist) {
		return pools, nil
	}
	if err != nil {
		return nil, err
	}
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(p.Records, e.Name()))
		if err != nil {
			return nil, err
		}
		var pool Pool
		if err := json.Unmarshal(b, &pool); err != nil {
			return nil, err
		}
		if !namePattern.MatchString(pool.Name) || pool.Path != filepath.Join(p.Pools, pool.Name) {
			return nil, errors.New("Invalid storage record")
		}
		pool.Mounted = mountedIn(string(mounts), pool.Path)
		if pool.Mounted {
			var stat syscall.Statfs_t
			if err := syscall.Statfs(pool.Path, &stat); err != nil {
				return nil, err
			}
			pool.Total, pool.Free = stat.Blocks*uint64(stat.Bsize), stat.Bavail*uint64(stat.Bsize)
		} else if pool.State == "ready" {
			// The record is fine, but a disk is unplugged or did not start.
			pool.State = "disconnected"
		}
		pools = append(pools, pool)
	}
	return pools, nil
}

// Pools returns recorded pools with their current mount state for app workers.
func Pools(p Paths) ([]Pool, error) { return readPools(p) }

// Apply is called only by the root oneshot, outside jenerd's mount namespace.
// Requests stay present until a terminal status is published. A root-owned flock
// serializes workers; O_EXCL pool reservations survive a crash/reboot and prevent
// automatic retries from overwriting a partly-created filesystem.
type workerOps struct {
	run      func(context.Context, string, ...string) ([]byte, error)
	discover func(context.Context, Paths) ([]Disk, error)
	blank    func(context.Context, string) error
	prepare  func(string) error
	mounted  func(string) (bool, error)
}

func Apply(p Paths) error {
	if os.Geteuid() != 0 {
		return errors.New("Storage worker requires root.")
	}
	return apply(p, workerOps{Run, Discover, blankDevice, filedirs.Prepare, isMounted})
}

func apply(p Paths, ops workerOps) (err error) {
	if err := os.MkdirAll(filepath.Dir(p.Status), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(p.Status), "worker.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return ErrBusy
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	var job Job
	status := Status{State: "working", Message: "Checking your disks…"}
	defer func() {
		if err != nil {
			status.State, status.Message = "failed", "Storage could not be created. "+err.Error()+" Check the disks before trying again."
			if job.Clear {
				status.Message = "The unfinished storage could not be cleared. " + err.Error()
			}
			err = errors.Join(err, atomicJSON(p.Status, status))
		}
		// Consume even rejected requests so the path unit cannot spin forever.
		if e := os.Remove(p.Request); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}()
	f, err := os.OpenFile(p.Request, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > 16384 {
		f.Close()
		return errors.New("Invalid storage request file.")
	}
	err = Decode(f, &job)
	f.Close()
	if err != nil {
		return err
	}
	status.ID, status.Name = job.ID, job.Name
	if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(job.ID) {
		return errors.New("Invalid storage request ID.")
	}
	if _, err := os.Stat(p.SetupDone); err != nil {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	if err := atomicJSON(p.Status, status); err != nil {
		return err
	}
	if _, err := ops.run(ctx, "udevadm", "settle", "--timeout=10"); err != nil {
		return err
	}
	if job.Clear {
		if err := clearUnfinished(ctx, p, job.Name, ops); err != nil {
			return err
		}
		status.State, status.Message, status.Percent = "done", "The unfinished storage is cleared. You can use its name and disks again.", 100
		return atomicJSON(p.Status, status)
	}
	disks, err := ops.discover(ctx, p)
	if err != nil {
		return err
	}
	if err := Validate(job.Request, disks); err != nil {
		return err
	}
	for _, path := range job.Disks {
		if err := ops.blank(ctx, path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(p.Pools, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(p.Records, 0o755); err != nil {
		return err
	}
	// The ID is on record before any disk is formatted, so an interrupted
	// creation can later be cleared from exactly the disks it formatted.
	id, err := newUUID()
	if err != nil {
		return err
	}
	pool := Pool{Name: job.Name, Profile: job.Profile, UUID: id, Path: filepath.Join(p.Pools, job.Name), State: "incomplete"}
	for _, path := range job.Disks {
		for _, d := range disks {
			if d.Path == path {
				pool.Members = append(pool.Members, Member{d.Model, d.Serial, d.Size})
			}
		}
	}
	unitName, err := mountUnit(ctx, pool.Path, ops)
	if err != nil {
		return err
	}
	unitPath := filepath.Join(p.Units, unitName)
	if _, err := os.Lstat(unitPath); !errors.Is(err, os.ErrNotExist) {
		return errors.New("A mount with that name already exists.")
	}
	recordPath := filepath.Join(p.Records, job.Name+".json")
	reservation, err := os.CreateTemp(p.Records, ".reservation-*")
	if err != nil {
		return err
	}
	if err := reservation.Close(); err != nil {
		return err
	}
	defer os.Remove(reservation.Name())
	if err := atomicJSON(reservation.Name(), pool); err != nil {
		return err
	}
	if err := os.Link(reservation.Name(), recordPath); err != nil {
		return errors.New("That storage name is already in use.")
	}
	// Until a disk command runs, a failure must not use up the name. Afterwards
	// the record stays, so an interrupted disk change is never forgotten.
	touched, madeDir := false, false
	defer func() {
		if err == nil || touched {
			return
		}
		if madeDir {
			err = errors.Join(err, os.Remove(pool.Path))
		}
		err = errors.Join(err, os.Remove(recordPath))
	}()
	if err := os.Mkdir(pool.Path, 0o755); err != nil {
		return err
	}
	madeDir = true
	for _, path := range job.Disks {
		// Refresh the whole selection immediately before each destructive command.
		disks, err := ops.discover(ctx, p)
		if err != nil {
			return err
		}
		if err := Validate(job.Request, disks); err != nil {
			return err
		}
		if err := ops.blank(ctx, path); err != nil {
			return err
		}
		status.Message, status.Percent = "Preparing your empty disks…", 15
		if err := atomicJSON(p.Status, status); err != nil {
			return err
		}
		touched = true
		if _, err := ops.run(ctx, "wipefs", "--all", path); err != nil {
			return err
		}
	}
	// No --force: mkfs retains its own mounted-device and signature safeguards.
	disks, err = ops.discover(ctx, p)
	if err != nil {
		return err
	}
	if err := Validate(job.Request, disks); err != nil {
		return err
	}
	for _, path := range job.Disks {
		if err := ops.blank(ctx, path); err != nil {
			return err
		}
	}
	status.Message, status.Percent = "Making a home for your files…", 35
	if err := atomicJSON(p.Status, status); err != nil {
		return err
	}
	args := append([]string{"-d", job.Profile, "-m", job.Profile, "-L", job.Name, "-U", pool.UUID}, job.Disks...)
	if _, err := ops.run(ctx, "mkfs.btrfs", args...); err != nil {
		return err
	}
	uuid, err := ops.run(ctx, "blkid", "-p", "-s", "UUID", "-o", "value", job.Disks[0])
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(uuid)) != pool.UUID {
		return errors.New("Could not identify the new filesystem.")
	}
	status.Message, status.Percent = "Connecting your storage…", 75
	if err := atomicJSON(p.Status, status); err != nil {
		return err
	}
	unit := fmt.Sprintf("[Unit]\nDescription=JenerOS storage %s\nJobTimeoutSec=60s\n\n[Mount]\nWhat=/dev/disk/by-uuid/%s\nWhere=%s\nType=btrfs\nOptions=nosuid,nodev\nTimeoutSec=60s\n\n[Install]\nWantedBy=local-fs.target\n", job.Name, pool.UUID, pool.Path)
	u, err := os.OpenFile(unitPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = u.WriteString(unit)
	if err == nil {
		err = u.Sync()
	}
	if e := u.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err := syncDir(p.Units); err != nil {
		return err
	}
	if _, err := ops.run(ctx, "btrfs", append([]string{"device", "scan"}, job.Disks...)...); err != nil {
		return err
	}
	if _, err := ops.run(ctx, "udevadm", "settle", "--timeout=10"); err != nil {
		return err
	}
	if _, err := ops.run(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if _, err := ops.run(ctx, "systemctl", "enable", unitName); err != nil {
		return err
	}
	if _, err := ops.run(ctx, "systemctl", "start", unitName); err != nil {
		return err
	}
	for _, dir := range poolDirs {
		if err := os.Mkdir(filepath.Join(pool.Path, dir), 0o755); err != nil {
			return err
		}
	}
	// Publish only once the private folders have their final permissions.
	if err := ops.prepare(pool.Path); err != nil {
		return err
	}
	pool.State = "ready"
	if err := atomicJSON(recordPath, pool); err != nil {
		return err
	}
	status.State, status.Message, status.Percent = "done", "Your storage is ready.", 100
	if _, err := ops.run(ctx, "systemctl", "try-restart", "jeneros-files.service"); err != nil {
		status.Message = "Your storage is ready. Restart the box to see it in Files."
	}
	return atomicJSON(p.Status, status)
}

func newUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func mountUnit(ctx context.Context, path string, ops workerOps) (string, error) {
	b, err := ops.run(ctx, "systemd-escape", "--path", "--suffix=mount", path)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(b))
	if name == "" || filepath.Base(name) != name || !strings.HasSuffix(name, ".mount") {
		return "", errors.New("Invalid mount unit name.")
	}
	return name, nil
}

var poolDirs = []string{"Photos", "Files", "Media", "Backups", ".jeneros", ".trash"}

// onlyEmptyFolders accepts a missing folder, or one holding at most the empty
// folders that creation itself makes.
func onlyEmptyFolders(path string) error {
	entries, err := os.ReadDir(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || !slices.Contains(poolDirs, e.Name()) {
			return errors.New("It holds files, so nothing was changed.")
		}
		inside, err := os.ReadDir(filepath.Join(path, e.Name()))
		if err != nil {
			return err
		}
		if len(inside) != 0 {
			return errors.New("It holds files, so nothing was changed.")
		}
	}
	return nil
}

var errUnchecked = errors.New("It could not be opened to check that it is empty, so nothing was changed.")

// ownDisks finds the disks that carry this creation's filesystem ID. Every disk
// chosen back then must be here: one that comes back later would hold leftovers
// that nothing could clear any more.
func ownDisks(ctx context.Context, pool Pool, disks []Disk, ops workerOps) ([]string, error) {
	left := slices.Clone(disks)
	for _, m := range pool.Members {
		i := slices.IndexFunc(left, func(d Disk) bool { return !d.System && Member{d.Model, d.Serial, d.Size} == m })
		if i < 0 {
			return nil, fmt.Errorf("Connect the disk %s first. Nothing was changed.", strings.TrimSpace(m.Model+" "+m.Serial))
		}
		left = slices.Delete(left, i, i+1)
	}
	var own []string
	if pool.UUID == "" {
		return own, nil
	}
	for _, d := range disks {
		if d.System || !diskPattern.MatchString(d.Path) {
			continue
		}
		id, err := ops.run(ctx, "blkid", "-p", "-s", "UUID", "-o", "value", d.Path)
		var exit interface{ ExitCode() int }
		if errors.As(err, &exit) && exit.ExitCode() == 2 {
			continue // no filesystem on it
		}
		if err != nil {
			if slices.Contains(pool.Members, Member{d.Model, d.Serial, d.Size}) {
				return nil, errors.New("A disk could not be read. Nothing was changed.")
			}
			continue
		}
		if strings.TrimSpace(string(id)) == pool.UUID {
			own = append(own, d.Path)
		}
	}
	return own, nil
}

// clearUnfinished frees the name and disks of a creation that never became
// ready. Only a disk carrying this creation's own filesystem ID is wiped. The
// record goes last, so an interrupted cleanup can be run again.
func clearUnfinished(ctx context.Context, p Paths, name string, ops workerOps) error {
	pool, err := unfinished(p, name)
	if err != nil {
		return err
	}
	unitName, err := mountUnit(ctx, pool.Path, ops)
	if err != nil {
		return err
	}
	unitPath := filepath.Join(p.Units, unitName)
	_, err = os.Lstat(unitPath)
	hasUnit := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	disks, err := ops.discover(ctx, p)
	if err != nil {
		return err
	}
	own, err := ownDisks(ctx, pool, disks, ops)
	if err != nil {
		return err
	}
	// It may have been connected once, so look inside before wiping. A cleanup
	// that already looked and was cut off cannot connect it again.
	if hasUnit && len(own) > 0 && pool.State != "clearing" {
		if _, err := ops.run(ctx, "systemctl", "start", unitName); err != nil {
			return errUnchecked
		}
		if on, err := ops.mounted(pool.Path); err != nil || !on {
			return errUnchecked
		}
	}
	if err := onlyEmptyFolders(pool.Path); err != nil {
		return err
	}
	pool.State = "clearing"
	if err := atomicJSON(filepath.Join(p.Records, name+".json"), pool); err != nil {
		return err
	}
	if hasUnit {
		if _, err := ops.run(ctx, "systemctl", "stop", unitName); err != nil {
			return err
		}
	}
	// Never recursive: this fails if the filesystem is still mounted.
	if err := os.Remove(pool.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, path := range own {
		// No --force: wipefs refuses a disk that is in use.
		if _, err := ops.run(ctx, "wipefs", "--all", path); err != nil {
			return err
		}
		// The kernel may not know this disk, which is fine.
		_, _ = ops.run(ctx, "btrfs", "device", "scan", "--forget", path)
	}
	if hasUnit {
		if _, err := ops.run(ctx, "systemctl", "disable", unitName); err != nil {
			return err
		}
		if err := os.Remove(unitPath); err != nil {
			return err
		}
		if _, err := ops.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if _, err := ops.run(ctx, "udevadm", "settle", "--timeout=10"); err != nil {
		return err
	}
	return os.Remove(filepath.Join(p.Records, name+".json"))
}

func blankDevice(ctx context.Context, path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeDevice == 0 || st.Mode()&os.ModeCharDevice != 0 || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("Choose a real whole disk.")
	}
	b, err := Run(ctx, "wipefs", "--no-act", "--json", path)
	if err != nil {
		return err
	}
	var report struct {
		Signatures *[]json.RawMessage `json:"signatures"`
	}
	if err := json.Unmarshal(b, &report); err != nil {
		return err
	}
	if report.Signatures == nil || len(*report.Signatures) != 0 {
		return errors.New("A selected disk contains a filesystem or partition table.")
	}
	return nil
}
