package terminalproto

import (
	"log/slog"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ProjectVarsFeature lets the controller ask a machine to set or remove a project's variables (ProjectVars).
const ProjectVarsFeature = "project-vars-v1"

// ProjectVarsStartFeature lets the controller name in a session's start the project whose variables it gets, and those
// variables (Create.Vars and VarNames, and those of SessionMode and ChatReattach). The machine then says
// too whether a reconnected chat was still running (SessionChanged.Kept).
const ProjectVarsStartFeature = "project-vars-start-v1"

// ProjectVarsVMFeature is the same for a VM (VMMake.Project and VarNames), and lets the machine say that it booted the VM
// (VMMakeResult.Booted).
const ProjectVarsVMFeature = "project-vars-vm-v1"

// SharedVMVarsFeature lets an enrolled host apply defaults to every guest at boot.
// Folder project IDs are generated as hex, so the two namespaces are disjoint.
const SharedVMVarsFeature = "shared-vm-vars-v1"
const SharedVMVarsPrefix = "vm-defaults-"

// SupportsProjectVars reports whether features includes project-vars-v1.
func SupportsProjectVars(features string) bool {
	return ParseFeatures(features).Has(ProjectVarsFeature)
}

// The bounds the protocol can judge. The machine applies the rest (projectvars, which imports this package).
const (
	maxProjectVarValue  = 8192
	maxProjectVarRoutes = 4
	maxProjectVarRoute  = 512
)

// MaxProjectVars is how many variables a project may have.
const MaxProjectVars = 16

// ValidVarNames reports whether names is a list of variables as a start carries it: 1 to MaxProjectVars names, none twice,
// joined by commas. It is one string so that Create stays comparable, as With is.
func ValidVarNames(names string) bool {
	seen := map[string]bool{}
	for _, name := range strings.Split(names, ",") {
		if seen[name] || len(seen) == MaxProjectVars || !projectVarNameRE.MatchString(name) {
			return false
		}
		seen[name] = true
	}
	return true
}

// ValidStartVars: a start names a project and its variables, or neither.
func ValidStartVars(project, names string) bool {
	return project == "" && names == "" || ValidID(project) && ValidVarNames(names)
}

var projectVarNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// ProjectVars sets or removes one of a project's variables, or with Remove and no Name all of them. It is sent only to
// a connection that negotiated project-vars-v1. Value is a secret: it is never printed or logged.
type ProjectVars struct {
	Project string   `json:"project"`
	Name    string   `json:"name,omitempty"`  // empty only with Remove: every variable of the project
	Value   string   `json:"value,omitempty"` // never with Remove
	Routes  []string `json:"routes,omitempty"`
	Real    bool     `json:"real,omitempty"`
	Remove  bool     `json:"remove,omitempty"`
}

func (ProjectVars) kind() string { return "project_vars" }
func (v ProjectVars) valid() bool {
	if !ValidID(v.Project) || v.Name != "" && !projectVarNameRE.MatchString(v.Name) {
		return false
	}
	if v.Remove {
		return v.Value == "" && len(v.Routes) == 0 && !v.Real
	}
	if v.Name == "" || v.Value == "" || len(v.Value) > maxProjectVarValue || !utf8.ValidString(v.Value) || strings.ContainsFunc(v.Value, unicode.IsControl) {
		return false
	}
	if v.Real == (len(v.Routes) > 0) || len(v.Routes) > maxProjectVarRoutes {
		return false
	}
	for _, route := range v.Routes {
		if route == "" || !plainText(route, maxProjectVarRoute) {
			return false
		}
	}
	return true
}

// String, GoString and LogValue give the project and name only, so that printing one never shows its value. A logger
// that writes a Message or a slice of these as JSON would still write it: log neither. String is not called for %d,
// nor for a ProjectVars held in an unexported field of another struct printed with %+v, so print neither.
func (v ProjectVars) String() string       { return "project_vars " + v.Project + " " + v.Name }
func (v ProjectVars) GoString() string     { return v.String() }
func (v ProjectVars) LogValue() slog.Value { return slog.StringValue(v.String()) }

// ProjectVarsResult answers a ProjectVars. Without a Reason the change is saved. VMMakeDenied: terminal access is off.
// VMMakeFailed: nothing was changed, and Detail is the machine's sentence why, which never holds the value.
type ProjectVarsResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
}

func (ProjectVarsResult) kind() string  { return "project_vars_result" }
func (r ProjectVarsResult) valid() bool { return validVMAnswer(r.Reason, r.Detail) }
