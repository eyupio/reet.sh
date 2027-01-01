//go:build linux || darwin

package terminalagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	varsProject = "project-000000001"
	varsMarker  = "reet-marker-7f3a9c21d4"
	// Long enough for one that may only be sent to its sites.
	routedValue = varsMarker + "-0b1c2d3e4f5a6b7c8d9e"
	hardValue   = varsMarker + `=b "c" $HOME 'd' \e #{x}; `
)

func putVar(t *testing.T, store projectvars.Store, name, value string) {
	t.Helper()
	v := projectvars.Variable{Name: name, Value: value, Real: true}
	if value == routedValue {
		v.Real, v.Routes = false, []string{"api.example.com"}
	}
	if err := store.Put(varsProject, v); err != nil {
		t.Fatal(err)
	}
}

// putOld keeps one by a name that is refused now, as a reet from before that may have.
func putOld(t *testing.T, store projectvars.Store, name string) {
	t.Helper()
	data, err := json.Marshal([]projectvars.Variable{{Name: name, Value: varsMarker, Real: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir, varsProject+".json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// varsChats is a machine that keeps its project's TOKEN and one that reet does not list, with what each chat's agent was
// started with.
type varsChats struct {
	*chatHost
	home, layout string
	store        projectvars.Store
	starts       []acpagent.Options
}

func newVarsChats(t *testing.T) *varsChats {
	t.Helper()
	v := &varsChats{store: projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}}
	putVar(t, v.store, "TOKEN", routedValue)
	putVar(t, v.store, "UNLISTED", varsMarker)
	v.chatHost, v.home, v.layout = recordedSwapHost(t)
	v.sup.opts.ProjectVars = v.store
	v.sup.start = v.start
	return v
}

func (v *varsChats) start(_ context.Context, opts acpagent.Options) (chatProcess, error) {
	v.starts = append(v.starts, opts)
	return &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{}), onEvent: opts.OnEvent}, nil
}

func (v *varsChats) create() terminalproto.Create {
	return terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: v.home, Vars: varsProject, VarNames: "TOKEN"}
}

// given checks that a chat's agent was given want, NAME=value each, and is let see no other name.
func given(t *testing.T, what string, opts acpagent.Options, want ...string) {
	t.Helper()
	own, _ := acpagent.Lookup(opts.Agent.Key)
	allowed := slices.Clone(own.EnvAllowlist)
	for _, entry := range want {
		name, _, _ := strings.Cut(entry, "=")
		allowed = append(allowed, name)
		if got := slices.DeleteFunc(slices.Clone(opts.BaseEnv), func(e string) bool { return !strings.HasPrefix(e, name+"=") }); !slices.Equal(got, []string{entry}) {
			t.Errorf("%s: %s was given as %q, want %q", what, name, got, entry)
		}
	}
	if !slices.Equal(opts.Agent.EnvAllowlist, allowed) {
		t.Errorf("%s: the agent may see %q, want %q", what, opts.Agent.EnvAllowlist, allowed)
	}
}

// noValueIn looks for a value in every file under the folders.
func noValueIn(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			if data, err := os.ReadFile(path); err != nil || bytes.Contains(data, []byte(varsMarker)) {
				t.Errorf("%s holds a value, or cannot be read: %v", path, err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// chatLogged is what is logged while the test runs.
func chatLogged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &out
}

func TestAChatGetsItsProjectsVars(t *testing.T) {
	logged := chatLogged(t)
	t.Setenv("TOKEN", "the machine's own")
	t.Setenv("UNLISTED", "the machine's own")
	v := newVarsChats(t)
	if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	given(t, "a new chat", v.starts[0], "TOKEN="+routedValue)
	if got := v.sup.sessions[swapSession].hide.text(routedValue + " and more"); got != "[hidden: TOKEN] and more" {
		t.Errorf("hidden in its text as %q", got)
	}
	if rec := recordedChatFields(t, v.layout)[swapSession]; rec["vars"] != varsProject || rec["varNames"] != "TOKEN" {
		t.Errorf("recorded as %v", rec)
	}
	in := v.create()
	in.Vars, in.VarNames = "", ""
	if _, err := v.open("request-vars-000002", "session-other-00001", in, true); err != nil {
		t.Fatal(err)
	}
	given(t, "a chat of no project with any", v.starts[1])
	noValueIn(t, v.home, v.layout)
	if strings.Contains(logged.String(), varsMarker) {
		t.Error("logged:", logged)
	}
}

// The real start, to the environment of a real program: byte for byte, and no name that was not listed.
func TestAChatsAgentRunsWithItsProjectsVars(t *testing.T) {
	logged := chatLogged(t)
	v := newVarsChats(t)
	putVar(t, v.store, "HARD", hardValue)
	t.Setenv("UNLISTED", "the machine's own")
	seen := filepath.Join(t.TempDir(), "seen")
	agent := filepath.Join(t.TempDir(), "opencode")
	// One that is no version: the start ends there, with an error that must not hold a value either.
	if err := os.WriteFile(agent, []byte("#!/bin/sh\nprintf '%s|%s|%s' \"$TOKEN\" \"$HARD\" \"$UNLISTED\" > '"+seen+"'\nprintf '%s' \"$TOKEN\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	v.sup.lookPath = func(string) (string, error) { return agent, nil }
	v.sup.start = func(ctx context.Context, opts acpagent.Options) (chatProcess, error) {
		return acpagent.Start(ctx, opts)
	}
	in := v.create()
	in.VarNames = "HARD,TOKEN"
	_, err := v.open("request-vars-000001", swapSession, in, true)
	if err == nil || strings.Contains(err.Error()+chatResult(err).Detail, varsMarker) {
		t.Errorf("a start that failed says %v", err)
	}
	if got, err := os.ReadFile(seen); err != nil || string(got) != routedValue+"|"+hardValue+"|" {
		t.Errorf("the agent saw %q, %v", got, err)
	}
	noValueIn(t, v.home, v.layout)
	if strings.Contains(logged.String(), varsMarker) {
		t.Error("logged:", logged)
	}
}

func TestAChatWhoseVarsCannotBeGivenIsRefused(t *testing.T) {
	for what, c := range map[string]struct {
		names, says string
		spoil       func(*testing.T, *varsChats)
	}{
		"one missing": {"GONE,TOKEN", "GONE", nil},
		"none there":  {"TOKEN", "TOKEN", func(t *testing.T, v *varsChats) { _ = v.store.Remove(varsProject, "") }},
		"a loose file": {"TOKEN", "private", func(t *testing.T, v *varsChats) {
			if err := os.Chmod(filepath.Join(v.store.Dir, varsProject+".json"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		"one saved before its name was refused": {"CLINE_API_KEY", "A project cannot set CLINE_API_KEY", func(t *testing.T, v *varsChats) { putOld(t, v.store, "CLINE_API_KEY") }},
	} {
		t.Run(what, func(t *testing.T) {
			v := newVarsChats(t)
			if c.spoil != nil {
				c.spoil(t, v)
			}
			in := v.create()
			in.VarNames = c.names
			// Refused before a worktree is made, which this folder, no repository, would be refused for.
			in.Worktree, in.Project = "20261231-120000-abcd", "site"
			_, err := v.open("request-vars-000001", swapSession, in, true)
			var refused terminalhost.ProjectVarsError
			if !errors.As(err, &refused) || len(v.starts) != 0 {
				t.Fatalf("%v, %d started", err, len(v.starts))
			}
			got := chatResult(err)
			if got.Code != terminalproto.ACPUnavailable || !strings.Contains(got.Detail, varsProject) || !strings.Contains(got.Detail, c.says) || strings.Contains(got.Detail, varsMarker) {
				t.Errorf("answered %+v", got)
			}
			if _, ok := v.snapshot(swapSession); ok || recordedChatFields(t, v.layout)[swapSession] != nil {
				t.Error("a refused chat was left")
			}
		})
	}
}

// The backstop for a name that a project may have: this agent would not see it, as reet sets it itself.
func TestAChatIsRefusedAVariableThatReetSetsForItsAgent(t *testing.T) {
	v := newVarsChats(t)
	putVar(t, v.store, "DISABLE_TELEMETRY", varsMarker)
	spec, _ := acpagent.Lookup("claude")
	if _, err := v.sup.chatVars(t.Context(), spec, varsProject, "DISABLE_TELEMETRY"); err == nil || !strings.Contains(err.Error(), "DISABLE_TELEMETRY") {
		t.Error(err)
	}
}

// A restart reads the values again, for the names the chat was last told.
func TestARestoredChatGetsItsVarsAsTheyAreThen(t *testing.T) {
	v := newVarsChats(t)
	if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	restart := func(change func()) (*varsChats, *sent) {
		t.Helper()
		v.sup.Close()
		change()
		next := &varsChats{home: v.home, layout: v.layout, store: v.store}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: v.home, Layout: terminalhost.Layout{Dir: v.layout}, ProjectVars: v.store})
		t.Cleanup(sup.Close)
		sup.lookPath, sup.start = v.sup.lookPath, next.start
		out := &sent{}
		next.chatHost = sup.attach(ctx, 1, out.send, true, true)
		sup.resumePersisted(sup.queueChats())
		return next, out
	}
	v, _ = restart(func() { putVar(t, v.store, "TOKEN", varsMarker+"-replaced") })
	if len(v.starts) != 1 {
		t.Fatal("not restored")
	}
	given(t, "restored", v.starts[0], "TOKEN="+varsMarker+"-replaced")
	if got := v.sup.sessions[swapSession].hide.text(varsMarker + "-replaced"); got != "[hidden: TOKEN]" {
		t.Errorf("hidden in its text as %q", got)
	}
	// Again, so that a restored chat's own record is seen to keep them.
	v, _ = restart(func() {})
	if len(v.starts) != 1 {
		t.Fatal("not restored again")
	}
	given(t, "restored again", v.starts[0], "TOKEN="+varsMarker+"-replaced")
	noValueIn(t, v.layout)
	v, out := restart(func() {
		if err := v.store.Remove(varsProject, ""); err != nil {
			t.Fatal(err)
		}
	})
	if len(v.starts) != 0 {
		t.Fatalf("restored without them")
	}
	if s, ok := v.snapshot(swapSession); !ok || s.State != terminalproto.Exited {
		t.Errorf("reported as %+v, %v", s, ok)
	}
	notices := out.events("notice")
	if len(notices) != 1 || !notices[0].Bad || !strings.Contains(notices[0].Text, "the variables of project "+varsProject+". ") || !strings.Contains(notices[0].Text, "TOKEN") {
		t.Errorf("notices %+v", notices)
	}
	if rec := recordedChatFields(t, v.layout)[swapSession]; rec["vars"] != varsProject {
		t.Errorf("its record is %v: the next start must not bring it back without them", rec)
	}
	// Reconnecting names what the project has now.
	in := terminalproto.ChatReattach{Tool: "opencode", Dir: v.home, ACPSessionID: swapACP, Title: "Chat", Trust: true}
	if changed, err := v.reattach("request-vars-000002", swapSession, in); err != nil || changed.Kept || len(v.starts) != 1 {
		t.Fatal(changed, err)
	}
	given(t, "reconnected once the project has none", v.starts[0])
	if rec := recordedChatFields(t, v.layout)[swapSession]; rec["vars"] != nil || rec["varNames"] != nil {
		t.Errorf("recorded as %v", rec)
	}
}

func TestAReattachedChatGetsItsVars(t *testing.T) {
	v := newVarsChats(t)
	in := terminalproto.ChatReattach{Tool: "opencode", Dir: v.home, ACPSessionID: swapACP, Title: "Chat", Trust: true, Vars: varsProject, VarNames: "GONE,TOKEN"}
	var refused terminalhost.ProjectVarsError
	if _, err := v.reattach("request-vars-000001", swapSession, in); !errors.As(err, &refused) || len(v.starts) != 0 {
		t.Fatal("one missing:", err, len(v.starts))
	}
	in.VarNames = "TOKEN"
	if changed, err := v.reattach("request-vars-000002", swapSession, in); err != nil || changed.Kept {
		t.Fatal(changed, err)
	}
	given(t, "reattached", v.starts[0], "TOKEN="+routedValue)
	// One that runs is left as it is, and says so: it has what it had.
	if changed, err := v.reattach("request-vars-000003", swapSession, in); err != nil || !changed.Kept || len(v.starts) != 1 {
		t.Error("one that runs:", changed, err, len(v.starts))
	}
	// Asked again by the same request, each is answered as it was.
	for request, kept := range map[string]bool{"request-vars-000002": false, "request-vars-000003": true} {
		if changed, err := v.reattach(request, swapSession, in); err != nil || changed.State != terminalproto.Running || changed.Kept != kept {
			t.Errorf("%s again: %+v, %v", request, changed, err)
		}
	}
	v.sup.ended(v.sup.sessions[swapSession], 0)
	if changed, err := v.reattach("request-vars-000003", swapSession, in); err != nil || changed.Kept {
		t.Errorf("again once it ended: %+v, %v", changed, err)
	}
}

func TestASwitchCarriesVarsBothWays(t *testing.T) {
	v := newVarsChats(t)
	if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	shells := newFakeShells()
	sw := &agentSwitch{chats: v.chatHost, shells: shells}
	putVar(t, v.store, "ADDED", varsMarker)
	terminal, chat := toTerminal(v.home), toChat(v.home)
	terminal.Vars, terminal.VarNames = varsProject, "ADDED,TOKEN"
	chat.Vars, chat.VarNames = varsProject, "ADDED,TOKEN"
	if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, terminal); err != nil {
		t.Fatal(err)
	}
	if c := shells.creates[0]; c.Vars != varsProject || c.VarNames != "ADDED,TOKEN" {
		t.Errorf("the terminal was started with %+v", c)
	}
	putVar(t, v.store, "TOKEN", varsMarker+"-replaced")
	if _, err := sw.swap(t.Context(), "request-swap-000002", swapSession, chat); err != nil {
		t.Fatal(err)
	}
	given(t, "switched to its chat", v.starts[1], "ADDED="+varsMarker, "TOKEN="+varsMarker+"-replaced")
	if rec := recordedChatFields(t, v.layout)[swapSession]; rec["varNames"] != "ADDED,TOKEN" {
		t.Errorf("recorded as %v", rec)
	}
	// A terminal that will not start leaves the chat, with what the switch named.
	shells.createErr = errors.New("tmux would not")
	terminal.VarNames = "TOKEN"
	if _, err := sw.swap(t.Context(), "request-swap-000003", swapSession, terminal); err == nil || len(v.starts) != 3 {
		t.Fatal(err, len(v.starts))
	}
	given(t, "put back", v.starts[2], "TOKEN="+varsMarker+"-replaced")
	noValueIn(t, v.home, v.layout)
}

// A switch is refused with the session as it was, not once its one side has been stopped.
func TestASwitchWithoutItsVarsStopsNothing(t *testing.T) {
	v := newVarsChats(t)
	if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	sw := &agentSwitch{chats: v.chatHost, shells: newFakeShells()}
	terminal := toTerminal(v.home)
	terminal.Vars, terminal.VarNames = varsProject, "GONE"
	var refused terminalhost.ProjectVarsError
	if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, terminal); !errors.As(err, &refused) {
		t.Error("to the terminal:", err)
	}
	if s, ok := v.snapshot(swapSession); !ok || s.State != terminalproto.Running || !v.idle(swapSession) {
		t.Errorf("the chat is %+v, %v", s, ok)
	}
	shells := newFakeShells()
	const other = "session-terminal-01"
	if _, err := shells.Create(t.Context(), "request-0123456789", other, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode"}); err != nil {
		t.Fatal(err)
	}
	chat := toChat(v.home)
	chat.ACPSessionID, chat.Vars, chat.VarNames = "ses_fake000000000000000000000002", varsProject, "GONE"
	if _, err := (&agentSwitch{chats: v.chatHost, shells: shells}).swap(t.Context(), "request-swap-000002", other, chat); !errors.As(err, &refused) || shells.ends != 0 {
		t.Error("to the chat:", err, shells.ends)
	}
}

// removingShells is a tmux whose project loses its variables between a switch's check and the start that follows, and whose
// terminals are refused without them, as the real one's are.
type removingShells struct {
	*fakeShells
	store projectvars.Store
	onEnd bool
}

func (r *removingShells) remove() { _ = r.store.Remove(varsProject, "") }

func (r *removingShells) End(ctx context.Context, request, session string) (terminalhost.ManagedSession, error) {
	if r.onEnd {
		r.remove()
	}
	return r.fakeShells.End(ctx, request, session)
}

func (r *removingShells) Create(ctx context.Context, request, session string, in terminalproto.Create) (terminalhost.ManagedSession, error) {
	if !r.onEnd {
		r.remove()
	}
	if _, err := terminalhost.ListedVars(r.store, in.Vars, in.VarNames); in.Vars != "" && err != nil {
		return terminalhost.ManagedSession{}, err
	}
	return r.fakeShells.Create(ctx, request, session, in)
}

// The one refusal that does not leave the session as it was: neither side can be started, so it ends, and says why.
func TestASwitchWhoseVarsGoAsItRunsEndsTheSession(t *testing.T) {
	for _, to := range []string{terminalproto.SessionModeTerminal, terminalproto.SessionModeChat} {
		t.Run(to, func(t *testing.T) {
			v := newVarsChats(t)
			shells := &removingShells{fakeShells: newFakeShells(), store: v.store, onEnd: to == terminalproto.SessionModeChat}
			in := toTerminal(v.home)
			if to == terminalproto.SessionModeChat {
				in = toChat(v.home)
				if _, err := shells.fakeShells.Create(t.Context(), "request-0123456789", swapSession, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", LaunchSession: swapACP}); err != nil {
					t.Fatal(err)
				}
			} else if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
				t.Fatal(err)
			}
			started := len(v.starts)
			in.Vars, in.VarNames = varsProject, "TOKEN"
			_, err := (&agentSwitch{chats: v.chatHost, shells: shells}).swap(t.Context(), "request-swap-000001", swapSession, in)
			if got := chatResult(err); got.Code != terminalproto.ACPUnavailable || !strings.Contains(got.Detail, "TOKEN") || !strings.Contains(got.Detail, varsProject) {
				t.Errorf("answered %+v", got)
			}
			if s, ok := v.snapshot(swapSession); !ok || s.State != terminalproto.Exited || len(v.starts) != started {
				t.Errorf("left as %+v, %v, %d started", s, ok, len(v.starts)-started)
			}
		})
	}
}

// The chat goes on as it was, and so must its record, once it can be written again.
func TestASwitchThatStopsNothingLeavesTheRecordsVars(t *testing.T) {
	v := newVarsChats(t)
	if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	putVar(t, v.store, "ADDED", varsMarker)
	blockRegistryWrites(t, v.layout)
	in := toTerminal(v.home)
	in.Vars, in.VarNames = varsProject, "ADDED"
	if _, err := (&agentSwitch{chats: v.chatHost, shells: newFakeShells()}).swap(t.Context(), "request-swap-000001", swapSession, in); !errors.Is(err, errSwapNotRecorded) {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(v.layout, "structured-chats.json.tmp")); err != nil {
		t.Fatal(err)
	}
	v.sup.registry.seen(swapSession)
	if rec := recordedChatFields(t, v.layout)[swapSession]; rec["varNames"] != "TOKEN" || rec["swapping"] != nil {
		t.Errorf("recorded as %v", rec)
	}
}

// A reet from before variables reads "chats" alone and writes back what it read. It must not find a chat there that it
// would start without its variables and say nothing: one that it does not know of is lost, which a person can see.
func TestAnOlderReetFindsNoChatWithVars(t *testing.T) {
	v := newVarsChats(t)
	if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	const plain = "session-other-00001"
	v.sup.registry.remember(chatRecord{ID: plain, Title: "Chat", Tool: "opencode", Dir: v.home, ACPSID: "ses_fake000000000000000000000002"})
	path := filepath.Join(v.layout, "structured-chats.json")
	type olderRecord struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		Tool      string `json:"tool"`
		Dir       string `json:"dir"`
		ACPSID    string `json:"acpSessionId"`
		UpdatedAt int64  `json:"updatedAt"`
	}
	var older struct {
		Version int           `json:"version"`
		Chats   []olderRecord `json:"chats"`
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &older) != nil || older.Version != 1 {
		t.Fatal(err, string(data))
	}
	if len(older.Chats) != 1 || older.Chats[0].ID != plain {
		t.Errorf("it would start %+v", older.Chats)
	}
	if kept := newChatRegistry(path).snapshot(); len(kept) != 2 || kept[0].Vars != varsProject && kept[1].Vars != varsProject {
		t.Errorf("this one reads %+v", kept)
	}
	if data, err = json.Marshal(older); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if kept := newChatRegistry(path).snapshot(); len(kept) != 1 || kept[0].ID != plain {
		t.Errorf("after an older one wrote it: %+v", kept)
	}
	// One that comes to have variables, or to have none, moves.
	r := newChatRegistry(path)
	for _, vars := range []string{varsProject, ""} {
		names := ""
		if vars != "" {
			names = "TOKEN"
		}
		r.remember(chatRecord{ID: plain, Title: "Chat", Tool: "opencode", Dir: v.home, ACPSID: "ses_fake000000000000000000000002", Vars: vars, VarNames: names})
		if data, err = os.ReadFile(path); err != nil || bytes.Count(data, []byte(plain)) != 1 {
			t.Errorf("with %q it is written %s, %v", vars, data, err)
		}
		older.Chats = nil
		if err := json.Unmarshal(data, &older); err != nil || (len(older.Chats) == 0) != (vars != "") {
			t.Errorf("with %q an older one reads %+v, %v", vars, older.Chats, err)
		}
	}
}

// Cut short by a restart, either way: the chat that is left gets what the switch named, or does not start.
func TestASwitchCutShortKeepsItsVars(t *testing.T) {
	v := newVarsChats(t)
	if _, err := v.open("request-vars-000001", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	putVar(t, v.store, "ADDED", varsMarker)
	terminal := toTerminal(v.home)
	terminal.Vars, terminal.VarNames = varsProject, "ADDED"
	shells := newFakeShells()
	shells.gate, shells.entered = make(chan struct{}), make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		_, err := (&agentSwitch{chats: v.chatHost, shells: shells}).swap(context.Background(), "request-swap-000001", swapSession, terminal)
		done <- err
	}()
	<-shells.entered
	left, _ := stopConnector(t, v.layout, shells)
	close(shells.gate)
	<-done
	if rec := recordedChatFields(t, left)[swapSession]; rec["swapping"] != terminalproto.SessionModeTerminal || rec["vars"] != varsProject || rec["varNames"] != "ADDED" {
		t.Errorf("left as %v", rec)
	}

	v = newVarsChats(t)
	chat := toChat(v.home)
	chat.Vars, chat.VarNames = varsProject, "TOKEN"
	if err := v.sup.recordSwapChat(swapSession, "Chat", chat); err != nil {
		t.Fatal(err)
	}
	if rec := recordedChatFields(t, v.layout)[swapSession]; rec["swapping"] != terminalproto.SessionModeChat || rec["vars"] != varsProject || rec["varNames"] != "TOKEN" {
		t.Errorf("left as %v", rec)
	}
}

// A record whose project or names cannot be read is not taken for a chat that has none.
func TestARecordWithHalfItsVarsIsNotRestored(t *testing.T) {
	for _, rec := range []chatRecord{{Vars: varsProject}, {VarNames: "TOKEN"}, {Vars: "../x", VarNames: "TOKEN"}} {
		dir := t.TempDir()
		rec.ID, rec.Title, rec.Tool, rec.Dir, rec.ACPSID, rec.UpdatedAt = swapSession, "Chat", "opencode", "/tmp", swapACP, time.Now().UnixMilli()
		if left := newChatRegistry(writeChatRegistry(t, dir, rec)).snapshot(); len(left) != 0 {
			t.Errorf("kept %+v", left)
		}
	}
}

func TestAChatNamingAProjectIsServedThroughDispatch(t *testing.T) {
	r := newChatDispatchRig(t)
	store := projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}
	putVar(t, store, "TOKEN", routedValue)
	r.sup.opts.ProjectVars = store
	headers := http.Header{terminalproto.FeatureHeader: {swapFeatures() + "," + terminalproto.ChatReattachFeature + "," + terminalproto.ProjectVarsFeature + "," + terminalproto.ProjectVarsStartFeature}}
	handle, cleanup := FactoryWithChats(r.sup.opts, &ChatSupervisor{s: r.sup})(r.ctx, http.DefaultClient, headers, 1, r.out.send)
	t.Cleanup(cleanup)
	r.handle = handle
	chat := &terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: r.home, Vars: varsProject, VarNames: "GONE"}
	if got, ok := r.ask(t, "request-chat-000001", lockedChat, chat).Body.(terminalproto.Result); !ok || got.Code != terminalproto.ACPUnavailable || !strings.Contains(got.Detail, "GONE") {
		t.Errorf("one missing: %+v", got)
	}
	chat.VarNames = "TOKEN"
	if got, ok := r.ask(t, "request-chat-000002", lockedChat, chat).Body.(terminalproto.SessionChanged); !ok || got.State != terminalproto.Running {
		t.Errorf("answered %+v", got)
	}
	again := &terminalproto.ChatReattach{Tool: "opencode", Dir: r.home, ACPSessionID: r.proc.SessionID(), Title: "Chat", Trust: true, Vars: varsProject, VarNames: "TOKEN"}
	if got, ok := r.ask(t, "request-chat-000003", lockedChat, again).Body.(terminalproto.SessionChanged); !ok || !got.Kept {
		t.Errorf("a chat still running answered %+v", got)
	}
}

// A terminal's conversation comes to the chat it is switched to, with what it told of the values it was started with.
func TestASwitchHidesWhatItsTerminalWasStartedWith(t *testing.T) {
	const told = "the token was " + routedValue
	for _, c := range []struct {
		name       string
		created    func(*terminalproto.Create) // nil for a terminal from before reet restarted
		removed    bool                        // the project has no variables by the switch
		never      bool                        // the machine has had none
		want, note string
	}{
		{name: "changed since", created: func(*terminalproto.Create) {}, want: "the token was [hidden: TOKEN]"},
		{name: "removed since", created: func(*terminalproto.Create) {}, removed: true, want: "the token was [hidden: TOKEN]"},
		{name: "before a restart", note: "earlier conversation"},
		{name: "before a restart, removed since", removed: true, note: "earlier conversation"},
		{name: "before a restart, on a machine with none", never: true, want: told},
		{name: "of a conversation from before", created: func(in *terminalproto.Create) { in.LaunchSession = swapACP }, note: "earlier conversation"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := newVarsChats(t)
			if c.never {
				v.sup.opts.ProjectVars = projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}
			}
			out := &sent{}
			v.chatHost = v.sup.attach(t.Context(), 1, out.send, true, true)
			v.sup.start = func(ctx context.Context, opts acpagent.Options) (chatProcess, error) {
				opts.OnEvent(acpagent.Event{Kind: "agent", MessageID: "message-1", Text: told})
				opts.OnReady()
				opts.OnEvent(acpagent.Event{Kind: "status", State: "idle"})
				return v.start(ctx, opts)
			}
			shells := newFakeShells()
			in := terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Vars: varsProject, VarNames: "TOKEN"}
			create := func() error {
				_, err := v.sup.createTerminal(t.Context(), shells, "request-vars-000001", swapSession, in)
				return err
			}
			if c.created == nil {
				create = func() error { _, err := shells.Create(t.Context(), "request-vars-000001", swapSession, in); return err }
			} else {
				c.created(&in)
			}
			if err := create(); err != nil {
				t.Fatal(err)
			}
			chat := toChat(v.home)
			if c.removed {
				if err := v.store.Remove(varsProject, ""); err != nil {
					t.Fatal(err)
				}
			} else if !c.never {
				putVar(t, v.store, "TOKEN", varsMarker+"-replaced")
				chat.Vars, chat.VarNames = varsProject, "TOKEN"
			}
			if _, err := (&agentSwitch{chats: v.chatHost, shells: shells}).swap(t.Context(), "request-swap-000001", swapSession, chat); err != nil {
				t.Fatal(err)
			}
			text := ""
			for _, e := range out.events("agent") {
				text += e.Text
			}
			notices := out.events("notice")
			if text != c.want || len(notices) > 1 || (c.note != "") != (len(notices) == 1 && strings.Contains(notices[0].Text, c.note)) {
				t.Errorf("sent %q, want %q, with the notices %+v", text, c.want, notices)
			}
			if len(out.events("status")) == 0 {
				t.Error("the chat was never said to be idle")
			}
		})
	}
}

// As above, where reet stopped in the middle of the switch and opens the chat as it starts.
func TestASwitchThatARestartSettlesTellsNoOldValue(t *testing.T) {
	v := newVarsChats(t)
	if err := v.sup.registry.markSwap(chatRecord{ID: swapSession, Title: "Chat", Tool: "opencode", Dir: v.home, Trust: true, ACPSID: swapACP, Vars: varsProject, VarNames: "TOKEN"}); err != nil {
		t.Fatal(err)
	}
	putVar(t, v.store, "TOKEN", varsMarker+"-replaced")
	out := &sent{}
	v.chatHost = v.sup.attach(t.Context(), 1, out.send, true, true)
	v.sup.start = func(ctx context.Context, opts acpagent.Options) (chatProcess, error) {
		opts.OnEvent(acpagent.Event{Kind: "agent", MessageID: "message-1", Text: "the token was " + routedValue})
		return v.start(ctx, opts)
	}
	rec := v.sup.registry.snapshot()[0]
	v.sup.resumeChat(rec)
	if got := out.events("agent"); len(got) != 0 {
		t.Errorf("sent %+v", got)
	}
	if !slices.ContainsFunc(out.events("notice"), func(e terminalproto.ACPEvent) bool { return strings.Contains(e.Text, "earlier conversation") }) {
		t.Errorf("the notices are %+v", out.events("notice"))
	}
}

// continuing is a machine whose chats replay what was told of the first value, and which can be restarted.
type continuing struct {
	*varsChats
	out *sent
}

func newContinuing(t *testing.T) *continuing {
	c := &continuing{varsChats: newVarsChats(t)}
	c.attach(t)
	return c
}

func (c *continuing) attach(t *testing.T) {
	c.out = &sent{}
	c.chatHost = c.sup.attach(t.Context(), 1, c.out.send, true, true)
	c.sup.start = func(ctx context.Context, opts acpagent.Options) (chatProcess, error) {
		if opts.Resume != "" {
			opts.OnEvent(acpagent.Event{Kind: "agent", MessageID: "message-1", Text: "the token was " + routedValue})
		}
		if opts.OnReady != nil { // not for one brought back
			opts.OnReady()
		}
		opts.OnEvent(acpagent.Event{Kind: "status", State: "idle"})
		return c.varsChats.start(ctx, opts)
	}
}

func (c *continuing) restart(t *testing.T) {
	c.sup.Close()
	sup := newChatSupervisor(t.Context(), terminalhost.ManagerOptions{Home: c.home, Layout: terminalhost.Layout{Dir: c.layout}, ProjectVars: c.sup.opts.ProjectVars})
	t.Cleanup(sup.Close)
	sup.lookPath = c.sup.lookPath
	c.sup = sup
	c.attach(t)
}

// chat opens a session and ends it again, and is what the controller was sent of the conversation it continues.
func (c *continuing) chat(t *testing.T, session, continues string, vars bool) (text string, told bool) {
	t.Helper()
	in := c.create()
	in.ResumeACP = continues
	if !vars {
		in.Vars, in.VarNames = "", ""
	}
	c.out.mu.Lock()
	c.out.msgs = nil
	c.out.mu.Unlock()
	if _, err := c.open("request-"+session, session, in, true); err != nil {
		t.Fatal(err)
	}
	for _, e := range c.out.events("agent") {
		text += e.Text
	}
	notices := c.out.events("notice")
	told = len(notices) == 1 && strings.Contains(notices[0].Text, "earlier conversation")
	if len(c.out.events("status")) == 0 {
		t.Error("the chat was never said to be idle")
	}
	if _, err := c.end(session); err != nil {
		t.Fatal(err)
	}
	return text, told
}

func TestAContinuedConversationTellsNoOldValue(t *testing.T) {
	const (
		conversation = "ses_fake000000000000000000000001" // what a fakeChat says it is
		raw          = "the token was " + routedValue
		hidden       = "the token was [hidden: TOKEN]"
		record       = "sessions-without-variables.json"
	)
	replace := func(t *testing.T, c *continuing) { putVar(t, c.store, "TOKEN", varsMarker+"-replaced") }
	terminal := func(t *testing.T, c *continuing, change func(*terminalproto.Create)) {
		in := terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Dir: c.home, Vars: varsProject, VarNames: "TOKEN"}
		change(&in)
		if _, err := c.sup.createTerminal(t.Context(), newFakeShells(), "request-terminal-1", "session-terminal-01", in); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name   string
		before func(*testing.T, *continuing)
		want   string // "" for left out, and said so
	}{
		{"started with it, and replaced", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", true)
			replace(t, c)
		}, hidden},
		{"and continued twice", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", true)
			replace(t, c)
			c.chat(t, "session-second-0001", conversation, true)
			c.chat(t, "session-third-00001", conversation, false)
		}, hidden},
		{"begun elsewhere", func(*testing.T, *continuing) {}, ""},
		{"started with it, before a restart", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", true)
			replace(t, c)
			c.restart(t)
		}, ""},
		{"started with none, before a restart", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			replace(t, c)
			c.restart(t)
		}, raw},
		{"with none, twice, before restarts", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			c.restart(t)
			c.chat(t, "session-second-0001", conversation, false)
			replace(t, c)
			c.restart(t)
		}, raw},
		{"with none before the machine had any", func(t *testing.T, c *continuing) {
			c.sup.opts.ProjectVars = projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}
			c.chat(t, "session-first-00001", "", false)
			c.sup.opts.ProjectVars = c.store
			replace(t, c)
			c.restart(t)
		}, raw},
		{"with none and then with it, before a restart", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			c.chat(t, "session-second-0001", conversation, true)
			replace(t, c)
			c.restart(t)
		}, ""},
		{"with it and then with none, before a restart", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", true)
			c.chat(t, "session-second-0001", conversation, false)
			replace(t, c)
			c.restart(t)
		}, ""},
		{"with none, and a terminal there was given it", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			terminal(t, c, func(in *terminalproto.Create) { in.Resume = true })
			replace(t, c)
		}, hidden},
		{"with none, and a terminal there was given it, before a restart", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			terminal(t, c, func(in *terminalproto.Create) { in.Resume = true })
			replace(t, c)
			c.restart(t)
		}, ""},
		{"with none, and a terminal opened it with it, before a restart", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			terminal(t, c, func(in *terminalproto.Create) { in.Dir, in.LaunchSession = t.TempDir(), conversation })
			replace(t, c)
			c.restart(t)
		}, ""},
		{"with none, and the record is damaged", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			if err := os.WriteFile(filepath.Join(c.layout, record), []byte(`{"version":1,"started":[{`), 0600); err != nil {
				t.Fatal(err)
			}
			c.restart(t)
		}, ""},
		{"with none, and the record is lost", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			if err := os.Remove(filepath.Join(c.layout, record)); err != nil {
				t.Fatal(err)
			}
			c.restart(t)
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newContinuing(t)
			tc.before(t, c)
			if text, told := c.chat(t, "session-last-000001", conversation, true); text != tc.want || told != (tc.want == "") {
				t.Errorf("sent %q, want %q; said to be left out: %v", text, tc.want, told)
			}
			noValueIn(t, c.home, c.layout)
		})
	}
}

func TestTheRecordOfSessionsWithoutVars(t *testing.T) {
	dir := t.TempDir()
	w := openWithoutVars(dir)
	for i := range maxWithoutVars + 10 {
		w.add(startedWithout{Session: fmt.Sprint("session-", i), Conversation: fmt.Sprint("opencode ses_", i)})
	}
	if again := openWithoutVars(dir); len(again.Started) != maxWithoutVars || again.has("session-9", "") || !again.has("session-10", "") || !again.has("", "opencode ses_509") || again.has("", "") {
		t.Errorf("%d are kept", len(again.Started))
	}
	// A disk that takes no new record must not leave the old one to be read.
	full := func(string, []byte) error { return errors.New("no space left on device") }
	writeWithoutVars = full
	t.Cleanup(func() { writeWithoutVars = terminalhost.WriteLasting })
	if err := w.drop("session-20", "", ""); err != nil || openWithoutVars(dir).has("session-20", "") {
		t.Error("one that is given variables is still in the record:", err)
	}
}

// keepWithoutVars puts something in the record's place that can neither be read, written over nor deleted, by root either.
func keepWithoutVars(t *testing.T, layout string) string {
	t.Helper()
	path := filepath.Join(layout, "sessions-without-variables.json")
	if err := errors.Join(os.RemoveAll(path), os.MkdirAll(filepath.Join(path, "kept"), 0700)); err != nil {
		t.Fatal(err)
	}
	return path
}

// One that does not read cleanly now may do so for the next reet, with a session in it that was given variables since.
func TestARecordOfSessionsWithoutVarsThatDoesNotReadIsDeleted(t *testing.T) {
	for name, data := range map[string]string{
		"damaged": `{"version":1,"started":[{"session":"session-1"}`, "from a newer reet": `{"version":2,"started":[{"session":"session-1"}]}`,
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "sessions-without-variables.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		w := openWithoutVars(dir)
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) || w.has("session-1", "") {
			t.Errorf("%s: it is still there: %v", name, err)
		}
		if err := w.drop("session-1", "", ""); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	dir := t.TempDir()
	path := keepWithoutVars(t, dir)
	w := openWithoutVars(dir)
	for range 2 {
		if err := w.drop("session-1", "", ""); !errors.Is(err, errWithoutVarsNotSaved) {
			t.Errorf("one that stays: %v", err)
		}
	}
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := w.drop("session-1", "", ""); err != nil {
		t.Errorf("once it is gone: %v", err)
	}
}

// The person reads why, and what to check on the machine, for a chat, a terminal and one brought back after a restart.
func TestARecordOfSessionsWithoutVarsThatCannotBeSavedSaysSo(t *testing.T) {
	const why = "Check that the machine's disk has room and that reet can write to its own folder there, then try again."
	c := newContinuing(t)
	if _, err := c.open("request-chat-00001", "session-chat-000001", c.create(), true); err != nil {
		t.Fatal(err)
	}
	keepWithoutVars(t, c.layout)
	c.restart(t)
	c.sup.resumeChat(c.sup.registry.snapshot()[0])
	notices := c.out.events("notice")
	if len(notices) != 1 || !strings.Contains(notices[0].Text, why) || strings.Contains(notices[0].Text, "removed on purpose") {
		t.Errorf("one brought back: %+v", notices)
	}
	in := c.create()
	_, err := c.open("request-chat-00002", "session-chat-000002", in, true)
	if r := chatResult(err); r.Code != terminalproto.ACPUnavailable || !strings.Contains(r.Detail, why) {
		t.Errorf("a chat: %+v (%v)", r, err)
	}
	in.Structured, in.Trust = false, false
	shells := newFakeShells()
	_, err = c.sup.createTerminal(t.Context(), shells, "request-terminal-1", "session-terminal-01", in)
	if r := resultFor(err, terminalproto.ACPFeature); r.Code != terminalproto.ACPUnavailable || !strings.Contains(r.Detail, why) {
		t.Errorf("a terminal: %+v (%v)", r, err)
	}
	if r := resultFor(err, ""); r != (terminalproto.Result{Code: terminalproto.LaunchFailed}) {
		t.Errorf("a terminal, for a controller without chats: %+v", r)
	}
	if len(shells.creates) != 0 || len(c.starts) != 1 {
		t.Error("something was started")
	}
}
