package scan

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

// atATerminal makes the set-up read its answers as if they were typed, on a
// Linux machine.
func atATerminal(t *testing.T) {
	t.Helper()
	oldInteractive, oldOS := vmInteractive, vmOS
	vmInteractive, vmOS = func(io.Reader) bool { return true }, "linux"
	t.Cleanup(func() { vmInteractive, vmOS = oldInteractive, oldOS })
}

func vmSetupRun(t *testing.T, config, answers string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := runVMSetup(append(args, "--config", config), strings.NewReader(answers), &out, "test")
	return out.String(), err
}

func TestVMSetupWalksAFreshMachine(t *testing.T) {
	config, _ := vmMachine(t)
	_, asked := preparing(t)
	atATerminal(t)
	typed(t, "a-hidden-value\n")
	out, err := vmSetupRun(t, config, "yes\n\nyes\nno\nno\n")
	if err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	for _, want := range []string{
		"reet · run agent sessions in VMs on studio\n",
		"\n1 of 5  This machine\n  ✓ ",
		"\n2 of 5  Turn VMs on\n",
		"  ✓ VMs are on\n",
		"\n3 of 5  The template\n",
		"The template is ready.",
		"\n4 of 5  Sign-ins handed to each VM\n",
		"Each VM started from now on is handed ANTHROPIC_API_KEY.\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("set-up did not say %q:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, vmReady) || strings.Count(out, "Ready.") != 1 || strings.Contains(out, "a-hidden-value") {
		t.Fatalf("set-up ended:\n%s", out)
	}
	c := loaded(t, config)
	if !c.VMs.On || c.VMs.TemplateAgent != "claude" || c.VMs.SignIns["ANTHROPIC_API_KEY"] != "a-hidden-value" {
		t.Fatalf("stored on=%v agent=%q", c.VMs.On, c.VMs.TemplateAgent)
	}
	if _, has := c.VMs.SignIns["GH_TOKEN"]; has {
		t.Fatal("a sign-in that was declined was stored")
	}
	if len(*asked) != 1 || len((*asked)[0].Setup) != 2 {
		t.Fatalf("the template was built %d times, or without Claude Code", len(*asked))
	}
}

func TestVMSetupStopsOnAMachineThatCannot(t *testing.T) {
	config, _ := vmMachine(t, "This machine has no /dev/kvm.", "passt is not installed.")
	atATerminal(t)
	out, err := vmSetupRun(t, config, "yes\nyes\nyes\nyes\n")
	if err == nil || !strings.Contains(err.Error(), "reet agent vm setup") {
		t.Fatalf("set-up on a machine that cannot: %v", err)
	}
	for _, want := range []string{"  ✕ This machine has no /dev/kvm.\n", "  ✕ passt is not installed.\n", "sudo apt-get install qemu-system-x86 qemu-utils passt\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("set-up did not say %q:\n%s", want, out)
		}
	}
	if c := loaded(t, config); (c.VMs != nil && c.VMs.On) || strings.Contains(out, "2 of 5") {
		t.Fatalf("VMs were turned on where they cannot run:\n%s", out)
	}
}

func TestVMSetupChangesNothingWhenDeclined(t *testing.T) {
	config, _ := vmMachine(t)
	_, asked := preparing(t)
	atATerminal(t)
	out, err := vmSetupRun(t, config, "no\n")
	if err != nil || !strings.HasSuffix(out, "VMs stay off. Nothing was changed.\n") {
		t.Fatalf("declined: %v\n%s", err, out)
	}
	if c := loaded(t, config); c.VMs != nil || len(*asked) != 0 {
		t.Fatalf("declining changed something: %+v", c.VMs)
	}
}

func TestVMSetupSkipsWhatIsDone(t *testing.T) {
	config, h := vmMachine(t)
	_, asked := preparing(t)
	atATerminal(t)
	vmOK(t, config, "on")
	vmOK(t, config, "prepare", "--agent", "claude")
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "GH_TOKEN"} {
		typed(t, "a-hidden-value")
		vmOK(t, config, "signin", "set", name)
	}
	// Only the fence is still to ask about.
	out, err := vmSetupRun(t, config, "no\n")
	if err != nil {
		t.Fatalf("set-up with everything done: %v\n%s", err, out)
	}
	for _, want := range []string{"  ✓ VMs are on\n", ", with Claude Code in it\n", "  ✓ CLAUDE_CODE_OAUTH_TOKEN is handed to each VM\n", "  ✓ GH_TOKEN is handed to each VM\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("set-up did not say %q:\n%s", want, out)
		}
	}
	if len(*asked) != 1 || !strings.HasSuffix(out, "\n"+vmReady) {
		t.Fatalf("a template that has Claude Code was built again, or the end is wrong:\n%s", out)
	}
}

func TestVMSetupOffersToRebuildATemplateWithNoAgent(t *testing.T) {
	config, h := vmMachine(t)
	_, asked := preparing(t)
	atATerminal(t)
	vmOK(t, config, "on")
	vmOK(t, config, "prepare")
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Enter keeps the template: building again is never the default.
	out, err := vmSetupRun(t, config, "\nno\nno\n")
	if err != nil || !strings.Contains(out, "It lacks Claude Code.\n") || len(*asked) != 1 {
		t.Fatalf("kept: %v, built %d times\n%s", err, len(*asked), out)
	}
	if strings.Contains(out, "Anthropic API key") {
		t.Fatalf("a key for Claude Code was asked for a template without it:\n%s", out)
	}
	if out, err = vmSetupRun(t, config, "yes\nno\nno\nno\n"); err != nil || len(*asked) != 2 || loaded(t, config).VMs.TemplateAgent != "claude" {
		t.Fatalf("rebuilt: %v, built %d times\n%s", err, len(*asked), out)
	}
}

func TestVMSetupWithoutATerminalChangesNothing(t *testing.T) {
	config, _ := vmMachine(t)
	out, err := vmSetupRun(t, config, "yes\nyes\nyes\nyes\n")
	if err == nil || !strings.Contains(err.Error(), "reet agent vm on") || !strings.Contains(err.Error(), "reet agent vm prepare --agent claude") {
		t.Fatalf("set-up without a terminal: %v\n%s", err, out)
	}
	if c := loaded(t, config); c.VMs != nil {
		t.Fatalf("set-up without a terminal changed %+v", c.VMs)
	}
}

func TestVMSetupStopsWhenInputEnds(t *testing.T) {
	config, _ := vmMachine(t)
	_, asked := preparing(t)
	atATerminal(t)
	out, err := vmSetupRun(t, config, "yes\n")
	if err == nil || !strings.Contains(err.Error(), "reet agent vm setup") {
		t.Fatalf("input ended at the template's question: %v\n%s", err, out)
	}
	// What was answered yes stays; what was not asked did not happen.
	if c := loaded(t, config); !c.VMs.On || len(*asked) != 0 {
		t.Fatalf("on=%v, built %d times", c.VMs.On, len(*asked))
	}
}

func TestTheOfferAsksOnceAndDefaultsToNo(t *testing.T) {
	config, _ := vmMachine(t)
	_, asked := preparing(t)
	atATerminal(t)
	out, err := vmSetupRun(t, config, "\n", "--offer")
	if err != nil || !strings.Contains(out, "your machine, your consent") || !strings.HasSuffix(out, "VMs stay off. Turn them on later with reet agent vm setup --config '"+config+"'.\n") {
		t.Fatalf("offer, Enter: %v\n%s", err, out)
	}
	if c := loaded(t, config); c.VMs != nil {
		t.Fatalf("Enter turned VMs on: %+v", c.VMs)
	}
	// Yes is the consent: the set-up does not ask to turn VMs on a second time.
	out, err = vmSetupRun(t, config, "yes\nno\nno\nno\n", "--offer")
	if err != nil || !loaded(t, config).VMs.On || len(*asked) != 0 || strings.Contains(out, "Let reet start VMs") {
		t.Fatalf("offer, yes: %v\n%s", err, out)
	}
	// Input that ends pauses the set-up and never fails the installer.
	vmOK(t, config, "off")
	out, err = vmSetupRun(t, config, "yes\n", "--offer")
	if err != nil || !strings.Contains(out, "VM set-up paused: ") || !strings.HasSuffix(out, "Resume with: reet agent vm setup --config '"+config+"'\n") {
		t.Fatalf("offer, input ended: %v\n%s", err, out)
	}
}

func TestTheOfferSaysNothingWhereVMsCannotBe(t *testing.T) {
	config, _ := vmMachine(t)
	atATerminal(t)
	vmOS = "darwin"
	if out, err := vmSetupRun(t, config, "yes\n", "--offer"); err != nil || out != "" {
		t.Fatalf("offer off Linux: %v %q", err, out)
	}
	vmOS = "linux"
	vmOK(t, config, "on")
	if out, err := vmSetupRun(t, config, "yes\n", "--offer"); err != nil || out != "" {
		t.Fatalf("offer with VMs on: %v %q", err, out)
	}
	vmOK(t, config, "off")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.TerminalEnabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if out, err := vmSetupRun(t, config, "yes\n", "--offer"); err != nil || out != "" {
		t.Fatalf("offer with terminal access off: %v %q", err, out)
	}
}

func TestTheOfferWithoutATerminalIsOneLine(t *testing.T) {
	config, _ := vmMachine(t)
	oldOS := vmOS
	vmOS = "linux"
	t.Cleanup(func() { vmOS = oldOS })
	want := "Running agent sessions in VMs is a separate local opt-in. Run reet agent vm setup --config '" + config + "' in your terminal to turn it on for this machine.\n"
	if out, err := vmSetupRun(t, config, "yes\n", "--offer"); err != nil || out != want {
		t.Fatalf("offer without a terminal: %v %q", err, out)
	}
	if c := loaded(t, config); c.VMs != nil {
		t.Fatalf("it changed %+v", c.VMs)
	}
}

// A sign-in that is not kept (here: Enter at the hidden prompt) is said, and
// the set-up carries on to the next one and to what is left.
func TestVMSetupCarriesOnWhenASignInIsNotKept(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	atATerminal(t)
	typed(t, "\n")
	out, err := vmSetupRun(t, config, "yes\n\nyes\nno\nno\n")
	if err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	for _, want := range []string{
		"  ! ANTHROPIC_API_KEY was not kept: ",
		"reet agent vm signin set ANTHROPIC_API_KEY hands it later.\n",
		"Hand each VM a GitHub token",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("set-up did not say %q:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, vmReady) {
		t.Fatalf("set-up ended:\n%s", out)
	}
}

func TestVMSetupSaysHowToCarryOnWhenTheBuildFails(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	vmPrepare = func(context.Context, *vmhost.Host, vmhost.PrepareOptions) error {
		return errors.New("the image could not be fetched")
	}
	atATerminal(t)
	out, err := vmSetupRun(t, config, "yes\nyes\n")
	if err == nil || !strings.Contains(err.Error(), "the image could not be fetched") ||
		!strings.HasSuffix(err.Error(), "What was answered is kept; run reet agent vm setup --config '"+config+"' to carry on") {
		t.Fatalf("a failed build: %v\n%s", err, out)
	}
	if !loaded(t, config).VMs.On {
		t.Fatal("the yes to VMs was not kept")
	}
}

// The questions name what is handed, so that none reads as the place to paste
// a key: an answer typed there is shown on the screen.
func TestVMSetupAsksToHandAKeyNotForTheKey(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	atATerminal(t)
	out, err := vmSetupRun(t, config, "yes\nyes\nno\nno\nno\n")
	if err != nil || !strings.Contains(out, "Hand each VM an Anthropic API key, so Claude Code is signed in inside it? (yes/no)") ||
		!strings.Contains(out, "Hand each VM a GitHub token, to clone private repositories and push? (yes/no)") {
		t.Fatalf("questions: %v\n%s", err, out)
	}
}

func TestVMSetupEnrolsAPersonalTokenMachineAgain(t *testing.T) {
	c := newCodeController(t)
	config, restarts := tokenEnrolled(t, c, true)
	vmStubs(t)
	_, _ = preparing(t)
	atATerminal(t)
	typed(t, "a-hidden-value\n")
	t.Setenv("REET_ENROL_CODE", c.code(t))
	before := loaded(t, config)
	out, err := vmSetupRun(t, config, "yes\nyes\n\nyes\nno\nno\n")
	if err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	after := loaded(t, config)
	if before.Token == "" || after.Token != "" || after.Secret == before.Secret || !after.VMs.On {
		t.Fatalf("token %q -> %q, VMs on=%v", before.Token, after.Token, after.VMs != nil && after.VMs.On)
	}
	for _, want := range []string{"enrolled with a personal token", "Machines, Add a machine", "Enrolled studio again with a code"} {
		if !strings.Contains(out, want) {
			t.Fatalf("set-up did not say %q:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, vmReady) || len(*restarts) != 1 {
		t.Fatalf("ended %q after %d restarts", out, len(*restarts))
	}
}

func TestVMSetupChangesNothingWhenAPersonalTokenIsKept(t *testing.T) {
	c := newCodeController(t)
	config, restarts := tokenEnrolled(t, c, true)
	vmStubs(t)
	atATerminal(t)
	before := loaded(t, config)
	out, err := vmSetupRun(t, config, "no\n")
	if err == nil || !strings.Contains(err.Error(), "reet agent vm setup") {
		t.Fatalf("set-up declined: %v\n%s", err, out)
	}
	if after := loaded(t, config); after.Token != before.Token || after.Secret != before.Secret || len(*restarts) != 0 {
		t.Fatal("a declined enrolment changed the machine")
	}
}

func TestACheckSaysAPersonalTokenCannotHostVMs(t *testing.T) {
	check := vmCheck
	h := vmhost.New(t.TempDir(), vmhost.Limits{})
	if missing := check(h, agentConfig{Token: "personal"}, false); len(missing) == 0 || !strings.Contains(missing[0], "personal token") || !strings.Contains(missing[0], "reet agent vm setup") {
		t.Fatalf("a personal token: %q", missing)
	}
	for _, line := range check(h, agentConfig{ID: "a", Secret: "b"}, false) {
		if strings.Contains(line, "personal token") {
			t.Fatalf("a machine with its own credential: %q", line)
		}
	}
}

func TestVMSetupRestartsTheAgentUnderItsServicePrefix(t *testing.T) {
	c := newCodeController(t)
	config, _ := tokenEnrolled(t, c, true)
	var prefixes []string
	controlAgentFn = func(action, cfg, prefix string, out io.Writer) error {
		prefixes = append(prefixes, prefix)
		return nil
	}
	vmStubs(t)
	_, _ = preparing(t)
	atATerminal(t)
	typed(t, "a-hidden-value\n")
	t.Setenv("REET_ENROL_CODE", c.code(t))
	if out, err := vmSetupRun(t, config, "yes\nyes\n\nyes\nno\nno\n", "--service-prefix", "studio"); err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	if len(prefixes) != 1 || prefixes[0] != "studio" {
		t.Fatalf("the agent was restarted under %q", prefixes)
	}
}

func TestSetupOffersToFenceANewMachine(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	atATerminal(t)
	typed(t, "sk-ant-api03-hidden-value-0123456789\n")
	// Enter answers the fence question, as it does the build and the API key.
	out, err := vmSetupRun(t, config, "yes\n\nyes\nno\n\n")
	if err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	if !strings.Contains(out, "\n5 of 5  Fence VMs\n") || !strings.Contains(out, "Fence VMs on this machine? (yes/no) [yes]") {
		t.Fatalf("the fence was not offered with yes as the default:\n%s", out)
	}
	c := loaded(t, config)
	if !c.VMs.Fence || len(c.VMs.CAs) != 1 || len(c.VMs.Allow) == 0 {
		t.Fatalf("Enter did not fence: %+v", c.VMs)
	}
}

func TestSetupAsksAMachineWithVMsAndDefaultsToNo(t *testing.T) {
	config, h := vmMachine(t)
	preparing(t)
	atATerminal(t)
	if err := os.MkdirAll(filepath.Join(h.Dir, "old"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.Dir, "old", "vm.json"), []byte(`{"name":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	typed(t, "a-hidden-value\n")
	out, err := vmSetupRun(t, config, "yes\n\nyes\nno\n\n")
	if err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Fence VMs on this machine? (yes/no) [no]") || loaded(t, config).VMs.Fence {
		t.Fatalf("a machine with VMs was fenced by Enter:\n%s", out)
	}
}

func TestSetupAsksForTheHostsOfASignInWithNoRoute(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	atATerminal(t)
	if err := editAgentConfig(config, func(c *agentConfig) error {
		c.VMs = &vmSettings{SignIns: map[string]string{"NPM_TOKEN": "npm_hiddenValue0123456789abcdef"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// On, no template, no Anthropic key, no GitHub token; fence, a bad host, then a good one.
	out, err := vmSetupRun(t, config, "yes\nno\nno\nno\nyes\nnot a host/\nregistry.npmjs.org\n")
	if err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	c := loaded(t, config)
	if !c.VMs.Fence || strings.Join(c.VMs.Routes["NPM_TOKEN"], ",") != "registry.npmjs.org" {
		t.Fatalf("fence=%v routes=%v\n%s", c.VMs.Fence, c.VMs.Routes, out)
	}
}

func TestSetupRefusesPlainBesideHostsAndAcceptsItAlone(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	atATerminal(t)
	if err := editAgentConfig(config, func(c *agentConfig) error {
		c.VMs = &vmSettings{SignIns: map[string]string{"NPM_TOKEN": "x"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	out, err := vmSetupRun(t, config, "yes\nno\nno\nno\nyes\nfoo.com,plain\nplain,foo.com\nplain\n")
	if err != nil {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	if n := strings.Count(out, "not both."); n != 2 {
		t.Fatalf("refused %d times, want 2:\n%s", n, out)
	}
	c := loaded(t, config)
	if !c.VMs.Plain["NPM_TOKEN"] || len(c.VMs.Routes["NPM_TOKEN"]) != 0 || !c.VMs.Fence {
		t.Fatalf("plain=%v routes=%v fence=%v", c.VMs.Plain, c.VMs.Routes, c.VMs.Fence)
	}
}
