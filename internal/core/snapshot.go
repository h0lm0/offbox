package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// SnapshotInfo describes an internal qcow2 snapshot on a VM overlay.
type SnapshotInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"vm-state-size"`
	DateSec     int64  `json:"date-sec"`
	DateNsec    int64  `json:"date-nsec"`
	VMClockSec  int64  `json:"vm-clock-sec"`
	VMClockNsec int64  `json:"vm-clock-nsec"`
	Date        string `json:"-"`
}

// SnapshotTagRe validates snapshot labels.
var SnapshotTagRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

type qemuInfoSnapshots struct {
	Snapshots []SnapshotInfo `json:"snapshots"`
}

// ListSnapshots returns the internal snapshots of a VM disk.
func ListSnapshots(name string) ([]SnapshotInfo, error) {
	if err := ensureInit(); err != nil {
		return nil, err
	}
	if _, err := LoadMeta(name); err != nil {
		return nil, err
	}
	disk := vmDisk(name)
	if _, err := os.Stat(disk); err != nil {
		return nil, fmt.Errorf("disk missing for VM %s: %s", name, disk)
	}
	res, err := RunCmd("qemu-img", []string{"info", "--output=json", disk}, RunOpts{Timeout: 30 * time.Second})
	if err != nil {
		return nil, resultError("qemu-img info", res, err)
	}
	var parsed qemuInfoSnapshots
	if err := json.Unmarshal([]byte(res.Stdout), &parsed); err != nil {
		return nil, fmt.Errorf("cannot parse qemu-img info for %s: %w", name, err)
	}
	for i := range parsed.Snapshots {
		if parsed.Snapshots[i].DateSec > 0 {
			t := time.Unix(parsed.Snapshots[i].DateSec, parsed.Snapshots[i].DateNsec).UTC()
			parsed.Snapshots[i].Date = t.Format(time.RFC3339)
		}
	}
	return parsed.Snapshots, nil
}

func requireStoppedForSnapshot(name, action string) error {
	st := DomainState(name)
	if st != "shut off" && st != "absent" {
		return fmt.Errorf("VM %s must be stopped to %s a snapshot (current state: %s)", name, action, st)
	}
	return nil
}

func findSnapshot(name, tag string) (bool, error) {
	snaps, err := ListSnapshots(name)
	if err != nil {
		return false, err
	}
	for _, s := range snaps {
		if s.Name == tag {
			return true, nil
		}
	}
	return false, nil
}

// CreateSnapshot creates an internal qcow2 snapshot (VM must be stopped).
func CreateSnapshot(name, tag string) error {
	if err := ensureInit(); err != nil {
		return err
	}
	if !SnapshotTagRe.MatchString(tag) {
		return errors.New("invalid snapshot tag (letters/digits/._- only, max 64 chars)")
	}
	if _, err := LoadMeta(name); err != nil {
		return err
	}
	if err := requireStoppedForSnapshot(name, "create"); err != nil {
		return err
	}
	exists, err := findSnapshot(name, tag)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("snapshot %q already exists on %s", tag, name)
	}
	res, err := RunCmd("qemu-img", []string{"snapshot", "-c", tag, vmDisk(name)}, RunOpts{Timeout: 120 * time.Second})
	if err != nil {
		return resultError("snapshot create", res, err)
	}
	return nil
}

// RestoreSnapshot applies an internal snapshot to the VM disk (VM stopped).
func RestoreSnapshot(name, tag string) error {
	if err := ensureInit(); err != nil {
		return err
	}
	if _, err := LoadMeta(name); err != nil {
		return err
	}
	if err := requireStoppedForSnapshot(name, "restore"); err != nil {
		return err
	}
	exists, err := findSnapshot(name, tag)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("snapshot %q not found on %s", tag, name)
	}
	res, err := RunCmd("qemu-img", []string{"snapshot", "-a", tag, vmDisk(name)}, RunOpts{Timeout: 120 * time.Second})
	if err != nil {
		return resultError("snapshot restore", res, err)
	}
	return nil
}

// DeleteSnapshot removes an internal snapshot (VM stopped).
func DeleteSnapshot(name, tag string) error {
	if err := ensureInit(); err != nil {
		return err
	}
	if _, err := LoadMeta(name); err != nil {
		return err
	}
	if err := requireStoppedForSnapshot(name, "delete"); err != nil {
		return err
	}
	exists, err := findSnapshot(name, tag)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("snapshot %q not found on %s", tag, name)
	}
	res, err := RunCmd("qemu-img", []string{"snapshot", "-d", tag, vmDisk(name)}, RunOpts{Timeout: 120 * time.Second})
	if err != nil {
		return resultError("snapshot delete", res, err)
	}
	return nil
}

// FormatSnapshotDate returns a compact date for snapshot listings.
func FormatSnapshotDate(s SnapshotInfo) string {
	if s.Date != "" {
		return s.Date
	}
	if s.DateSec <= 0 {
		return "-"
	}
	return time.Unix(s.DateSec, s.DateNsec).UTC().Format(time.RFC3339)
}

// SnapshotNames returns snapshot names for shell completion.
func SnapshotNames(name string) []string {
	snaps, err := ListSnapshots(name)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, s.Name)
	}
	return out
}

var _ = strings.TrimSpace
