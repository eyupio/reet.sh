package terminalhost

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// SessionEnvCommand is the hidden `reet session-env [--shell] [--project ID --vars NAMES --store DIR] -- program args...`: how
// an agent is started on a VM, and any session of a project with variables. A pane's environment is the
// tmux server's, fixed when its service started, and anything added at a session's start
// would be an argument of tmux. So tmux starts reet, which reads the sign-ins
// the VM was handed and the project's variables, and becomes the program. --shell is for a plain terminal on a VM, which
// is given the project's variables and none of the sign-ins.
const SessionEnvCommand = "session-env"

// RunWithHandedEnv replaces this process with args' program, its arguments
// unchanged and its environment this one's plus HandedEnv, HandedVars and ProjectEnv. It returns only
// when it could not, and its error never holds a value.
func RunWithHandedEnv(args []string) error {
	var project *string
	var names string
	var store projectvars.Store
	shell := len(args) > 0 && args[0] == "--shell"
	if shell {
		args = args[1:]
	}
	if len(args) > 6 && args[0] == "--project" && args[2] == "--vars" && args[4] == "--store" {
		project, names, store.Dir = &args[1], args[3], args[5]
		args = args[6:]
	}
	if len(args) < 2 || args[0] != "--" || !filepath.IsAbs(args[1]) || project != nil && !(filepath.IsAbs(store.Dir) && terminalproto.ValidVarNames(names)) {
		return errors.New("usage: reet session-env [--shell] [--project ID --vars NAMES --store DIR] -- /path/to/program [argument...]")
	}
	env := os.Environ()
	var handed []string
	if !shell {
		handed = HandedEnv(env)
	}
	if filepath.Base(args[1]) == "claude" {
		// Claude Code reads its key from its own file, where PrepareClaude puts it: given as a variable too, it would
		// first ask whether to use it, with nobody there to answer.
		home, _ := os.UserHomeDir()
		dir, _ := os.Getwd()
		PrepareClaude(home, dir)
		if slices.Contains(args[2:], launchPresets["claude"].yoloArgs[0]) {
			acceptClaudeYolo(home, dir)
		}
		handed = slices.DeleteFunc(handed, func(e string) bool { return strings.HasPrefix(e, claudeKeyName+"=") })
	}
	vars, err := HandedVars(context.Background())
	if err != nil {
		return err
	}
	env = WithVars(append(env, handed...), vars)
	if project != nil {
		if env, err = ProjectEnv(store, *project, names, env); err != nil {
			return err
		}
	}
	if err := syscall.Exec(args[1], args[1:], env); err != nil {
		return errors.New("reet session-env: " + args[1] + " could not be started: " + err.Error())
	}
	return nil
}

// ProjectVarsError is a session not started, as it could not be given its project's variables. It names the project by
// its id, as a machine knows no name, or not at all in a VM, which knows no id. It never holds a value.
type ProjectVarsError struct {
	Project string
	Err     error
}

func (e ProjectVarsError) Error() string {
	if e.Project == "" {
		return "reet could not give this session its project's variables. " + e.Err.Error()
	}
	return "reet could not give this session the variables of project " + e.Project + ". " + e.Err.Error()
}

func (e ProjectVarsError) Unwrap() error { return e.Err }

// NoVarValue is a variable that was named and is not on this machine: removed on purpose, or lost.
type NoVarValue struct{ Name string }

func (e NoVarValue) Error() string {
	return "This machine has no value for " + e.Name + ". Add it again."
}

// ProjectEnv is env with the project's variables that names lists (terminalproto.ValidVarNames), each in place of any of
// its name. One that is not here is an error, as is one whose name reet has come to refuse since it was saved, and one that is here but not listed is left out: reet may have forgotten it.
func ProjectEnv(s projectvars.Store, project, names string, env []string) ([]string, error) {
	vars, err := ListedVars(s, project, names)
	if err != nil {
		return nil, err
	}
	return WithVars(env, vars), nil
}

// ListedVars is the project's variables that names lists, or ProjectEnv's error. They hold values: log none of them.
func ListedVars(s projectvars.Store, project, names string) ([]projectvars.Variable, error) {
	all, err := s.Read(project)
	if err != nil && !errors.Is(err, projectvars.ErrNone) {
		return nil, ProjectVarsError{project, err}
	}
	var out []projectvars.Variable
	for _, name := range strings.Split(names, ",") {
		i := slices.IndexFunc(all, func(v projectvars.Variable) bool { return v.Name == name })
		if i < 0 {
			return nil, ProjectVarsError{project, NoVarValue{name}}
		}
		if err := projectvars.CheckName(name); err != nil {
			return nil, ProjectVarsError{project, errors.New(err.Error() + " Remove it from the project.")}
		}
		out = append(out, all[i])
	}
	return out, nil
}

// WithVars is a copy of env with vars, each in place of any of its name.
func WithVars(env []string, vars []projectvars.Variable) []string {
	out := slices.Clone(env)
	for _, v := range vars {
		out = slices.DeleteFunc(out, func(e string) bool { return strings.HasPrefix(e, v.Name+"=") })
		out = append(out, v.Name+"="+v.Value)
	}
	return out
}

// CheckProjectVars refuses a session that a terminal could not be started for with the variables of project, if it is of
// one, and with those that a VM was handed. It reads them and makes nothing.
func CheckProjectVars(ctx context.Context, s projectvars.Store, project, names string) error {
	handed, err := HandedVars(ctx)
	if err != nil {
		return err
	}
	return checkGivenVars(s, handed, project, names)
}

// checkGivenVars is CheckProjectVars where it is known what the VM was handed.
func checkGivenVars(s projectvars.Store, handed []projectvars.Variable, project, names string) error {
	if project != "" && InVM() {
		if err := CheckHandedVars(handed, project, names); err != nil {
			return err
		}
	}
	if _, err := wrappedArgv([]string{""}, false, len(handed) > 0, project, names, s); err != nil || project == "" || InVM() {
		return err
	}
	_, err := ListedVars(s, project, names)
	return err
}

// CheckHandedVars refuses a session in a VM that was not handed each variable that names lists of project. The VM keeps
// none of its own: one that was added since it started is not there until it is started again. One it has and that is not
// listed, as it was removed since, stays until then too and is no reason to refuse.
func CheckHandedVars(handed []projectvars.Variable, project, names string) error {
	for _, name := range strings.Split(names, ",") {
		if !slices.ContainsFunc(handed, func(v projectvars.Variable) bool { return v.Name == name }) {
			return varNotHanded(project, name)
		}
	}
	return nil
}

func varNotHanded(project, name string) error {
	return ProjectVarsError{project, errors.New("The machine that hosts this microVM did not hand it " + name + ". Stop the microVM and then start it on Machines in reet, which offers that after about five minutes.")}
}

// wrappedArgv is how a session's argv is given to tmux: through reet for a project with variables, whether they are kept
// here or were handed to this VM, and for an agent on a VM, and otherwise unchanged. shell is a plain terminal. A reet
// that cannot find its own binary starts a VM's agent as it is, without its sign-ins, but refuses one that would be
// without its project's variables. In a VM the project is not named: what the VM was handed is all that there is of it.
func wrappedArgv(argv []string, shell, handed bool, project, names string, store projectvars.Store) ([]string, error) {
	if InVM() {
		project = ""
	}
	given := project != "" || handed
	if len(argv) == 0 || !given && (shell || !InVM()) {
		return argv, nil
	}
	binary, err := paneLogBinary()
	if !given {
		if err != nil || !filepath.IsAbs(binary) {
			return argv, nil
		}
		return append([]string{binary, SessionEnvCommand, "--"}, argv...), nil
	}
	if err != nil || !filepath.IsAbs(binary) || !executableFile(binary) {
		return nil, ProjectVarsError{project, errors.New("reet cannot find its own program on this machine.")}
	}
	wrapper := []string{binary, SessionEnvCommand}
	if shell && InVM() {
		wrapper = append(wrapper, "--shell")
	}
	if project == "" {
		return append(append(wrapper, "--"), argv...), nil
	}
	dir, err := filepath.Abs(store.Dir)
	if err != nil || store.Dir == "" {
		return nil, ProjectVarsError{project, errors.New("This machine keeps no project variables.")}
	}
	return append(append(wrapper, "--project", project, "--vars", names, "--store", dir, "--"), argv...), nil
}

// LeaveGuestPathsForTest points the sign-ins file and the channel's devices
// at paths that do not exist. It is for tests' TestMain, here and in the
// packages that start sessions: run in a VM by a session working on reet,
// they would otherwise read the VM's real sign-ins and start their sessions
// through the test binary.
func LeaveGuestPathsForTest() {
	GuestPathsForTest("/nonexistent/reet-test/signins.json", "/nonexistent/reet-test/port")
	vmhost.FencePort, vmhost.PortNames = "/nonexistent/reet-test/fence", "/nonexistent/reet-test/ports"
	vmhost.VarsPort = "/nonexistent/reet-test/vars"
}

// GuestPathsForTest makes a test's machine a VM that was handed what file holds, port being its channel to its host.
func GuestPathsForTest(file, port string) { handedSignInsFile, vmGuestPort = file, port }
