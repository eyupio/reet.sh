package terminalhost

import (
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

// SessionEnvCommand is the hidden `reet session-env [--project ID --vars NAMES --store DIR] -- program args...`: how
// an agent is started on a VM, and any session of a project with variables. A pane's environment is the
// tmux server's, fixed when its service started, and anything added at a session's start
// would be an argument of tmux. So tmux starts reet, which reads the sign-ins
// the VM was handed and the project's variables, and becomes the program.
const SessionEnvCommand = "session-env"

// RunWithHandedEnv replaces this process with args' program, its arguments
// unchanged and its environment this one's plus HandedEnv and ProjectEnv. It returns only
// when it could not, and its error never holds a value.
func RunWithHandedEnv(args []string) error {
	var project *string
	var names string
	var store projectvars.Store
	if len(args) > 6 && args[0] == "--project" && args[2] == "--vars" && args[4] == "--store" {
		project, names, store.Dir = &args[1], args[3], args[5]
		args = args[6:]
	}
	if len(args) < 2 || args[0] != "--" || !filepath.IsAbs(args[1]) || project != nil && !(filepath.IsAbs(store.Dir) && terminalproto.ValidVarNames(names)) {
		return errors.New("usage: reet session-env [--project ID --vars NAMES --store DIR] -- /path/to/program [argument...]")
	}
	env := os.Environ()
	handed := HandedEnv(env)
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
	env = append(env, handed...)
	if project != nil {
		var err error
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
// its id, as a machine knows no name, and never holds a value.
type ProjectVarsError struct {
	Project string
	Err     error
}

func (e ProjectVarsError) Error() string {
	return "reet could not give this session the variables of project " + e.Project + ". " + e.Err.Error()
}

func (e ProjectVarsError) Unwrap() error { return e.Err }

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
			return nil, ProjectVarsError{project, errors.New("This machine has no value for " + name + ". Add it again.")}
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

// CheckProjectVars refuses a session that a terminal could not be started for with the project's variables. It reads them
// and makes nothing.
func CheckProjectVars(s projectvars.Store, project, names string) error {
	if _, err := wrappedArgv([]string{""}, project, names, s); err != nil {
		return err
	}
	_, err := ListedVars(s, project, names)
	return err
}

// wrappedArgv is how a session's argv is given to tmux: through reet for a project with variables and for an agent on a
// VM, and otherwise unchanged. A reet that cannot find its own binary starts a VM's agent as it is, without its
// sign-ins, but refuses one that would be without its project's variables.
func wrappedArgv(argv []string, project, names string, store projectvars.Store) ([]string, error) {
	if len(argv) == 0 || project == "" && !InVM() {
		return argv, nil
	}
	binary, err := paneLogBinary()
	if project == "" {
		if err != nil || !filepath.IsAbs(binary) {
			return argv, nil
		}
		return append([]string{binary, SessionEnvCommand, "--"}, argv...), nil
	}
	if err != nil || !filepath.IsAbs(binary) || !executableFile(binary) {
		return nil, ProjectVarsError{project, errors.New("reet cannot find its own program on this machine.")}
	}
	dir, err := filepath.Abs(store.Dir)
	if err != nil || store.Dir == "" {
		return nil, ProjectVarsError{project, errors.New("This machine keeps no project variables.")}
	}
	return append([]string{binary, SessionEnvCommand, "--project", project, "--vars", names, "--store", dir, "--"}, argv...), nil
}

// LeaveGuestPathsForTest points the sign-ins file and the channel's devices
// at paths that do not exist. It is for tests' TestMain, here and in the
// packages that start sessions: run in a VM by a session working on reet,
// they would otherwise read the VM's real sign-ins and start their sessions
// through the test binary.
func LeaveGuestPathsForTest() {
	handedSignInsFile, vmGuestPort = "/nonexistent/reet-test/signins.json", "/nonexistent/reet-test/port"
	vmhost.FencePort, vmhost.PortNames = "/nonexistent/reet-test/fence", "/nonexistent/reet-test/ports"
}
