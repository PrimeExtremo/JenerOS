package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All disk/command operations are fake. These tests need neither root nor disks.
func TestWorker(t *testing.T) {
	for _, scenario := range []string{"success", "disk-changed", "signature", "format-failed"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			p := Paths{Request: filepath.Join(dir, "request"), Status: filepath.Join(dir, "status.json"), SetupDone: filepath.Join(dir, "done"), Pools: filepath.Join(dir, "pools"), Records: filepath.Join(dir, "records"), Units: filepath.Join(dir, "units")}
			if err := os.Mkdir(p.Units, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p.SetupDone, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			job := Job{Request: requestFor("raid1", 2), ID: strings.Repeat("a", 32)}
			if err := atomicJSON(p.Request, job); err != nil {
				t.Fatal(err)
			}
			var commands []string
			var uuid string
			var prepared string
			discoveries := 0
			ops := workerOps{
				prepare: func(path string) error {
					prepared = path
					return nil
				},
				discover: func(context.Context, Paths) ([]Disk, error) {
					discoveries++
					disks := testDisks()
					if scenario == "disk-changed" && discoveries > 1 {
						disks[0].Identity = "replacement"
					}
					return disks, nil
				},
				blank: func(context.Context, string) error {
					if scenario == "signature" {
						return errors.New("Disk contains data")
					}
					return nil
				},
				run: func(_ context.Context, program string, args ...string) ([]byte, error) {
					commands = append(commands, program+" "+strings.Join(args, " "))
					switch program {
					case "systemd-escape":
						return []byte("fixture.mount\n"), nil
					case "blkid":
						return []byte(uuid + "\n"), nil
					case "mkfs.btrfs":
						pool, err := unfinished(p, job.Name)
						if uuid = pool.UUID; err != nil || uuid == "" {
							t.Fatal("formatted before the filesystem ID was on record", err)
						}
						if scenario == "format-failed" {
							return nil, errors.New("format failed")
						}
					}
					return nil, nil
				},
			}
			err := apply(p, ops)
			if (err == nil) != (scenario == "success") {
				t.Fatalf("unexpected worker result: %v", err)
			}
			if _, err := os.Stat(p.Request); !os.IsNotExist(err) {
				t.Fatal("request was not consumed")
			}
			info, err := Read(p)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "success" {
				if info.Status.State != "done" || info.Status.Percent != 100 {
					t.Fatalf("unexpected status: %+v", info.Status)
				}
				joined := strings.Join(commands, "\n")
				if prepared != filepath.Join(p.Pools, job.Name) || !strings.Contains(joined, "systemctl try-restart jeneros-files.service") {
					t.Fatal("Files did not get the new pool")
				}
				if !strings.Contains(joined, "mkfs.btrfs -d raid1 -m raid1 -L family-files -U "+uuid+" /dev/sdb /dev/sdc") {
					t.Fatal(joined)
				}
				if discoveries != 4 || strings.Count(joined, "wipefs --all") != 2 {
					t.Fatal("missing fresh disk checks")
				}
				unit, err := os.ReadFile(filepath.Join(p.Units, "fixture.mount"))
				if err != nil || !strings.Contains(string(unit), "What=/dev/disk/by-uuid/"+uuid+"\n") || !strings.Contains(string(unit), "Options=nosuid,nodev\n") || !strings.Contains(string(unit), "WantedBy=local-fs.target") {
					t.Fatal("persistent UUID mount missing", err)
				}
				for _, folder := range []string{"Photos", "Files", "Media", "Backups", ".jeneros"} {
					if _, err := os.Stat(filepath.Join(p.Pools, job.Name, folder)); err != nil {
						t.Fatal(err)
					}
				}
			} else {
				if info.Status.State != "failed" {
					t.Fatalf("unexpected status: %+v", info.Status)
				}
				// Only a failure after disk work began keeps the name reserved.
				_, recordErr := os.Stat(filepath.Join(p.Records, job.Name+".json"))
				_, dirErr := os.Stat(filepath.Join(p.Pools, job.Name))
				if kept := scenario == "format-failed"; os.IsNotExist(recordErr) == kept || os.IsNotExist(dirErr) == kept {
					t.Fatalf("name reservation: record %v, folder %v", recordErr, dirErr)
				}
				for _, command := range commands {
					if scenario != "format-failed" && (strings.HasPrefix(command, "wipefs ") || strings.HasPrefix(command, "mkfs.btrfs ")) {
						t.Fatal("unsafe command: " + command)
					}
					if strings.HasPrefix(command, "systemctl start") {
						t.Fatal("mounted a failed pool")
					}
				}
			}
		})
	}
}

// A name that is already taken must never lose its record or its folder.
func TestWorkerKeepsExisting(t *testing.T) {
	for _, taken := range []string{"record", "folder"} {
		t.Run(taken, func(t *testing.T) {
			dir := t.TempDir()
			p := Paths{Request: filepath.Join(dir, "request"), Status: filepath.Join(dir, "status.json"), SetupDone: filepath.Join(dir, "done"), Pools: filepath.Join(dir, "pools"), Records: filepath.Join(dir, "records"), Units: filepath.Join(dir, "units")}
			job := Job{Request: requestFor("raid1", 2), ID: strings.Repeat("a", 32)}
			keep := filepath.Join(p.Records, job.Name+".json")
			if taken == "folder" {
				keep = filepath.Join(p.Pools, job.Name, "family.txt")
			}
			for _, d := range []string{p.Units, p.Records, filepath.Dir(keep)} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range []string{p.SetupDone, keep} {
				if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := atomicJSON(p.Request, job); err != nil {
				t.Fatal(err)
			}
			ops := workerOps{
				discover: func(context.Context, Paths) ([]Disk, error) { return testDisks(), nil },
				blank:    func(context.Context, string) error { return nil },
				run: func(_ context.Context, program string, args ...string) ([]byte, error) {
					if program == "wipefs" || program == "mkfs.btrfs" {
						t.Fatal("touched a disk for a taken name")
					}
					return []byte("fixture.mount\n"), nil
				},
			}
			if err := apply(p, ops); err == nil {
				t.Fatal("a taken name was accepted")
			}
			if b, err := os.ReadFile(keep); err != nil || string(b) != "{}" {
				t.Fatalf("existing %s changed: %q %v", taken, b, err)
			}
		})
	}
}

// Clearing may only wipe disks that carry the unfinished creation's own ID.
func TestClearUnfinished(t *testing.T) {
	const own = "12345678-abcd-4bcd-8bcd-123456789abc"
	for _, tc := range []struct {
		name, state, uuid, file string
		stopFails, unit         bool
		startFails, unmounted   bool
		missing, unreadable     bool
		ok                      bool
		wiped                   string
	}{
		{name: "after format", state: "incomplete", uuid: own, unit: true, ok: true, wiped: "/dev/sdc"},
		{name: "before the mount", state: "incomplete", uuid: own, ok: true, wiped: "/dev/sdc"},
		{name: "older record without an ID", state: "incomplete", ok: true},
		{name: "holds a file", state: "incomplete", uuid: own, unit: true, file: "Photos/family.jpg"},
		{name: "unknown folder", state: "incomplete", uuid: own, unit: true, file: "Other/x"},
		{name: "still in use", state: "incomplete", uuid: own, unit: true, stopFails: true},
		{name: "cannot be opened", state: "incomplete", uuid: own, unit: true, startFails: true},
		{name: "start lied", state: "incomplete", uuid: own, unit: true, unmounted: true},
		{name: "cut off while clearing", state: "clearing", uuid: own, unit: true, startFails: true, ok: true, wiped: "/dev/sdc"},
		{name: "a chosen disk is unplugged", state: "incomplete", uuid: own, missing: true},
		{name: "a chosen disk is unreadable", state: "incomplete", uuid: own, unreadable: true},
		{name: "ready", state: "ready", uuid: own, unit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := Paths{Request: filepath.Join(dir, "request"), Status: filepath.Join(dir, "status.json"), SetupDone: filepath.Join(dir, "done"), Helper: filepath.Join(dir, "done"), Pools: filepath.Join(dir, "pools"), Records: filepath.Join(dir, "records"), Units: filepath.Join(dir, "units")}
			pool := Pool{Name: "files", Profile: "raid1", UUID: tc.uuid, Path: filepath.Join(p.Pools, "files"), State: tc.state, Members: []Member{{"Disk", "C", 9}, {"Disk", "D", 9}}}
			for _, d := range []string{p.Units, p.Records, filepath.Join(pool.Path, filepath.Dir(tc.file))} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			record, unit := filepath.Join(p.Records, "files.json"), filepath.Join(p.Units, "fixture.mount")
			files := []string{p.SetupDone}
			if tc.unit {
				files = append(files, unit)
			}
			if tc.file != "" {
				files = append(files, filepath.Join(pool.Path, tc.file))
			}
			for _, f := range files {
				if err := os.WriteFile(f, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := atomicJSON(record, pool); err != nil {
				t.Fatal(err)
			}
			if _, err := QueueClear(p, "files"); (err == nil) != (tc.state != "ready") {
				t.Fatalf("queue: %v", err)
			}
			// The worker checks again, whatever the request says.
			if err := atomicJSON(p.Request, Job{Request: Request{Name: "files"}, ID: strings.Repeat("a", 32), Clear: true}); err != nil {
				t.Fatal(err)
			}
			wiped := ""
			ops := workerOps{
				blank:   func(context.Context, string) error { return nil },
				mounted: func(string) (bool, error) { return !tc.unmounted, nil },
				discover: func(context.Context, Paths) ([]Disk, error) {
					disks := []Disk{{Path: "/dev/sda", System: true}, {Path: "/dev/sdb"}, {Path: "/dev/sdc", Model: "Disk", Serial: "C", Size: 9}, {Path: "/dev/sdd", Model: "Disk", Serial: "D", Size: 9}}
					if tc.missing {
						disks = disks[:3]
					}
					return disks, nil
				},
				run: func(_ context.Context, program string, args ...string) ([]byte, error) {
					last := args[len(args)-1]
					switch {
					case program == "systemd-escape":
						return []byte("fixture.mount\n"), nil
					case program == "blkid" && last == "/dev/sdd":
						if tc.unreadable {
							return nil, errors.New("input/output error")
						}
						return nil, fmt.Errorf("blkid failed: %w", exitCode(2))
					case program == "blkid" && last == "/dev/sdb":
						return []byte("99999999-abcd-4bcd-8bcd-123456789abc\n"), nil
					case program == "blkid": // the system disk too, to prove it is skipped
						return []byte(own + "\n"), nil
					case program == "wipefs":
						if _, err := os.Stat(pool.Path); !os.IsNotExist(err) {
							t.Fatal("wiped before the folder was gone")
						}
						wiped += last
					case program == "systemctl" && args[0] == "stop" && tc.stopFails:
						return nil, errors.New("busy")
					case program == "systemctl" && args[0] == "start" && tc.startFails:
						return nil, errors.New("mount failed")
					}
					return nil, nil
				},
			}
			if err := apply(p, ops); (err == nil) != tc.ok {
				t.Fatalf("result: %v", err)
			}
			if wiped != tc.wiped {
				t.Fatalf("wiped %q, want %q", wiped, tc.wiped)
			}
			for _, f := range []string{record, unit} {
				if _, err := os.Stat(f); os.IsNotExist(err) != (tc.ok || f == unit && !tc.unit) {
					t.Fatalf("%s: %v", f, err)
				}
			}
			if tc.file != "" {
				if _, err := os.Stat(filepath.Join(pool.Path, tc.file)); err != nil {
					t.Fatal("a file was lost", err)
				}
			}
			info, err := Read(p)
			if err != nil || info.Requested || (info.Status.State == "done") != tc.ok {
				t.Fatalf("status %+v %v", info, err)
			}
			if tc.ok {
				if err := idle(p); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

type exitCode int

func (e exitCode) Error() string { return "exit" }
func (e exitCode) ExitCode() int { return int(e) }

func TestDisconnectedPool(t *testing.T) {
	p := Paths{Records: t.TempDir(), Pools: "/nowhere"}
	for name, state := range map[string]string{"files": "ready", "half": "incomplete"} {
		if err := atomicJSON(filepath.Join(p.Records, name+".json"), Pool{Name: name, Path: "/nowhere/" + name, State: state}); err != nil {
			t.Fatal(err)
		}
	}
	pools, err := readPools(p)
	if err != nil || len(pools) != 2 || pools[0].State != "disconnected" || pools[1].State != "incomplete" {
		t.Fatalf("%+v %v", pools, err)
	}
}
