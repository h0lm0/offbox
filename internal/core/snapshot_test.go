package core

import (
	"os"
	"os/exec"
	"testing"
)

func TestSnapshotLifecycle(t *testing.T) {
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skip("qemu-img not installed")
	}
	name := "snaptest"
	meta := Meta{Name: name, User: DefaultUser, Net: NetConfig{Mode: "allow"}, CPUs: 1, MemoryMiB: 1024, DiskGiB: 1}
	if err := os.MkdirAll(vmDir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SaveMeta(meta); err != nil {
		t.Fatal(err)
	}
	if res, err := RunCapture("qemu-img", "create", "-q", "-f", "qcow2", vmDisk(name), "64M"); err != nil {
		t.Fatalf("qemu-img create: %v: %s", err, res.Stderr)
	}
	if err := CreateSnapshot(name, "clean"); err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	snaps, err := ListSnapshots(name)
	if err != nil {
		t.Fatalf("ListSnapshots: %v", err)
	}
	if len(snaps) != 1 || snaps[0].Name != "clean" {
		t.Fatalf("unexpected snapshots: %+v", snaps)
	}
	if err := CreateSnapshot(name, "clean"); err == nil {
		t.Fatal("duplicate snapshot should fail")
	}
	if err := CreateSnapshot(name, "bad/tag"); err == nil {
		t.Fatal("invalid tag should fail")
	}
	if err := RestoreSnapshot(name, "clean"); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	if err := DeleteSnapshot(name, "clean"); err != nil {
		t.Fatalf("DeleteSnapshot: %v", err)
	}
	if snaps, _ := ListSnapshots(name); len(snaps) != 0 {
		t.Fatalf("expected no snapshots, got %+v", snaps)
	}
}
