package core

import (
	"strings"
	"testing"
)

func TestNormalizeKeymap(t *testing.T) {
	if got, err := NormalizeKeymap(""); err != nil || got != DefaultKeymap {
		t.Fatalf("NormalizeKeymap(\"\") = %q, %v; want %q", got, err, DefaultKeymap)
	}
	if got, err := NormalizeKeymap(" US "); err != nil || got != "us" {
		t.Fatalf("NormalizeKeymap(US) = %q, %v; want us", got, err)
	}
	for _, bad := range []string{"f r", "fr\nbad", "-fr", "a"} {
		if _, err := NormalizeKeymap(bad); err == nil {
			t.Errorf("NormalizeKeymap(%q) should fail", bad)
		}
	}
}

func TestRenderCloudInitKeymap(t *testing.T) {
	if _, _, err := ProjectKey(); err != nil {
		t.Fatalf("ProjectKey: %v", err)
	}
	cases := []struct {
		keymap string
		want   string
	}{
		{"", DefaultKeymap},
		{"fr", "fr"},
		{"US", "us"},
		{"de", "de"},
	}
	for _, tc := range cases {
		meta := Meta{Name: "kb", User: "pwn", Keymap: tc.keymap, UUID: "uuid-kb", Net: NetConfig{Mode: "allow"}}
		userData, _, err := RenderCloudInit(meta)
		if err != nil {
			t.Fatalf("RenderCloudInit(%q): %v", tc.keymap, err)
		}
		for _, want := range []string{
			"/etc/vconsole.conf",
			"KEYMAP=" + tc.want,
			"/etc/X11/xorg.conf.d/00-keyboard.conf",
			`Option "XkbLayout" "` + tc.want + `"`,
			`Option "XkbModel" "pc105"`,
			"systemctl restart systemd-vconsole-setup",
		} {
			if !strings.Contains(userData, want) {
				t.Errorf("keymap %q: cloud-init missing %q:\n%s", tc.keymap, want, userData)
			}
		}
	}
	bad := Meta{Name: "kb", User: "pwn", Keymap: "fr\nbad", UUID: "uuid-kb", Net: NetConfig{Mode: "allow"}}
	if _, _, err := RenderCloudInit(bad); err == nil {
		t.Fatal("expected invalid keymap error")
	}
}
