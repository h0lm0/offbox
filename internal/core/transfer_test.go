package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNamedVolumeExportImport(t *testing.T) {
	src, err := CreateNamedVolume("vtest-src")
	if err != nil {
		t.Fatalf("CreateNamedVolume: %v", err)
	}
	payload := filepath.Join(src.Path, "loot.txt")
	if err := os.WriteFile(payload, []byte("offbox-volume-data\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src.Path, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src.Path, "sub", "nested.bin"), []byte{1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "vtest.tar.gz")
	if err := ExportNamedVolume("vtest-src", archive); err != nil {
		t.Fatalf("ExportNamedVolume: %v", err)
	}
	if err := ImportNamedVolume(archive, "vtest-dst"); err != nil {
		t.Fatalf("ImportNamedVolume: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(VolumesDir, "vtest-dst", "loot.txt"))
	if err != nil || string(data) != "offbox-volume-data\n" {
		t.Fatalf("imported file mismatch: %q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(VolumesDir, "vtest-dst", "sub", "nested.bin")); err != nil {
		t.Fatalf("missing nested file: %v", err)
	}
	if err := ImportNamedVolume(archive, "vtest-dst"); err == nil {
		t.Fatal("import into existing volume should fail")
	}
}

func TestSafeArchiveNameRejectsTraversal(t *testing.T) {
	for _, bad := range []string{"../etc/passwd", "/abs/path", "a/../../b", ""} {
		if _, err := safeArchiveName(bad); err == nil {
			t.Errorf("expected rejection for %q", bad)
		}
	}
	if _, err := safeArchiveName("data/file.txt"); err != nil {
		t.Errorf("unexpected rejection: %v", err)
	}
}

func TestNamedVolumeNameDetection(t *testing.T) {
	if n, ok := namedVolumeName("/repo/.state/volumes/loot"); !ok || n != "loot" {
		t.Fatalf("expected loot, got %q %v", n, ok)
	}
	if _, ok := namedVolumeName("/tmp/loot"); ok {
		t.Fatal("bind mount misdetected as named volume")
	}
}
