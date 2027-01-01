package scan

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
)

const agentVarsUsage = "usage: reet agent vars list|clear [--config FILE]"

// vmChangeProjectVars sets or removes one of a project's variables, asked for from reet. The enrolment is read each
// time: with terminal access off or the machine locked nothing is written.
func vmChangeProjectVars(config string) func(terminalproto.ProjectVars) terminalproto.ProjectVarsResult {
	store := projectvars.Beside(config)
	return func(v terminalproto.ProjectVars) terminalproto.ProjectVarsResult {
		c, err := loadAgentConfig(config)
		if err != nil {
			return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeFailed, Detail: "reet could not read this machine's enrolment."}
		}
		if c.Locked || !c.TerminalEnabled || (strings.HasPrefix(v.Project, terminalproto.SharedVMVarsPrefix) && v.Project != terminalproto.SharedVMVarsPrefix+c.ID) {
			return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied}
		}
		if v.Remove {
			err = store.Remove(v.Project, v.Name)
		} else {
			err = store.Put(v.Project, projectvars.Variable{Name: v.Name, Value: v.Value, Routes: v.Routes, Real: v.Real, SetAt: time.Now().UnixMilli()})
		}
		if err != nil {
			// Every error of the store is a sentence for a person that holds no value.
			return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain("%v", err)}
		}
		return terminalproto.ProjectVarsResult{}
	}
}

// runAgentVars is reet agent vars: what is kept of projects' variables beside one enrolment file, never a value. It needs no
// enrolment, so that someone who no longer trusts the controller can always clear them.
func runAgentVars(args []string, out io.Writer) error {
	mode := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		mode, args = args[0], args[1:]
	}
	f := flag.NewFlagSet("agent vars", flag.ContinueOnError)
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprintln(out, agentVarsUsage+"\nThe projects' variables kept beside the enrolment file (--config). list shows each project's names and the sites they are sent to, never a value.\nclear deletes every project's variables in that folder. Both name the folder. A running session keeps the ones it already has.")
	}
	config := f.String("config", agentConfigPath(), "private machine enrollment file")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || (mode != "list" && mode != "clear") {
		return errors.New(agentVarsUsage)
	}
	absolute, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	// Every answer names the folder: a mistyped --config, or another user's, must not read as nothing kept anywhere.
	store := projectvars.Beside(absolute)
	if mode == "clear" {
		// Counted here, as Projects refuses a folder with loosened permissions and clearing must not.
		entries, _ := os.ReadDir(store.Dir)
		n := 0
		for _, e := range entries {
			if id, ok := strings.CutSuffix(e.Name(), ".json"); ok && terminalproto.ValidID(id) {
				n++
			}
		}
		if err := store.Clear(); err != nil {
			return fmt.Errorf("In %s: %w", store.Dir, err)
		}
		switch n {
		case 0:
			fmt.Fprintf(out, "No project variables in %s.\n", store.Dir)
		case 1:
			fmt.Fprintln(out, "Cleared the variables of 1 project in "+store.Dir+".")
		default:
			fmt.Fprintf(out, "Cleared the variables of %d projects in %s.\n", n, store.Dir)
		}
		return nil
	}
	projects, err := store.Projects()
	if err != nil {
		return fmt.Errorf("In %s: %w", store.Dir, err)
	}
	return listVars(out, store, projects)
}

func listVars(out io.Writer, store projectvars.Store, projects []string) error {
	var failed error
	listed := false
	for _, id := range projects {
		all, err := store.Read(id)
		// Its last variable went after the folder was listed.
		if errors.Is(err, projectvars.ErrNone) {
			continue
		}
		if !listed {
			fmt.Fprintf(out, "Project variables in %s:\n", store.Dir)
			listed = true
		}
		fmt.Fprintln(out, id)
		if err != nil {
			fmt.Fprintf(out, "  %v\n", err)
			failed = fmt.Errorf("Some projects' variables in %s could not be read.", store.Dir)
		}
		for _, v := range all {
			where := "real value"
			if !v.Real {
				var hosts []string
				for _, route := range v.Routes {
					// Only the host: a route that cannot be read is not repeated.
					if r, err := vmegress.ParseRoute(route); err == nil {
						hosts = append(hosts, r.Host)
					}
				}
				where = strings.Join(hosts, ", ")
			}
			fmt.Fprintf(out, "  %s  %s\n", v.Name, where)
		}
	}
	if !listed {
		fmt.Fprintf(out, "No project variables in %s.\n", store.Dir)
	}
	return failed
}
