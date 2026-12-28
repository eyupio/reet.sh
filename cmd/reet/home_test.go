package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCLIProbe(t *testing.T) {
	if os.Getenv("REET_CLI_PROBE") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{"reet"}, os.Args[i+1:]...)
			main()
			os.Exit(0)
		}
	}
	os.Exit(99)
}

func TestRemovedDashboardAndPlainCompatibilityEntryPoints(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"tui"}, 2, ""},
		{[]string{"version", "--tui"}, 1, ""},
		{[]string{"--non-interactive", "version"}, 0, "reet dev (unknown)"},
		{[]string{"--no-animation", "version"}, 0, "reet dev (unknown)"},
		{[]string{"help"}, 0, "Check & maintain"},
	} {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLIProbe$", "--"}, tc.args...)...)
		cmd.Env = append(cleanHomeEnvironment(os.Environ()), "REET_CLI_PROBE=1")
		output, err := cmd.Output()
		code := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		if code != tc.code || !strings.Contains(string(output), tc.out) || strings.Contains(string(output), "\x1b") {
			t.Fatalf("%v: code=%d out=%q err=%v", tc.args, code, output, err)
		}
	}
}

// Removed skill commands say what replaced them instead of failing as an
// unknown command, and change nothing.
func TestRemovedSkillCommandsNameTheirReplacement(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"sync"}, "reet sync has been removed. Archive or restore skills on the Skills page, and machines that follow your library keep up."},
		{[]string{"sync", "--apply", "--target", "abc"}, "reet sync has been removed."},
		{[]string{"agent", "library-import"}, "reet agent library-import has been removed. Skills found on a machine that follows your library appear on the Skills page under New on a machine, where you keep or archive them."},
		{[]string{"agent", "library-import", "--folder", "/tmp/skills"}, "reet agent library-import has been removed."},
	} {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLIProbe$", "--"}, tc.args...)...)
		cmd.Env = append(cleanHomeEnvironment(os.Environ()), "REET_CLI_PROBE=1", "HOME="+t.TempDir())
		output, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 {
			t.Fatalf("%v: err=%v out=%q", tc.args, err, output)
		}
		text := string(output)
		if !strings.Contains(text, tc.want) || strings.Contains(text, "usage:") || strings.Count(strings.TrimSpace(text), "\n") != 0 {
			t.Fatalf("%v: %q", tc.args, text)
		}
	}
}

func TestUpgradeContinuationKeepsSelectedCommandAndFlagsAndClearsMarkers(t *testing.T) {
	for _, command := range []string{"upgrade", "update"} {
		t.Run(command, func(t *testing.T) {
			args := []string{command, "--version", "dev", "--state-dir", "/tmp/reet state", "--no-animation", "--skip-terminal-setup"}
			calls := 0
			err := resumeUpgrade("/opt/reet", args, func(path string, argv, env []string) error {
				calls++
				if path != "/opt/reet" || !slices.Equal(argv, append([]string{path}, args...)) {
					t.Fatalf("argv=%v", argv)
				}
				for _, entry := range env {
					key, value, _ := strings.Cut(entry, "=")
					if key == homeReturnEnv || key == homeResumeEnv {
						t.Setenv(key, value)
					}
				}
				return nil
			})
			if err != nil || calls != 1 {
				t.Fatal(err, calls)
			}
			r, err := takeHomeContinuation(args)
			if err != nil || r == nil || !slices.Equal(r.Args, args) {
				t.Fatal(r, err)
			}
			for _, key := range []string{homeReturnEnv, homeResumeEnv} {
				if _, ok := os.LookupEnv(key); ok {
					t.Fatal("stale marker", key)
				}
			}
			runs := 0
			pauses := 0
			code, err := homeLoop(homeActions{
				choose: func() ([]string, error) { return nil, nil },
				run:    func([]string) (homeRun, error) { runs++; return homeRun{}, nil },
				pause:  func(int) (bool, error) { pauses++; return false, nil },
			}, nil, r)
			if code != 0 || err != nil || runs != 0 || pauses != 1 {
				t.Fatal("completed upgrade repeated", runs, pauses, err)
			}
		})
	}
}

func TestAnUpgradeReplacementFromHomeReexecsTheSelectedFlagsExactlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reet")
	if err := os.WriteFile(path, []byte("old"), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"upgrade", "--version", "dev", "--state-dir", "/tmp/reet state", "--no-animation"}
	runs, reexecs := 0, 0
	code, err := runHomeSelection(path, args, func(got []string) int {
		runs++
		if !slices.Equal(got, args) {
			t.Fatal(got)
		}
		if err := os.WriteFile(path+".next", []byte("new"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".next", path); err != nil {
			t.Fatal(err)
		}
		return 0
	}, func(got string, argv, env []string) error {
		reexecs++
		if got != path || !slices.Equal(argv[1:], args) || !slices.Contains(env, homeReturnEnv+"=1") {
			t.Fatal(got, argv)
		}
		return nil
	})
	if code != 0 || err != nil || runs != 1 || reexecs != 1 {
		t.Fatal(code, err, runs, reexecs)
	}
	_, err = runHomeSelection(path, args, func([]string) int { return 0 }, func(string, []string, []string) error { t.Fatal("unchanged check re-execed"); return nil })
	if err != nil {
		t.Fatal(err)
	}
}

func TestInvalidUpgradeContinuationCannotSkipAnotherCommand(t *testing.T) {
	t.Setenv(homeReturnEnv, "1")
	t.Setenv(homeResumeEnv, `{"Args":["upgrade","--yes"],"Code":0}`)
	if _, err := takeHomeContinuation([]string{"doctor"}); err == nil {
		t.Fatal("stale continuation accepted")
	}
	if os.Getenv(homeReturnEnv) != "" || os.Getenv(homeResumeEnv) != "" {
		t.Fatal("markers not cleared on invalid continuation")
	}
}

func TestScanAndDoctorGetTheTerminalOnlyWhenTheyHaveToAsk(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		args []string
		own  bool // of both, unless args names one
	}{
		{"nothing set", nil, nil, true},
		{"no token", map[string]string{"REET_URL": "https://reet.example"}, nil, true},
		{"no server", map[string]string{"REET_TOKEN": "x"}, nil, true},
		{"both set", map[string]string{"REET_URL": "https://reet.example", "REET_TOKEN": "x"}, nil, false},
		{"server given", map[string]string{"REET_TOKEN": "x"}, []string{"--server", "https://reet.example"}, false},
		{"structured", nil, []string{"--json"}, false},
		{"help", nil, []string{"--help"}, false},
		{"dry run", nil, []string{"scan", "--dry-run"}, false},
		{"token given", map[string]string{"REET_URL": "https://reet.example"}, []string{"scan", "--token=x"}, false},
		{"doctor's own pair", map[string]string{"REET_CONTROLLER_URL": "https://reet.example", "REET_CONTROLLER_TOKEN": "x"}, []string{"doctor"}, false},
		{"scan has no such pair", map[string]string{"REET_CONTROLLER_URL": "https://reet.example", "REET_CONTROLLER_TOKEN": "x"}, []string{"scan"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			for key, value := range map[string]string{"HOME": home, "XDG_CONFIG_HOME": filepath.Join(home, "config"), "REET_ENV_FILE": "",
				"REET_URL": "", "REET_TOKEN": "", "REET_CONTROLLER_URL": "", "REET_CONTROLLER_TOKEN": ""} {
				t.Setenv(key, value)
			}
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			runs := [][]string{append([]string{"scan"}, tc.args...), append([]string{"doctor"}, tc.args...)}
			if len(tc.args) > 0 && !strings.HasPrefix(tc.args[0], "-") {
				runs = [][]string{tc.args}
			}
			for _, args := range runs {
				if got := ownsTerminal(args); got != tc.own {
					t.Errorf("%v owns terminal=%v, want %v", args, got, tc.own)
				}
			}
		})
	}
}

func TestOwnsTerminalClassification(t *testing.T) {
	t.Setenv("REET_URL", "https://reet.example")
	t.Setenv("REET_TOKEN", "x")
	for _, tc := range []struct {
		args []string
		own  bool
	}{
		{[]string{"doctor"}, false},
		{[]string{"healthcheck"}, true},
		{[]string{"scan", "--prune"}, false},
		{[]string{"sync"}, false},
		{[]string{"setup", "scan"}, false},
		{[]string{"setup", "profile"}, true},
		{[]string{"setup", "profile", "list"}, false},
		{[]string{"setup", "profile", "push", "x"}, true},
		{[]string{"backup", "list"}, false},
		{[]string{"backup", "restore"}, true},
		{[]string{"branches", "status"}, false},
		{[]string{"branches", "prune", "--yes"}, true},
		{[]string{"terminal", "status"}, false},
		{[]string{"terminal", "start"}, true},
		{[]string{"agent", "status"}, false},
		{[]string{"agent", "enroll"}, true},
		{[]string{"agent", "vm", "setup"}, true},
		{[]string{"agent", "vm", "signin", "set", "GH_TOKEN"}, true},
		{[]string{"agent", "vm", "signin", "claude"}, true},
		{[]string{"agent", "vm", "prepare"}, false},
		{[]string{"agent", "vm", "status"}, false},
		{[]string{"agent", "vm", "--help"}, false},
		{[]string{"agent", "terminal", "setup"}, true},
		{[]string{"agent", "terminal", "status"}, false},
		{[]string{"agent", "skill", "import", "--name", "x"}, false},
		{[]string{"agent", "skill", "import", "--name", "x", "--upload"}, true},
		{[]string{"agent", "skill", "import", "--name", "x", "--upload", "--yes"}, false},
		{[]string{"agent", "enroll", "--help"}, false},
		{[]string{"serve", "--help"}, false},
		{[]string{"setup", "backup", "--preview"}, false},
		{[]string{"setup", "backup"}, true},
		{[]string{"setup", "backup", "--password-file", "-"}, true},
		{[]string{"setup", "backup", "--password-file", "/tmp/p"}, false},
		{[]string{"setup", "verify", "ID"}, true},
		{[]string{"setup", "verify", "--password-file=/tmp/p", "ID"}, false},
		{[]string{"install"}, true},
		{[]string{"upgrade"}, true},
		{[]string{"serve"}, true},
	} {
		if got := ownsTerminal(tc.args); got != tc.own {
			t.Fatalf("%v owns terminal=%v, want %v", tc.args, got, tc.own)
		}
	}
}

func TestCapturedChildOutputGoesToTheWriterWithoutPrompts(t *testing.T) {
	var out strings.Builder
	code := runHomeCaptured(context.Background(), "/bin/sh", []string{"-c", "printf 'captured\\n'; test -z \"$REET_NON_INTERACTIVE\" && exit 9; exit 0"}, &out)
	if code != 0 || !strings.Contains(out.String(), "captured") {
		t.Fatalf("code=%d output=%q", code, out.String())
	}
}

func TestHomePreservesFailureExitStatusAndDoesNotRetry(t *testing.T) {
	runs := 0
	code, err := homeLoop(homeActions{
		choose: func() ([]string, error) { return []string{"doctor", "--json"}, nil },
		run: func(args []string) (homeRun, error) {
			runs++
			if !slices.Equal(args, []string{"doctor", "--json"}) {
				t.Fatal(args)
			}
			return homeRun{code: 7, quit: true}, nil
		},
		pause: func(int) (bool, error) {
			t.Fatal("captured command used the scrollback pause")
			return true, nil
		},
	}, nil, nil)
	if err != nil || code != 7 || runs != 1 {
		t.Fatal(code, err, runs)
	}
}

func TestFailedReexecReturnsTheFailureWithoutRetryingUpgrade(t *testing.T) {
	want := errors.New("exec refused")
	calls := 0
	err := resumeUpgrade("/opt/reet", []string{"upgrade", "--version", "dev"}, func(string, []string, []string) error { calls++; return want })
	if !errors.Is(err, want) || calls != 1 {
		t.Fatal(err, calls)
	}
}

func TestStructuredArgumentsDisableInteractivePresentation(t *testing.T) {
	for _, args := range [][]string{{"--json"}, {"--json=true"}, {"--output", "json"}, {"--output=json"}, {"--non-interactive"}} {
		if !structuredArgs(args) {
			t.Fatal(args)
		}
	}
	if structuredArgs([]string{"--json=false"}) {
		t.Fatal("false JSON flag treated as structured")
	}
}

func TestHomeChildExitStatusAndContextCancellation(t *testing.T) {
	if code := runHomeCommand(context.Background(), "/bin/sh", []string{"-c", "exit 7"}); code != 7 {
		t.Fatal(code)
	}
	if code := runHomeCommand(context.Background(), "/bin/sh", []string{"-c", "kill -TERM $$"}); code != 143 {
		t.Fatal(code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := runHomeCommand(ctx, "/bin/sh", []string{"-c", "trap 'exit 19' INT; while :; do :; done"}); code == 0 {
		t.Fatal("cancelled child reported success")
	}
}
