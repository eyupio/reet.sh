package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmCloneHost is how studio and the VMs it makes answer in a test.
type vmCloneHost struct {
	refuse func(name string) terminalproto.Body // studio's answer in place of making a VM
	silent bool                                 // the VM enrols and its agent never connects
	clone  func() terminalproto.Body            // the VM's answer to the clone; nil clones acme/site
	end    terminalproto.Body                   // studio's answer when asked to end a VM; nil ends it
	caps   func(*terminalproto.Capabilities)    // changes what studio says it can do
	guest  func(*terminalproto.Capabilities)    // changes what the VMs say they can do
}

func vmCloneCaps() terminalproto.Capabilities {
	caps := vmEndCaps()
	caps.VMMake = true
	return caps
}

// vmCloneFixture is an account whose machine, studio, makes a VM when asked:
// the VM is enrolled under it and connects as a machine that can clone.
func vmCloneFixture(t *testing.T, h vmCloneHost) *browseAPI {
	t.Helper()
	caps := vmCloneCaps()
	if h.caps != nil {
		h.caps(&caps)
	}
	f := vmDestroyFixture(t, caps)
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		switch op := body.(type) {
		case terminalproto.VMMake:
			if h.refuse != nil {
				return h.refuse(op.Name)
			}
			vm := f.addVM(t, f.agent, op.Name)
			if !h.silent {
				guest := repoCloneCaps()
				if h.guest != nil {
					h.guest(&guest)
				}
				f.connect(t, vm.ID, guest)
			}
			return terminalproto.VMMakeResult{}
		case terminalproto.RepoClone:
			if h.clone != nil {
				return h.clone()
			}
			return cloned("acme", "site")
		case terminalproto.VMEnd:
			if h.end != nil {
				return h.end
			}
		}
		return terminalproto.VMEndResult{}
	})
	return f
}

// startVMClone asks for acme/site cloned into a new VM on host.
func (f *browseAPI) startVMClone(t *testing.T, host string) (int, map[string]any) {
	t.Helper()
	f.freshWrites()
	raw, _ := json.Marshal(map[string]any{"host": host, "repo": "acme/site", "vm": true})
	return f.post(t, f.cookie, fromGitHubPath, string(raw))
}

// vmClone starts one and waits for its end.
func (f *browseAPI) vmClone(t *testing.T) map[string]any {
	t.Helper()
	code, out := f.startVMClone(t, f.agent)
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	return f.waitClone(t, out["cloneId"].(string))
}

// vmAsked is the name studio was asked to make a VM under.
func (f *browseAPI) vmAsked(t *testing.T) string {
	t.Helper()
	for _, body := range f.sentRequests() {
		if m, ok := body.(terminalproto.VMMake); ok {
			return m.Name
		}
	}
	t.Fatal("studio was not asked for a VM")
	return ""
}

func (f *browseAPI) ended() []terminalproto.VMEnd {
	var out []terminalproto.VMEnd
	for _, body := range f.sentRequests() {
		if m, ok := body.(terminalproto.VMEnd); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestARepositoryIsClonedIntoANewVM(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	out := f.vmClone(t)
	if out["state"] != "done" {
		t.Fatal(out)
	}
	name := f.vmAsked(t)
	if !regexp.MustCompile(`^vm-[0-9a-f]{4}$`).MatchString(name) {
		t.Fatalf("the VM was named %q", name)
	}
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	if len(vms) != 1 {
		t.Fatal(vms)
	}
	p := out["project"].(map[string]any)
	if p["host"] != vms[0].ID || p["machine"] != name+".studio" || p["temporary"] != true || p["origin"] != "acme/site" {
		t.Fatalf("the project: %v", p)
	}
	want := []terminalproto.Body{terminalproto.VMMake{Name: name}, terminalproto.RepoClone{Owner: "acme", Repo: "site"}}
	if sent := f.sentRequests(); !reflect.DeepEqual(sent, want) {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestAVMCloneSaysItsStep(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{clone: func() terminalproto.Body { return nil }})
	code, out := f.startVMClone(t, f.agent)
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	f.waitHeld(t, 1)
	if _, status, raw := f.cloneStatus(t, f.cookie, out["cloneId"].(string)); status["state"] != "cloning" || status["stage"] != "clone" {
		t.Fatal(raw)
	}
}

func TestAHostThatCannotRunVMsIsRefusedAtOnce(t *testing.T) {
	f := vmDestroyFixture(t, vmEndCaps()) // ends VMs and makes none
	if code, out := f.startVMClone(t, f.agent); code != 409 || out["code"] != "vm_unsupported" || !strings.HasPrefix(out["error"].(string), "studio cannot run a VM from here.") {
		t.Fatal(code, out)
	}
	g := vmCloneFixture(t, vmCloneHost{})
	vm := g.addVM(t, g.agent, "vm-1")
	g.connect(t, vm.ID, vmCloneCaps())
	if code, out := g.startVMClone(t, vm.ID); code != 409 || out["code"] != "vm_unsupported" {
		t.Fatal(code, out)
	}
	if sent := append(f.sentRequests(), g.sentRequests()...); len(sent) != 0 {
		t.Fatalf("asked %+v", sent)
	}
}

func TestAVMThatWasNotMadeLeavesNothing(t *testing.T) {
	for _, c := range []struct {
		reason         terminalproto.VMMakeReason
		detail         string
		code, sentence string
	}{
		{terminalproto.VMMakeDenied, "", "vm_unsupported", "studio cannot run a VM from here. Turn VMs on there with reet agent vm on, and update its reet if it is older than this one."},
		{terminalproto.VMMakeBusy, "", "vm_busy", "studio is busy with another VM. Try again in a moment."},
		{terminalproto.VMMakeFailed, "This machine already has a VM called it.", "vm_failed", "studio could not start a VM. This machine already has a VM called it."},
	} {
		t.Run(string(c.reason), func(t *testing.T) {
			f := vmCloneFixture(t, vmCloneHost{refuse: func(string) terminalproto.Body {
				return terminalproto.VMMakeResult{Reason: c.reason, Detail: c.detail}
			}})
			if out := f.vmClone(t); out["state"] != "failed" || out["code"] != c.code || out["sentence"] != c.sentence {
				t.Fatal(out)
			}
			if ended := f.ended(); len(ended) != 0 {
				t.Fatalf("a VM that was not made was ended: %+v", ended)
			}
		})
	}
}

func TestAVMThatDoesNotConnectIsDestroyed(t *testing.T) {
	old := vmConnectWait
	vmConnectWait = 50 * time.Millisecond
	t.Cleanup(func() { vmConnectWait = old })
	f := vmCloneFixture(t, vmCloneHost{silent: true})
	out := f.vmClone(t)
	name := f.vmAsked(t)
	if out["state"] != "failed" || out["code"] != "vm_connect" || out["sentence"] != name+" started on studio and did not connect." {
		t.Fatal(out)
	}
	if ended := f.ended(); !reflect.DeepEqual(ended, []terminalproto.VMEnd{{Name: name}}) {
		t.Fatalf("ended %+v", ended)
	}
	if got := f.enrolled(t); !reflect.DeepEqual(got, []string{"studio"}) {
		t.Fatalf("still enrolled: %v", got)
	}
}

func TestAVMWhoseCloneFailsIsDestroyed(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{clone: func() terminalproto.Body {
		return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneNotSignedIn}
	}})
	out := f.vmClone(t)
	name := f.vmAsked(t)
	if out["state"] != "failed" || out["code"] != "not_signed_in" || out["sentence"] != name+" has no GitHub sign-in that can read acme/site. Give studio's VMs one with reet agent vm signin set GH_TOKEN there, then try again." {
		t.Fatal(out)
	}
	if ended := f.ended(); !reflect.DeepEqual(ended, []terminalproto.VMEnd{{Name: name}}) {
		t.Fatalf("ended %+v", ended)
	}
	if got := f.enrolled(t); !reflect.DeepEqual(got, []string{"studio"}) {
		t.Fatalf("still enrolled: %v", got)
	}
	if list, _ := f.st.ListFolderProjectsFor(f.uid); len(list) != 0 {
		t.Fatalf("a project was saved: %+v", list)
	}
}

func TestAVMThatCannotBeRemovedIsNamed(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{
		clone: func() terminalproto.Body {
			return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneNotSignedIn}
		},
		end: terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy},
	})
	out := f.vmClone(t)
	name := f.vmAsked(t)
	if sentence, _ := out["sentence"].(string); out["state"] != "failed" || !strings.HasSuffix(sentence, " "+name+" is still on studio: destroy it on Machines.") {
		t.Fatal(out)
	}
	if got := f.enrolled(t); !reflect.DeepEqual(got, []string{"studio", name + ".studio"}) {
		t.Fatalf("enrolled: %v", got)
	}
}

func TestTwoVMClonesOfOneRepositoryAreTwoVMs(t *testing.T) {
	hold := make(chan struct{})
	f := vmCloneFixture(t, vmCloneHost{clone: func() terminalproto.Body { <-hold; return cloned("acme", "site") }})
	_, first := f.startVMClone(t, f.agent)
	_, second := f.startVMClone(t, f.agent)
	close(hold)
	if first["cloneId"] == second["cloneId"] || first["cloneId"] == nil {
		t.Fatal(first, second)
	}
	for _, out := range []map[string]any{first, second} {
		if done := f.waitClone(t, out["cloneId"].(string)); done["state"] != "done" {
			t.Fatal(done)
		}
	}
	if vms, _ := f.st.VMsOf(f.uid, f.agent); len(vms) != 2 {
		t.Fatalf("VMs: %+v", vms)
	}
}

// A host that was asked and not heard from may or may not have a VM of that
// name. Nothing is removed by name on a guess: the person is told to look.
func TestAHostThatDoesNotAnswerAboutAVMIsLeftAlone(t *testing.T) {
	old := terminalbroker.VMMakeCallTimeout
	terminalbroker.VMMakeCallTimeout = 50 * time.Millisecond
	t.Cleanup(func() { terminalbroker.VMMakeCallTimeout = old })
	f := vmCloneFixture(t, vmCloneHost{refuse: func(string) terminalproto.Body { return nil }})
	out := f.vmClone(t)
	name := f.vmAsked(t)
	want := "studio did not answer in time, so " + name + " may still be there. Look under studio on Machines."
	if out["state"] != "failed" || out["code"] != "vm_unknown" || out["sentence"] != want {
		t.Fatal(out)
	}
	if ended := f.ended(); len(ended) != 0 {
		t.Fatalf("a VM was ended on a guess: %+v", ended)
	}
}

// A server that closes during the clone ends the job and asks the host
// nothing more: the VM stays, and is named.
func TestAServerThatClosesDuringAVMCloneAsksNothingMore(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{clone: func() terminalproto.Body { return nil }})
	_, out := f.startVMClone(t, f.agent)
	id := out["cloneId"].(string)
	f.waitHeld(t, 1)
	done := make(chan struct{})
	go func() { _ = f.srv.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waited on a clone into a VM")
	}
	name := f.vmAsked(t)
	f.srv.s.clones.mu.Lock()
	job := *f.srv.s.clones.jobs[id]
	f.srv.s.clones.mu.Unlock()
	if job.state != cloneFailed || !strings.HasSuffix(job.sentence, " "+name+" is still on studio: destroy it on Machines.") {
		t.Fatalf("%s %q", job.state, job.sentence)
	}
	if ended := f.ended(); len(ended) != 0 {
		t.Fatalf("asked on a closing server: %+v", ended)
	}
}

// The host made the VM and its connection ended before its answer came:
// whether there is a VM is not known, so nothing is removed and it is named.
func TestAHostWhoseConnectionEndsWhileItMakesAVMIsNamed(t *testing.T) {
	var f *browseAPI
	f = vmCloneFixture(t, vmCloneHost{refuse: func(name string) terminalproto.Body {
		vm := f.addVM(t, f.agent, name)
		f.connect(t, vm.ID, repoCloneCaps())
		return nil // made, and the answer never arrives
	}})
	code, out := f.startVMClone(t, f.agent)
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	f.waitHeld(t, 1)
	f.peers[f.agent].Close()
	done := f.waitClone(t, out["cloneId"].(string))
	name := f.vmAsked(t)
	want := "studio did not answer in time, so " + name + " may still be there. Look under studio on Machines."
	if done["state"] != "failed" || done["code"] != "vm_unknown" || done["sentence"] != want {
		t.Fatal(done)
	}
	if ended := f.ended(); len(ended) != 0 {
		t.Fatalf("a VM was ended on a guess: %+v", ended)
	}
}

// A locked machine is said to be locked, not offline, and is asked nothing.
func TestALockedHostIsNotAskedForAVM(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	rec, _ := f.st.RemoteCapabilitiesRawFor(f.uid, f.agent)
	// As a locked machine reports itself: terminal access off, and nothing offered.
	caps := browseCaps()
	caps.TerminalEnabled, caps.Readiness, caps.Locked = false, terminalproto.DisabledLocally, true
	if err := f.st.UpdateRemoteCapabilitiesFor(f.uid, f.agent, rec.InstanceID, rec.Generation, caps); err != nil {
		t.Fatal(err)
	}
	f.peers[f.agent].Capabilities(false)
	if code, out := f.startVMClone(t, f.agent); code != 409 || out["code"] != "vm_locked" || out["error"] != "studio is locked. Unlock it on the machine first." {
		t.Fatal(code, out)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("asked %+v", sent)
	}
}

// skillsVMFixture is an account whose machine, studio, follows the library
// the old way and was enrolled again by code, as a long-standing machine that
// hosts VMs is. The VMs it makes follow the library too.
func skillsVMFixture(t *testing.T) *browseAPI {
	t.Helper()
	f := browseAPIFixture(t, browseCaps())
	f.peers[f.agent].Close()
	code := terminalbroker.ID()
	if err := f.st.CreateEnrolCode(f.uid, code, time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, again, _, _, err := f.st.EnrolWithCode(code, "studio", "test", "", f.agent)
	if err != nil || again.SkillPolicy != store.SkillPolicyLegacy {
		t.Fatal(err, again.SkillPolicy)
	}
	f.agent = again.ID
	f.connect(t, f.agent, vmCloneCaps())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		switch op := body.(type) {
		case terminalproto.VMMake:
			vm := f.addVM(t, f.agent, op.Name)
			if err := f.st.SetAgentSkillsProtocolFor(f.uid, vm.ID, store.CurrentSkillsProtocol); err != nil {
				panic(err)
			}
			f.connect(t, vm.ID, repoCloneCaps())
			return terminalproto.VMMakeResult{}
		case terminalproto.RepoClone:
			return cloned("acme", "site")
		}
		return terminalproto.VMEndResult{}
	})
	old := vmLookEvery
	vmLookEvery = 5 * time.Millisecond
	t.Cleanup(func() { vmLookEvery = old })
	return f
}

func TestAVMCloneWaitsForItsSkills(t *testing.T) {
	f := skillsVMFixture(t)
	_, out := f.startVMClone(t, f.agent)
	id := out["cloneId"].(string)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, status, raw := f.cloneStatus(t, f.cookie, id); status["stage"] == "skills" {
			break
		} else if status["state"] != "cloning" || time.Now().After(deadline) {
			t.Fatal("never waited for skills: " + raw)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if list, _ := f.st.ListFolderProjectsFor(f.uid); len(list) != 1 {
		t.Fatalf("the project is saved before the wait: %+v", list)
	}
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	if err := f.st.RecordSkillReportFor(f.uid, vms[0].ID, store.SkillReport{Version: "v1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if done := f.waitClone(t, id); done["state"] != "done" || done["withoutSkills"] != nil {
		t.Fatal(done)
	}
}

func TestAVMCloneGoesOnWithoutSkills(t *testing.T) {
	old := vmSkillsWait
	vmSkillsWait = 50 * time.Millisecond
	t.Cleanup(func() { vmSkillsWait = old })
	f := skillsVMFixture(t)
	if done := f.vmClone(t); done["state"] != "done" || done["withoutSkills"] != true || done["project"] == nil {
		t.Fatal(done)
	}
}

// A VM whose host gets no skills has none to wait for.
func TestAVMThatGetsNoSkillsDoesNotWait(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	if done := f.vmClone(t); done["state"] != "done" || done["withoutSkills"] != nil {
		t.Fatal(done)
	}
}

// savedLike saves a repository project on studio as a person would have it:
// its own base branch, settings and starter prompt, and the repository on
// GitHub its machine reported for it ("" for none).
func (f *browseAPI) savedLike(t *testing.T, remote string) store.FolderProject {
	t.Helper()
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/site", Name: "site", IsRepo: true,
		BaseBranch: "develop", WorktreeDefault: "no", PullLatest: "yes", DefaultTool: "codex", DefaultModel: "m1", DefaultEffort: "high",
		DefaultYolo: true, StarterPrompt: "Read the README first."})
	if err != nil {
		t.Fatal(err)
	}
	if remote != "" {
		if err := f.st.SetFolderProjectRemoteFor(f.uid, p.ID, p.Host, p.Dir, remote, time.Now().Unix()); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func (f *browseAPI) postLike(t *testing.T, body map[string]any) (int, map[string]any) {
	t.Helper()
	f.freshWrites()
	raw, _ := json.Marshal(body)
	return f.post(t, f.cookie, fromGitHubPath, string(raw))
}

func TestAVMCloneLikeASavedProjectCarriesItsSettings(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	saved := f.savedLike(t, "acme/site")
	// The machine and the repository are the project's own, whatever is sent.
	code, out := f.postLike(t, map[string]any{"like": saved.ID, "vm": true, "host": "another-machine", "repo": "someone/else"})
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	out = f.waitClone(t, out["cloneId"].(string))
	if out["state"] != "done" {
		t.Fatal(out)
	}
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	if len(vms) != 1 {
		t.Fatal(vms)
	}
	shown := out["project"].(map[string]any)
	if shown["host"] != vms[0].ID || shown["temporary"] != true || shown["origin"] != "acme/site" {
		t.Fatalf("the project: %v", shown)
	}
	want2 := []terminalproto.Body{terminalproto.VMMake{Name: f.vmAsked(t)}, terminalproto.RepoClone{Owner: "acme", Repo: "site"}}
	if sent := f.sentRequests(); !reflect.DeepEqual(sent, want2) {
		t.Fatalf("the machines were asked %+v", sent)
	}
	p, err := f.st.FolderProjectFor(f.uid, shown["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{p.BaseBranch, p.WorktreeDefault, p.PullLatest, p.DefaultTool, p.DefaultModel, p.DefaultEffort, p.StarterPrompt}
	want := []string{"develop", "no", "yes", "codex", "m1", "high", "Read the README first."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the VM's project has %q, want %q", got, want)
	}
	// Nothing about a VM turns YOLO on.
	if p.DefaultYolo {
		t.Fatal("the VM's project opens with YOLO selected")
	}
}

func TestAVMCloneLikeAProjectIsRefused(t *testing.T) {
	for _, c := range []struct {
		name   string
		body   func(f *browseAPI) map[string]any
		status int
		code   string
	}{
		{"a project that is not saved", func(*browseAPI) map[string]any { return map[string]any{"like": "nope", "vm": true} }, 404, "project_not_found"},
		{"a project with no repository on GitHub", func(f *browseAPI) map[string]any {
			return map[string]any{"like": f.savedLike(t, "").ID, "vm": true}
		}, 422, "no_github"},
		{"not for a VM", func(f *browseAPI) map[string]any {
			return map[string]any{"like": f.savedLike(t, "acme/site").ID}
		}, 422, "like_needs_vm"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := vmCloneFixture(t, vmCloneHost{})
			code, out := f.postLike(t, c.body(f))
			if code != c.status || out["code"] != c.code {
				t.Fatal(code, out)
			}
			if sent := f.sentRequests(); len(sent) != 0 {
				t.Fatalf("the machines were asked %+v", sent)
			}
		})
	}
}

// likeRow rewrites the saved project's row as an older reet could have left it.
func (f *browseAPI) likeRow(t *testing.T, id, set string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE folder_projects SET `+set+` WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
}

// vmLike clones like the saved project and gives the VM's project.
func (f *browseAPI) vmLike(t *testing.T, id string) store.FolderProject {
	t.Helper()
	code, out := f.postLike(t, map[string]any{"like": id, "vm": true})
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	out = f.waitClone(t, out["cloneId"].(string))
	if out["state"] != "done" {
		t.Fatalf("the clone: %v, the machines were asked %+v", out, f.sentRequests())
	}
	p, err := f.st.FolderProjectFor(f.uid, out["project"].(map[string]any)["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAVMCloneLikeAProjectWithNoBaseKeepsTheRepositorysOwn(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	saved := f.savedLike(t, "acme/site")
	f.likeRow(t, saved.ID, `base_branch=''`)
	if p := f.vmLike(t, saved.ID); p.BaseBranch != "main" {
		t.Fatalf("the VM's project starts from %q", p.BaseBranch)
	}
}

func TestAVMCloneLikeAProjectAddedFromGitHubUsesWhereItCameFrom(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	saved := f.savedLike(t, "")
	f.likeRow(t, saved.ID, `origin='acme/site'`)
	if p := f.vmLike(t, saved.ID); p.Origin != "acme/site" || p.BaseBranch != "develop" {
		t.Fatalf("the VM's project: %+v", p)
	}
}

// Settings saved before today's rules stay on the project, as they do when
// it is edited: they are no reason to make a VM and then throw it away.
func TestAVMCloneLikeAProjectKeepsSettingsSavedUnderOlderRules(t *testing.T) {
	for name, set := range map[string]string{
		"a model with no agent":     `default_tool='', default_effort=''`,
		"a one-word starter prompt": `default_tool='claude', default_effort='', starter_prompt='go'`,
	} {
		t.Run(name, func(t *testing.T) {
			f := vmCloneFixture(t, vmCloneHost{})
			saved := f.savedLike(t, "acme/site")
			f.likeRow(t, saved.ID, set)
			want, err := f.st.FolderProjectFor(f.uid, saved.ID)
			if err != nil {
				t.Fatal(err)
			}
			p := f.vmLike(t, saved.ID)
			if want.DefaultTool == "" {
				// A new project is not saved with a model and no agent.
				want.DefaultModel = ""
			}
			if p.DefaultTool != want.DefaultTool || p.DefaultModel != want.DefaultModel || p.StarterPrompt != want.StarterPrompt {
				t.Fatalf("the VM's project has %q %q %q", p.DefaultTool, p.DefaultModel, p.StarterPrompt)
			}
		})
	}
}

// A clone that ended but whose project is no longer there is an error, not a ready VM with no name.
func TestAPipelineVMWhoseProjectWentIsNotReady(t *testing.T) {
	old := vmLookEvery
	vmLookEvery = 300 * time.Millisecond
	t.Cleanup(func() { vmLookEvery = old })
	var f *browseAPI
	f = vmCloneFixture(t, vmCloneHost{clone: func() terminalproto.Body {
		go func() {
			for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
				list, _ := f.st.ListFolderProjectsFor(f.uid)
				for _, p := range list {
					if p.Temporary {
						_ = f.st.DeleteFolderProjectFor(f.uid, p.ID, 0)
						return
					}
				}
			}
		}()
		return cloned("acme", "site")
	}})
	like := f.savedLike(t, "acme/site")
	recorded := ""
	vm, err := pipelineVMs{f.srv.s}.Make(t.Context(), f.uid, f.agent, like.ID, "", func(vm store.GafferPipelineVM) { recorded = vm.Name })
	if err == nil {
		t.Fatalf("a VM with nothing of its project was made ready: %+v", vm)
	}
	// Its name is recorded all the same, so a later attempt can find what is left of it.
	if recorded != f.vmAsked(t) || vm.Name != recorded {
		t.Fatalf("recorded %q, and it came back as %q", recorded, vm.Name)
	}
}

// stepStates is the steps of a start in a line, without their times.
func stepStates(steps []store.StartStep) string {
	var out []string
	for _, step := range steps {
		out = append(out, step.Name+" "+step.State)
	}
	return strings.Join(out, ", ")
}

// ticking has each reading of the clones' clock be a millisecond after the one before it, so that no step is over at once.
func (f *browseAPI) ticking() {
	from := time.Now()
	var ticks atomic.Int64
	f.srv.s.clones.now = func() time.Time { return from.Add(time.Duration(ticks.Add(1)) * time.Millisecond) }
}

func TestAPipelineVMSaysHowFarItIs(t *testing.T) {
	f := skillsVMFixture(t) // its VMs wait for their skills, so that is a step with a time too
	f.ticking()
	like := f.savedLike(t, "acme/site")
	var told []store.GafferPipelineVM
	vm, err := pipelineVMs{f.srv.s}.Make(t.Context(), f.uid, f.agent, like.ID, "", func(vm store.GafferPipelineVM) {
		told = append(told, vm)
		if vm.Steps[2].State == "running" {
			f.reportsSkills(t, f.onlyVM(t))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if first := told[0]; stepStates(first.Steps) != "machine running, code waiting, skills waiting, agent waiting" || first.Name != "" || first.Steps[0].Began == 0 {
		t.Fatalf("as it began: %+v", first)
	}
	if vm.State != "ready" || vm.AgentID != f.onlyVM(t).ID {
		t.Fatalf("it came back %+v", vm)
	}
	for _, vm := range []store.GafferPipelineVM{told[len(told)-1], vm} {
		if vm.Host != f.agent || vm.Name != f.vmAsked(t) || vm.Repo != "acme/site" {
			t.Fatalf("the VM: %+v", vm)
		}
		if got := stepStates(vm.Steps); got != "machine done, code done, skills done, agent running" {
			t.Fatal(got)
		}
		for i, step := range vm.Steps {
			if step.Began == 0 || (step.Ended == 0) != (step.Name == "agent") || i > 0 && step.Began != vm.Steps[i-1].Ended {
				t.Fatalf("the times: %+v", vm.Steps)
			}
		}
	}
}

func TestAPipelineVMThatFailsSaysWhere(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{clone: func() terminalproto.Body {
		return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneNoAccess}
	}})
	like := f.savedLike(t, "acme/site")
	failed := func() store.GafferPipelineVM {
		t.Helper()
		vm, err := pipelineVMs{f.srv.s}.Make(t.Context(), f.uid, f.agent, like.ID, "", func(store.GafferPipelineVM) {})
		if err == nil {
			t.Fatalf("made %+v", vm)
		}
		return vm
	}
	vm := failed()
	if got := stepStates(vm.Steps); got != "machine done, code failed, skills waiting, agent waiting" || vm.Steps[1].Stage != stageClone {
		t.Fatal(got, vm.Steps)
	}
	if vm.Name != f.vmAsked(t) || vm.Host != f.agent || vm.Repo != "acme/site" {
		t.Fatalf("the VM: %+v", vm)
	}
	// With nothing to clone, none is asked for.
	f.likeRow(t, like.ID, `remote=''`)
	if got := stepStates(failed().Steps); got != "machine failed, code waiting, skills waiting, agent waiting" {
		t.Fatal(got)
	}
}

// What is not there is its code, also where its skills came after that.
func TestAPipelineVMWhoseProjectWentFailsAtItsCode(t *testing.T) {
	f := skillsVMFixture(t)
	like := f.savedLike(t, "acme/site")
	vm, err := pipelineVMs{f.srv.s}.Make(t.Context(), f.uid, f.agent, like.ID, "", func(vm store.GafferPipelineVM) {
		if vm.Steps[2].State != "running" {
			return
		}
		list, err := f.st.ListFolderProjectsFor(f.uid)
		for _, p := range list {
			if err == nil && p.Temporary {
				err = f.st.DeleteFolderProjectFor(f.uid, p.ID, 0)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		f.reportsSkills(t, f.onlyVM(t))
	})
	if got := stepStates(vm.Steps); err == nil || got != "machine done, code failed, skills waiting, agent waiting" {
		t.Fatal(got, err)
	}
}

// Nobody measured the steps of a VM that was there already.
func TestAPipelineVMTakenUpAgainHasNoMadeUpTimes(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	made, err := pipelineVMs{f.srv.s}.Make(t.Context(), f.uid, f.agent, like.ID, "", func(store.GafferPipelineVM) {})
	if err != nil {
		t.Fatal(err)
	}
	asked, before := len(f.sentRequests()), time.Now().UnixMilli()
	f.ticking()
	vm, err := pipelineVMs{f.srv.s}.Make(t.Context(), f.uid, f.agent, like.ID, made.Name, func(vm store.GafferPipelineVM) {
		if vm.Name != made.Name {
			t.Errorf("its name went: %+v", vm)
		}
	})
	if err != nil || vm.AgentID != made.AgentID || vm.Name != made.Name || vm.Repo != "acme/site" || len(f.sentRequests()) != asked {
		t.Fatalf("taken up: %+v %v", vm, err)
	}
	if got := stepStates(vm.Steps); got != "machine done, code done, skills done, agent running" {
		t.Fatal(got)
	}
	for _, step := range vm.Steps[:3] {
		if step.Began != 0 || step.Ended != 0 {
			t.Fatalf("a time nobody measured: %+v", vm.Steps)
		}
	}
	if agent := vm.Steps[3]; agent.Began < before || agent.Ended != 0 {
		t.Fatalf("its agent, since %d: %+v", before, agent)
	}
}
