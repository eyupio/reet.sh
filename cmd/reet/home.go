package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/eyupio/reet.sh/internal/cliui"
	"github.com/eyupio/reet.sh/internal/scan"
)

const homeReturnEnv = "REET_RETURN_HOME"
const homeResumeEnv = "REET_UPGRADE_CONTINUATION"

type homeResult struct {
	Args []string
	Code int
}

func cleanHomeEnvironment(env []string) []string {
	return slices.DeleteFunc(append([]string{}, env...), func(s string) bool {
		return strings.HasPrefix(s, homeReturnEnv+"=") || strings.HasPrefix(s, homeResumeEnv+"=")
	})
}

// The operation already finished, including cleanup, in the previous process.
// Resume its result after exec, never repeat the upgrade. Bind the marker to
// the original argv so stale continuation state cannot affect another command.
func takeHomeContinuation(args []string) (*homeResult, error) {
	returnHome, raw := os.Getenv(homeReturnEnv), os.Getenv(homeResumeEnv)
	_ = os.Unsetenv(homeReturnEnv)
	_ = os.Unsetenv(homeResumeEnv)
	if returnHome == "" && raw == "" {
		return nil, nil
	}
	var r homeResult
	valid := returnHome == "1" && len(raw) <= 64<<10 && json.Unmarshal([]byte(raw), &r) == nil &&
		r.Code == 0 && slices.Equal(args, r.Args) && len(args) > 0 &&
		(args[0] == "upgrade" || args[0] == "update")
	if !valid {
		return nil, fmt.Errorf("invalid upgrade continuation; restart reet (the upgrade will not be repeated)")
	}
	return &r, nil
}

func resumeUpgrade(path string, args []string, reexec func(string, []string, []string) error) error {
	raw, err := json.Marshal(homeResult{Args: args})
	if err != nil {
		return err
	}
	env := append(cleanHomeEnvironment(os.Environ()), homeReturnEnv+"=1", homeResumeEnv+"="+string(raw))
	return reexec(path, append([]string{path}, args...), env)
}

type homeRun struct {
	code int
	quit bool
}

type homeActions struct {
	choose func() ([]string, error)
	run    func([]string) (homeRun, error)
	pause  func(int) (bool, error)
}

// machineStatus is what home says about this machine.
func machineStatus() cliui.Status {
	good, text, next := scan.HomeStatus(scan.AgentConfigPath())
	return cliui.Status{Good: good, Text: text, Next: next}
}

func homeLoop(a homeActions, initial []string, resumed *homeResult) (int, error) {
	if resumed != nil {
		quit, err := a.pause(resumed.Code)
		if quit || err != nil {
			return resumed.Code, err
		}
	}
	for {
		args := initial
		initial = nil
		if len(args) == 0 {
			var err error
			args, err = a.choose()
			if err != nil || len(args) == 0 {
				return 0, err
			}
		}
		result, err := a.run(args)
		if err != nil {
			return 1, err
		}
		if result.quit {
			return result.code, nil
		}
	}
}

func runHome(initial []string, resumed *homeResult) (int, error) {
	path, err := os.Executable()
	if err != nil {
		return 1, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return 1, err
	}
	ctx := context.Background()
	home := cliui.NewHome(version, machineStatus)
	return homeLoop(homeActions{
		choose: func() ([]string, error) { return home.Choose(ctx, os.Stdin, os.Stdout) },
		// A resumed upgrade re-executed inside the frame its first half opened.
		pause: func(code int) (bool, error) {
			defer cliui.LeaveFrame(os.Stdout)
			return cliui.Pause(ctx, os.Stdin, os.Stdout, code)
		},
		run: func(args []string) (homeRun, error) {
			// Commands that must prompt or own the terminal run on the
			// interface's own screen with the real terminal attached. The rest
			// run under the output view. Neither leaves reet for the shell's
			// scrollback.
			label := strings.Join(append([]string{"reet"}, args...), " ")
			if ownsTerminal(args) {
				cliui.EnterFrame(os.Stdout, label)
				defer cliui.LeaveFrame(os.Stdout)
				code, err := runHomeSelection(path, args, func(args []string) int { return runHomeCommand(ctx, path, args) }, reexecBinary)
				if err != nil {
					return homeRun{}, err
				}
				quit, err := cliui.Pause(ctx, os.Stdin, os.Stdout, code)
				return homeRun{code: code, quit: quit}, err
			}
			code, quit, err := cliui.RunOutput(ctx, os.Stdin, os.Stdout, label, func(ctx context.Context, out io.Writer) (int, error) {
				return runHomeCaptured(ctx, path, args, out), nil
			})
			if err != nil {
				return homeRun{}, err
			}
			return homeRun{code: code, quit: quit}, nil
		},
	}, initial, resumed)
}

func runHomeSelection(path string, args []string, run func([]string) int, reexec func(string, []string, []string) error) (int, error) {
	before, _ := os.Stat(path)
	code := run(args)
	after, err := os.Stat(path)
	upgrade := len(args) > 0 && (args[0] == "upgrade" || args[0] == "update")
	changed := err == nil && before != nil && !os.SameFile(before, after)
	runUpgrade := code == 0 && upgrade
	if runUpgrade && changed {
		if err := resumeUpgrade(path, args, reexec); err != nil {
			return code, fmt.Errorf("upgrade finished, but could not restart home: %w", err)
		}
	}
	return code, nil
}

// Commands that may prompt, start a server, or replace the running binary own
// the real terminal. Everything else is captured into the output view.
func ownsTerminal(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		return false // help never prompts, and the output view scrolls
	}
	action := ""
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		action = args[1]
	}
	switch args[0] {
	case "configure", "install", "init", "upgrade", "update", "serve", "healthcheck":
		return true
	case "terminal":
		return action == "start" || action == "restart"
	case "setup":
		// Reading a profile asks nothing.
		return action == "profile" && !(len(args) > 2 && (args[2] == "list" || args[2] == "show")) || action == "restore" || action == "rollback" ||
			(action == "verify" || action == "backup" && !slices.Contains(args, "--preview")) && !passphraseInFile(args)
	case "backup":
		return action == "restore" || action == "open" || action == "escrow" ||
			action == "unescrow" || action == "keygen"
	case "branches":
		return action == "prune"
	case "agent":
		if len(args) > 2 && (action == "vm" && (args[2] == "setup" || args[2] == "signin") || action == "terminal" && args[2] == "setup") {
			return true
		}
		return action == "enroll" || action == "skill" && slices.Contains(args, "--upload") && !slices.Contains(args, "--yes")
	}
	return false
}

// passphraseInFile is whether a setup command is told which file holds its passphrase, so it asks for none.
func passphraseInFile(args []string) bool {
	for i, arg := range args {
		name, file, given := strings.Cut(arg, "=")
		if name != "--password-file" {
			continue
		}
		if !given && i+1 < len(args) {
			file = args[i+1]
		}
		return file != "" && file != "-"
	}
	return false
}

// The launcher is fully stopped before the child starts. Inheriting the real
// terminal preserves password input, confirmations and both output streams.
// Do not use CommandContext: killing a child would interrupt its recovery.
func runHomeCommand(ctx context.Context, path string, args []string) int {
	return runHomeProcess(ctx, path, args, os.Stdin, os.Stdout, os.Stderr, nil)
}

// runHomeCaptured runs a command that cannot prompt. Its output is copied into
// the view instead of the terminal, and no interactive input reaches it.
func runHomeCaptured(ctx context.Context, path string, args []string, out io.Writer) int {
	return runHomeProcess(ctx, path, args, nil, out, out, []string{"REET_NON_INTERACTIVE=1"})
}

func runHomeProcess(ctx context.Context, path string, args []string, in io.Reader, stdout, stderr io.Writer, extraEnv []string) int {
	if ctx.Err() != nil {
		return 130
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, stdout, stderr
	cmd.Env = append(cleanHomeEnvironment(os.Environ()), extraEnv...)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	done, joined := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(joined)
		cancelled := ctx.Done()
		for {
			select {
			case sig := <-signals:
				_ = cmd.Process.Signal(sig)
			case <-cancelled:
				_ = cmd.Process.Signal(os.Interrupt)
				cancelled = nil
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	close(done)
	<-joined
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if code := exit.ExitCode(); code >= 0 {
			return code
		}
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal())
		}
		return 130
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
