package terminalhost

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testPlan(t *testing.T, env []string) ServicePlan {
	t.Helper()
	layout := privateLayout(t)
	config := filepath.Join(filepath.Dir(layout.Dir), "agent.json")
	plan, err := PlanServices(context.Background(), ServiceOptions{
		Binary: "/bin/sh", ConfigPath: config, Layout: layout, UnitDir: t.TempDir(), Env: env,
	})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestControlAgentServicePreservesTmuxAndChecksEnrollment(t *testing.T) {
	plan := testPlan(t, nil)
	if err := writePrivateFile(plan.AgentPath, []byte(plan.AgentText())); err != nil {
		t.Fatal(err)
	}
	old := runServiceOutput
	defer func() { runServiceOutput = old }()
	var calls []string
	runServiceOutput = func(_ context.Context, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return "", nil
	}
	for _, action := range []string{"stop", "start"} {
		if err := ControlAgentService(context.Background(), plan, action); err != nil {
			t.Fatal(err)
		}
	}
	for _, call := range calls {
		if strings.Contains(call, plan.TerminalName) || strings.Contains(call, plan.TerminalLabel) {
			t.Fatal("agent lifecycle touched terminal supervisor", call)
		}
	}
	calls = nil
	if err := writePrivateFile(plan.AgentPath, []byte("unrelated enrollment")); err != nil {
		t.Fatal(err)
	}
	if err := ControlAgentService(context.Background(), plan, "stop"); err == nil || len(calls) != 0 {
		t.Fatal("foreign agent service was controlled", err, calls)
	}
}

func TestPlanServicesSeparatesUnitsAndFiltersEnvironment(t *testing.T) {
	plan := testPlan(t, []string{
		"PATH=/usr/bin:/bin", "HOME=/home/tester", "USER=tester", "LOGNAME=tester", "SHELL=/bin/sh",
		"TERM=xterm-256color", "REET_TOKEN=must-not-leak", "SSH_AUTH_SOCK=/tmp/agent.sock", "BAD\nKEY=x",
	})
	agent, terminal := plan.AgentText(), plan.TerminalText()
	if !strings.Contains(agent, "--foreground") || !strings.Contains(agent, "--supervised") {
		t.Fatal("native service would detach from its supervisor")
	}
	if strings.Contains(agent+terminal, "must-not-leak") || strings.Contains(agent+terminal, "SSH_AUTH_SOCK") {
		t.Fatal("service environment inherited a credential")
	}
	if runtime.GOOS == "darwin" {
		if !strings.Contains(agent, "<key>RunAtLoad</key>") || !strings.Contains(terminal, "<string>"+plan.TmuxPath+"</string>") {
			t.Fatalf("plist content: %s\n%s", agent, terminal)
		}
		if plan.AgentLabel != "sh.reet.agent" || plan.AgentName != "sh.reet.agent.plist" {
			t.Fatalf("labels: %+v", plan)
		}
	} else {
		if !strings.Contains(agent, "ExecStart=") || !strings.Contains(agent, "Description=reet agent") {
			t.Fatalf("agent unit: %s", agent)
		}
		for _, unit := range []string{agent, terminal} {
			if !strings.Contains(unit, "NoNewPrivileges=false") || strings.Contains(unit, "NoNewPrivileges=true") {
				t.Fatal("shells would inherit a restriction that prevents sudo", unit)
			}
		}
		if !strings.Contains(agent, "UMask=0077") || strings.Contains(agent, "PartOf=") || strings.Contains(terminal, "PartOf=") {
			t.Fatalf("unit safety: %s\n%s", agent, terminal)
		}
		if !strings.Contains(terminal, "-D") || !strings.Contains(terminal, plan.Layout.Socket) || !strings.Contains(terminal, "-f") {
			t.Fatalf("terminal unit: %s", terminal)
		}
		if plan.AgentName != "reet-agent.service" || plan.TerminalName != "reet-terminal.service" {
			t.Fatalf("names: %+v", plan)
		}
	}
	if !strings.Contains(agent, "-i") || !strings.Contains(agent, plan.Binary) || !strings.Contains(agent, "agent") || !strings.Contains(agent, "run") {
		t.Fatalf("agent command: %s", agent)
	}
}

func TestPlanServicesRejectsUnsafeConfiguration(t *testing.T) {
	layout := privateLayout(t)
	config := filepath.Join(filepath.Dir(layout.Dir), "agent.json")
	for _, options := range []ServiceOptions{
		{Prefix: "Bad Prefix", Binary: "/bin/sh", ConfigPath: config, Layout: layout, UnitDir: t.TempDir()},
		{Prefix: "reet", Binary: "/does/not/exist", ConfigPath: config, Layout: layout, UnitDir: t.TempDir()},
		{Prefix: "reet", Binary: "/bin/sh", ConfigPath: filepath.Join(t.TempDir(), "missing.json"), Layout: layout, UnitDir: t.TempDir()},
	} {
		if _, err := PlanServices(context.Background(), options); err == nil {
			t.Fatalf("unsafe options accepted: %+v", options)
		}
	}
}

func TestInstallAndUninstallUseIndependentServices(t *testing.T) {
	plan := testPlan(t, []string{"PATH=/usr/bin:/bin", "HOME=/home/tester", "USER=tester", "SHELL=/bin/sh"})
	original := runServiceOutput
	defer func() { runServiceOutput = original }()
	var calls []string
	runServiceOutput = func(ctx context.Context, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "systemctl" && len(args) > 1 && args[1] == "is-active" {
			return "inactive", nil
		}
		if name == "launchctl" && len(args) > 0 && args[0] == "print" {
			return "Could not find service", errors.New("not loaded")
		}
		return "", nil
	}
	if err := Install(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{plan.AgentPath, plan.TerminalPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing unit %s", path)
		}
	}
	if runtime.GOOS == "linux" {
		terminalEnable := indexOf(calls, "systemctl --user enable "+plan.TerminalName)
		terminalRestart := indexOf(calls, "systemctl --user restart "+plan.TerminalName)
		agentEnable := indexOf(calls, "systemctl --user enable "+plan.AgentName)
		agentRestart := indexOf(calls, "systemctl --user restart "+plan.AgentName)
		if terminalEnable < 0 || terminalRestart < 0 || agentEnable < 0 || agentRestart < 0 || terminalRestart > agentEnable {
			t.Fatalf("service order: %v", calls)
		}
	}
	status := ReadStatus(context.Background(), plan)
	if !status.Installed && runtime.GOOS != "darwin" {
		t.Fatalf("status: %+v", status)
	}
	if err := Uninstall(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{plan.AgentPath, plan.TerminalPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unit not removed: %s", path)
		}
	}
}

func indexOf(values []string, want string) int {
	for i, value := range values {
		if value == want {
			return i
		}
	}
	return -1
}

func TestValidateEnvironmentAllowsOnlySafeKeys(t *testing.T) {
	got := validateEnvironment([]string{
		"PATH=/bin", "HOME=/home/tester", "REET_TOKEN=secret", "SSH_AUTH_SOCK=/tmp/x",
		"LANG=en_GB.UTF-8", "WITH\nNEWLINE=x", "NOEQUALS",
		"ANTHROPIC_CUSTOM_HEADERS=anthropic-workspace-id: wrkspc_test",
		"CLAUDE_CODE_ENTRYPOINT=sdk-cli",
	})
	joined := strings.Join(got, ",")
	if strings.Contains(joined, "secret") || strings.Contains(joined, "SSH_AUTH_SOCK") || strings.Contains(joined, "NOEQUALS") || strings.Contains(joined, "NEWLINE") {
		t.Fatalf("unsafe environment: %v", got)
	}
	if !strings.Contains(joined, "PATH=/bin") || !strings.Contains(joined, "LANG=en_GB.UTF-8") {
		t.Fatalf("safe environment missing: %v", got)
	}
	// An organisation-scoped Claude Code key needs the workspace header, and the
	// client's classification is set through the entrypoint, so both survive.
	if !strings.Contains(joined, "ANTHROPIC_CUSTOM_HEADERS=anthropic-workspace-id: wrkspc_test") || !strings.Contains(joined, "CLAUDE_CODE_ENTRYPOINT=sdk-cli") {
		t.Fatalf("claude variables missing: %v", got)
	}
}

func TestSafeEnvironmentForwardsClaudeVariables(t *testing.T) {
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "anthropic-workspace-id: wrkspc_test")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "sdk-cli")
	joined := strings.Join(safeEnvironment(), ",")
	if !strings.Contains(joined, "ANTHROPIC_CUSTOM_HEADERS=anthropic-workspace-id: wrkspc_test") || !strings.Contains(joined, "CLAUDE_CODE_ENTRYPOINT=sdk-cli") {
		t.Fatalf("claude variables not forwarded: %v", joined)
	}
}

// Copilot reads COPILOT_ALLOW_ALL as allow-all. The tmux server and the
// service keep only the allowlist, so a variable in the connector's own
// environment never turns a safe Copilot launch into an allow-all one.
func TestCopilotAllowAllNeverReachesALaunch(t *testing.T) {
	t.Setenv("COPILOT_ALLOW_ALL", "true")
	for name, env := range map[string][]string{
		"tmux server": safeEnvironment(),
		"service":     validateEnvironment(os.Environ()),
	} {
		if strings.Contains(strings.Join(env, ","), "COPILOT_ALLOW_ALL") {
			t.Fatalf("%s environment carries COPILOT_ALLOW_ALL: %v", name, env)
		}
	}
}

func TestServiceRefreshPreservesRunningTmux(t *testing.T) {
	m, _ := managerFixture(t)
	s := createManaged(t, m, 1)
	pid := managedPID(t, m, s.ID)
	config := filepath.Join(filepath.Dir(m.layout.Dir), "agent.json")
	plan, err := PlanServices(context.Background(), ServiceOptions{Binary: "/bin/sh", ConfigPath: config, Layout: m.layout, UnitDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	original := runServiceOutput
	defer func() { runServiceOutput = original }()
	var calls []string
	runServiceOutput = func(_ context.Context, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "systemctl" && len(args) > 1 && args[1] == "is-active" {
			return "active", nil
		}
		return "", nil
	}
	if err := Install(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	if managedPID(t, m, s.ID) != pid {
		t.Fatal("refresh killed local shell")
	}
	if indexOf(calls, "systemctl --user restart "+plan.TerminalName) >= 0 {
		t.Fatal("refresh restarted terminal unit")
	}
	for _, call := range calls {
		if strings.HasPrefix(call, "launchctl bootout ") && strings.HasSuffix(call, "/"+plan.TerminalLabel) {
			t.Fatal("refresh stopped terminal LaunchAgent")
		}
	}
}
