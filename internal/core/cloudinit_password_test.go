package core

import (
	"os"
	"strings"
	"testing"
)

func TestRenderCloudInitConsolePasswordAndStateMode(t *testing.T) {
	meta := Meta{
		Name:            "pwtest",
		User:            "pwn",
		UUID:            "uuid-pw",
		Net:             NetConfig{Mode: "allow"},
		CPUs:            1,
		MemoryMiB:       1024,
		DiskGiB:         20,
		ConsolePassword: "s3cret-pass",
	}
	userData, _, err := RenderCloudInit(meta)
	if err != nil {
		t.Fatalf("RenderCloudInit: %v", err)
	}
	for _, want := range []string{
		"lock_passwd: false",
		`plain_text_passwd: "s3cret-pass"`,
		"ssh_pwauth: false",
	} {
		if !strings.Contains(userData, want) {
			t.Errorf("cloud-init missing %q:\n%s", want, userData)
		}
	}
	if err := SaveMeta(meta); err != nil {
		t.Fatalf("SaveMeta: %v", err)
	}
	st, err := os.Stat(metaPath(meta.Name))
	if err != nil {
		t.Fatalf("stat state file: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("state file mode = %o, want 0600", st.Mode().Perm())
	}
}

func TestVersionedBaseName(t *testing.T) {
	if got := VersionedBaseName("abcdef0123456789"); got != "offbox-base-abcdef012345.qcow2" {
		t.Errorf("VersionedBaseName = %q", got)
	}
	if !validBaseName("offbox-base-abc.qcow2") || !validBaseName("offbox-base.qcow2") {
		t.Error("expected valid base image names")
	}
	for _, bad := range []string{"../evil.qcow2", "offbox-base-.tmp", "other.qcow2"} {
		if validBaseName(bad) {
			t.Errorf("expected invalid base name: %q", bad)
		}
	}
}

func TestVolumeSyncScriptUsesSudo(t *testing.T) {
	meta := Meta{Volumes: []Volume{{Source: "/host/data", Target: "/data", Tag: "offbox0"}}}
	script := volumeSyncScript(meta)
	if !strings.HasPrefix(script, "sudo ") || !strings.Contains(script, "/data") {
		t.Fatalf("unexpected volume sync script: %q", script)
	}
}
