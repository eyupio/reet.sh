package scan

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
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
		if c.Locked || !c.TerminalEnabled {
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

// runAgentVars is reet agent vars: what this machine keeps of its projects' variables, never a value. It needs no
// enrolment, so that someone who no longer trusts the controller can always clear them.
func runAgentVars(args []string, out io.Writer) error {
	mode := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		mode, args = args[0], args[1:]
	}
	f := flag.NewFlagSet("agent vars", flag.ContinueOnError)
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprintln(out, agentVarsUsage+"\nThe projects' variables kept on this machine. list shows each project's names and the sites they are sent to, never a value.\nclear deletes every project's variables from this machine. A running session keeps the ones it already has.")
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
	store := projectvars.Beside(*config)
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
			return err
		}
		switch n {
		case 0:
			fmt.Fprintln(out, "No project variables on this machine.")
		case 1:
			fmt.Fprintln(out, "Cleared the variables of 1 project on this machine.")
		default:
			fmt.Fprintf(out, "Cleared the variables of %d projects on this machine.\n", n)
		}
		return nil
	}
	projects, err := store.Projects()
	if err != nil {
		return err
	}
	if len(projects) == 0 {
		fmt.Fprintln(out, "No project variables on this machine.")
	}
	var failed error
	for _, id := range projects {
		fmt.Fprintln(out, id)
		all, err := store.Read(id)
		if err != nil {
			fmt.Fprintf(out, "  %v\n", err)
			failed = errors.New("Some projects' variables could not be read.")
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
	return failed
}
