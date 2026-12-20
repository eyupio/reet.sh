package api

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// serverStarts is studio, which makes VMs as vmCloneFixture's does, with VMs looked for quickly. Studio and its VMs
// can start OpenCode chats.
func serverStarts(t *testing.T, h vmCloneHost) *browseAPI {
	t.Helper()
	old := vmLookEvery
	vmLookEvery = 5 * time.Millisecond
	t.Cleanup(func() { vmLookEvery = old })
	more := h.caps
	h.caps = func(caps *terminalproto.Capabilities) {
		chatting(caps)
		if more != nil {
			more(caps)
		}
	}
	guest := h.guest
	h.guest = func(caps *terminalproto.Capabilities) {
		chatting(caps)
		if guest != nil {
			guest(caps)
		}
	}
	return vmCloneFixture(t, h)
}

func chatting(caps *terminalproto.Capabilities) {
	caps.ACP, caps.ACPWorktree, caps.Tools = true, true, append(caps.Tools, "opencode")
}

// vmReady is a studio that reports it can host VMs.
func vmReady(caps *terminalproto.Capabilities) {
	caps.VMHost = &terminalproto.VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20}
}

// startAndWait starts in and asks again with its request id until it has started or failed.
func (f *browseAPI) startAndWait(t *testing.T, in sessionStartInput) sessionStart {
	t.Helper()
	got, err := f.srv.s.startAgentSession(f.uid, in)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for got.State == "starting" {
		if time.Now().After(deadline) {
			t.Fatalf("the start never ended: %+v", got)
		}
		time.Sleep(5 * time.Millisecond)
		if got, err = f.srv.s.startAgentSession(f.uid, in); err != nil {
			t.Fatal(err)
		}
	}
	return got
}

func (f *browseAPI) createsSent() []terminalproto.Create {
	var out []terminalproto.Create
	for _, body := range f.sentRequests() {
		if c, ok := body.(terminalproto.Create); ok {
			out = append(out, c)
		}
	}
	return out
}

func refusedWith(t *testing.T, err error, sentence string) {
	t.Helper()
	if err == nil || err.Error() != sentence+" Nothing was started." {
		t.Fatalf("refused with %v, not %q", err, sentence)
	}
}

func TestAServerStartDefaultsToTheVM(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "acme/site")
	got := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat("1", 32), Machine: "STUDIO", ProjectID: like.ID, Tool: "opencode", Prompt: "Tidy the README", By: "mcp"})
	if got.State != "started" || got.Where != "vm" {
		t.Fatalf("the start: %+v", got)
	}
	if makes := f.vmMakesSent(); len(makes) != 1 || makes[0].Copy != nil {
		t.Fatalf("studio was asked for %+v", makes)
	}
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	creates := f.createsSent()
	if len(vms) != 1 || len(creates) != 1 || creates[0].Dir != browseTestHome+"/reet/repos/acme/site" || creates[0].Prompt != "Tidy the README" || !creates[0].Structured || creates[0].Yolo {
		t.Fatalf("the VMs %+v, the creates %+v", vms, creates)
	}
	if got.Session["agent_id"] != vms[0].ID || got.Session["machine"] != vms[0].Host || got.Href != "https://reet.example/sessions?agent="+vms[0].ID+"&session="+got.Session["id"].(string) {
		t.Fatalf("the answer: %+v", got)
	}
}

func TestAServerStartCopiesAFolderWithNoWorktree(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: copying})
	like := f.savedLike(t, "")
	// Its folder is the only source it has, so it is copied without being asked.
	got := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat("2", 32), Machine: f.agent, Folder: like.Dir, Tool: "opencode", Prompt: "Hi", By: "machine"})
	if got.State != "started" || got.Where != "vm" || got.From != "folder" {
		t.Fatalf("the start: %+v", got)
	}
	if makes := f.vmMakesSent(); len(makes) != 1 || makes[0].Copy == nil || makes[0].Copy.Dir != like.Dir {
		t.Fatalf("studio was asked for %+v", makes)
	}
	if creates := f.createsSent(); len(creates) != 1 || creates[0].Dir != "/home/ubuntu/reet/repos/site" || creates[0].Worktree != "" {
		t.Fatalf("the creates %+v", creates)
	}
}

func TestAServerStartAskedForAVMOnAMachineThatCannotSaysTheWebsSentence(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("3", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", Where: "vm", By: "mcp"})
	refusedWith(t, err, "VMs are off on studio. Turn them on there with reet agent vm on to start in a reet microVM.")
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

// A start that names no place runs in a VM, and is refused, never moved onto the machine, when it cannot: the person
// asks for the machine by name.
func TestAnEmptyWhereThatCannotRunInAVMIsRefusedAndSaysHowToStartOnTheMachine(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("4", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", By: "mcp"})
	refusedWith(t, err, `VMs are off on studio. Turn them on there with reet agent vm on to start in a reet microVM. To start on studio itself, ask with where "machine".`)
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
	got := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat("6", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", Where: "machine", By: "mcp"})
	if got.State != "started" || got.Where != "machine" {
		t.Fatalf("the start: %+v", got)
	}
	if creates := f.createsSent(); len(creates) != 1 || creates[0].Dir != like.Dir || len(f.vmMakesSent()) != 0 {
		t.Fatalf("the machines were asked %+v", f.sentRequests())
	}
	// The project is the controller's own record, never sent to the machine.
	if session, err := f.st.TerminalSessionFor(f.uid, got.Session["id"].(string)); err != nil || session.ProjectID == nil || *session.ProjectID != like.ID {
		t.Fatalf("the session's project: %+v %v", session, err)
	}
}

// A copy asked for on a machine whose template cannot take one is refused with the reason, never started elsewhere.
func TestAFolderCopyAMachineCannotMakeIsRefused(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "")
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("7", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", From: "folder", By: "machine"})
	if err == nil || !strings.Contains(err.Error(), "to copy folders into VMs.") || !strings.Contains(err.Error(), "--on-machine") || !strings.HasSuffix(err.Error(), "Nothing was started.") {
		t.Fatalf("the refusal: %v", err)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestTheSameRequestIDAnswersTheSameStart(t *testing.T) {
	// studio holds its answer to the VM make until the test gives it.
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	like := f.savedLike(t, "acme/site")
	in := sessionStartInput{RequestID: strings.Repeat("5", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", By: "mcp"}
	first, err := f.srv.s.startAgentSession(f.uid, in)
	if err != nil || first.State != "starting" || first.Where != "vm" {
		t.Fatal(first, err)
	}
	f.waitHeld(t, 1)
	// Asked again while studio makes the VM, it is the same start, at the same step.
	deadline := time.Now().Add(5 * time.Second)
	for {
		again, err := f.srv.s.startAgentSession(f.uid, in)
		if err != nil || again.State != "starting" || again.Where != "vm" {
			t.Fatal(again, err)
		}
		if again.Stage == stageVM {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the start never said its step: %+v", again)
		}
		time.Sleep(5 * time.Millisecond)
	}
	guest := repoCloneCaps()
	chatting(&guest)
	f.connect(t, f.addVM(t, f.agent, f.vmAsked(t)).ID, guest)
	f.release(t, terminalproto.VMMakeResult{})
	got := f.startAndWait(t, in)
	if got.State != "started" || got.Session["id"] == nil {
		t.Fatalf("the start: %+v", got)
	}
	if makes, creates := f.vmMakesSent(), f.createsSent(); len(makes) != 1 || len(creates) != 1 {
		t.Fatalf("studio was asked for %d VMs and %d sessions", len(makes), len(creates))
	}
}

const notAProject = "/home/tester/elsewhere is not a project in reet. Add it as a project first, or start on the machine."

func TestAFolderThatIsNotAProjectCannotBeCopied(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: copying})
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{Machine: f.agent, Folder: browseTestHome + "/elsewhere", From: "folder", Tool: "opencode", Prompt: "Hi", Where: "vm", By: "mcp"})
	refusedWith(t, err, notAProject)
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestAFolderThatIsNotAProjectIsRefusedUnlessOnTheMachine(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: copying})
	in := sessionStartInput{RequestID: strings.Repeat("6", 32), Machine: f.agent, Folder: browseTestHome + "/elsewhere", Tool: "opencode", Prompt: "Hi", By: "machine"}
	for _, where := range []string{"", "vm"} {
		in.Where = where
		_, err := f.srv.s.startAgentSession(f.uid, in)
		refusedWith(t, err, notAProject)
	}
	in.Where = "machine"
	got := f.startAndWait(t, in)
	if got.State != "started" || got.Where != "machine" {
		t.Fatalf("the start: %+v", got)
	}
	if creates := f.createsSent(); len(creates) != 1 || creates[0].Dir != browseTestHome+"/elsewhere" || len(f.vmMakesSent()) != 0 {
		t.Fatalf("the machines were asked %+v", f.sentRequests())
	}
}

func TestAServerStartRefusesWhatItCannotStart(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "acme/site")
	vm := f.addVM(t, f.agent, "vm-1")
	base := sessionStartInput{Machine: f.agent, Tool: "opencode", Prompt: "Hi", By: "mcp"}
	for sentence, in := range map[string]sessionStartInput{
		"No machine of yours is called nowhere.":                                                  {Machine: "nowhere", Tool: "opencode", Prompt: "Hi"},
		"vm-1.studio is a reet microVM. Start on studio instead.":                                 {Machine: vm.ID, Tool: "opencode", Prompt: "Hi"},
		"Name one of a project, a folder and a repository.":                                       {Machine: f.agent, ProjectID: like.ID, Repo: "acme/site", Tool: "opencode", Prompt: "Hi"},
		"The prompt is over 8,000 bytes. Shorten it.":                                             {Machine: f.agent, Tool: "opencode", Prompt: strings.Repeat("é", 4001)},
		"acme/site is not a project in reet. Add it as a project first, or start on the machine.": {Machine: f.agent, Repo: "acme/site", From: "folder", Tool: "opencode", Prompt: "Hi"},
	} {
		_, err := f.srv.s.startAgentSession(f.uid, in)
		refusedWith(t, err, sentence)
	}
	// A project on another machine.
	other := f.addMachine(t, "laptop", vmCloneCaps())
	base.Machine = other
	base.ProjectID = like.ID
	_, err := f.srv.s.startAgentSession(f.uid, base)
	refusedWith(t, err, "site is on studio, not on laptop.")
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestAStartAnswersWithItsRequestIDAndRefusesABadOne(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	in := sessionStartInput{Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", By: "gaffer", Where: "machine"}
	first, err := f.srv.s.startAgentSession(f.uid, in)
	if err != nil || !startRequestID.MatchString(first.RequestID) {
		t.Fatalf("the server's id: %+v %v", first, err)
	}
	in.RequestID = first.RequestID
	got := f.startAndWait(t, in)
	if got.RequestID != first.RequestID || got.State != "started" {
		t.Fatalf("asked again with the id: %+v", got)
	}
	if creates := f.createsSent(); len(creates) != 1 {
		t.Fatalf("asking again started %d sessions", len(creates))
	}
	for _, bad := range []string{"short", strings.Repeat("A", 32), strings.Repeat("g", 32), strings.Repeat("1", 33)} {
		in.RequestID = bad
		_, err := f.srv.s.startAgentSession(f.uid, in)
		refusedWith(t, err, "The request id is not 32 lowercase hexadecimal characters.")
	}
}

func TestAStartOnAMachineThatRunsAgentsOnlyInVMsIsRefusedAtOnce(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { vmReady(caps); caps.VMHost.Only = true }})
	like := f.savedLike(t, "acme/site")
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("7", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", Where: "machine", By: "mcp"})
	refusedWith(t, err, "studio runs agents only in reet microVMs, so a session cannot start on the machine itself.")
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestAnAgentTheMachineCannotChatWithFailsTheStartLater(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) {
		caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1"}, {Tool: "claude", Adapter: "claude-agent-acp", State: "missing"}}
	}})
	like := f.savedLike(t, "acme/site")
	got := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat("8", 32), Machine: f.agent, ProjectID: like.ID, Tool: "claude", Prompt: "Hi", Where: "machine", By: "mcp"})
	// Claude's chat is gated and off for an account that has not turned it on, whatever the machine says: that is why.
	if got.State != "failed" || got.Sentence != "studio cannot start a claude chat: chats with claude are off for this account while they are still being verified. Turn claude on under Account, Agents, Chats still being verified, or choose an agent it can start: opencode. Nothing was started." || got.Session != nil {
		t.Fatalf("the start: %+v", got)
	}
	if creates := f.createsSent(); len(creates) != 0 {
		t.Fatalf("a failed start created %+v", creates)
	}
}

func TestTheOnlyRefusalOnAFallbackKeepsWhyTheVMIsNotOffered(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) {
		vmReady(caps)
		caps.VMHost.Only, caps.VMHost.Missing = true, []string{"qemu is not installed."}
	}})
	like := f.savedLike(t, "acme/site")
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("9", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", By: "mcp"})
	refusedWith(t, err, "studio runs agents only in reet microVMs, so a session cannot start on the machine itself. studio cannot run reet microVMs yet. qemu is not installed.")
}

// Every refusal planSessionStart makes once the machine is known, each before any machine is asked.
func TestAServerStartRefusesBeforeAskingAMachine(t *testing.T) {
	for _, c := range []struct {
		name, sentence string
		caps           func(*terminalproto.Capabilities)
		in             sessionStartInput
		before         func(t *testing.T, f *browseAPI)
	}{
		{name: "a bad where", sentence: `Where is "vm" or "machine".`, caps: vmReady, in: sessionStartInput{Where: "cloud"}},
		{name: "a bad from", sentence: `From is "github" or "folder".`, caps: vmReady, in: sessionStartInput{From: "gitlab"}},
		{name: "a source that is off", sentence: "Update reet on studio to copy folders into VMs.", caps: vmReady, in: sessionStartInput{Where: "vm", From: "folder"}},
		{name: "a locked machine", sentence: "studio is locked. Unlock it on the machine first.", caps: vmReady, in: sessionStartInput{Where: "vm"}, before: func(t *testing.T, f *browseAPI) {
			rec, err := f.st.RemoteCapabilitiesRawFor(f.uid, f.agent)
			if err != nil {
				t.Fatal(err)
			}
			caps := rec.Capabilities
			caps.TerminalEnabled, caps.Readiness, caps.Locked = false, terminalproto.DisabledLocally, true
			if err := f.st.UpdateRemoteCapabilitiesFor(f.uid, f.agent, rec.InstanceID, rec.Generation, caps); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "an offline machine", sentence: "studio is offline. Try again when it's back.", caps: vmReady, before: func(t *testing.T, f *browseAPI) { f.peers[f.agent].Close() }},
		{name: "no room for the VM's project", sentence: "You have 100 projects, the most reet keeps. Remove one first.", caps: vmReady, before: func(t *testing.T, f *browseAPI) {
			for i := 1; i < store.MaxFolderProjects; i++ {
				if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/d/" + strconv.Itoa(i)}); err != nil {
					t.Fatal(err)
				}
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: c.caps})
			in := c.in
			in.RequestID, in.Machine, in.ProjectID, in.Tool, in.Prompt, in.By = strings.Repeat("a", 32), f.agent, f.savedLike(t, "acme/site").ID, "opencode", "Hi", "mcp"
			if c.before != nil {
				c.before(t, f)
			}
			_, err := f.srv.s.startAgentSession(f.uid, in)
			refusedWith(t, err, c.sentence)
			if sent := f.sentRequests(); len(sent) != 0 {
				t.Fatalf("the machines were asked %+v", sent)
			}
			if f.srv.s.startKnown(f.uid, in.RequestID) {
				t.Fatal("a refused start was kept")
			}
		})
	}
}

// A start past the account's clone limit is refused and forgotten, so the same request id may be asked again.
func TestAStartPastTheCloneLimitIsForgotten(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }})
	f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
	for i, repo := range []string{"a", "b", "c", "d", "e"} {
		got, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat(strconv.Itoa(i), 32), Machine: f.agent, Repo: "acme/" + repo, Where: "machine", Tool: "opencode", Prompt: "Hi", By: "mcp"})
		if err != nil || got.State != "starting" {
			t.Fatal(got, err)
		}
	}
	f.waitHeld(t, 5)
	in := sessionStartInput{RequestID: strings.Repeat("f", 32), Machine: f.agent, Repo: "acme/f", Where: "machine", Tool: "opencode", Prompt: "Hi", By: "mcp"}
	_, err := f.srv.s.startAgentSession(f.uid, in)
	refusedWith(t, err, sentenceCloneLimit)
	if f.srv.s.startKnown(f.uid, in.RequestID) {
		t.Fatal("the refused start was kept")
	}
}

// An account may have 32 starts starting at once, whether on the machine or in a VM.
func TestAnAccountHasAtMost32StartsStarting(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	for i := range maxStartsRunning {
		key := strconv.FormatInt(f.uid, 10) + "/" + strconv.Itoa(i)
		if _, fresh, err := f.srv.s.sessionStarts.add(key, sessionStart{State: startStarting}); !fresh || err != nil {
			t.Fatal(fresh, err)
		}
		t.Cleanup(func() { f.srv.s.sessionStarts.drop(key) })
	}
	// Another account's starts are its own.
	if _, fresh, err := f.srv.s.sessionStarts.add(strconv.FormatInt(f.uid+1, 10)+"/x", sessionStart{State: startStarting}); !fresh || err != nil {
		t.Fatal(fresh, err)
	}
	t.Cleanup(func() { f.srv.s.sessionStarts.drop(strconv.FormatInt(f.uid+1, 10) + "/x") })
	like := f.savedLike(t, "acme/site")
	_, err := f.srv.s.startAgentSession(f.uid, sessionStartInput{RequestID: strings.Repeat("b", 32), Machine: f.agent, ProjectID: like.ID, Where: "machine", Tool: "opencode", Prompt: "Hi", By: "mcp"})
	refusedWith(t, err, "32 sessions of yours are starting already. Ask again once one has started.")
	if creates := f.createsSent(); len(creates) != 0 {
		t.Fatalf("started %+v", creates)
	}
}

func TestAChatWhoseAdapterIsMissingSaysWhichAndWhatToDo(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) {
		caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1"}, {Tool: "cline", Adapter: "cline", State: "missing"}}
	}})
	like := f.savedLike(t, "acme/site")
	got := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat("6", 32), Machine: f.agent, ProjectID: like.ID, Tool: "cline", Prompt: "Hi", Where: "machine", By: "mcp"})
	if got.State != "failed" || got.Sentence != "studio cannot start a cline chat: reet there cannot find the adapter its chat needs (cline) on its PATH. Install it on studio, or choose an agent it can start: opencode. Nothing was started." || got.Session != nil {
		t.Fatalf("the start: %+v", got)
	}
}

// A chat that fails in a VM that was made does not say nothing was started: it names the VM and what becomes of it.
func TestAChatThatFailsInANewVMSaysTheVMWasMade(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, guest: func(caps *terminalproto.Capabilities) {
		caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "missing", MinimumVersion: "1"}}
	}})
	like := f.savedLike(t, "acme/site")
	got := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat("c", 32), Machine: f.agent, ProjectID: like.ID, Tool: "opencode", Prompt: "Hi", By: "mcp"})
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	if len(vms) != 1 {
		t.Fatalf("the VMs: %+v", vms)
	}
	want := "reet made the reet microVM " + vms[0].Host + ", but the session could not start in it. " + vms[0].Host +
		" cannot start a opencode chat: reet there cannot find the adapter its chat needs (opencode) on its PATH. Install it on " + vms[0].Host + ". reet removes the VM by itself once nothing has used it for a while."
	if got.State != "failed" || got.Sentence != want || got.Session != nil {
		t.Fatalf("the start: %+v\nwant %q", got, want)
	}
}
