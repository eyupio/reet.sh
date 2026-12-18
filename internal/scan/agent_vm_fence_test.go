package scan

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/vmegress"
)

func vmSettingsOf(t *testing.T, config string) *vmSettings {
	t.Helper()
	c, err := loadAgentConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	if c.VMs == nil {
		c.VMs = &vmSettings{}
	}
	return c.VMs
}

func TestFenceOnFillsTheBaseListAndDefaultRoutes(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "sk-ant-api03-abcdefghijklmnopqrstuvwxyz\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	vmOK(t, config, "fence", "on")
	s := vmSettingsOf(t, config)
	if !s.Fence || !slices.Equal(s.Allow, vmegress.BaseList) || len(s.CAs) != 1 {
		t.Fatalf("fence %v allow %v cas %d", s.Fence, s.Allow, len(s.CAs))
	}
	cfg, _, err := s.egressConfig("reet.example:443", nil, time.Now())
	if err != nil || len(cfg.Rules.Keys) != 1 || cfg.Rules.Keys[0].Routes[0].Host != "api.anthropic.com" {
		t.Fatalf("keys %+v, %v", cfg.Rules.Keys, err)
	}
	vmOK(t, config, "fence", "off")
	if s := vmSettingsOf(t, config); s.Fence || len(s.Allow) == 0 || len(s.CAs) == 0 {
		t.Fatalf("off lost settings: %+v", s)
	}
}

func TestFenceOnStopsAndNamesAKeyWithNoRoute(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "some-long-value-0123456789abcdef\n")
	vmOK(t, config, "signin", "set", "OTHER_KEY")
	out, err := vm(t, config, "fence", "on")
	if err == nil || !strings.Contains(out, "OTHER_KEY has no route. Give it one with reet agent vm signin set OTHER_KEY --to HOST, or --plain.\n") {
		t.Fatalf("out %q err %v", out, err)
	}
	if vmSettingsOf(t, config).Fence {
		t.Fatal("fence turned on")
	}
}

func TestSigninSetTakesRoutesAndPlain(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "ghp_abcdefghijklmnopqrstuvwxyz\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN", "--to", "api.github.com/repos/", "--to", "github.com")
	s := vmSettingsOf(t, config)
	if !slices.Equal(s.Routes["GH_TOKEN"], []string{"api.github.com/repos/", "github.com"}) {
		t.Fatalf("routes %v", s.Routes)
	}
	typed(t, "X-Thing: one\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_CUSTOM_HEADERS", "--plain")
	typed(t, "ghp_abcdefghijklmnopqrstuvwxyz\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN", "--plain")
	s = vmSettingsOf(t, config)
	if !s.Plain["ANTHROPIC_CUSTOM_HEADERS"] || !s.Plain["GH_TOKEN"] || len(s.Routes["GH_TOKEN"]) != 0 {
		t.Fatalf("plain %v routes %v", s.Plain, s.Routes)
	}
	typed(t, "ghp_abcdefghijklmnopqrstuvwxyz\n")
	if _, err := vm(t, config, "signin", "set", "GH_TOKEN", "--to", "*.com"); err == nil {
		t.Fatal("accepted a route that is too broad")
	}
	vmOK(t, config, "signin", "remove", "GH_TOKEN")
	if s := vmSettingsOf(t, config); s.Plain["GH_TOKEN"] {
		t.Fatal("remove kept the plain mark")
	}
}

func TestANameStartingReetIsRefused(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "value-value-value-value\n")
	_, err := vm(t, config, "signin", "set", "REET_X")
	if err == nil || !strings.Contains(err.Error(), "REET_") {
		t.Fatalf("err %v", err)
	}
	if vmSecretIn.(*strings.Reader).Len() == 0 {
		t.Fatal("a value was asked for")
	}
}

func TestAllowAddRemoveListAndCap(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "fence", "on")
	vmOK(t, config, "allow", "add", "PyPI.Example.org.")
	vmOK(t, config, "allow", "add", "pypi.example.org")
	vmOK(t, config, "allow", "remove", "pypi.org")
	vmOK(t, config, "allow", "--project-cap", "5")
	list := vmOK(t, config, "allow", "list")
	if strings.Count(list, "pypi.example.org\n") != 1 || strings.Contains(list, "\npypi.org\n") || !strings.HasPrefix(list, "api.anthropic.com\n") {
		t.Fatalf("list %q", list)
	}
	if vmSettingsOf(t, config).ProjectCap != 5 {
		t.Fatal("cap not stored")
	}
	for _, args := range [][]string{{"allow", "--project-cap", "-1"}, {"allow", "add", "a b"}, {"allow"}, {"allow", "remove", "nothere.example"}} {
		if _, err := vm(t, config, args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestEgressConfigHandsOnlyFakesAndPlainValues(t *testing.T) {
	real, plain := "sk-ant-api03-RealRealRealRealRealReal123", "X-Header: plain"
	s := &vmSettings{
		SignIns: map[string]string{"ANTHROPIC_API_KEY": real, "ANTHROPIC_CUSTOM_HEADERS": plain},
		Plain:   map[string]bool{"ANTHROPIC_CUSTOM_HEADERS": true},
		Allow:   []string{"pypi.org", "10.1.2.3"},
	}
	cfg, handed, err := s.egressConfig("ctl:443", []string{"relay:443"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if handed["ANTHROPIC_CUSTOM_HEADERS"] != plain || handed["ANTHROPIC_API_KEY"] == real || !strings.HasPrefix(handed["ANTHROPIC_API_KEY"], "sk-ant-api03-") {
		t.Fatalf("handed %v", handed)
	}
	for _, v := range handed {
		if strings.Contains(v, real) {
			t.Fatal("real value handed")
		}
	}
	pemBytes, err := base64.StdEncoding.DecodeString(handed["REET_EGRESS_CA"])
	if err != nil || !strings.Contains(string(pemBytes), "BEGIN CERTIFICATE") {
		t.Fatalf("ca %v", err)
	}
	if !slices.Equal(cfg.Rules.Splice, []string{"ctl:443", "relay:443"}) || !slices.Equal(cfg.Listed, []string{"10.1.2.3"}) || len(cfg.Rules.Keys) != 1 {
		t.Fatalf("cfg %+v", cfg)
	}
	s.SignIns["OTHER"] = "abcdefghijklmnopqrstuvwxyz0123456789"
	if _, _, err := s.egressConfig("ctl:443", nil, time.Now()); err == nil || !strings.Contains(err.Error(), "OTHER") {
		t.Fatalf("no route: %v", err)
	}
	s.Routes = map[string][]string{"OTHER": {"example.org"}}
	s.SignIns["OTHER"] = "qzxv"
	_, _, err = s.egressConfig("ctl:443", nil, time.Now())
	if err == nil || !strings.Contains(err.Error(), "OTHER") || strings.Contains(err.Error(), "qzxv") {
		t.Fatalf("short value: %v", err)
	}
}

func TestTheAuthorityRollsThirtyDaysBeforeExpiry(t *testing.T) {
	now := time.Now()
	s := &vmSettings{}
	if _, _, err := s.egressConfig("c:443", nil, now); err != nil || len(s.CAs) != 1 {
		t.Fatalf("first: %d %v", len(s.CAs), err)
	}
	if _, _, err := s.egressConfig("c:443", nil, now.Add(100*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(s.CAs) != 1 {
		t.Fatalf("rolled early: %d", len(s.CAs))
	}
	at := now.Add(340 * 24 * time.Hour)
	if _, _, err := s.egressConfig("c:443", nil, at); err != nil {
		t.Fatal(err)
	}
	if len(s.CAs) != 2 {
		t.Fatalf("not rolled: %d", len(s.CAs))
	}
	if _, _, err := s.egressConfig("c:443", nil, now.Add(366*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(s.CAs) != 1 {
		t.Fatalf("expired kept: %d", len(s.CAs))
	}
}

func TestStatusSaysFencedUnfencedOrAllHosts(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	if out := vmOK(t, config, "status"); !strings.Contains(out, "VMs unfenced. Fence them with reet agent vm fence on.\n") {
		t.Fatalf("unfenced: %q", out)
	}
	vmOK(t, config, "fence", "on")
	out := vmOK(t, config, "status")
	if !strings.Contains(out, "VMs fenced.\n") || !strings.Contains(out, "Authority SHA-256: ") || !strings.Contains(out, vmSettingsOf(t, config).CAs[0].Expires().Format("2006-01-02")) {
		t.Fatalf("fenced: %q", out)
	}
	vmOK(t, config, "allow", "add", "*")
	if out := vmOK(t, config, "status"); !strings.Contains(out, "VMs fenced, all hosts allowed.\n") {
		t.Fatalf("all: %q", out)
	}
}

func TestCustomHeadersArePlainByDefault(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "X-Thing: one-two-three-four\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_CUSTOM_HEADERS")
	vmOK(t, config, "fence", "on")
	s := vmSettingsOf(t, config)
	cfg, handed, err := s.egressConfig("c:443", nil, time.Now())
	if err != nil || handed["ANTHROPIC_CUSTOM_HEADERS"] != "X-Thing: one-two-three-four" || len(cfg.Rules.Keys) != 0 {
		t.Fatalf("handed %v keys %v err %v", handed, cfg.Rules.Keys, err)
	}
	s.Routes = map[string][]string{"ANTHROPIC_CUSTOM_HEADERS": {"example.org"}}
	cfg, handed, err = s.egressConfig("c:443", nil, time.Now())
	if err != nil || len(cfg.Rules.Keys) != 1 || handed["ANTHROPIC_CUSTOM_HEADERS"] == "X-Thing: one-two-three-four" {
		t.Fatalf("a route did not make it a key: %v %v", handed, err)
	}
}

func TestAFencedMachineRefusesAKeyWithNoRoute(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "fence", "on")
	typed(t, "some-long-value-0123456789abcdef\n")
	_, err := vm(t, config, "signin", "set", "OTHER_KEY")
	if err == nil || !strings.Contains(err.Error(), "OTHER_KEY has no route. Give it one with reet agent vm signin set OTHER_KEY --to HOST, or --plain.") {
		t.Fatalf("err %v", err)
	}
	if vmSecretIn.(*strings.Reader).Len() == 0 {
		t.Fatal("a value was asked for")
	}
	vmOK(t, config, "signin", "set", "OTHER_KEY", "--to", "example.org")
}

func TestSigninSetSaysWhereAKeyGoes(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "ghp_abcdefghijklmnopqrstuvwxyz\n")
	if out := vmOK(t, config, "signin", "set", "GH_TOKEN"); !strings.Contains(out, "GH_TOKEN goes to github.com, api.github.com, uploads.github.com.\n") {
		t.Fatalf("default: %q", out)
	}
	typed(t, "ghp_abcdefghijklmnopqrstuvwxyz\n")
	if out := vmOK(t, config, "signin", "set", "GH_TOKEN", "--to", "a.example", "--to", "b.example/x"); !strings.Contains(out, "GH_TOKEN goes to a.example, b.example/x.\n") {
		t.Fatalf("given: %q", out)
	}
}
