package egress

import (
	"strings"
	"testing"
)

func TestValidateConfigNormalizesValues(t *testing.T) {
	cfg, err := ValidateConfig(Config{
		Name:    "lab1",
		Mode:    "restricted",
		MAC:     "52:54:00:AA:BB:CC",
		Domains: []string{"Example.COM.", "example.com"},
		IPs:     []string{"1.2.3.4/24", "8.8.8.8", "8.8.8.8"},
	}, "lab1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MAC != "52:54:00:aa:bb:cc" {
		t.Fatalf("MAC not normalized: %s", cfg.MAC)
	}
	if cfg.Bridge != LibvirtBridge {
		t.Fatalf("default bridge not set: %s", cfg.Bridge)
	}
	if len(cfg.Domains) != 1 || cfg.Domains[0] != "example.com" {
		t.Fatalf("domains not normalized/deduped: %v", cfg.Domains)
	}
	if len(cfg.IPs) != 2 || cfg.IPs[0] != "1.2.3.0/24" || cfg.IPs[1] != "8.8.8.8" {
		t.Fatalf("ips not normalized/deduped: %v", cfg.IPs)
	}
}

func TestValidateConfigRejectsInvalid(t *testing.T) {
	bad := []Config{
		{Name: "bad name", Mode: "none", MAC: "52:54:00:aa:bb:cc"},
		{Name: "lab1", Mode: "allow", MAC: "52:54:00:aa:bb:cc"},
		{Name: "lab1", Mode: "none", MAC: "not-a-mac"},
		{Name: "lab1", Mode: "restricted", MAC: "52:54:00:aa:bb:cc", Domains: []string{"bad_domain"}},
		{Name: "lab1", Mode: "restricted", MAC: "52:54:00:aa:bb:cc", IPs: []string{"2001:db8::1"}},
		{Name: "lab1", Mode: "restricted", MAC: "52:54:00:aa:bb:cc", IPs: []string{"999.1.1.1"}},
	}
	for i, c := range bad {
		if _, err := ValidateConfig(c, ""); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
}

func TestRenderNftRestrictedAndNone(t *testing.T) {
	configs := []Config{
		{Name: "lab1", Mode: "restricted", MAC: "52:54:00:aa:bb:cc", Bridge: "virbr0",
			Domains: []string{"example.com"}, IPs: []string{"1.2.3.0/24"}},
		{Name: "off", Mode: "none", MAC: "52:54:00:aa:bb:cd", Bridge: "virbr0"},
	}
	cache := map[string][]string{"example.com": {"93.184.216.34"}}
	out, newCache := RenderNft(configs, cache, false)
	for _, want := range []string{
		"table inet offbox",
		"delete table inet offbox",
		"set allow4_0",
		"elements = { 1.2.3.0/24, 93.184.216.34 }",
		`iifname "virbr0" ether saddr 52:54:00:aa:bb:cc ip daddr @allow4_0 accept`,
		`iifname "virbr0" ether saddr 52:54:00:aa:bb:cc drop`,
		`iifname "virbr0" ether saddr 52:54:00:aa:bb:cd drop`,
		"type nat hook postrouting priority srcnat",
		`ip saddr 192.168.122.0/24 oifname != "virbr0" masquerade`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered rules missing %q\n%s", want, out)
		}
	}
	if got := newCache["example.com"]; len(got) != 1 || got[0] != "93.184.216.34" {
		t.Errorf("unexpected cache: %v", newCache)
	}
	if strings.Contains(out, "set allow4_1") {
		t.Errorf("mode none should not get an allow set")
	}
}

func TestNormalizeNetworkRejectsIPv6(t *testing.T) {
	if _, err := NormalizeNetwork("2001:db8::/32"); err == nil {
		t.Fatal("expected IPv6 to be rejected")
	}
	if got, err := NormalizeNetwork("10.0.0.1/8"); err != nil || got != "10.0.0.0/8" {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestLibvirtDockerRuleScript(t *testing.T) {
	script := libvirtDockerRuleScript()
	for _, want := range []string{
		"insert rule ip libvirt_network guest_input",
		`oifname "virbr0"`,
		"ip saddr 172.16.0.0/12",
		"ip daddr 192.168.122.0/24",
		`comment "offbox-docker-in"`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("libvirt rule missing %q: %s", want, script)
		}
	}
}
