package api

import (
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmChoiceAnswer is vmChoiceFor's answer: whether a start in a reet microVM is offered, why not (Why, empty exactly
// when offered), where the code may come from (Sources, "github" and "folder"), the one to choose first (From), and
// why a source cannot be chosen (Off, by source).
type vmChoiceAnswer struct {
	Offer, Only bool
	Why         string
	Sources     []string
	From        string
	Off         map[string]string
}

// vmChoiceFor is the Go twin of the web's vmChoice (web/src/lib/vmHost.ts), so MCP and the command word a refusal
// as the web does; testdata/vm_choice.json keeps the two the same. caps is what host last reported (nil for none),
// repo the project's GitHub remote, folder whether its folder may be copied in, pipelines a Factory start (which
// clones), shell a plain terminal (which may start in an empty VM), and project the name the no-remote sentence uses.
func vmChoiceFor(host string, caps *terminalproto.Capabilities, repo string, folder, pipelines, shell bool, project string) vmChoiceAnswer {
	if caps == nil {
		caps = &terminalproto.Capabilities{}
	}
	report := caps.VMHost
	a := vmChoiceAnswer{Only: report != nil && report.Only, Sources: []string{}, Off: map[string]string{}}
	if repo != "" || folder {
		a.Sources = append(a.Sources, "github")
		if repo == "" {
			a.Off["github"] = project + " has no GitHub remote." // as the web words it for a name given, even ""
		}
	}
	if folder {
		a.Sources = append(a.Sources, "folder")
		if report == nil || !report.Copy {
			a.Off["folder"] = sentenceNoCopy(host, caps.ProjectWork)
		}
	}
	a.From = "github"
	if i := slices.IndexFunc(a.Sources, func(id string) bool { return a.Off[id] == "" }); i >= 0 {
		a.From = a.Sources[i]
	}
	no := func(why string) vmChoiceAnswer { a.Why = why; return a }
	switch {
	case report == nil && caps.VMEnd && caps.OS == "linux":
		return no("VMs are off on " + host + ". Turn them on there with reet agent vm on to start in a reet microVM.")
	case report == nil && caps.VMEnd:
		return no(host + " cannot run reet microVMs because it is not a Linux machine.")
	case report == nil:
		return no(host + " cannot run a reet microVM from here. Turn VMs on there with reet agent vm on, and update its reet if it is older than this one.")
	case len(report.Missing) > 0:
		return no(host + " cannot run reet microVMs yet. " + strings.TrimSuffix(report.Missing[0], ".") + ".")
	case !caps.VMMake || !caps.VMEnd:
		// The controller refuses a start in a VM on a machine that cannot both make one and end it.
		return no(host + " needs a newer reet to start a session in a reet microVM.")
	case len(a.Sources) == 0 && pipelines:
		return no("A pipeline's reet microVM clones its project from GitHub, and this project has no GitHub remote.")
	case len(a.Sources) == 0 && !shell:
		return no("Choose a project, or From GitHub, to start in a reet microVM.")
	case len(a.Sources) > 0 && len(a.Off) == len(a.Sources):
		return no(a.Off[a.Sources[len(a.Sources)-1]])
	}
	a.Offer = true
	return a
}
