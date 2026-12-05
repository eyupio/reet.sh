// Package scan finds locally installed agent skills so they can be imported as "used".
package scan

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eyupio/reet.sh/internal/clientconfig"
	"github.com/eyupio/reet.sh/internal/ref"
)

// Found is one installed skill in one place; Source is "owner/repo" when the skills CLI lock file knows it.
type Found struct {
	Name, Source, Host, Agent, Project, Path string
	Digest                                   string
}

// ScannedEnv is one environment a scan looked at, including folders with no skills.
type ScannedEnv struct {
	Host    string   `json:"host"`
	Agent   string   `json:"agent"`
	Project string   `json:"project"`
	Path    string   `json:"path"`
	Skills  []string `json:"skills"`
	Errors  []string `json:"errors,omitempty"`
}

// Scan is everything a run found and every environment it looked at.
type Scan struct {
	Found []Found
	Envs  []ScannedEnv
}

var homeDirs = []struct{ Dir, Agent string }{
	{".claude/skills", "claude"},
	{".agents/skills", "agents"},
	{".cursor/skills", "cursor"},
	{".codex/skills", "codex"},
	{".config/opencode/skills", "opencode"},
	// Read only: reet lists what these agents keep for themselves and never
	// writes to them (see managedFolders).
	{".pi/agent/skills", "pi"},
	{".gemini/config/skills", "antigravity"},
	{".copilot/skills", "copilot"},
}

var projectDirs = []struct{ Dir, Agent string }{
	{".claude/skills", "claude"},
	{".agents/skills", "agents"},
}

// CollectScan gathers installed skills and the environments they live in.
func CollectScan(home, cwd string, extraDirs []string, host string) Scan {

	// A lock entry is read under the folder the installer made and, when it
	// differs, the folder the skill had upstream. Only the first is reported as
	// a lock-only skill; the second is another name for the same entry.
	sources, upstream := map[string]string{}, map[string]string{}
	globalSources, projectSources := map[string]string{}, map[string]string{}
	keep := func(scope map[string]string) func(name, alias, source string) {
		return func(name, alias, source string) {
			if source == "" {
				return
			}
			scope[name], sources[name] = source, source
			if alias != "" {
				scope[alias], upstream[name] = source, alias
			}
		}
	}
	readLock(filepath.Join(home, ".agents", ".skill-lock.json"), keep(globalSources))
	readLock(filepath.Join(cwd, "skills-lock.json"), keep(projectSources))
	found := map[string]Found{}
	envs := map[string]*ScannedEnv{}
	addEnv := func(agent, project, path string) *ScannedEnv {
		key := host + "\x00" + agent + "\x00" + project
		if env := envs[key]; env != nil {
			return env
		}
		env := &ScannedEnv{Host: host, Agent: agent, Project: project, Path: path}
		envs[key] = env
		return env
	}
	read := func(dir, agent, project, label string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			// A missing skills folder under an existing agent configuration is an
			// empty inventory, not evidence that its old skills are still installed.
			if os.IsNotExist(err) {
				if parent, e := os.Stat(filepath.Dir(dir)); e == nil && parent.IsDir() {
					addEnv(agent, project, label)
				}
			}
			if !os.IsNotExist(err) {
				addEnv(agent, project, label).Errors = append(addEnv(agent, project, label).Errors, err.Error())
			}
			return
		}
		scopeSources := map[string]string{}
		for _, lock := range []string{filepath.Join(filepath.Dir(dir), ".skill-lock.json"), filepath.Join(filepath.Dir(dir), "skills-lock.json"), filepath.Join(dir, ".skill-lock.json")} {
			readLock(lock, func(name, alias, source string) {
				if source == "" {
					return
				}
				scopeSources[name] = source
				if alias != "" {
					scopeSources[alias] = source
				}
			})
		}
		env := addEnv(agent, project, label)
		seen := map[string]bool{}
		for _, e := range entries {
			if !e.IsDir() && e.Type()&os.ModeSymlink == 0 {
				continue
			}
			st, err := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md"))
			if err != nil {
				if !os.IsNotExist(err) || e.Type()&os.ModeSymlink != 0 {
					env.Errors = append(env.Errors, fmt.Sprintf("%s: %v", e.Name(), err))
				}
				continue
			}
			if !st.IsDir() {
				name := e.Name()
				source := sourceForScope(globalSources, projectSources, project, name)
				if scoped := scopeSources[name]; scoped != "" {
					source = scoped
				}
				found[host+"\x00"+agent+"\x00"+project+"\x00"+name] = Found{
					Name: name, Source: source, Host: host, Agent: agent, Project: project, Path: label,
				}
				if !seen[name] {
					seen[name] = true
					env.Skills = append(env.Skills, name)
				}
			}
		}
	}
	for _, d := range homeDirs {
		read(filepath.Join(home, d.Dir), d.Agent, "", d.Dir)
	}
	project := filepath.Clean(cwd)
	if resolved, err := filepath.EvalSymlinks(project); err == nil {
		project = resolved
	}
	for _, d := range projectDirs {
		dir := filepath.Join(cwd, d.Dir)
		// Running from the home directory, or from a project whose agent folder
		// is linked to the home one, describes the same installs that the global
		// scan already reported. Treating them as a project duplicates every
		// skill and loses the lock-file source because the project lock is empty.
		if sameDirectory(dir, filepath.Join(home, d.Dir)) {
			continue
		}
		read(dir, d.Agent, project, filepath.Join(project, d.Dir))
	}
	for _, dir := range extraDirs {
		label := filepath.Base(dir)
		if label == "." || label == string(filepath.Separator) {
			label = "extra"
		}
		read(dir, "other", "", label)
	}
	anyEnv := map[string]bool{}
	for _, f := range found {
		anyEnv[f.Name] = true
	}
	for name, source := range sources {
		if !anyEnv[name] && !anyEnv[upstream[name]] {
			found["\x00"+name] = Found{Name: name, Source: source}
		}
	}
	out := Scan{}
	for _, f := range found {
		out.Found = append(out.Found, f)
	}
	sort.Slice(out.Found, func(i, j int) bool {
		if out.Found[i].Name != out.Found[j].Name {
			return out.Found[i].Name < out.Found[j].Name
		}
		return out.Found[i].Agent < out.Found[j].Agent
	})
	for _, env := range envs {
		sort.Strings(env.Skills)
		out.Envs = append(out.Envs, *env)
	}
	sort.Slice(out.Envs, func(i, j int) bool {
		if out.Envs[i].Agent != out.Envs[j].Agent {
			return out.Envs[i].Agent < out.Envs[j].Agent
		}
		return out.Envs[i].Project < out.Envs[j].Project
	})
	return out
}

// Collect merges the scan into one row per name for callers that only need the list.
func Collect(home, cwd string, extraDirs []string) []Found {
	scan := CollectScan(home, cwd, extraDirs, "")
	out := []Found{}
	seen := map[string]bool{}
	for _, f := range scan.Found {
		if seen[f.Name] {
			continue
		}
		seen[f.Name] = true
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readLock(path string, add func(name, alias, source string)) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var v struct {
		Skills json.RawMessage `json:"skills"`
	}
	if json.Unmarshal(b, &v) != nil {
		return
	}
	var asMap map[string]struct {
		Source        string `json:"source"`
		SourceType    string `json:"sourceType"`
		SourceBaseURL string `json:"sourceBaseUrl"`
		SourceURL     string `json:"sourceUrl"`
		SkillPath     string `json:"skillPath"`
	}
	if json.Unmarshal(v.Skills, &asMap) == nil {
		for key, e := range asMap {
			name, alias := lockSkillNames(key, e.SkillPath)
			source := e.Source
			if source == "" && e.SourceType == "github" {
				source = e.SourceURL
			}
			if e.SourceType == "well-known" {
				base := e.SourceBaseURL
				if base == "" {
					base = e.SourceURL
				}
				u, err := url.Parse(base)
				valid := err == nil && u.Host != "" && u.User == nil
				if valid {
					parts := strings.Split(strings.Trim(u.Path, "/"), "/")
					match := len(parts) == 2 && (parts[1] == name || parts[1] == alias || parts[1] == key)
					if match {
						source = u.Scheme + "://" + u.Host + "/" + parts[0]
					}
				}
			}
			add(name, alias, source)
		}
		return
	}
	var asList []struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	}
	if json.Unmarshal(v.Skills, &asList) == nil {
		for _, e := range asList {
			add(e.Name, "", e.Source)
		}
	}
}

// lockSkillNames gives the folder names a lock entry can describe. The skills
// CLI keys an entry by the skill's own name and installs it into a folder made
// from that name, which is the first result. The folder the skill had in its
// repository (skillPath) can differ, and is returned as an alias when it does:
// "Python Backend Architecture Review" is installed as
// python-backend-architecture-review but lives in python-architecture-review.
func lockSkillNames(key, skillPath string) (name, alias string) {
	name = ref.InstalledFolder(key)
	if skillPath != "" {
		base := path.Base(path.Dir(strings.ReplaceAll(skillPath, "\\", "/")))
		if base != "." && base != "/" && base != "" && base != name {
			return name, base
		}
	}
	if key != name {
		// Not written by the skills CLI: the entry may name its folder exactly.
		return name, key
	}
	return name, ""
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

// Run implements `reet scan`.
func Run(args []string, out io.Writer) error { return RunVersion(args, out, "dev") }

func RunVersion(args []string, out io.Writer, version string) error {
	return runVersionAt("", args, out, version, nil)
}

// runVersionAt scans an explicit directory instead of the process working
// directory. Background collectors must never change global process state.
// runVersionAt is reet scan in dir. machine, when given, is the enrolment
// the agent's own scans report with: without a personal token in it, the
// report is authenticated by the machine's id and secret alone.
func runVersionAt(dir string, args []string, out io.Writer, version string, machine *agentConfig) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(out)
	def := os.Getenv("REET_URL")
	server := fs.String("server", def, "reet server URL (env REET_URL)")
	token := fs.String("token", "", "access token (env REET_TOKEN)")
	tokenEnvFile := fs.String("env-file", "", "read REET_TOKEN from an explicitly selected .env file; flags/exported token win")
	dry := fs.Bool("dry-run", false, "list what would be imported without sending it")
	reconcile := fs.Bool("reconcile", false, "repair hostname/--env aliases before refreshing inventories; never changes installed skills")
	prune := fs.Bool("prune", false, "remove stale inventory reports for scanned environments; keeps installed files and shelf entries")
	serverHost := fs.Bool("server-host", false, "register this process as a reet server")
	envName := fs.String("env", clientconfig.EnvName(), "environment name for this machine (default hostname)")
	agentConfig := fs.String("agent-config", AgentConfigPath(), "this machine's enrolment, used to report when no personal token is given")
	var dirs multi
	fs.Var(&dirs, "dir", "extra skills folder to scan (repeatable)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments; use --help")
	}
	usedEnrolment := false
	if machine == nil && !*dry {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		enrolled, err := scanEnrolment(*agentConfig, *token, *tokenEnvFile, server, envName, set["env"])
		if err != nil {
			return err
		}
		if enrolled != nil && enrolled.Token != "" {
			// Enrolled with a personal token: it reports, and reconciles, with it.
			*token = enrolled.Token
			enrolled = nil
		}
		machine, usedEnrolment = enrolled, enrolled != nil
		if usedEnrolment && *reconcile {
			fmt.Fprintf(out, "--reconcile skipped: merging machine names needs a personal API token (or Merge on the Machines page); reporting as %s.\n", machine.Host)
		}
	}
	r, err := RunReport(ReportOptions{
		Server:      *server,
		Token:       *token,
		TokenFile:   *tokenEnvFile,
		Host:        *envName,
		Dir:         dir,
		Dirs:        dirs,
		Prune:       *prune,
		Reconcile:   *reconcile,
		ServerHost:  *serverHost,
		DryRun:      *dry,
		Version:     version,
		Machine:     machine,
		Interactive: true,
		In:          os.Stdin,
		Out:         os.Stderr,
		OnScan:      func(found Scan) { RenderFindings(out, found.Found) },
		OnReconciled: func(from, to string) {
			fmt.Fprintf(out, "Reet, hostname %s now reports as %s. Refreshing inventories.\n", from, to)
		},
	})
	success := err == nil || r.DryRun
	if success || r.Sent {
		RenderResult(out, r)
	}
	if clientconfig.IsRejected(err) && !usedEnrolment && machine == nil {
		err = fmt.Errorf("%w. To report from this machine, enrol it with reet agent enroll (an enrolment code from Machines, Add a machine), or give a personal API token", err)
	}
	return err
}

// scanEnrolment is the machine's own enrolment a standalone scan reports
// with when no personal token is given, flagged, exported, in an env file or
// saved (a token still wins). Its secret goes only to the controller it was
// made for, and only for its own name (a machine enrolled with a personal
// token sends that token too). With no enrolment it returns nil and
// the scan carries on as before.
func scanEnrolment(path, token, tokenFile string, server, env *string, envSet bool) (*agentConfig, error) {
	found, _, err := clientconfig.ResolveTokenSource(token, tokenFile, strings.NewReader(""), io.Discard)
	if err != nil || found != "" {
		return nil, err
	}
	c, err := loadAgentConfig(path)
	if err != nil || c.ID == "" || c.Secret == "" {
		return nil, nil
	}
	if *server == "" {
		*server = c.Server
	}
	if origin, err := controllerOrigin(*server); err != nil || !strings.EqualFold(origin, c.Server) {
		return nil, fmt.Errorf("this machine is enrolled with %s, not %s; scan that controller, or give a personal API token for this one", c.Server, *server)
	}
	if !envSet {
		*env = c.Host
	} else if !strings.EqualFold(strings.TrimSpace(*env), c.Host) {
		return nil, fmt.Errorf("this machine is enrolled as %s; its enrolment reports only under that name, so use --env %s or give a personal API token", c.Host, c.Host)
	}
	return &c, nil
}

func sourceForScope(global, project map[string]string, scope, name string) string {
	if scope != "" {
		return project[name]
	}
	return global[name]
}

// sameDirectory reports whether two paths point at the same folder, including
// through symlinks. Missing paths still compare by their cleaned absolute name.
func sameDirectory(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	if filepath.Clean(absA) == filepath.Clean(absB) {
		return true
	}
	resolvedA, errA := filepath.EvalSymlinks(absA)
	resolvedB, errB := filepath.EvalSymlinks(absB)
	return errA == nil && errB == nil && filepath.Clean(resolvedA) == filepath.Clean(resolvedB)
}

// Err reports incomplete scopes without converting unreadable files to absence.
func (s Scan) Err() error {
	var problems []string
	for _, env := range s.Envs {
		for _, problem := range env.Errors {
			problems = append(problems, env.Path+": "+problem)
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
