package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "offbox-core-test-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("OFFBOX_ROOT", tmp)
	if err := Init(); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

func TestParseVolumeSpecsNamedAndBind(t *testing.T) {
	root := os.Getenv("OFFBOX_ROOT")
	bind := filepath.Join(root, "shared")
	vols, err := ParseVolumeSpecs([]string{"loot:/loot", bind + ":/work:ro"})
	if err != nil {
		t.Fatalf("ParseVolumeSpecs: %v", err)
	}
	if len(vols) != 2 {
		t.Fatalf("expected 2 volumes, got %d", len(vols))
	}
	if vols[0].Source != filepath.Join(root, ".state", "volumes", "loot") || vols[0].Target != "/loot" || vols[0].ReadOnly {
		t.Fatalf("unexpected named volume: %+v", vols[0])
	}
	if vols[0].Tag != "offbox0" || vols[1].Tag != "offbox1" {
		t.Fatalf("unexpected tags: %+v", vols)
	}
	if !vols[1].ReadOnly || vols[1].Source != bind {
		t.Fatalf("unexpected bind volume: %+v", vols[1])
	}
	for _, p := range []string{vols[0].Source, vols[1].Source} {
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			t.Fatalf("volume dir not created: %s (%v)", p, err)
		}
	}
}

func TestParseVolumeSpecsErrors(t *testing.T) {
	cases := [][]string{
		{"loot"},               // missing guest path
		{"loot:/loot:bad"},     // bad mode
		{"loot:relative"},      // relative guest path
		{"loot:/proc/x"},       // forbidden mount
		{"loot:/"},             // root mount
		{"a:/same", "b:/same"}, // duplicate target
	}
	for _, c := range cases {
		if _, err := ParseVolumeSpecs(c); err == nil {
			t.Errorf("expected error for %v", c)
		}
	}
}

func TestRenderCloudInitMountsAndLightdm(t *testing.T) {
	if _, _, err := ProjectKey(); err != nil {
		t.Fatalf("ProjectKey: %v", err)
	}
	meta := Meta{
		Name: "lab1", User: "pwn", GUI: true, UUID: "uuid-1",
		Volumes: []Volume{
			{Source: "/host/data", Target: "/data", Tag: "offbox0"},
			{Source: "/host/ro", Target: "/ro", Tag: "offbox1", ReadOnly: true},
		},
	}
	userData, metaData, err := RenderCloudInit(meta)
	if err != nil {
		t.Fatalf("RenderCloudInit: %v", err)
	}
	for _, want := range []string{
		"autologin-user=pwn",
		"allow-user-switching=false",
		"/etc/xdg/autostart/xfce4-screensaver.desktop",
		"Hidden=true",
		"/etc/xdg/xfce4/xfconf/xfce-perchannel-xml/xfce4-screensaver.xml",
		"<property name=\"lock\" type=\"empty\">",
		"/etc/modules-load.d/offbox-virtiofs.conf",
		"mount -t virtiofs -o defaults offbox0 /data",
		"mount -t virtiofs -o ro offbox1 /ro",
		"offbox1 /ro virtiofs ro,nofail 0 0",
		"systemctl set-default graphical.target",
		"usermod -aG docker pwn",
	} {
		if !contains(userData, want) {
			t.Errorf("cloud-init missing %q\n%s", want, userData)
		}
	}
	if !contains(metaData, "local-hostname: lab1") {
		t.Errorf("unexpected meta-data: %s", metaData)
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
