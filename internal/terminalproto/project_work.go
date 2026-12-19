package terminalproto

import (
	"path"
	"regexp"
	"strings"
)

// ProjectWorkFeature lets the controller ask a machine to merge or discard work that landed beside a folder.
const ProjectWorkFeature = "project-work-v1"

// SupportsProjectWork reports whether features includes project-work-v1.
func SupportsProjectWork(features string) bool {
	return ParseFeatures(features).Has(ProjectWorkFeature)
}

// workBranchRE is the branch a VM's work lands on: reet/vm-<VM name>, or reet-vm-<VM name> where a branch called reet
// blocks that name.
var workBranchRE = regexp.MustCompile(`^reet[/-]vm-[a-z0-9][a-z0-9-]{0,30}$`)

func validPatch(p string) bool {
	return validDir(p) && strings.HasSuffix(p, ".patch") && path.Clean(p) == p
}

// ProjectWork asks the machine to merge into Dir the work that landed there as Branch or Patch, or to discard it.
type ProjectWork struct {
	Action string `json:"action"` // "merge" or "discard"
	Dir    string `json:"dir"`
	Branch string `json:"branch,omitempty"`
	Patch  string `json:"patch,omitempty"`
}

func (ProjectWork) kind() string { return "project_work" }
func (w ProjectWork) valid() bool {
	branch, patch := w.Branch != "", w.Patch != ""
	return (w.Action == "merge" || w.Action == "discard") && validDir(w.Dir) && branch != patch &&
		(!branch || workBranchRE.MatchString(w.Branch)) && (!patch || validPatch(w.Patch))
}

// ProjectWorkResult answers a ProjectWork. Without a Reason the work was merged or discarded; with one nothing was
// changed and Detail is the machine's own sentence.
type ProjectWorkResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
}

func (ProjectWorkResult) kind() string  { return "project_work_result" }
func (r ProjectWorkResult) valid() bool { return validVMAnswer(r.Reason, r.Detail) }
