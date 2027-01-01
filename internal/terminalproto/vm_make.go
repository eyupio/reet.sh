package terminalproto

import (
	"path"
	"regexp"
)

// VMMakeFeature lets the controller ask a machine that hosts VMs to make
// one. A machine offers it only while its owner has VMs on.
const VMMakeFeature = "vm-make-v1"

// MaxVMMakeDetail bounds the sentence a machine sends with a failure.
const MaxVMMakeDetail = 300

// SupportsVMMake reports whether features includes vm-make-v1.
func SupportsVMMake(features string) bool { return ParseFeatures(features).Has(VMMakeFeature) }

// VMAgainFeature lets the controller ask a machine to start a VM it kept, and
// lets the machine say what a kept VM's disk takes.
const VMAgainFeature = "vm-again-v1"

// SupportsVMAgain reports whether features includes vm-again-v1.
func SupportsVMAgain(features string) bool { return ParseFeatures(features).Has(VMAgainFeature) }

// vmNameRE is a VM's name on its host, as the host itself checks it.
var vmNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// VMMake asks the machine to make a VM called Name from its template, start
// it and enrol it under itself. It is sent only to a connection that
// negotiated vm-make-v1.
type VMMake struct {
	Name string `json:"name"`
	// Again boots the VM of that name the machine already has, kept from
	// before, and makes none. It is sent only where vm-again-v1 was agreed.
	Again bool `json:"again,omitempty"`
	// Copy copies the folder Dir into the new VM. It is sent only where vm-copy-v1 was agreed, and never with Again.
	Copy *VMCopy `json:"copy,omitempty"`
	// Project is the id of the project whose variables the VM gets, for a new VM and with Again. It is sent only
	// where project-vars-vm-v1 was agreed.
	Project string `json:"project,omitempty"`
	// VarNames is the variables the controller lists for Project, as Create.VarNames is for Vars.
	VarNames string `json:"varNames,omitempty"`
}

func (VMMake) kind() string { return "vm_make" }
func (m VMMake) valid() bool {
	return vmNameRE.MatchString(m.Name) && ValidStartVars(m.Project, m.VarNames) && (m.Copy == nil || !m.Again && m.Copy.valid())
}

// VMCopyFeature lets the controller ask a machine to copy a folder into a new VM and bring the VM's work back,
// and lets the machine's VMHost say its template can (VMHost.Copy).
const VMCopyFeature = "vm-copy-v1"

// SupportsVMCopy reports whether features includes vm-copy-v1.
func SupportsVMCopy(features string) bool { return ParseFeatures(features).Has(VMCopyFeature) }

// MaxVMWorkName bounds a file name in VMWork.Names; MaxVMWorkNames bounds how many there are.
const (
	MaxVMWorkName  = 300
	MaxVMWorkNames = 20
	// VMGuestHome is the guest's home folder, where a terminal in an empty VM starts.
	VMGuestHome = "/home/ubuntu"
	// VMGuestRepos is the folder in the guest that holds a copied project, as <VMGuestRepos>/<name>.
	VMGuestRepos = VMGuestHome + "/reet/repos"
)

// VMCopy names the folder to copy into the VM. The controller sends only a saved project's Dir.
type VMCopy struct {
	Dir string `json:"dir"`
	// Name is the project's name, which words the sentence when the folder is over the cap.
	Name string `json:"name"`
	// NoRemote says the project has no GitHub remote, so that sentence does not offer GitHub.
	NoRemote bool `json:"noRemote,omitempty"`
}

func (c VMCopy) valid() bool { return validDir(c.Dir) && c.Name != "" && plainText(c.Name, 100) }

// VMWorkName is the folder's name in the guest: the last part of dir when that is a plain name, else "work".
func VMWorkName(dir string) string {
	name := path.Base(dir) // validDir has already refused control characters
	if !validDir(dir) || name == "/" || name[0] == '.' || len(name) > 100 {
		return "work"
	}
	return name
}

// VMMakeReason says why no VM was made.
type VMMakeReason string

const (
	// VMMakeBusy: the machine is already making one; nothing was started.
	VMMakeBusy VMMakeReason = "busy"
	// VMMakeDenied: the machine's owner has VMs, or terminal access, off.
	VMMakeDenied VMMakeReason = "denied"
	// VMMakeTimedOut: the machine ran out of time, and removed what it made.
	VMMakeTimedOut VMMakeReason = "timed_out"
	// VMMakeFailed: the VM was not made, or did not enrol and was removed.
	VMMakeFailed VMMakeReason = "failed"
)

func (r VMMakeReason) valid() bool {
	switch r {
	case VMMakeBusy, VMMakeDenied, VMMakeTimedOut, VMMakeFailed:
		return true
	}
	return false
}

// VMMakeResult answers a VMMake. Without a Reason the VM runs, is enrolled
// under the machine and holds its sign-ins. With one there is no such VM;
// Detail is the machine's own sentence about a failure, and never holds a
// sign-in or an enrolment code.
type VMMakeResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
	// Booted is the machine's word that the VM was not running and that it booted it for this request, and handed it all
	// that it was asked for with. Without it the VM may have run all along. Set only on a connection that negotiated
	// project-vars-vm-v1.
	Booted bool `json:"booted,omitempty"`
}

func (VMMakeResult) kind() string { return "vm_make_result" }
func (r VMMakeResult) valid() bool {
	return validVMAnswer(r.Reason, r.Detail) && !(r.Booted && r.Reason != "")
}

// validVMAnswer is the rule for a machine's answer about a VM: a known
// reason or none, and a sentence only with a failure.
func validVMAnswer(reason VMMakeReason, detail string) bool {
	if reason != VMMakeFailed {
		return detail == "" && (reason == "" || reason.valid())
	}
	return plainText(detail, MaxVMMakeDetail)
}
