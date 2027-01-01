package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/privateconn"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// givesVars is a machine that keeps variables and gives them to what it starts.
func givesVars(caps *terminalproto.Capabilities) {
	caps.ProjectVars, caps.ProjectVarsStart, caps.ProjectVarsVM = true, true, true
}

func copyingVars(caps *terminalproto.Capabilities) { copying(caps); givesVars(caps) }

// withVariable gives p a variable on its machine.
func (f *browseAPI) withVariable(t *testing.T, p store.FolderProject) {
	t.Helper()
	f.setVariable(t, p, "TOKEN", 1)
}

func (f *browseAPI) setVariable(t *testing.T, p store.FolderProject, name string, at int64) {
	t.Helper()
	if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: p.ID, Host: p.Host, Name: name, Real: true, SetAt: at}); err != nil {
		t.Fatal(err)
	}
}

// deletesVars has the machines answer what they are asked about variables with answer, and all else as they do.
func (f *browseAPI) deletesVars(answer terminalproto.ProjectVarsResult) {
	f.mu.Lock()
	before := f.answer
	f.mu.Unlock()
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.ProjectVars); ok {
			return answer
		}
		return before(body)
	})
}

// breakVariables makes every read of the variables fail.
func (f *browseAPI) breakVariables(t *testing.T) {
	t.Helper()
	(&varsMachine{browseAPI: f}).inDatabase(t, `ALTER TABLE project_variables RENAME TO hidden`)
}

// newVMs is every way to ask for a new VM for the project like. Each returns why there is none, "" once it is made.
var newVMs = map[string]func(t *testing.T, f *browseAPI, like store.FolderProject) string{
	"a clone": func(t *testing.T, f *browseAPI, like store.FolderProject) string {
		return f.clonedInVM(t, map[string]any{"like": like.ID})
	},
	"a copy of its folder": func(t *testing.T, f *browseAPI, like store.FolderProject) string {
		return f.clonedInVM(t, map[string]any{"like": like.ID, "from": "folder"})
	},
	"its repository, typed": func(t *testing.T, f *browseAPI, _ store.FolderProject) string {
		return f.clonedInVM(t, map[string]any{"host": f.agent, "repo": "acme/site"})
	},
	"the browser's start": func(t *testing.T, f *browseAPI, like store.FolderProject) string {
		ask := inVM()
		delete(ask, "repo")
		ask["projectId"] = like.ID
		b := f.browser()
		got := b.startEnds(t, b.startBegins(t, f.agent, ask))
		if got.State != "started" && got.Code != "project_variables" && got.Code != "vm_failed" {
			t.Errorf("the start: %+v", got)
		}
		return got.Sentence
	},
	"an agent's over MCP, naming no place": func(t *testing.T, f *browseAPI, like store.FolderProject) string {
		return f.toolStart(t, f.mcpAccess(t, "write"), like)
	},
	"Gaffer's": func(t *testing.T, f *browseAPI, like store.FolderProject) string {
		access := f.mcpAccess(t, "write")
		access.Connection = store.MCPConnection{Name: "Gaffer", Scope: "write", Kind: "gaffer"}
		return f.toolStart(t, access, like)
	},
	"a pipeline of the Factory's": func(t *testing.T, f *browseAPI, like store.FolderProject) string {
		if _, err := (pipelineVMs{f.srv.s}).Make(t.Context(), f.uid, f.agent, like.ID, "", func(store.GafferPipelineVM) {}); err != nil {
			return err.Error()
		}
		return ""
	},
}

func (f *browseAPI) clonedInVM(t *testing.T, ask map[string]any) string {
	t.Helper()
	ask["vm"] = true
	code, out := f.postLike(t, ask)
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	out = f.waitClone(t, out["cloneId"].(string))
	if said, _ := out["sentence"].(string); out["state"] != "done" {
		return said
	}
	return ""
}

func (f *browseAPI) toolStart(t *testing.T, access mcpAccess, like store.FolderProject) string {
	t.Helper()
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi", "request_id": cloneID(), "confirm": true}
	var out map[string]any
	eventually(t, "the start's end", func() bool {
		var err error
		if out, err = f.mcpStart(t, access, args); err != nil {
			t.Fatal(err)
		}
		return out["state"] != "starting"
	})
	if out["state"] == "started" {
		return ""
	}
	return fmt.Sprint(out["sentence"])
}

// vmHost is studio making VMs in a test of newVMs, for a project that lets agents work only in a VM.
func vmHost(t *testing.T, h vmCloneHost) (*browseAPI, store.FolderProject) {
	t.Helper()
	f := serverStarts(t, h)
	like := f.savedLike(t, "acme/site")
	like.Isolation = store.IsolationVM
	if _, err := f.st.UpdateFolderProjectFor(f.uid, like, like.Version); err != nil {
		t.Fatal(err)
	}
	f.withVariable(t, like)
	return f, like
}

// removedFirst checks that the machine was asked to delete the project's OLD before it was asked for a VM.
func (f *browseAPI) removedFirst(t *testing.T, project string) {
	t.Helper()
	for _, body := range f.sentRequests() {
		switch op := body.(type) {
		case terminalproto.ProjectVars:
			if op.Project == project && op.Name == "OLD" && op.Remove {
				return
			}
		case terminalproto.VMMake:
			t.Fatal("the VM was asked for before the removal was sent")
		}
	}
	t.Fatal("the removal was not sent")
}

func TestANewVMIsAskedForWithItsProjectsVariables(t *testing.T) {
	for name, start := range newVMs {
		t.Run(name, func(t *testing.T) {
			f, like := vmHost(t, vmCloneHost{caps: copyingVars, guest: givesVars})
			f.setVariable(t, like, "DATABASE_URL", 1)
			f.setVariable(t, like, "OLD", 1)
			if err := f.st.RemovingProjectVariablesFor(f.uid, like.ID, "", "OLD"); err != nil {
				t.Fatal(err)
			}
			// What the machine has still to delete goes before the VM is asked for, and a failure refuses.
			f.deletesVars(terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeBusy})
			if said := start(t, f, like); !strings.Contains(said, "site's removed variables may still be on studio, so nothing was started.") || len(f.vmMakesSent()) != 0 {
				t.Fatalf("while a removal fails: %q, studio was asked for %+v", said, f.vmMakesSent())
			}
			f.deletesVars(terminalproto.ProjectVarsResult{})
			if said := start(t, f, like); said != "" {
				t.Fatal(said)
			}
			makes := f.vmMakesSent()
			if len(makes) != 1 || makes[0].Project != like.ID || makes[0].VarNames != "DATABASE_URL,TOKEN" {
				t.Fatalf("studio was asked for %+v", makes)
			}
			f.removedFirst(t, like.ID)
			// A session in it asks for the same.
			for _, c := range f.createsSent() {
				if c.Vars != like.ID || c.VarNames != "DATABASE_URL,TOKEN" {
					t.Errorf("the session was asked for with %q %q", c.Vars, c.VarNames)
				}
			}
		})
	}
}

func TestANewVMIsRefusedWhereItsVariablesCannotBeGiven(t *testing.T) {
	sessionsOnly := func(caps *terminalproto.Capabilities) { copyingVars(caps); caps.ProjectVarsVM = false }
	for name, start := range newVMs {
		for _, tc := range []struct {
			what   string
			host   vmCloneHost
			breaks bool
			want   string
		}{
			{"gives them to sessions only", vmCloneHost{caps: sessionsOnly}, false, "studio's reet is too old to give a microVM site's variables. Update it."},
			{"not read", vmCloneHost{caps: copyingVars}, true, "reet could not read whether this project has variables, so nothing was started. Try again."},
		} {
			t.Run(name+"/"+tc.what, func(t *testing.T) {
				f, like := vmHost(t, tc.host)
				if tc.breaks {
					f.breakVariables(t)
				}
				if said := start(t, f, like); !strings.HasPrefix(said, tc.want) || len(f.vmMakesSent()) != 0 {
					t.Errorf("%q, want %q, studio was asked for %+v", said, tc.want, f.vmMakesSent())
				}
				// Nothing is left half made.
				if left := f.enrolled(t); !slices.Equal(left, []string{"studio"}) || len(f.createsSent()) != 0 {
					t.Errorf("left %v and sessions %+v", left, f.createsSent())
				}
			})
		}
	}
}

// Where it is not certain which project a VM is for, or none of its variables stay, it gets none and is made.
func TestAVMOfNoCertainProjectIsAskedForWithoutVariables(t *testing.T) {
	typed := newVMs["its repository, typed"]
	for name, tc := range map[string]struct {
		start  func(*testing.T, *browseAPI, store.FolderProject) string
		before func(*testing.T, *browseAPI, store.FolderProject)
	}{
		"two projects of its repository": {typed, func(t *testing.T, f *browseAPI, like store.FolderProject) {
			if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/other", Name: "other", IsRepo: true, Origin: "acme/site"}); err != nil {
				t.Fatal(err)
			}
		}},
		"its project is gone": {typed, func(t *testing.T, f *browseAPI, like store.FolderProject) {
			if err := f.st.DeleteFolderProjectFor(f.uid, like.ID, 0); err != nil {
				t.Fatal(err)
			}
		}},
		"neither": {func(t *testing.T, f *browseAPI, _ store.FolderProject) string {
			return f.clonedInVM(t, map[string]any{"host": f.agent, "empty": true})
		}, func(*testing.T, *browseAPI, store.FolderProject) {}},
		"all were removed": {newVMs["a clone"], func(t *testing.T, f *browseAPI, like store.FolderProject) {
			if err := f.st.RemovingProjectVariablesFor(f.uid, like.ID, "", ""); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f, like := vmHost(t, vmCloneHost{caps: copyingVars})
			f.deletesVars(terminalproto.ProjectVarsResult{})
			tc.before(t, f, like)
			if said := tc.start(t, f, like); said != "" {
				t.Fatal(said)
			}
			if makes := f.vmMakesSent(); len(makes) != 1 || makes[0].Project != "" || makes[0].VarNames != "" {
				t.Fatalf("studio was asked for %+v", makes)
			}
		})
	}
}

// madeFrom is a project on studio with a variable, that vm is on record as made for.
func (f *browseAPI) madeFrom(t *testing.T, vm store.SyncAgent) store.FolderProject {
	t.Helper()
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/source", Name: "source", IsRepo: true, Origin: "acme/site"})
	if err != nil {
		t.Fatal(err)
	}
	f.withVariable(t, p)
	(&varsMachine{browseAPI: f}).inDatabase(t, `UPDATE sync_agents SET source_project_id='`+p.ID+`' WHERE id='`+vm.ID+`'`)
	return p
}

// wakes is every way to have a kept VM started again, p being the project in it. Each returns why it was not, where its
// asker is told.
var wakes = map[string]func(t *testing.T, f *browseAPI, vm store.SyncAgent, p store.FolderProject) string{
	"the Machines page": func(t *testing.T, f *browseAPI, vm store.SyncAgent, _ store.FolderProject) string {
		_, out := f.control(t, vm.ID, "start")
		return errorIn(out)
	},
	"a session continued on it": func(t *testing.T, f *browseAPI, vm store.SyncAgent, _ store.FolderProject) string {
		_, out := f.start(t, vm.ID)
		return errorIn(out)
	},
	"a run of projects": func(t *testing.T, f *browseAPI, _ store.SyncAgent, p store.FolderProject) string {
		logged := captureLog(t)
		second, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: p.Host, Dir: p.Dir + "-two", IsRepo: true})
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]any{"requestId": terminalbroker.ID(), "projectIds": []string{p.ID, second.ID}, "tool": "claude", "model": "", "effort": "", "prompt": "Say hello", "worktree": false})
		code, out := f.ask(t, "POST", "/api/v2/folder-projects/runs", string(body))
		if code != http.StatusCreated {
			t.Fatal(code, out)
		}
		// Its member says why only in general, and the log has the rest.
		eventually(t, "the run's wake", func() bool {
			_, run := f.ask(t, "GET", fmt.Sprintf("/api/v2/folder-projects/runs/%v", out["id"]), "")
			said, _ := json.Marshal(run)
			return len(f.vmMakesSent()) != 0 || strings.Contains(string(said), sentenceRunVariables)
		})
		_, why, _ := strings.Cut(logged.String(), "was not woken: ")
		return why
	},
	"a stage of the Factory's": func(t *testing.T, f *browseAPI, vm store.SyncAgent, _ store.FolderProject) string {
		_, _, err := outcomeStarter{f.srv.s}.StartOutcomeSession(t.Context(), f.uid, gaffer.OutcomeLaunch{
			AgentID: vm.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "claude", Dir: "/tmp", Prompt: "Add the export."})
		if err != nil {
			return err.Error()
		}
		return ""
	},
	"Gaffer's or an agent's chat": func(t *testing.T, f *browseAPI, vm store.SyncAgent, _ store.FolderProject) string {
		_, err := f.srv.s.createReviewedChat(t.Context(), f.uid, vm.ID, vm.Host, terminalbroker.ID(), terminalproto.Create{Tool: "opencode", Prompt: "Hi", Dir: "/tmp"}, func(string) {})
		if err != nil {
			return err.Error()
		}
		return ""
	},
}

func errorIn(out map[string]any) string {
	said, _ := out["error"].(string)
	return said
}

// keptWithVars is a kept VM that was made from a project with TOKEN.
func keptWithVars(t *testing.T, host func(*terminalproto.Capabilities)) (f *browseAPI, vm store.SyncAgent, p, source store.FolderProject) {
	t.Helper()
	quickLooks(t)
	caps := vmAgainCaps()
	host(&caps)
	f, vm, p = keptVM(t, caps)
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.VMMake); ok {
			guest := cloneRemoveCaps()
			chatting(&guest)
			givesVars(&guest)
			f.connect(t, vm.ID, guest)
			return terminalproto.VMMakeResult{}
		}
		return terminalproto.ProjectVarsResult{}
	})
	// What it can start is known from its last report.
	guest := cloneRemoveCaps()
	chatting(&guest)
	givesVars(&guest)
	f.connect(t, vm.ID, guest)
	f.peers[vm.ID].Close()
	<-f.peers[vm.ID].Done()
	return f, vm, p, f.madeFrom(t, vm)
}

func TestAKeptVMIsStartedAgainWithItsProjectsVariables(t *testing.T) {
	for name, wake := range wakes {
		t.Run(name, func(t *testing.T) {
			f, vm, p, source := keptWithVars(t, givesVars)
			f.setVariable(t, source, "OLD", 1)
			if err := f.st.RemovingProjectVariablesFor(f.uid, source.ID, "", "OLD"); err != nil {
				t.Fatal(err)
			}
			wake(t, f, vm, p)
			want := []terminalproto.VMMake{{Name: "vm-1", Again: true, Project: source.ID, VarNames: "TOKEN"}}
			if makes := f.vmMakesSent(); !slices.Equal(makes, want) {
				t.Fatalf("studio was asked for %+v", makes)
			}
			f.removedFirst(t, source.ID)
		})
	}
}

func TestAKeptVMThatCannotBeGivenItsVariablesStaysDown(t *testing.T) {
	keepsOnly := func(caps *terminalproto.Capabilities) { caps.ProjectVars, caps.ProjectVarsStart = true, true }
	for name, wake := range wakes {
		for _, tc := range []struct {
			what, want string
			host       func(*terminalproto.Capabilities)
			before     func(*testing.T, *browseAPI, store.FolderProject)
		}{
			{"too old", "studio's reet is too old to give a microVM source's variables. Update it. For work that is still in vm-1, go to studio and run reet agent vm start vm-1.", keepsOnly, func(*testing.T, *browseAPI, store.FolderProject) {}},
			{"not read", "reet could not read whether this project has variables, so nothing was started. Try again.", givesVars, func(t *testing.T, f *browseAPI, _ store.FolderProject) { f.breakVariables(t) }},
			{"a removal fails", "source's removed variables may still be on studio, so nothing was started.", givesVars, func(t *testing.T, f *browseAPI, source store.FolderProject) {
				// First, as reet also asks by itself once a machine is connected.
				f.deletesVars(terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeBusy})
				if err := f.st.RemovingProjectVariablesFor(f.uid, source.ID, "", "TOKEN"); err != nil {
					t.Fatal(err)
				}
			}},
		} {
			t.Run(name+"/"+tc.what, func(t *testing.T) {
				f, vm, p, source := keptWithVars(t, tc.host)
				tc.before(t, f, source)
				if said := wake(t, f, vm, p); !strings.HasPrefix(said, tc.want) {
					t.Errorf("%q, want %q", said, tc.want)
				}
				if makes := f.vmMakesSent(); len(makes) != 0 || f.vmRecord(t, vm.ID).KeptAt == 0 || len(f.createsSent()) != 0 {
					t.Errorf("studio was asked for %+v", makes)
				}
			})
		}
	}
}

// However long its machine takes to delete what was removed, it then has all its time for the VM.
func TestAHostsTimeForAVMStartsAfterTheRemovals(t *testing.T) {
	ordinary := terminalbroker.VMMakeCallTimeout
	t.Cleanup(func() { terminalbroker.VMMakeCallTimeout = ordinary })
	wait, every := vmBusyWait, vmBusyEvery
	vmBusyWait, vmBusyEvery = time.Hour, time.Millisecond
	t.Cleanup(func() { vmBusyWait, vmBusyEvery = wait, every })
	// short gives a VM hardly any time until a removal is answered, so a limit that began before that has passed. Whatever the
	// machine answers about a VM has the ordinary one.
	short := func() { terminalbroker.VMMakeCallTimeout = 50 * time.Millisecond }
	slow := func(f *browseAPI, before func(terminalproto.VMMake) terminalproto.Body, made func() terminalproto.Body) {
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			switch op := body.(type) {
			case terminalproto.ProjectVars:
				time.Sleep(terminalbroker.VMMakeCallTimeout + 100*time.Millisecond)
				terminalbroker.VMMakeCallTimeout = ordinary
				return terminalproto.ProjectVarsResult{}
			case terminalproto.VMMake:
				if said := before(op); said != nil {
					return said
				}
				return made()
			}
			return terminalproto.VMEndResult{}
		})
	}
	t.Run("a kept one", func(t *testing.T) {
		f, vm, _, source := keptWithVars(t, givesVars)
		f.setVariable(t, source, "OLD", 1)
		if err := f.st.RemovingProjectVariablesFor(f.uid, source.ID, "", "OLD"); err != nil {
			t.Fatal(err)
		}
		slow(f, func(terminalproto.VMMake) terminalproto.Body { return nil }, func() terminalproto.Body { return terminalproto.VMMakeResult{Booted: true} })
		short()
		if code, out := f.control(t, vm.ID, "start"); code != http.StatusOK {
			t.Error(code, out)
		}
	})
	t.Run("a new one", func(t *testing.T) {
		f, like := vmHost(t, vmCloneHost{caps: copyingVars})
		asked := 0
		slow(f, func(terminalproto.VMMake) terminalproto.Body {
			if asked++; asked > 1 {
				return nil
			}
			// Another VM has its turn, and a variable is removed meanwhile.
			f.setVariable(t, like, "OLD", 1)
			if err := f.st.RemovingProjectVariablesFor(f.uid, like.ID, "", "OLD"); err != nil {
				t.Error(err)
			}
			short()
			return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}
		}, func() terminalproto.Body {
			return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "It was heard."}
		})
		if said := newVMs["a clone"](t, f, like); !strings.HasSuffix(said, "It was heard.") || asked != 2 {
			t.Errorf("%q, asked %d times", said, asked)
		}
	})
}

// Only the VM knows what it was handed, so a session in a running one is asked for with what is listed now, and the VM's
// refusal is told with the project's name.
func TestASessionInARunningVMIsRefusedOnlyByTheVM(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmAgainCaps(), terminalproto.VMEndResult{})
	guest := cloneRemoveCaps()
	givesVars(&guest)
	f.connect(t, vm.ID, guest)
	source := f.madeFrom(t, vm)
	if code, out := f.start(t, vm.ID); code >= 400 {
		t.Fatal(code, out)
	}
	if got := f.createsSent(); len(got) != 1 || got[0].Vars != source.ID || got[0].VarNames != "TOKEN" {
		t.Fatalf("asked for %+v", got)
	}
	f.creating(func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "reet could not give this session its project's variables. The machine that hosts this microVM did not hand it TOKEN. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."}
	})
	body, _ := json.Marshal(launchBody(vm.ID, strings.Repeat("b", 32), nil))
	code, out := f.ask(t, "POST", "/api/v2/terminal/sessions", string(body))
	if want := "reet could not give this session the variables of project source. The machine that hosts this microVM did not hand it TOKEN. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."; code != http.StatusConflict || !strings.HasPrefix(errorIn(out), want) {
		t.Fatal(code, out)
	}
}

// saysItBooted connects the VM whose key is secret as its own agent does, and has it say how long it has run.
func (f *browseAPI) saysItBooted(t *testing.T, id, secret string, ago time.Duration) {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.srv.s.privateHandler().ServeHTTP(w, r.WithContext(privateconn.WithPrivateTransport(r.Context())))
	}))
	defer ts.Close()
	conn, _, err := websocket.Dial(t.Context(), ts.URL+"/private/v1/control", &websocket.DialOptions{HTTPHeader: http.Header{"X-Reet-Agent": {id}, "X-Reet-Agent-Key": {secret}, "X-Reet-Version": {"test"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(terminalproto.MaxControlBytes)
	instance := terminalbroker.ID()
	handshake, err := terminalproto.EncodeHandshake(terminalproto.Handshake{ProtocolVersion: 1, RequestID: terminalbroker.ID(), AgentInstanceID: instance, Capabilities: healthOnlyCapabilities()})
	if err = errors.Join(err, conn.Write(t.Context(), websocket.MessageText, handshake)); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	reply, err := terminalproto.DecodeHandshakeReply(data)
	if err != nil {
		t.Fatal(err)
	}
	some, uptime := 1.0, float64(ago/time.Second)
	one := terminalproto.Reading{Value: &some}
	report, err := terminalproto.Encode(terminalproto.Message{Version: 1, RequestID: terminalbroker.ID(), Generation: reply.Generation, Body: terminalproto.HealthReport{SchemaVersion: 1, Sequence: 1, AgentInstanceID: instance,
		SampledAt: time.Now().UnixMilli(), Scope: "host", CPUPercent: one, Memory: terminalproto.CapacityReading{Total: one, Available: one}, Disk: terminalproto.CapacityReading{Total: one, Available: one}, HostUptimeSeconds: terminalproto.Reading{Value: &uptime}}})
	if err = errors.Join(err, conn.Write(t.Context(), websocket.MessageText, report)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the health report", func() bool {
		got, _ := f.srv.s.healthHub.Status(f.uid, id)
		return got.InstanceID == instance && got.ReportFresh
	})
}

func TestHeldByListsTheVMsThatHoldAnOldValue(t *testing.T) {
	f, vm, p, source := keptWithVars(t, givesVars)
	vars := &varsMachine{browseAPI: f, project: source}
	held := func() string {
		t.Helper()
		code, out, raw := vars.do(t, "GET", vars.path(""), "")
		if code != 200 {
			t.Fatal(code, raw)
		}
		said, _ := json.Marshal(out["heldBy"])
		return string(said)
	}
	const none = "[]"
	theVM := `[{"id":"` + vm.ID + `","kind":"vm","name":"vm-1"}]`
	is := func(what, want string) {
		t.Helper()
		if got := held(); got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	is("before it is started", none)
	if said := wakes["a session continued on it"](t, f, vm, p); said != "" {
		t.Fatal(said)
	}
	is("started with what there is", none)
	f.setVariable(t, source, "LATER", time.Now().UnixMilli())
	is("one was added since", none)
	// The session in it, which has the value too, neither hides nor doubles it.
	f.setVariable(t, source, "TOKEN", time.Now().UnixMilli())
	is("replaced", theVM)
	if err := f.st.RemovingProjectVariablesFor(f.uid, source.ID, "", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	is("removed", theVM)
	// Shut down it holds nothing, and started again it has only what is there now.
	f.peers[vm.ID].Close()
	<-f.peers[vm.ID].Done()
	if err := f.st.MarkVMKept(f.uid, vm.ID, vmKeptBecause, 1<<30, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	is("shut down without its host's word", theVM)
	_, host, _ := f.srv.s.vmHostOf(f.uid, vm.ID)
	end := func(result terminalproto.VMEndResult) {
		t.Helper()
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); ok {
				return result
			}
			return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeBusy}
		})
		if !f.srv.s.keepVM(f.uid, vm, host, "vm-1", vmKeptBecause) {
			t.Fatal("not kept")
		}
	}
	end(terminalproto.VMEndResult{Reason: terminalproto.VMMakeTimedOut})
	is("its host did not say in time", theVM)
	end(terminalproto.VMEndResult{})
	is("shut down", none)
	// Somebody starts it by hand, and then its connection drops.
	f.connect(t, vm.ID, cloneRemoveCaps())
	f.peers[vm.ID].Close()
	<-f.peers[vm.ID].Done()
	is("started by hand", theVM)
}

// The person stops it on its machine and starts it on Machines, as reet says. Where the host says that it booted the VM
// that ends the list, and where it does not, the VM may have run all along.
func TestAVMStartedOnMachinesIsListedUntilItsHostBootsIt(t *testing.T) {
	for booted, listed := range map[bool]int{true: 0, false: 1} {
		f, vm, _, source := keptWithVars(t, givesVars)
		start := func() {
			t.Helper()
			f.answering(func(body terminalproto.Body) terminalproto.Body {
				if _, ok := body.(terminalproto.VMMake); ok {
					return terminalproto.VMMakeResult{Booted: booted}
				}
				return terminalproto.ProjectVarsResult{}
			})
			if code, out := f.control(t, vm.ID, "start"); code != http.StatusOK {
				t.Fatal(code, out)
			}
		}
		start()
		f.setVariable(t, source, "TOKEN", time.Now().UnixMilli())
		for range 3 {
			start()
		}
		if got, err := f.st.VMsHoldingOldVariablesFor(f.uid, source.ID); err != nil || len(got) != listed {
			t.Errorf("booted %v: held by %+v, %v", booted, got, err)
		}
	}
}

// A repository's VM runs with the variables of a project that is gone, and the repository has another now. However its
// host refuses to start it again for that one, no session gets the old values under the new one's name.
func TestAVMWithAnotherProjectsVariablesStartsNoSessionUntilItsHostBootsIt(t *testing.T) {
	failed := terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "vm-1 is already running and has not been given this project's variable TOKEN."}
	for _, tc := range []struct {
		what     string
		answer   terminalproto.VMMakeResult
		without  bool // the repository's project of now has no variables
		sentence string
	}{
		{"refused", failed, false, "Start in a new microVM."},
		{"timed out", terminalproto.VMMakeResult{Reason: terminalproto.VMMakeTimedOut}, false, "Start in a new microVM."},
		{"ran all along", terminalproto.VMMakeResult{}, true, "Start in a new microVM, or stop this one and then start it on Machines in reet, which offers that after about five minutes."},
		{"booted", terminalproto.VMMakeResult{Booted: true}, false, ""},
		{"booted with none", terminalproto.VMMakeResult{Booted: true}, true, ""},
	} {
		t.Run(tc.what, func(t *testing.T) {
			f, vm, _ := vmHoldingWork(t, vmAgainCaps(), terminalproto.VMEndResult{})
			host := vmAgainCaps()
			givesVars(&host)
			f.connect(t, f.agent, host)
			guest := cloneRemoveCaps()
			givesVars(&guest)
			f.connect(t, vm.ID, guest)
			(&varsMachine{browseAPI: f}).inDatabase(t, `UPDATE sync_agents SET source_project_id='', source_repo='acme/site' WHERE id='`+vm.ID+`'`)
			project := func(dir string) store.FolderProject {
				t.Helper()
				p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/" + dir, Name: dir, IsRepo: true, Origin: "acme/site"})
				if err != nil {
					t.Fatal(err)
				}
				return p
			}
			asks := func(answer terminalproto.VMMakeResult) {
				t.Helper()
				f.answering(func(body terminalproto.Body) terminalproto.Body {
					if _, ok := body.(terminalproto.VMMake); ok {
						return answer
					}
					return terminalproto.ProjectVarsResult{}
				})
				req := terminalproto.VMMake{Name: "vm-1", Again: true}
				var err error
				if req.Project, req.VarNames, err = f.srv.s.terminals.VMVarsAgain(t.Context(), f.uid, vm.ID); err == nil {
					_, err = f.srv.s.terminals.MakeVM(t.Context(), f.uid, f.agent, req)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			first := project("first")
			f.setVariable(t, first, "TOKEN", 1)
			asks(terminalproto.VMMakeResult{Booted: true})
			if err := f.st.DeleteFolderProjectFor(f.uid, first.ID, 0); err != nil {
				t.Fatal(err)
			}
			second := project("second")
			if !tc.without {
				f.setVariable(t, second, "TOKEN", 2)
			}
			if code, out := f.start(t, vm.ID); code != http.StatusConflict || !strings.Contains(errorIn(out), "another project of its repository") {
				t.Fatal("before it is started again:", code, out)
			}
			asks(tc.answer)
			code, out := f.start(t, vm.ID)
			if tc.sentence == "" && code >= 400 || tc.sentence != "" && (code != http.StatusConflict || !strings.HasSuffix(errorIn(out), tc.sentence)) {
				t.Error(code, out)
			}
		})
	}
}

// What a VM that was never made was asked for goes with it. One that may run stays listed: its host is away and has not
// cleared it, or it is there and in use.
func TestTheSweepForgetsTheVariablesOfAVMThatWasNeverMade(t *testing.T) {
	f := &varsMachine{browseAPI: vmDestroyFixture(t, vmAgainCaps())}
	f.project = f.savedLike(t, "acme/site")
	used := f.addVM(t, f.agent, "vm-used")
	f.vmProject(t, used)
	making := func(name string) {
		t.Helper()
		if err := f.st.VMMaking(f.uid, f.agent, name, f.project.ID, ""); err != nil {
			t.Fatal(err)
		}
	}
	holding := func() (names []string) {
		t.Helper()
		held, err := f.st.VMsHoldingOldVariablesFor(f.uid, f.project.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range held {
			names = append(names, h.Name)
		}
		return names
	}
	f.setVariable(t, f.project, "TOKEN", 1)
	for _, name := range []string{"vm-never", "vm-used"} {
		making(name)
		if _, err := f.st.VMStartingWithFor(f.uid, f.agent, name, f.project.ID, "TOKEN", 2); err != nil {
			t.Fatal(err)
		}
	}
	f.setVariable(t, f.project, "TOKEN", 3)
	both := []string{"vm-never", "vm-used"}
	if got := holding(); !slices.Equal(got, both) {
		t.Fatalf("as they start: %q", got)
	}
	later := time.Now().Add(vmMakingWait + time.Minute)
	f.disconnect(t)
	if f.srv.s.sweepUnfinishedVMs(later); !slices.Equal(holding(), both) {
		t.Errorf("with their host away: %q", holding())
	}
	f.connect(t, f.agent, vmAgainCaps())
	f.srv.s.sweepUnfinishedVMs(later)
	making("vm-never") // one of its name now, which has been asked for with nothing
	if got := holding(); !slices.Equal(got, both[1:]) {
		t.Errorf("after the sweep: %q", got)
	}
}

// A VM's own agent says how long it has run, and could say anything: it hides nothing that way.
func TestAVMsOwnWordDoesNotUnlistIt(t *testing.T) {
	f := vmDestroyFixture(t, vmAgainCaps())
	code := terminalbroker.ID()
	if _, err := f.st.CreateVMEnrolCode(f.uid, f.agent, "vm-1", code, time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, vm, secret, _, err := f.st.EnrolWithCode(code, "the-guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	source := f.madeFrom(t, vm)
	hour := time.Hour.Milliseconds()
	now := time.Now().UnixMilli()
	if _, err := f.st.VMStartingWithFor(f.uid, f.agent, "vm-1", source.ID, "TOKEN", now-3*hour); err != nil {
		t.Fatal(err)
	}
	f.setVariable(t, source, "TOKEN", now-2*hour)
	for _, ago := range []time.Duration{3 * time.Hour, time.Hour, 0} {
		f.saysItBooted(t, vm.ID, secret, ago)
		if got, err := f.st.VMsHoldingOldVariablesFor(f.uid, source.ID); err != nil || len(got) != 1 {
			t.Errorf("up for %v: held by %+v, %v", ago, got, err)
		}
	}
}

// The machine has the value and the controller only its name, whatever becomes of the VM.
func TestAVMsStartLeavesNoValueWithTheController(t *testing.T) {
	logged := captureLog(t)
	caps := vmAgainCaps()
	copyingVars(&caps)
	f := &varsMachine{browseAPI: vmDestroyFixture(t, caps), kept: map[string]map[string]string{}}
	f.srv.s.folderWrites = auth.NewLimiter(1000, time.Minute)
	f.project = f.savedLike(t, "acme/site")
	quickLooks(t)
	refusal := "This machine has no value for OWTON_TOKEN. Add it again."
	refuses := false
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		switch op := body.(type) {
		case terminalproto.VMMake:
			if refuses {
				return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: refusal}
			}
			guest := repoCloneCaps()
			givesVars(&guest)
			if op.Again {
				f.connect(t, f.onlyVM(t).ID, guest)
			} else {
				f.connect(t, f.addVM(t, f.agent, op.Name).ID, guest)
			}
			return terminalproto.VMMakeResult{}
		case terminalproto.RepoClone:
			return cloned("acme", "site")
		}
		return f.keep(body)
	})
	f.put(t, "OWTON_TOKEN")
	if said := newVMs["a clone"](t, f.browseAPI, f.project); said != "" {
		t.Fatal("made:", said)
	}
	vm := f.onlyVM(t)
	if err := f.st.MarkVMKept(f.uid, vm.ID, vmKeptBecause, 1<<30, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if code, out := f.control(t, vm.ID, "start"); code != http.StatusOK {
		t.Fatal("woken:", code, out)
	}
	refuses = true
	if said := newVMs["a clone"](t, f.browseAPI, f.project); said != "studio could not start a VM. "+refusal {
		t.Fatal("refused:", said)
	}
	if makes := f.vmMakesSent(); len(makes) != 3 || !slices.ContainsFunc(makes, func(m terminalproto.VMMake) bool { return m.Again && m.VarNames == "OWTON_TOKEN" }) {
		t.Fatalf("studio was asked for %+v", makes)
	}
	f.valueNowhere(t, logged.String())
}
