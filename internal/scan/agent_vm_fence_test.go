package scan

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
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
	cfg, _, err := s.egressConfig("reet.example:443", nil, nil, time.Now())
	if err != nil || len(cfg.Rules.Keys) != 1 || cfg.Rules.Keys[0].Routes[0].Host != "api.anthropic.com" {
		t.Fatalf("keys %+v, %v", cfg.Rules.Keys, err)
	}
	vmOK(t, config, "fence", "off")
	if s := vmSettingsOf(t, config); s.Fence || len(s.Allow) == 0 || len(s.CAs) == 0 {
		t.Fatalf("off lost settings: %+v", s)
	}
}

func TestASubscriptionTokenIsRoutedToItsProviderByDefault(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "sk-ant-oat01-abcdefghijklmnopqrstuvwxyz0123456789\n")
	vmOK(t, config, "signin", "set", "CLAUDE_CODE_OAUTH_TOKEN")
	vmOK(t, config, "fence", "on")
	s := vmSettingsOf(t, config)
	if !s.Fence {
		t.Fatal("fence on refused a subscription token with a default route")
	}
	cfg, _, err := s.egressConfig("reet.example:443", nil, nil, time.Now())
	if err != nil || len(cfg.Rules.Keys) != 1 || cfg.Rules.Keys[0].Routes[0].Host != "api.anthropic.com" {
		t.Fatalf("keys %+v, %v", cfg.Rules.Keys, err)
	}
	if fake := cfg.Rules.Keys[0].Fake; !strings.HasPrefix(fake, "sk-ant-oat01-") || strings.Contains(fake, "abcdefghij") {
		t.Fatalf("fake %q keeps more than the vendor tag", fake)
	}
	// A subscription sign-in also serves claude.ai's account calls and Anthropic's connector proxy.
	var hosts []string
	for _, r := range cfg.Rules.Keys[0].Routes {
		hosts = append(hosts, r.Host)
	}
	if !slices.Equal(hosts, []string{"api.anthropic.com", "claude.ai", "mcp-proxy.anthropic.com"}) {
		t.Fatalf("routed to %q", hosts)
	}
}

func TestOneClaudeSignInIsHandedAtATime(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "sk-ant-api03-hidden-value\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	typed(t, "sk-ant-oat01-hidden-value\n")
	out := vmOK(t, config, "signin", "set", "CLAUDE_CODE_OAUTH_TOKEN")
	if s := vmSettingsOf(t, config); len(s.SignIns) != 1 || s.SignIns["CLAUDE_CODE_OAUTH_TOKEN"] == "" {
		t.Fatalf("handed %v", slices.Sorted(maps.Keys(s.SignIns)))
	}
	if !strings.HasPrefix(out, "ANTHROPIC_API_KEY is no longer handed to VMs: Claude Code in a VM is signed in one way at a time.\n") {
		t.Fatalf("said %q", out)
	}
	typed(t, "sk-ant-api03-hidden-value\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	if s := vmSettingsOf(t, config); len(s.SignIns) != 1 || s.SignIns["ANTHROPIC_API_KEY"] == "" {
		t.Fatalf("handed %v", slices.Sorted(maps.Keys(s.SignIns)))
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
	cfg, handed, err := s.egressConfig("ctl:443", []string{"relay:443"}, nil, time.Now())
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
	if !slices.Equal(cfg.Rules.Splice, []string{"ctl:443", "relay:443"}) || cfg.Controller != "ctl:443" || !slices.Equal(cfg.Listed, []string{"10.1.2.3"}) || len(cfg.Rules.Keys) != 1 {
		t.Fatalf("cfg %+v", cfg)
	}
	var many []string
	for i := range 10 {
		many = append(many, fmt.Sprintf("relay-%d:443", i))
	}
	if cfg, _, err := s.egressConfig("ctl:443", many, nil, time.Now()); err != nil || len(cfg.Rules.Splice) != 11 || !slices.Equal(s.Relays, many[:vmegress.MaxRelays]) {
		t.Fatalf("relays kept %v, handed %v, %v", s.Relays, cfg.Rules.Splice, err)
	}
	s.SignIns["OTHER"] = "abcdefghijklmnopqrstuvwxyz0123456789"
	if _, _, err := s.egressConfig("ctl:443", nil, nil, time.Now()); err == nil || !strings.Contains(err.Error(), "OTHER") {
		t.Fatalf("no route: %v", err)
	}
	s.Routes = map[string][]string{"OTHER": {"example.org"}}
	s.SignIns["OTHER"] = "qzxv"
	_, _, err = s.egressConfig("ctl:443", nil, nil, time.Now())
	if err == nil || !strings.Contains(err.Error(), "OTHER") || strings.Contains(err.Error(), "qzxv") {
		t.Fatalf("short value: %v", err)
	}
}

// A kept VM is handed the fakes it had, so logins it saved still work: for a changed real value too, which the
// same fake then stands in for. A name with none kept gets a new one.
func TestEgressConfigHandsTheFakesAVMKept(t *testing.T) {
	real, newer := "ghp_"+strings.Repeat("R", 36), "ghp_"+strings.Repeat("N", 36)
	kept := "ghp_" + strings.Repeat("k", 36)
	s := &vmSettings{SignIns: map[string]string{"GH_TOKEN": real, "ANTHROPIC_API_KEY": "sk-ant-api03-" + strings.Repeat("A", 40)}}
	cfg, handed, err := s.egressConfig("c:443", nil, map[string]string{"GH_TOKEN": kept, "GONE": "x"}, time.Now())
	if err != nil || handed["GH_TOKEN"] != kept || handed["ANTHROPIC_API_KEY"] == "" || handed["GONE"] != "" {
		t.Fatalf("handed %v, %v", handed, err)
	}
	s.SignIns["GH_TOKEN"] = newer
	cfg, handed, err = s.egressConfig("c:443", nil, map[string]string{"GH_TOKEN": kept}, time.Now())
	if err != nil || handed["GH_TOKEN"] != kept {
		t.Fatalf("a changed key: handed %v, %v", handed, err)
	}
	for _, k := range cfg.Rules.Keys {
		if k.Name == "GH_TOKEN" && (k.Real != newer || k.Fake != kept) {
			t.Fatalf("the kept fake stands in for %q", k.Real)
		}
	}
}

func TestTheAuthorityRollsThirtyDaysBeforeExpiry(t *testing.T) {
	now := time.Now()
	s := &vmSettings{}
	if _, _, err := s.egressConfig("c:443", nil, nil, now); err != nil || len(s.CAs) != 1 {
		t.Fatalf("first: %d %v", len(s.CAs), err)
	}
	if _, _, err := s.egressConfig("c:443", nil, nil, now.Add(100*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(s.CAs) != 1 {
		t.Fatalf("rolled early: %d", len(s.CAs))
	}
	at := now.Add(340 * 24 * time.Hour)
	if _, _, err := s.egressConfig("c:443", nil, nil, at); err != nil {
		t.Fatal(err)
	}
	if len(s.CAs) != 2 {
		t.Fatalf("not rolled: %d", len(s.CAs))
	}
	if _, _, err := s.egressConfig("c:443", nil, nil, now.Add(366*24*time.Hour)); err != nil {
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
	cfg, handed, err := s.egressConfig("c:443", nil, nil, time.Now())
	if err != nil || handed["ANTHROPIC_CUSTOM_HEADERS"] != "X-Thing: one-two-three-four" || len(cfg.Rules.Keys) != 0 {
		t.Fatalf("handed %v keys %v err %v", handed, cfg.Rules.Keys, err)
	}
	s.Routes = map[string][]string{"ANTHROPIC_CUSTOM_HEADERS": {"example.org"}}
	// A header line has a space and a colon after its tag, which no key alphabet holds, so it is refused routed.
	if _, _, err = s.egressConfig("c:443", nil, nil, time.Now()); err == nil || strings.Contains(err.Error(), "one-two") {
		t.Fatalf("a header line was taken as a key: %v", err)
	}
	s.SignIns["ANTHROPIC_CUSTOM_HEADERS"] = "hdr-0123456789abcdefghijk"
	cfg, handed, err = s.egressConfig("c:443", nil, nil, time.Now())
	if err != nil || len(cfg.Rules.Keys) != 1 || handed["ANTHROPIC_CUSTOM_HEADERS"] == "hdr-0123456789abcdefghijk" {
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

const fenceKey = "sk-ant-api03-RealRealRealRealRealReal123"

// privateAddress is a private connection address with a key in it, on two relays.
func privateAddress() string {
	ci := tailcat.ConnInfo{ServerPublic: tailcat.NodePublic{NodePublic: key.NewNode().Public()}, PresharedKey: tailcat.NewPresharedKey(),
		Region: []*tailcfg.DERPRegion{{RegionID: 1, Nodes: []*tailcfg.DERPNode{
			{Name: "1a", RegionID: 1, HostName: "relay-a.example"},
			{Name: "1b", RegionID: 1, HostName: "relay-b.example", DERPPort: 8443},
		}}}}
	return string(ci.Addr())
}

// privateController stands for the machine's controller answering where its private connection goes, with status
// and address. It says what it was asked.
func privateController(t *testing.T, config string, status int, address string) *[]string {
	t.Helper()
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.Header.Get("X-Reet-Agent")+" "+r.Header.Get("X-Reet-Agent-Key"))
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{"protocolVersion": terminalproto.Version, "address": address})
	}))
	t.Cleanup(srv.Close)
	old := httpClient
	t.Cleanup(func() { httpClient = old })
	httpClient = srv.Client() // a fenced VM's controller is on https
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Server = srv.URL; return nil }); err != nil {
		t.Fatal(err)
	}
	return &asked
}

// egressGiven is the configuration the stand-in proxy of VM name was given.
func egressGiven(t *testing.T, h *vmhost.Host, name string) vmegress.Config {
	t.Helper()
	var cfg vmegress.Config
	var err error
	// The stand-in may still be writing it: the start waits for its pipe to take the configuration, not for it to
	// be read.
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		var b []byte
		if b, err = os.ReadFile(filepath.Join(h.Dir, name, "given.json")); err == nil {
			if err = json.Unmarshal(b, &cfg); err == nil {
				return cfg
			}
		}
	}
	t.Fatal(err)
	return cfg
}

// fencedMachine is vmMachine with VMs on, ANTHROPIC_API_KEY set to fenceKey, a controller that says where the
// private connection goes, and a stand-in for the VM's proxy that keeps its configuration beside its socket and
// waits. served is what each start handed its guest.
func fencedMachine(t *testing.T) (config string, h *vmhost.Host, served *[]map[string]string) {
	t.Helper()
	onLinux(t)
	config, h = vmMachine(t)
	h.Reet = filepath.Join(t.TempDir(), "reet")
	if err := os.WriteFile(h.Reet, []byte("#!/bin/sh\ncat <&3 >\"$(dirname \"$5\")/given.json\"\nsleep 60 & child=$!\ntrap 'kill $child; exit 0' TERM\nwait\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	privateController(t, config, 200, privateAddress())
	vmOK(t, config, "on")
	typed(t, fenceKey+"\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	served = &[]map[string]string{}
	vmServe = func(_ context.Context, _ *vmhost.Host, _ string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		*served = append(*served, values)
		return vmhost.Served{Enrolled: true}, nil
	}
	return config, h, served
}

// keptFromBefore is a fenced machine with a VM, a, made and kept before the fence.
func keptFromBefore(t *testing.T) (config string, h *vmhost.Host, served *[]map[string]string) {
	t.Helper()
	config, h, served = fencedMachine(t)
	vmOK(t, config, "start", "a")
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "fence", "on")
	*served = nil
	return config, h, served
}

const notFenceableA = "a was made from a template from before VMs could be fenced, so it cannot start fenced. To push its work, start it once unfenced: reet agent vm start a --unfenced-once"

func TestAFencedStartHandsFakesAndTheAuthority(t *testing.T) {
	config, h, served := fencedMachine(t)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateFenceable = true; return nil }); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "fence", "on")
	vmOK(t, config, "start", "a")
	if r := makeVM(t, t.Context(), config, "b"); r != (terminalproto.VMMakeResult{Booted: true}) {
		t.Fatalf("the controller's start: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 2 || !vms[0].Fenced || !vms[0].Running || !vms[1].Fenced || !vms[1].Running {
		t.Fatalf("the VMs: %+v", vms)
	}
	if len(*served) != 2 {
		t.Fatalf("served %d times", len(*served))
	}
	for _, values := range *served {
		if fake := values["ANTHROPIC_API_KEY"]; fake == fenceKey || !strings.HasPrefix(fake, "sk-ant-api03-") || values["REET_EGRESS_CA"] == "" {
			t.Fatalf("handed %v", values)
		}
		for _, v := range values {
			if strings.Contains(v, fenceKey) {
				t.Fatal("a real value was handed to the guest")
			}
		}
	}
}

func TestAKeptVMFromBeforeTheFenceIsRefusedWithTheOneOffOffer(t *testing.T) {
	config, h, served := keptFromBefore(t)
	if _, err := vm(t, config, "start", "a"); err == nil || err.Error() != notFenceableA {
		t.Fatalf("err %v", err)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running || len(*served) != 0 {
		t.Fatalf("the VM: %+v, served %v", vms, *served)
	}
}

func TestUnfencedOnceStartsWithTheRealValuesAndSaysSo(t *testing.T) {
	config, h, served := keptFromBefore(t)
	if out := vmOK(t, config, "start", "a", "--unfenced-once"); !strings.Contains(out, "Started a unfenced, this once.\n") {
		t.Fatalf("out %q", out)
	}
	if len(*served) != 1 || (*served)[0]["ANTHROPIC_API_KEY"] != fenceKey {
		t.Fatalf("served %v", *served)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running || vms[0].Fenced || !vmSettingsOf(t, config).Fence {
		t.Fatalf("the VM: %+v", vms)
	}
	if _, err := vm(t, config, "stop", "a", "--unfenced-once"); err == nil {
		t.Fatal("--unfenced-once was taken by stop")
	}
}

func TestTheControllersStartOfAnOldKeptVMIsRefusedWithAReason(t *testing.T) {
	config, h, served := keptFromBefore(t)
	if r := againVM(t, config, "a"); r != vmFailed(vmPlain("%s", notFenceableA)) {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running || len(*served) != 0 {
		t.Fatalf("the VM: %+v, served %v", vms, *served)
	}
	long := strings.Repeat("x", 31)
	if got := vmPlain("%s", vmNotFenceable(long)); len(got) > terminalproto.MaxVMMakeDetail {
		t.Fatalf("not trimmed: %d", len(got))
	}
}

func TestTheEgressCommandSaysNothingOfItsConfiguration(t *testing.T) {
	old := vmEgressConfig
	t.Cleanup(func() { vmEgressConfig = old })
	vmEgressConfig = func() *os.File {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		w.WriteString(`{"Rules": "` + fenceKey)
		w.Close()
		return r
	}
	socket := filepath.Join(t.TempDir(), "egress.sock")
	err := runVMEgress(t.Context(), []string{"--socket", socket})
	if err == nil || strings.Contains(err.Error(), fenceKey) || strings.Contains(err.Error(), "Rules") {
		t.Fatalf("err %v", err)
	}
}

func TestTheEgressCommandServesQEMUsSocketUntilStopped(t *testing.T) {
	old := vmEgressConfig
	t.Cleanup(func() { vmEgressConfig = old })
	config, err := json.Marshal(vmegress.Config{Rules: vmegress.Rules{Allow: []string{"pypi.org"}}})
	if err != nil {
		t.Fatal(err)
	}
	vmEgressConfig = func() *os.File {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		w.Write(config)
		w.Close()
		return r
	}
	dir := t.TempDir()
	socket := filepath.Join(dir, "egress.sock")
	qemu, err := net.Listen("unix", socket) // QEMU owns the socket; the proxy dials it
	if err != nil {
		t.Fatal(err)
	}
	defer qemu.Close()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runVMEgress(ctx, []string{"--socket", socket}) }()
	c, err := qemu.Accept()
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it did not stop")
	}
	if _, err := os.Stat(filepath.Join(dir, "egress.log")); err != nil {
		t.Fatal("no log beside the socket:", err)
	}
}

func TestAFencedStartSplicesTheControllerAndItsRelays(t *testing.T) {
	config, h, _ := fencedMachine(t)
	address := privateAddress()
	asked := privateController(t, config, 200, address)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateFenceable = true; return nil }); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "fence", "on")
	out := vmOK(t, config, "start", "a")
	server := strings.TrimPrefix(loaded(t, config).Server, "https://")
	if got := egressGiven(t, h, "a"); !slices.Equal(got.Rules.Splice, []string{server, "relay-a.example:443", "relay-b.example:8443"}) || got.Controller != server {
		t.Fatalf("spliced %v, controller %q", got.Rules.Splice, got.Controller)
	}
	if status := vmOK(t, config, "status"); !strings.Contains(status, "Relays from the controller, spliced unread: relay-a.example:443, relay-b.example:8443\n") {
		t.Fatalf("status %q", status)
	}
	if len(*asked) != 1 || (*asked)[0] != "/api/v2/sync/private "+testMachineID+" "+testMachineSecret {
		t.Fatalf("the controller was asked %v", *asked)
	}
	if strings.Contains(out, address) {
		t.Fatal("the address was printed")
	}
}

func TestAFencedStartIsRefusedWhenThePrivateConnectionCannotBeFound(t *testing.T) {
	const why = "reet could not ask the controller where this VM's private connection goes, so it did not start fenced."
	for _, answer := range []struct {
		status  int
		address string
	}{{500, ""}, {200, "tc-not-an-address"}, {401, ""}} {
		config, h, served := fencedMachine(t)
		address := privateAddress() + answer.address
		privateController(t, config, answer.status, address)
		if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateFenceable = true; return nil }); err != nil {
			t.Fatal(err)
		}
		vmOK(t, config, "fence", "on")
		out, err := vm(t, config, "start", "a")
		if err == nil || err.Error() != why || strings.Contains(out, address) {
			t.Fatalf("%d: out %q err %v", answer.status, out, err)
		}
		if r := makeVM(t, t.Context(), config, "b"); r != vmFailed(why) {
			t.Fatalf("%d: the controller's start: %+v", answer.status, r)
		}
		if vms, _ := h.List(); len(vms) != 0 || len(*served) != 0 {
			t.Fatalf("%d: the VMs %+v, served %v", answer.status, vms, *served)
		}
	}
}

func TestTheEgressCommandSaysWhenItsProxyStopped(t *testing.T) {
	old := vmEgressConfig
	t.Cleanup(func() { vmEgressConfig = old })
	vmEgressConfig = func() *os.File {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		w.WriteString(`{"Listed": ["not-an-address"]}`)
		w.Close()
		return r
	}
	err := runVMEgress(t.Context(), []string{"--socket", filepath.Join(t.TempDir(), "egress.sock")})
	if err == nil || err.Error() != "the VM's proxy could not read its configuration" {
		t.Fatalf("a configuration it cannot use: %v", err)
	}
}

// processAlive reports whether pid runs and is not a zombie waiting to be reaped, as vmhost judges it.
func processAlive(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	fields := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
	return len(fields) > 0 && fields[0] != "Z"
}

func TestTheVMReportStopsAFencedVMWhoseProxyDied(t *testing.T) {
	config, h, _ := fencedMachine(t)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateFenceable = true; return nil }); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "fence", "on")
	vmOK(t, config, "start", "a")
	var r struct{ QEMUPid, EgressPid int }
	b, _ := os.ReadFile(filepath.Join(h.Dir, "a", "vm.json"))
	if err := json.Unmarshal(b, &r); err != nil || r.QEMUPid == 0 || r.EgressPid == 0 {
		t.Fatalf("record %s: %v", b, err)
	}
	syscall.Kill(r.EgressPid, syscall.SIGKILL)
	// A killed process can look alive for a moment on a busy machine; the report must see it gone, as a real one would.
	for end := time.Now().Add(10 * time.Second); processAlive(r.EgressPid); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the killed proxy never went away")
		}
	}
	reported(t, vmHostReport(config))
	for end := time.Now().Add(10 * time.Second); syscall.Kill(r.QEMUPid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("QEMU still runs without its proxy after a report")
		}
	}
}

func TestFenceOnMakesANewTemplateWhenTheCurrentOneCannotRunFenced(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	_, asked := preparing(t)
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateAgent = "claude"; return nil }); err != nil {
		t.Fatal(err)
	}
	out := vmOK(t, config, "fence", "on")
	if !strings.Contains(out, "This machine's template was made before VMs could be fenced, so reet is making a new one.") ||
		!strings.Contains(out, "The template is ready.") || len(*asked) != 1 || len((*asked)[0].Setup) != 2 {
		t.Fatalf("out %q, prepared %+v", out, *asked)
	}
	if s := vmSettingsOf(t, config); !s.Fence || !s.TemplateFenceable || s.TemplateAgent != "claude" {
		t.Fatalf("settings %+v", s)
	}
	vmOK(t, config, "fence", "on") // a template that can run fenced is kept
	if len(*asked) != 1 {
		t.Fatalf("prepared again: %d", len(*asked))
	}
}

func TestANewVMFromATemplateThatCannotRunFencedNamesPrepare(t *testing.T) {
	config, h, served := fencedMachine(t)
	vmOK(t, config, "fence", "on")
	const want = "This machine's template was made before VMs could be fenced. Make a new one with reet agent vm prepare."
	if _, err := vm(t, config, "start", "a"); err == nil || err.Error() != want {
		t.Fatalf("err %v", err)
	}
	if r := makeVM(t, t.Context(), config, "b"); r != vmFailed(want) {
		t.Fatalf("the controller's start: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 0 || len(*served) != 0 {
		t.Fatalf("the VMs %+v, served %v", vms, *served)
	}
}

func TestAFencedStartNeedsItsControllerOnHTTPS(t *testing.T) {
	config, h, served := fencedMachine(t)
	if err := editAgentConfig(config, func(c *agentConfig) error {
		c.Server, c.VMs.TemplateFenceable = "http://reet.example:8080", true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "fence", "on")
	const want = "A fenced VM needs its controller on https."
	if _, err := vm(t, config, "start", "a"); err == nil || err.Error() != want {
		t.Fatalf("err %v", err)
	}
	if r := makeVM(t, t.Context(), config, "b"); r != vmFailed(want) {
		t.Fatalf("the controller's start: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 0 || len(*served) != 0 {
		t.Fatalf("the VMs %+v, served %v", vms, *served)
	}
	if out := vmOK(t, config, "start", "a", "--unfenced-once"); !strings.Contains(out, "Started a unfenced, this once.") {
		t.Fatalf("the one-off open start: %q", out)
	}
}
