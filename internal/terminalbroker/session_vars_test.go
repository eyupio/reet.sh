package terminalbroker

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// varsChat is a machine whose project Site, in /tmp, has the variable TOKEN, and a chat there that was started with it.
type varsChat struct {
	b       *Broker
	p       *Peer
	uid     int64
	agent   string
	machine *switchMachine
	site    store.FolderProject
	chat    store.TerminalSession
}

func newVarsChat(t *testing.T) *varsChat {
	t.Helper()
	f := &varsChat{}
	f.b, f.p, f.uid, f.agent, f.machine = switchFixtureCaps(t, func(c *terminalproto.Capabilities) {
		c.SessionMode, c.ChatReattach, c.ProjectVars, c.ProjectVarsStart = true, true, true, true
	})
	var err error
	if f.site, err = f.b.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/tmp", Name: "Site"}); err != nil {
		t.Fatal(err)
	}
	f.set(t, "TOKEN", 1)
	f.chat = switchChat(t, f.b, f.uid, f.agent)
	return f
}

func (f *varsChat) set(t *testing.T, name string, at int64) {
	t.Helper()
	if err := f.b.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: f.site.ID, Host: f.agent, Name: name, Real: true, SetAt: at}); err != nil {
		t.Fatal(err)
	}
}

func (f *varsChat) remove(t *testing.T, name string) {
	t.Helper()
	if err := errors.Join(f.b.st.RemovingProjectVariablesFor(f.uid, f.site.ID, f.agent, name), f.b.st.ForgetProjectVariableFor(f.uid, f.site.ID, f.agent, name)); err != nil {
		t.Fatal(err)
	}
}

// tooOld has the machine say that it does not give a start its variables.
func (f *varsChat) tooOld(t *testing.T) {
	t.Helper()
	got, err := f.b.st.RemoteCapabilitiesFor(f.uid, f.agent)
	if err != nil {
		t.Fatal(err)
	}
	caps := got.Capabilities
	caps.ProjectVarsStart = false
	if err := f.b.st.UpdateRemoteCapabilitiesFor(f.uid, f.agent, got.InstanceID, f.p.Generation, caps); err != nil {
		t.Fatal(err)
	}
}

// old says whether the chat is listed as one that holds a value its project no longer has.
func (f *varsChat) old(t *testing.T) bool {
	t.Helper()
	held, err := f.b.st.SessionsHoldingOldVariablesFor(f.uid, f.site.ID)
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(held, func(h store.SessionHolding) bool { return h.ID == f.chat.ID })
}

func (f *varsChat) lose(t *testing.T) {
	t.Helper()
	if err := f.b.st.ObserveTerminalStateFor(f.uid, f.agent, f.chat.ID, f.p.Generation, terminalproto.Lost, nil); err != nil {
		t.Fatal(err)
	}
}

// restart is a switch, or a reconnect of the chat once lost, with the variables that the machine was sent.
type varsRestart struct {
	name   string
	before func(*testing.T, *varsChat)
	run    func(*testing.T, *varsChat) error
	sent   func(terminalproto.Body) (vars, names string)
	reply  func(*varsChat, terminalproto.Body)
}

func varsRestarts() []varsRestart {
	mode := func(b terminalproto.Body) (string, string) {
		in := b.(*terminalproto.SessionMode)
		return in.Vars, in.VarNames
	}
	modeReply := func(f *varsChat, body terminalproto.Body) {
		f.machine.reply = func(*Peer, terminalproto.Message, *terminalproto.SessionMode) terminalproto.Body { return body }
	}
	swap := func(to string) func(*testing.T, *varsChat) error {
		return func(t *testing.T, f *varsChat) error {
			return f.b.SwitchSessionMode(t.Context(), f.uid, f.chat.ID, to, to == terminalproto.SessionModeChat)
		}
	}
	return []varsRestart{
		{"to the terminal", func(*testing.T, *varsChat) {}, swap(terminalproto.SessionModeTerminal), mode, modeReply},
		{"to the chat", func(t *testing.T, f *varsChat) {
			if err := f.b.st.SetTerminalStructuredFor(f.uid, f.chat.ID, false); err != nil {
				t.Fatal(err)
			}
		}, swap(terminalproto.SessionModeChat), mode, modeReply},
		{"a reconnect", func(t *testing.T, f *varsChat) { f.lose(t) }, func(t *testing.T, f *varsChat) error {
			return f.b.ReattachChat(t.Context(), f.uid, f.chat.ID, false)
		}, func(b terminalproto.Body) (string, string) {
			in := b.(*terminalproto.ChatReattach)
			return in.Vars, in.VarNames
		}, func(f *varsChat, body terminalproto.Body) {
			f.machine.reattach = func(*Peer, terminalproto.Message, *terminalproto.ChatReattach) terminalproto.Body { return body }
		}},
	}
}

func eachVarsRestart(t *testing.T, do func(*testing.T, *varsChat, varsRestart)) {
	for _, r := range varsRestarts() {
		t.Run(r.name, func(t *testing.T) {
			f := newVarsChat(t)
			r.before(t, f)
			do(t, f, r)
		})
	}
}

// Looked up again, as a new start's are, and recorded as what the session has now.
func TestASessionStartedAgainGetsItsVarsAsTheyAreThen(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		f.set(t, "TOKEN", 2)
		f.set(t, "ADDED", 2)
		if !f.old(t) && r.name != "a reconnect" {
			t.Error("not listed as holding the old one before")
		}
		if err := r.run(t, f); err != nil {
			t.Fatal(err)
		}
		sent := f.machine.sent()
		if vars, names := r.sent(sent[len(sent)-1].Body); vars != f.site.ID || names != "ADDED,TOKEN" {
			t.Errorf("sent %q, %q", vars, names)
		}
		if f.old(t) {
			t.Error("listed as holding the old one after")
		}
		f.set(t, "ADDED", 3)
		if !f.old(t) {
			t.Error("the one it was given now is not recorded")
		}
	})
}

func TestASessionStartedAgainOnceItsVarsWentGetsNone(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		f.remove(t, "TOKEN")
		if err := r.run(t, f); err != nil {
			t.Fatal(err)
		}
		sent := f.machine.sent()
		if vars, names := r.sent(sent[len(sent)-1].Body); vars != "" || names != "" {
			t.Errorf("sent %q, %q", vars, names)
		}
		if f.old(t) {
			t.Error("still listed as holding one")
		}
	})
}

// What the machine has still to delete goes first, and what there is after that wait is what is sent.
func TestASessionStartedAgainWaitsForItsProjectsRemovedVars(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		was := row(t, f.b, f.uid, f.chat.ID)
		fails := errors.New("still there")
		asked := 0
		f.b.OnProjectStart(func(_ context.Context, uid int64, project, agent string) error {
			if asked++; uid != f.uid || project != f.site.ID || agent != f.agent {
				t.Error("asked for", uid, project, agent)
			}
			return fails
		})
		if err := r.run(t, f); !errors.Is(err, fails) || len(f.machine.sent()) != 0 {
			t.Error("a removal that failed:", err, len(f.machine.sent()))
		}
		if got := row(t, f.b, f.uid, f.chat.ID); got.State != was.State || got.Structured != was.Structured {
			t.Errorf("it is now %+v", got)
		}
		f.b.OnProjectStart(func(context.Context, int64, string, string) error {
			f.remove(t, "TOKEN")
			f.set(t, "LATER", 2)
			return nil
		})
		if err := r.run(t, f); err != nil || asked != 1 {
			t.Fatal(err, asked)
		}
		if _, names := r.sent(f.machine.sent()[0].Body); names != "LATER" {
			t.Errorf("sent %q", names)
		}
	})
}

// Refused, and left as it was: the machine would take neither the names nor a start without them.
func TestAMachineTooOldForVarsKeepsTheSessionAsItIs(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		was := row(t, f.b, f.uid, f.chat.ID)
		f.tooOld(t)
		var refused *ProjectVarsError
		if err := r.run(t, f); !errors.As(err, &refused) || !strings.HasSuffix(refused.Sentence, "'s reet is too old to give this session Site's variables. Update it.") || len(f.machine.sent()) != 0 {
			t.Error(err, len(f.machine.sent()))
		}
		if got := row(t, f.b, f.uid, f.chat.ID); got.State != was.State || got.Structured != was.Structured {
			t.Errorf("it is now %+v", got)
		}
		f.remove(t, "TOKEN")
		if err := r.run(t, f); err != nil {
			t.Error("once the project has none:", err)
		}
	})
}

// Where reet does not know what the session was left with, it is listed for what it had and for what it may have been given.
func TestASessionLeftInDoubtIsListedForBothItsVars(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		r.reply(f, terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "reet could not give this session the variables of project " + f.site.ID + ". This machine has no value for TOKEN. Add it again."})
		f.set(t, "ADDED", 1)
		var refused *ProjectVarsError
		want := "reet could not give this session the variables of project Site. This machine has no value for TOKEN. Add it again."
		if err := r.run(t, f); !errors.As(err, &refused) || refused.Sentence != want {
			t.Errorf("%v, want %q", err, want)
		}
		// Whatever became of it, it is live again to be listed.
		if err := f.b.st.ObserveTerminalStateFor(f.uid, f.agent, f.chat.ID, f.p.Generation, terminalproto.Running, nil); err != nil {
			t.Fatal(err)
		}
		if f.old(t) {
			t.Error("listed though nothing was replaced")
		}
		for _, name := range []string{"TOKEN", "ADDED"} {
			f.set(t, name, 2)
			if !f.old(t) {
				t.Errorf("not listed for %s", name)
			}
			f.set(t, name, 1)
		}
	})
}

// A chat that ran all along has what it had, whatever the reconnect named.
func TestAKeptChatIsStillListedForItsOldVars(t *testing.T) {
	f := newVarsChat(t)
	f.lose(t)
	f.machine.reattach = func(_ *Peer, _ terminalproto.Message, in *terminalproto.ChatReattach) terminalproto.Body {
		return terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: in.ACPSessionID, Kept: true}
	}
	f.set(t, "TOKEN", 2)
	if err := f.b.ReattachChat(t.Context(), f.uid, f.chat.ID, false); err != nil {
		t.Fatal(err)
	}
	if !f.old(t) {
		t.Error("not listed as holding the old one")
	}
}

// The machine knows a project's id only, so what it tells a chat of it is given the name.
func TestAChatIsToldItsProjectByName(t *testing.T) {
	f := newVarsChat(t)
	receive(t, f.p, f.chat.ID, terminalproto.ACPEvent{Kind: "notice", Bad: true, Text: "This chat was not restored. reet could not give this session the variables of project " + f.site.ID + ". This machine has no value for TOKEN."})
	snapshot, _, _, cancel := f.b.SubscribeChat(f.uid, f.chat.ID)
	defer cancel()
	want := "This chat was not restored. reet could not give this session the variables of project Site. This machine has no value for TOKEN."
	if len(snapshot) != 1 || snapshot[0].Text != want {
		t.Errorf("told %+v", snapshot)
	}
}

// Where the machine could leave neither side running, the reason is still the variable, and what to do is said after it.
func TestASwitchThatEndsTheSessionOverItsVarsSaysWhy(t *testing.T) {
	for _, r := range varsRestarts()[:2] {
		t.Run(r.name, func(t *testing.T) {
			f := newVarsChat(t)
			r.before(t, f)
			f.machine.reply = func(p *Peer, m terminalproto.Message, _ *terminalproto.SessionMode) terminalproto.Body {
				if err := p.Receive(terminalproto.Message{Version: terminalproto.Version, RequestID: ID(), SessionID: m.SessionID, Generation: p.Generation, Body: &terminalproto.SessionChanged{State: terminalproto.Exited}}); err != nil {
					t.Error(err)
				}
				return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "reet could not give this session the variables of project " + f.site.ID + ". This machine has no value for TOKEN. Add it again."}
			}
			err := r.run(t, f)
			var refused *ProjectVarsError
			want := "reet could not give this session the variables of project Site. This machine has no value for TOKEN. Add it again. The session has ended. Start a new session or continue it with history."
			if !errors.As(err, &refused) || refused.Sentence != want || !errors.Is(err, ErrSessionModeEnded) {
				t.Errorf("%v, want %q", err, want)
			}
		})
	}
}

// inVM makes the fixture's machine a VM on studio, made from the project Source, which has TOKEN and not the VM's own.
func (f *varsChat) inVM(t *testing.T) store.FolderProject {
	t.Helper()
	f.remove(t, "TOKEN")
	return vmOf(t, f.b.st, f.uid, f.agent)
}

// vmOf makes agent a VM on studio, made from the project Source there, which has TOKEN.
func vmOf(t *testing.T, st *store.Store, uid int64, agent string) store.FolderProject {
	t.Helper()
	host, _, err := st.EnrollSyncAgent(uid, "studio", "test")
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateFolderProjectFor(uid, store.FolderProject{Host: host.ID, Dir: "/srv/source", Name: "Source"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveProjectVariableFor(uid, store.ProjectVariable{ProjectID: source.ID, Host: host.ID, Name: "TOKEN", Real: true, SetAt: 1}); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE sync_agents SET parent_id=?,source_project_id=? WHERE id=?`, host.ID, source.ID, agent); err != nil {
		t.Fatal(err)
	}
	return source
}

// The VM is told what the project lists now, and says itself whether it was handed that. What the machine has still to
// delete is no reason to wait: the VM has it until it stops.
func TestASessionInAVMIsStartedAgainWithWhatItsProjectLists(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		source := f.inVM(t)
		if err := f.b.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: source.ID, Host: source.Host, Name: "GONE", Real: true, SetAt: 1}); err != nil {
			t.Fatal(err)
		}
		if err := f.b.st.RemovingProjectVariablesFor(f.uid, source.ID, "", "GONE"); err != nil {
			t.Fatal(err)
		}
		f.b.OnProjectStart(func(_ context.Context, _ int64, project, _ string) error {
			if project == source.ID {
				return errors.New("asked")
			}
			return nil
		})
		if err := r.run(t, f); err != nil {
			t.Fatal(err)
		}
		if id, names := r.sent(f.machine.sent()[0].Body); id != source.ID || names != "TOKEN" {
			t.Errorf("sent %q, %q", id, names)
		}
	})
}

// A repository's VM may have been handed the variables of a project that is gone, under the names that its next one has.
func TestAVMAskedForWithAnotherProjectsVarsStartsNoSession(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		source := f.inVM(t)
		vm, err := f.b.st.SyncAgentsWithVMsFor(f.uid)
		if err != nil {
			t.Fatal(err)
		}
		name := ""
		for _, a := range vm {
			if a.ID == f.agent {
				name, _, _ = strings.Cut(a.Host, ".")
			}
		}
		other, err := f.b.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: source.Host, Dir: "/srv/other", Name: "Other"})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.b.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: other.ID, Host: source.Host, Name: "TOKEN", Real: true, SetAt: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.b.st.VMStartingWithFor(f.uid, source.Host, name, other.ID, "TOKEN", 1); err != nil {
			t.Fatal(err)
		}
		var refused *ProjectVarsError
		if err := r.run(t, f); !errors.As(err, &refused) || !strings.Contains(refused.Sentence, "another project of its repository") || len(f.machine.sent()) != 0 {
			t.Errorf("%v, sent %+v", err, f.machine.sent())
		}
	})
}

// A VM's refusal says what to do about the VM, with the project's name, whichever reet it has.
func TestAVMThatWasNotHandedItsVarsIsQuoted(t *testing.T) {
	const want = "reet could not give this session the variables of project Source. The machine that hosts this microVM did not hand it TOKEN. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."
	for what, says := range map[string]func(id string) string{
		"this reet": func(id string) string {
			return "reet could not give this session the variables of project " + id + ". The machine that hosts this microVM did not hand it TOKEN. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."
		},
		"one that names no project": func(string) string {
			return "reet could not give this session its project's variables. The machine that hosts this microVM did not hand it TOKEN. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."
		},
		"one from before microVMs had any": func(id string) string {
			return "reet could not give this session the variables of project " + id + ". This machine has no value for TOKEN. Add it again."
		},
	} {
		t.Run(what, func(t *testing.T) {
			eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
				source := f.inVM(t)
				r.reply(f, terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: says(source.ID)})
				var refused *ProjectVarsError
				if err := r.run(t, f); !errors.As(err, &refused) || refused.Sentence != want {
					t.Errorf("%v, want %q", err, want)
				}
			})
			f := launchFixture(t, func() terminalproto.Capabilities {
				caps := launchCapabilities("claude")
				caps.ProjectVars, caps.ProjectVarsStart = true, true
				return caps
			}())
			source := vmOf(t, f.st, f.uid, f.agent)
			f.reply = func(terminalproto.Create) terminalproto.Body {
				return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: says(source.ID)}
			}
			request, in := ID(), terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/site"}
			for _, when := range []string{"at once", "asked again"} {
				var refused *ProjectVarsError
				if _, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in); started || !errors.As(err, &refused) || refused.Sentence != want {
					t.Errorf("a new session, %s: %v, want %q", when, err, want)
				}
			}
			if sent := f.sent(); len(sent) != 1 || sent[0].Vars != source.ID || sent[0].VarNames != "TOKEN" {
				t.Errorf("sent %+v", sent)
			}
		})
	}
}

func TestAVMTooOldForVarsSaysHowToGetANewOne(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		f.inVM(t)
		f.tooOld(t)
		var refused *ProjectVarsError
		if err := r.run(t, f); !errors.As(err, &refused) || !strings.HasSuffix(refused.Sentence, "'s reet is too old to give this session Source's variables. Run reet agent vm prepare on the machine that hosts it, then start in a new microVM.") || len(f.machine.sent()) != 0 {
			t.Error(err, len(f.machine.sent()))
		}
	})
}

// said is what the chat's page says it was given: its names, "" for nothing said.
func (f *varsChat) said(t *testing.T) string {
	t.Helper()
	got, err := f.b.st.SessionVariablesSaidFor(f.uid, f.chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		return ""
	}
	return got.Project + ": " + strings.Join(got.Names, " ")
}

// A session's page says what it runs with, and nothing while that is not known.
func TestASessionStartedAgainSaysWhatItHasNow(t *testing.T) {
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		if got := f.said(t); got != "Site: TOKEN" {
			t.Fatal("at its start", got)
		}
		f.set(t, "ADDED", 2)
		if got := f.said(t); got != "Site: TOKEN" {
			t.Error("one added since", got)
		}
		r.reply(f, terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "reet could not give this session the variables of project " + f.site.ID + ". This machine has no value for ADDED. Add it again."})
		if err := r.run(t, f); err == nil {
			t.Fatal("it was not refused")
		}
		if got := f.said(t); got != "Site: TOKEN" {
			t.Error("refused, so it goes on as it was", got)
		}
		r.reply(f, terminalproto.Result{Code: terminalproto.ACPTrustRequired, Detail: "This folder has agent extensions: a."})
		if err := r.run(t, f); err == nil {
			t.Fatal("it was not refused")
		}
		if got := f.said(t); got != "Site: TOKEN" {
			t.Error("its folder is not trusted", got)
		}
		// Either side may have been started with either, as the machine does not say at what point it failed.
		r.reply(f, terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "The agent did not start."})
		if err := r.run(t, f); err == nil {
			t.Fatal("it did not fail")
		}
		if got := f.said(t); got != "" {
			t.Error("left in doubt", got)
		}
		r.reply(f, terminalproto.Result{Code: terminalproto.ACPTrustRequired, Detail: "This folder has agent extensions: a."})
		if err := r.run(t, f); err == nil {
			t.Fatal("it was not refused")
		}
		if got := f.said(t); got != "" {
			t.Error("still in doubt", got)
		}
	})
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		f.set(t, "ADDED", 2)
		if err := r.run(t, f); err != nil {
			t.Fatal(err)
		}
		if got := f.said(t); got != "Site: ADDED TOKEN" {
			t.Error("started again", got)
		}
	})
	eachVarsRestart(t, func(t *testing.T, f *varsChat, r varsRestart) {
		f.remove(t, "TOKEN")
		if err := r.run(t, f); err != nil {
			t.Fatal(err)
		}
		if got := f.said(t); got != "" {
			t.Error("its project has none now", got)
		}
	})
}

func TestAKeptChatSaysWhatItHad(t *testing.T) {
	f := newVarsChat(t)
	f.lose(t)
	f.machine.reattach = func(_ *Peer, _ terminalproto.Message, in *terminalproto.ChatReattach) terminalproto.Body {
		return terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: in.ACPSessionID, Kept: true}
	}
	f.set(t, "ADDED", 2)
	if err := f.b.ReattachChat(t.Context(), f.uid, f.chat.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := f.said(t); got != "Site: TOKEN" {
		t.Error(got)
	}
}

// None, where reet cannot say why, is still something to say: that is not the same as a project without any.
func TestAMachineIsInNoDoubtOfItsVars(t *testing.T) {
	f := newVarsChat(t)
	if got := f.b.vmInDoubt(f.uid, f.agent, &store.StartVariables{}, true); got == nil || got.Doubt != "" {
		t.Error(got)
	}
	if got := f.b.vmInDoubt(f.uid, f.agent, nil, true); got != nil {
		t.Error(got)
	}
}
