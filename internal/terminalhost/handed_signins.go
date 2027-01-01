package terminalhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// Where a VM's guest keeps what its host handed it, and the device its
// channel to that host is. Tests replace them.
var (
	handedSignInsFile = vmhost.SignInsFile
	vmGuestPort       = vmhost.GuestPort
)

// InVM reports whether this machine is a VM a reet host started: only such
// a guest has the channel's device.
func InVM() bool {
	_, err := os.Lstat(vmGuestPort)
	return err == nil
}

// A VM's agent answers its controller before the VM has written what its host
// handed it, so the first session of a VM started by hand could begin without
// its sign-ins. signInsAwaited is this process's one wait for them, which
// signInsWait bounds. Tests replace all three.
var (
	signInsAwaited = new(sync.Once)
	signInsWait    = 30 * time.Second
	// signInsComing is whether the template's unit that takes them is still
	// queued or at work: systemd has a job for it from the boot until it ends,
	// however it ends. known is false where systemd did not say.
	signInsComing = func() (coming, known bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		job, err := exec.CommandContext(ctx, "systemctl", "show", "--property=Job", "--value", "reet-signins.service").Output()
		return len(bytes.TrimSpace(job)) > 0, err == nil
	}
)

func awaitSignIns() {
	for end := time.Now().Add(signInsWait); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if _, err := os.Lstat(handedSignInsFile); err == nil {
			return
		}
		if coming, known := signInsComing(); !coming || !known {
			return
		}
	}
}

// handedSignIns is what a VM's host handed it, by name, or nothing, which is
// every ordinary machine. It is waited for while the VM is still taking it.
func handedSignIns() map[string]string {
	if _, err := os.Lstat(handedSignInsFile); errors.Is(err, fs.ErrNotExist) && InVM() {
		signInsAwaited.Do(awaitSignIns)
	}
	return readHanded()
}

// readHanded is handedSignIns as things are now. The file is read on each call
// and kept nowhere: it is in memory (/run). Only this user's own private file
// is believed, and a value its host would not have stored is not passed on.
// Nothing here reports why: an error must never be able to repeat a value.
func readHanded() map[string]string {
	info, err := os.Lstat(handedSignInsFile)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o177 != 0 || info.Size() > 512<<10 || ownedByCurrentUser(info) != nil {
		return nil
	}
	b, err := os.ReadFile(handedSignInsFile)
	if err != nil {
		return nil
	}
	var values map[string]string
	if json.Unmarshal(b, &values) != nil {
		return nil
	}
	for name, value := range values {
		if vmhost.ValidSignIn(name, value) != nil {
			delete(values, name)
		}
	}
	return values
}

// handedSignIn is the one value handed under name, or "".
func handedSignIn(name string) string {
	return handedSignIns()[name]
}

// HandedEnv is what a session started on a VM is given on top of env: each
// sign-in the VM was handed that env does not already set, sorted by name.
// A session's own variables (its PATH, a key its service was given) are never
// replaced, and no name starting REET_, which are reet's own, is handed on. In
// a fenced VM it then adds vmhost.FenceEnv, by the same rule. With GH_TOKEN
// among them it also names gh as git's credential helper for github.com, as
// environment, so that a push from the session works and nothing is written
// in the guest; settings env already gives git that way are left alone. On an
// ordinary machine it is nothing. The project's variables are not among them: HandedVars.
func HandedEnv(env []string) []string {
	has := map[string]bool{}
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		has[name] = true
	}
	handed := handedSignIns()
	vars := handedVarNames(handed)
	var out []string
	for name, value := range handed {
		// A subscription token is given to Claude Code in its own file (PrepareClaude), never as a variable.
		if !has[name] && !strings.HasPrefix(name, "REET_") && name != claudeTokenName && !slices.Contains(vars, name) {
			out = append(out, name+"="+value)
		}
	}
	sort.Strings(out)
	if vmhost.InFencedGuest() {
		for _, entry := range vmhost.FenceEnv {
			if name, _, _ := strings.Cut(entry, "="); !has[name] {
				out = append(out, entry)
			}
		}
	}
	if helper := ghCredentialArgs(); len(helper) == 2 && !has["GH_TOKEN"] && !has["GIT_CONFIG_COUNT"] && handed["GH_TOKEN"] != "" {
		key, value, _ := strings.Cut(helper[1], "=")
		out = append(out, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0="+key, "GIT_CONFIG_VALUE_0="+value)
	}
	return out
}

// varsUnknownWait bounds a wait for variables while systemd does not say whether they are still coming: a little over what
// it gives the unit that takes them (TimeoutStartSec in internal/vmhost/prepare.go).
const varsUnknownWait = 6 * time.Minute

var errVarsNotHanded = ProjectVarsError{Err: errors.New("The machine that hosts this microVM did not hand it any when it started. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes.")}

// AwaitHandedVars returns once this VM has what its host said it would hand it, variables among it, and at once on any
// other machine. It is an error where they did not come. Unlike the wait for sign-ins alone, each caller waits for as long
// as they can still come: a session without them would say nothing.
func AwaitHandedVars(ctx context.Context) error {
	if !vmhost.VarsComing() {
		return nil
	}
	for end := time.Now().Add(varsUnknownWait); ; {
		_, err := os.Lstat(handedSignInsFile)
		if err == nil {
			return nil
		}
		if coming, known := signInsComing(); known && !coming || !known && time.Now().After(end) {
			if _, err := os.Lstat(handedSignInsFile); err == nil { // written since, as the unit's last step
				return nil
			}
			return errVarsNotHanded
		}
		select {
		case <-ctx.Done():
			return ProjectVarsError{Err: errors.New("The machine that hosts this microVM is still handing it them. Try again in a minute.")}
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// HandedVars is the variables of the project that this VM was made for, as its host handed them when it started, and nothing
// on an ordinary machine. It waits for those that are coming, and never for sign-ins alone, which a plain terminal is not
// given. One that is named and not there is an error, and so is a VM
// that was to be handed some and names none: its sessions would lack them and say nothing. They hold values: log none.
func HandedVars(ctx context.Context) ([]projectvars.Variable, error) {
	if err := AwaitHandedVars(ctx); err != nil {
		return nil, err
	}
	values := readHanded()
	if vmhost.VarsComing() && len(handedVarNames(values)) == 0 {
		return nil, errVarsNotHanded
	}
	var out []projectvars.Variable
	for _, name := range handedVarNames(values) {
		value, ok := values[name]
		if !ok {
			return nil, varNotHanded("", name)
		}
		out = append(out, projectvars.Variable{Name: name, Value: value})
	}
	return out, nil
}

// handedVarNames is which of the values that a VM's host handed it are its project's variables.
func handedVarNames(values map[string]string) []string {
	if values[vmhost.ProjectVarsName] == "" {
		return nil
	}
	return strings.Split(values[vmhost.ProjectVarsName], ",")
}

// handedGitHubEnv is the one handed sign-in gh and git are given: GH_TOKEN,
// which gh reads itself and answers git with as its credential helper. What
// the agent's own environment holds under that name is never passed on.
func handedGitHubEnv() []string {
	if token := handedSignIn("GH_TOKEN"); token != "" {
		return []string{"GH_TOKEN=" + token}
	}
	return nil
}

// ghEnvironment is what gh runs with: the three variables git keeps, a VM's
// handed GitHub sign-in, and a fenced guest's proxy.
func ghEnvironment() []string {
	return append(append(gitEnvironment(os.Environ()), handedGitHubEnv()...), guestFenceEnv()...)
}

// guestFenceEnv is the proxy a fenced guest goes out by, for the git and gh
// reet runs itself: their environment is cut to HOME, PATH and LANG, so the
// agent's own proxy settings never reach them.
func guestFenceEnv() []string {
	if !vmhost.InFencedGuest() {
		return nil
	}
	return vmhost.FenceEnv
}
