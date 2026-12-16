package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveArtexConfigDefaults(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "keys"), 0o755); err != nil {
		t.Fatal(err)
	}
	pub := filepath.Join(root, "keys", "worker.pub")
	if err := os.WriteFile(pub, []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestKey test@worker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := ResolveArtexConfig(root, "", "")
	if err != nil {
		t.Fatalf("ResolveArtexConfig: %v", err)
	}
	if cfg.Root != root || cfg.DataDir != filepath.Join(root, "data") || cfg.WorkerPubKey != pub {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if err := SaveArtexConfig(cfg); err != nil {
		t.Fatalf("SaveArtexConfig: %v", err)
	}
	loaded, err := LoadArtexConfig()
	if err != nil {
		t.Fatalf("LoadArtexConfig: %v", err)
	}
	if loaded.Root != cfg.Root || loaded.DataDir != cfg.DataDir || loaded.WorkerPubKey != cfg.WorkerPubKey {
		t.Fatalf("loaded config differs: %+v", loaded)
	}
}

func TestResolveArtexConfigErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "keys"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArtexConfig("", "", ""); err == nil {
		t.Fatal("missing root should fail")
	}
	if _, err := ResolveArtexConfig(filepath.Join(root, "missing"), "", ""); err == nil {
		t.Fatal("missing checkout should fail")
	}
	if _, err := ResolveArtexConfig(root, filepath.Join(root, "nope"), ""); err == nil {
		t.Fatal("missing data dir should fail")
	}
	if _, err := ResolveArtexConfig(root, "", ""); err == nil {
		t.Fatal("missing worker.pub should fail")
	}
	bad := filepath.Join(root, "keys", "worker.pub")
	if err := os.WriteFile(bad, []byte("not-a-key\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArtexConfig(root, "", ""); err == nil {
		t.Fatal("invalid worker.pub should fail")
	}
}

func TestArtexMCPFilesList(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"mcp-nmap", "mcp-netexec", "mcp-enum4linux", "artex-commit", "ignore.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OFFBOX_ARTEX_MCP_DIR", dir)
	files := artexMCPFiles()
	if len(files) != 4 {
		t.Fatalf("expected 4 files, got %v", files)
	}
}
