package core

import (
	"strings"
	"testing"
)

func TestResolveToolSelection(t *testing.T) {
	selected, packages, err := ResolveToolSelection([]string{"ad", "ffuf", "web", "ffuf"})
	if err != nil {
		t.Fatalf("ResolveToolSelection: %v", err)
	}
	if len(selected) != 2 || selected[0].Name != "ad" || selected[1].Name != "web" {
		t.Fatalf("unexpected profiles: %+v", selected)
	}
	seen := map[string]int{}
	for _, p := range packages {
		seen[p]++
	}
	if seen["ffuf"] != 1 || seen["krb5-workstation"] != 1 {
		t.Fatalf("packages not deduplicated: %v", packages)
	}
	script := buildToolScript(selected, packages)
	for _, want := range []string{"sudo dnf install -y", "'ffuf'", "'impacket'", "'certipy-ad'", "evil-winrm", "pipx install", "PIPX_HOME=/opt/pipx"} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q:\n%s", want, script)
		}
	}
}

func TestResolveToolSelectionRejectsBadInput(t *testing.T) {
	for _, items := range [][]string{{}, {"../bad"}, {"no-such-profile;rm"}} {
		if _, _, err := ResolveToolSelection(items); err == nil {
			t.Errorf("expected error for %v", items)
		}
	}
}
