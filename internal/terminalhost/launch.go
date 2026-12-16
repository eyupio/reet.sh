package terminalhost

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ErrLaunchUnavailable means a requested agent cannot be started on this
// machine: the tool is not in the built-in table, its binary is not on PATH, or
// the folder is refused. The connector reports it as terminalproto.LaunchFailed
// (see LaunchResultCode); it never falls back to a plain shell.
var ErrLaunchUnavailable = errors.New("the requested agent cannot be started here")

// These errors deliberately distinguish unsupported options from missing tools.
var ErrLaunchOptionUnsupported = errors.New("the requested launch option is not supported")
var ErrYoloRefused = errors.New("approval bypass is not available")

// ErrVMOnly refuses an agent on a machine whose owner set it to run agents in VMs only (reet agent vm only on).
// Its words are shown to the person who asked as they are.
var ErrVMOnly = errors.New("This machine is set to VM only, so it starts no agent on itself. Start the session in a reet microVM, or run reet agent vm only off on the machine.")

// ErrFolderGone means a desk pane's folder (Create.Desk.Dir) is missing, not a
// directory or cannot be entered by this user. It always wraps
// ErrLaunchUnavailable, so it is answered as launch_failed, with the
// terminalproto.FolderGone detail.
var ErrFolderGone = errors.New("the desk pane's folder is gone")

func launchUnavailable(reason string) error {
	return fmt.Errorf("%w: %s", ErrLaunchUnavailable, reason)
}

func folderGone(reason string) error {
	return fmt.Errorf("%w: %w: %s", ErrLaunchUnavailable, ErrFolderGone, reason)
}

// LaunchResultCode maps launch refusals to their wire codes. It returns ""
// for other errors, preserving their existing mapping (normally Unavailable).
func LaunchResultCode(err error) terminalproto.ResultCode {
	if errors.Is(err, ErrYoloRefused) {
		return terminalproto.YoloRefused
	}
	if errors.Is(err, ErrLaunchOptionUnsupported) {
		return terminalproto.LaunchOptionUnsupported
	}
	if errors.Is(err, ErrLaunchUnavailable) {
		return terminalproto.LaunchFailed
	}
	return ""
}

// tmux hands a single-argument command to the shell (`sh -c`), so a binary
// path is restricted to characters no shell or tmux format treats specially.
// The leading '/' also makes it absolute.
var safeBinaryPath = regexp.MustCompile(`^/[A-Za-z0-9._+@/-]+$`)

func resolveBinary(p launchPreset, lookPath func(string) (string, error)) (string, bool) {
	if lookPath == nil {
		return "", false
	}
	path, err := lookPath(p.binary)
	if err != nil || !safeBinaryPath.MatchString(path) {
		return "", false
	}
	return path, true
}

// launchArgv returns the program and arguments to start in.Tool, or nil for a
// plain shell. The model and prompt are each exactly one argument element; the
// prompt is guarded by "--" or by its flag so it can never be read as a flag.
// A managed path, when given, is used instead of PATH, so a system copy is
// never run in its place.
func launchArgv(in terminalproto.Create, lookPath func(string) (string, error), managed string) ([]string, error) {
	return launchArgvWith(in, lookPath, managed, nil)
}

// withNote tells an agent which extra folders it has, in the opening prompt.
// Every tool gets it, so the labels reach the agent whether or not the tool
// also takes the folders as arguments.
func withNote(prompt string, dirs []terminalproto.WithDir, paths []string) string {
	var b strings.Builder
	b.WriteString(prompt)
	if prompt != "" {
		b.WriteString("\n\n")
	}
	b.WriteString("Besides the folder you start in, these folders are part of this task:")
	for i, d := range dirs {
		b.WriteString("\n- " + paths[i] + " (" + d.Label + ")")
	}
	return b.String()
}

// launchArgvWith is launchArgv for a start with extra folders: paths are
// where each one now is (its worktree, when it has one), in the order of
// in.With. Without any it is launchArgv exactly.
func launchArgvWith(in terminalproto.Create, lookPath func(string) (string, error), managed string, paths []string) ([]string, error) {
	p, ok := launchPresets[in.Tool]
	if in.Tool != "" && !ok {
		return nil, launchUnavailable("unknown tool")
	}
	if in.Validate() != nil {
		return nil, terminalproto.ErrInvalid
	}
	if in.Tool == "" {
		return nil, nil
	}
	var flags []string
	if dirs, _ := terminalproto.ParseWith(in.With); len(dirs) > 0 {
		if len(paths) != len(dirs) {
			return nil, terminalproto.ErrInvalid
		}
		in.Prompt = withNote(in.Prompt, dirs, paths)
		if len(in.Prompt) > terminalproto.MaxPromptBytes {
			return nil, launchUnavailable("prompt too long with the extra folders")
		}
		if p.addDirFlag != "" {
			for _, d := range paths {
				flags = append(flags, p.addDirFlag, d)
			}
		}
	}
	path, ok := managed, managed != ""
	if !ok {
		path, ok = resolveBinary(p, lookPath)
	}
	if !ok {
		return nil, launchUnavailable("tool not installed")
	}
	if in.Yolo && len(p.yoloArgs) == 0 {
		return nil, ErrLaunchOptionUnsupported
	}
	args := p.safeArgs
	if in.Yolo {
		args = p.yoloArgs
	}
	argv := append([]string{path}, args...)
	argv = append(argv, flags...)
	if in.Resume {
		if len(p.resumeArgs) == 0 {
			return nil, ErrLaunchOptionUnsupported
		}
		argv = append(argv, p.resumeArgs...)
	}
	if in.LaunchSession != "" {
		if len(p.sessionArgs) == 0 {
			return nil, ErrLaunchOptionUnsupported
		}
		argv = append(argv, p.sessionArgs...)
		argv = append(argv, in.LaunchSession)
	}
	if in.Effort != "" {
		args, supported := p.effortArgs[in.Effort]
		if !supported || len(args) == 0 {
			return nil, ErrLaunchOptionUnsupported
		}
		argv = append(argv, args...)
	}
	if in.Provider != "" {
		if p.providerFlag == "" {
			return nil, ErrLaunchOptionUnsupported
		}
		argv = append(argv, p.providerFlag, in.Provider)
	}
	if in.Model != "" {
		if p.modelFlag == "" {
			return nil, ErrLaunchOptionUnsupported
		}
		argv = append(argv, p.modelFlag, in.Model)
	}
	if in.Prompt != "" {
		if p.promptFlag != "" {
			argv = append(argv, p.promptFlag, in.Prompt)
		} else {
			// A command name is one word, so a prompt with whitespace can never
			// be dispatched as a subcommand.
			if terminalproto.PromptNeedsWords(in.Tool, in.Prompt) {
				return nil, launchUnavailable("single-word prompt")
			}
			argv = append(argv, "--", in.Prompt)
		}
	}
	return argv, nil
}

// ResolveDir returns the working directory for a launch: home when dir is
// empty, otherwise dir with symlinks followed, which must be absolute, exist,
// be a directory and lie within home (also resolved). Failures wrap
// ErrLaunchUnavailable.
func ResolveDir(home, dir string) (string, error) {
	if !filepath.IsAbs(home) {
		return "", launchUnavailable("home is not absolute")
	}
	if dir == "" {
		return home, nil
	}
	if !filepath.IsAbs(dir) {
		return "", launchUnavailable("folder is not absolute")
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", launchUnavailable("home is unavailable")
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", launchUnavailable("folder is unavailable")
	}
	rel, err := filepath.Rel(realHome, resolved)
	escaped := rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(rel)
	if err != nil || escaped {
		return "", launchUnavailable("folder is outside home")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", launchUnavailable("folder is not a directory")
	}
	return resolved, nil
}

// ResolveDeskDir returns the folder a desk pane's shell reopens in: dir with
// symlinks followed, which must be absolute, exist, be a directory and be one
// this user can enter. Unlike ResolveDir there is no home rule: the controller
// sends a desk folder only when this machine itself reported that pane's shell
// in it (Create.Desk.Dir), and every other launch keeps ResolveDir. Failures
// wrap ErrFolderGone (and so ErrLaunchUnavailable).
func ResolveDeskDir(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", folderGone("folder is not absolute")
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", folderGone("folder is unavailable")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", folderGone("folder is not a directory")
	}
	if !canEnter(resolved) {
		return "", folderGone("folder cannot be entered")
	}
	return resolved, nil
}

// tmuxLiteral escapes a value that tmux format-expands, such as new-session's
// -c directory: without it a folder named "a#(cmd)" runs cmd and "#S" or
// "#{...}" rewrite the path. Doubling every '#' makes tmux read it literally.
func tmuxLiteral(s string) string { return strings.ReplaceAll(s, "#", "##") }

// tmuxArgument protects one argument handed to a tmux command. tmux reads an
// argument that ends in ';' as a command separator, unless the character before
// that ';' is a backslash, which it then replaces by ';' (cmd-parse.y,
// cmd_parse_from_arguments, unchanged from 3.2 to 3.4). Inserting a backslash
// before a final ';' therefore yields the argument unchanged: "x;" -> "x\;"
// reaches the program as "x;", and "x\;" -> "x\\;" as "x\;". A ';' anywhere
// else is literal and left alone. This is independent of tmuxLiteral, which
// handles format expansion of -c.
func tmuxArgument(s string) string {
	if strings.HasSuffix(s, ";") {
		return s[:len(s)-1] + `\;`
	}
	return s
}

// resolveWith resolves a start's extra folders under home, like the folder
// it starts in (dir, already resolved): the repository each is, and the place
// it will be at (its worktree's, when it has one). Two names for one folder
// are refused, since an agent given a folder twice would work in it twice.
func (m *Manager) resolveWith(in terminalproto.Create, dirs []terminalproto.WithDir, dir string) (repos, paths []string, err error) {
	seen := map[string]bool{dir: true}
	for _, d := range dirs {
		repo, err := ResolveDir(m.home, d.Dir)
		if err != nil {
			return nil, nil, err
		}
		if seen[repo] {
			return nil, nil, launchUnavailable("the same folder twice")
		}
		seen[repo] = true
		at := repo
		if d.Worktree {
			root, realHome, err := worktreeRepoPath(m.home, d.Dir)
			if err != nil {
				return nil, nil, err
			}
			_, at, _ = worktreePlace(realHome, root, in.Project, in.Worktree)
			// The controller names this worktree from the saved folder, so a link whose name differs from its target
			// would leave a worktree it cannot find to clean up.
			if terminalproto.Slug(filepath.Base(root), "repo") != terminalproto.Slug(filepath.Base(filepath.Clean(d.Dir)), "repo") {
				return nil, nil, launchUnavailable("a linked folder with another name cannot be an extra project; save its real folder as the project")
			}
		}
		repos, paths = append(repos, repo), append(paths, at)
	}
	return repos, paths, nil
}
