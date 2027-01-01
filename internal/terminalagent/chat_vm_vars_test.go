//go:build linux || darwin

package terminalagent

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// guestHanded makes this machine a VM whose host handed it values.
func guestHanded(t *testing.T, values map[string]string) {
	t.Helper()
	b, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file, port := filepath.Join(dir, "signins.json"), filepath.Join(dir, "port")
	if err := errors.Join(os.WriteFile(file, b, 0o600), os.WriteFile(port, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	terminalhost.GuestPathsForTest(file, port)
	t.Cleanup(terminalhost.LeaveGuestPathsForTest)
}

func tokenHanded(t *testing.T, value string) {
	guestHanded(t, map[string]string{"A_KEY": "the-machines-own", "TOKEN": value, vmhost.ProjectVarsName: "TOKEN"})
}

// newGuestChats is the chats of a VM that was handed TOKEN, whose agents tell its first value. The controller names no
// project to it, and it keeps no variable of its own.
func newGuestChats(t *testing.T) *continuing {
	t.Helper()
	c := newContinuing(t)
	c.store = projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}
	c.sup.opts.ProjectVars = c.store
	tokenHanded(t, routedValue)
	return c
}

func (c *continuing) guestCreate() terminalproto.Create {
	in := c.create()
	in.Vars, in.VarNames = "", ""
	return in
}

func envOf(env []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(e string) bool { return !strings.HasPrefix(e, name+"=") })
}

func TestAChatInAVMGetsItsProjectsVarsAndHidesThem(t *testing.T) {
	logged := chatLogged(t)
	t.Setenv("TOKEN", "the guest's own")
	c := newGuestChats(t)
	if _, err := c.open("request-vars-000001", swapSession, c.guestCreate(), true); err != nil {
		t.Fatal(err)
	}
	got := c.starts[0]
	if !slices.Equal(envOf(got.BaseEnv, "TOKEN"), []string{"TOKEN=" + routedValue}) || !slices.Equal(envOf(got.BaseEnv, "A_KEY"), []string{"A_KEY=the-machines-own"}) || len(envOf(got.BaseEnv, vmhost.ProjectVarsName)) != 0 {
		t.Errorf("the agent was given %q, %q, %q", envOf(got.BaseEnv, "TOKEN"), envOf(got.BaseEnv, "A_KEY"), envOf(got.BaseEnv, vmhost.ProjectVarsName))
	}
	if !slices.Contains(got.Agent.EnvAllowlist, "TOKEN") || !slices.Contains(got.Agent.EnvAllowlist, "A_KEY") {
		t.Errorf("the agent may see %q", got.Agent.EnvAllowlist)
	}
	if text := c.sup.sessions[swapSession].hide.text(routedValue + " and more"); text != "[hidden: TOKEN] and more" {
		t.Errorf("hidden in its text as %q", text)
	}
	noValueIn(t, c.home, c.layout, filepath.Dir(c.store.Dir))
	if strings.Contains(logged.String(), varsMarker) {
		t.Error("logged:", logged)
	}
}

// Each way that a chat in a VM is started again. The first value is the one its agent tells of.
func TestAChatInAVMTellsNoOldValue(t *testing.T) {
	const (
		conversation = "ses_fake000000000000000000000001"
		raw          = "the token was " + routedValue
		hidden       = "the token was [hidden: TOKEN]"
	)
	// boot is the VM woken again, handed what its project has now.
	boot := func(t *testing.T, c *continuing, value string) {
		if value == "" {
			guestHanded(t, map[string]string{"A_KEY": "the-machines-own"})
		} else {
			tokenHanded(t, value)
		}
		c.restart(t)
	}
	for _, tc := range []struct {
		name   string
		before func(*testing.T, *continuing)
		want   string // "" for left out, and said so
	}{
		{"continued in the same boot", func(t *testing.T, c *continuing) { c.chat(t, "session-first-00001", "", false) }, hidden},
		{"after a restart of the VM's reet", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			c.restart(t)
		}, ""},
		{"woken with another value", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			boot(t, c, varsMarker+"-replaced")
		}, ""},
		{"woken with none", func(t *testing.T, c *continuing) {
			c.chat(t, "session-first-00001", "", false)
			boot(t, c, "")
		}, ""},
		{"started with none, and woken with some", func(t *testing.T, c *continuing) {
			guestHanded(t, map[string]string{})
			c.chat(t, "session-first-00001", "", false)
			boot(t, c, varsMarker+"-replaced")
		}, raw},
		{"in a VM that never had any", func(t *testing.T, c *continuing) {
			guestHanded(t, map[string]string{})
		}, raw},
		{"with none, and a terminal there was given some before the VM was woken", func(t *testing.T, c *continuing) {
			guestHanded(t, map[string]string{})
			c.chat(t, "session-first-00001", "", false)
			tokenHanded(t, routedValue)
			in := terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Dir: c.home, Resume: true}
			if _, err := c.sup.createTerminal(t.Context(), newFakeShells(), "request-terminal-1", "session-terminal-01", in); err != nil {
				t.Fatal(err)
			}
			boot(t, c, varsMarker+"-replaced")
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newGuestChats(t)
			tc.before(t, c)
			if text, told := c.chat(t, "session-last-000001", conversation, false); text != tc.want || told != (tc.want == "") {
				t.Errorf("sent %q, want %q; said to be left out: %v", text, tc.want, told)
			}
			noValueIn(t, c.home, c.layout, filepath.Dir(c.store.Dir))
		})
	}
}

// Brought back by the guest's reet, switched and reconnected: each start has today's value, and hides it.
func TestAChatInAVMStartedAgainHasItsVars(t *testing.T) {
	c := newGuestChats(t)
	hides := func(what, value string) {
		t.Helper()
		if got := envOf(c.starts[len(c.starts)-1].BaseEnv, "TOKEN"); !slices.Equal(got, []string{"TOKEN=" + value}) {
			t.Errorf("%s: given %q", what, got)
		}
		if text := c.sup.sessions[swapSession].hide.text(value); text != "[hidden: TOKEN]" {
			t.Errorf("%s: hidden as %q", what, text)
		}
	}
	if _, err := c.open("request-vars-000001", swapSession, c.guestCreate(), true); err != nil {
		t.Fatal(err)
	}
	tokenHanded(t, varsMarker+"-second")
	c.restart(t)
	c.sup.resumePersisted(c.sup.queueChats())
	if len(c.starts) != 2 {
		t.Fatal("not restored")
	}
	hides("restored", varsMarker+"-second")

	shells := newFakeShells()
	sw := &agentSwitch{chats: c.chatHost, shells: shells}
	if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, toTerminal(c.home)); err != nil {
		t.Fatal(err)
	}
	if _, err := sw.swap(t.Context(), "request-swap-000002", swapSession, toChat(c.home)); err != nil {
		t.Fatal(err)
	}
	hides("switched there and back", varsMarker+"-second")

	if _, err := c.end(swapSession); err != nil {
		t.Fatal(err)
	}
	in := terminalproto.ChatReattach{Tool: "opencode", Dir: c.home, ACPSessionID: swapACP, Title: "Chat", Trust: true}
	if _, err := c.reattach("request-vars-000002", swapSession, in); err != nil {
		t.Fatal(err)
	}
	hides("reconnected", varsMarker+"-second")
	noValueIn(t, c.home, c.layout, filepath.Dir(c.store.Dir))
}

// Refused, by name, before anything is stopped or started.
func TestAChatInAVMWithoutItsVarsIsNotStarted(t *testing.T) {
	c := newGuestChats(t)
	if _, err := c.open("request-vars-000001", swapSession, c.guestCreate(), true); err != nil {
		t.Fatal(err)
	}
	guestHanded(t, map[string]string{vmhost.ProjectVarsName: "TOKEN"})
	shells := newFakeShells()
	var refused terminalhost.ProjectVarsError
	if _, err := (&agentSwitch{chats: c.chatHost, shells: shells}).swap(t.Context(), "request-swap-000001", swapSession, toTerminal(c.home)); !errors.As(err, &refused) || len(shells.creates) != 0 {
		t.Error("a switch:", err)
	}
	if s, ok := c.snapshot(swapSession); !ok || s.State != terminalproto.Running {
		t.Errorf("the chat is %+v", s)
	}
	_, err := c.open("request-vars-000002", "session-other-00001", c.guestCreate(), true)
	if !errors.As(err, &refused) || !strings.Contains(chatResult(err).Detail, "TOKEN") || len(c.starts) != 1 {
		t.Error("a new chat:", err)
	}
	// One that reet sets for the agent itself would not be seen.
	guestHanded(t, map[string]string{"DISABLE_TELEMETRY": varsMarker, vmhost.ProjectVarsName: "DISABLE_TELEMETRY"})
	in := c.guestCreate()
	in.Tool = "claude"
	if _, err := c.open("request-vars-000003", "session-other-00002", in, true); !errors.As(err, &refused) || !strings.Contains(err.Error(), "DISABLE_TELEMETRY") || strings.Contains(err.Error(), varsMarker) {
		t.Error("a name of the agent's:", err)
	}
}

// Without it, the next reet in this VM would show what it can no longer hide.
func TestAVMThatCannotNoteThatItWasGivenVarsStartsNone(t *testing.T) {
	c := newGuestChats(t)
	blocked := filepath.Join(t.TempDir(), "a file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.sup.opts.ProjectVars = projectvars.Store{Dir: filepath.Join(blocked, "project-variables")}
	if err := c.sup.opts.ProjectVars.Remember(); err == nil {
		t.Fatal("noted all the same")
	}
	if _, err := c.open("request-vars-000001", swapSession, c.guestCreate(), true); !errors.Is(err, errWithoutVarsNotSaved) || len(c.starts) != 0 {
		t.Error("a chat:", err)
	}
	shells := newFakeShells()
	if _, err := c.sup.createTerminal(t.Context(), shells, "request-terminal-1", "session-terminal-01", terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30}); !errors.Is(err, errWithoutVarsNotSaved) || len(shells.creates) != 0 {
		t.Error("a terminal:", err)
	}
}

// varsComing makes this machine a VM whose host said that it would hand it variables, and which says that they are still
// coming. arrive hands it TOKEN.
func varsComing(t *testing.T) (arrive func()) {
	t.Helper()
	tokenHanded(t, routedValue)
	dir := t.TempDir()
	port, file := filepath.Join(dir, "reet.2"), filepath.Join(dir, "signins.json")
	b, err := json.Marshal(map[string]string{"TOKEN": routedValue, vmhost.ProjectVarsName: "TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.WriteFile(port, nil, 0o600), os.WriteFile(filepath.Join(dir, "systemctl"), []byte("#!/bin/sh\necho 1\n"), 0o700)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	terminalhost.GuestPathsForTest(file, port)
	vmhost.VarsPort = port
	return func() {
		if err := errors.Join(os.WriteFile(file+".new", b, 0o600), os.Rename(file+".new", file)); err != nil {
			t.Error(err)
		}
	}
}

// The VM is started again and its reet brings a chat back before the VM has been handed anything.
func TestAChatBroughtBackAsItsVMStartsWaitsForItsVars(t *testing.T) {
	c := newGuestChats(t)
	if _, err := c.open("request-vars-000001", swapSession, c.guestCreate(), true); err != nil {
		t.Fatal(err)
	}
	arrive := varsComing(t)
	c.restart(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.sup.resumePersisted(c.sup.queueChats())
	}()
	select {
	case <-done:
		t.Error("it did not wait")
	case <-time.After(time.Second):
	}
	c.sup.mu.Lock()
	if !c.sup.sessions[swapSession].queued {
		t.Error("the wait takes from the minute that its start has")
	}
	c.sup.mu.Unlock()
	arrive()
	<-done
	if len(c.starts) != 2 || !slices.Equal(envOf(c.starts[1].BaseEnv, "TOKEN"), []string{"TOKEN=" + routedValue}) {
		t.Fatalf("started %d times", len(c.starts))
	}
}

// Reconnecting cannot help there, and only one that has gone can have been removed.
func TestAChatInAVMNotBroughtBackIsNotSaidToWantReconnecting(t *testing.T) {
	c := newGuestChats(t)
	if _, err := c.open("request-vars-000001", swapSession, c.guestCreate(), true); err != nil {
		t.Fatal(err)
	}
	guestHanded(t, map[string]string{vmhost.ProjectVarsName: "TOKEN"})
	c.restart(t)
	c.sup.resumePersisted(c.sup.queueChats())
	notices := c.out.events("notice")
	if len(notices) != 1 || !strings.Contains(notices[0].Text, "Stop the microVM and then start it on Machines in reet, which offers that after about five minutes.") || strings.Contains(notices[0].Text, "removed on purpose") {
		t.Errorf("%+v", notices)
	}
}

// What it is started with has to be known, to be hidden from then on. One started already is still answered for.
func TestATerminalWhoseVarsCannotBeReadIsNotStarted(t *testing.T) {
	c := newGuestChats(t)
	guestHanded(t, map[string]string{vmhost.ProjectVarsName: "TOKEN"})
	shells := newFakeShells()
	in := terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30}
	var refused terminalhost.ProjectVarsError
	if _, err := c.sup.createTerminal(t.Context(), shells, "request-terminal-1", "session-terminal-01", in); !errors.As(err, &refused) || len(shells.creates) != 0 {
		t.Errorf("%v, started %d", err, len(shells.creates))
	}
	shells.sessions["session-terminal-01"] = terminalhost.ManagedSession{ID: "session-terminal-01"}
	// The stand-in answers any second request for a session with a conflict: here, that it was asked.
	if _, err := c.sup.createTerminal(t.Context(), shells, "request-terminal-1", "session-terminal-01", in); !errors.Is(err, terminalhost.ErrOperationConflict) {
		t.Errorf("one made again: %v", err)
	}
}

// waitedFor returns once a session waits for what its VM is handed: it has asked, twice, whether that still comes.
func waitedFor(t *testing.T) {
	t.Helper()
	dir, _, _ := strings.Cut(os.Getenv("PATH"), string(os.PathListSeparator)) // varsComing's
	asked := filepath.Join(dir, "asked")
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte("#!/bin/sh\necho 1 | tee -a '"+asked+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if b, _ := os.ReadFile(asked); len(b) >= 4 {
			return
		}
		if time.Now().After(end) {
			t.Fatal("nothing waits for the hand-over")
		}
	}
}

// The wait can take minutes. What the machine's owner turns off meanwhile holds for the session that waits.
func TestASettingTurnedOffDuringTheWaitForAVMsVarsRefusesTheStart(t *testing.T) {
	refuses, allows := func() error { return errors.New("no") }, func() error { return nil }
	for _, tc := range []struct {
		name string
		off  func(consent, yolo, host *atomic.Pointer[func() error], locked *atomic.Bool)
		want error
	}{
		{"terminal access", func(consent, _, _ *atomic.Pointer[func() error], _ *atomic.Bool) { consent.Store(&refuses) }, terminalhost.ErrTerminalDisabled},
		{"YOLO", func(_, yolo, _ *atomic.Pointer[func() error], _ *atomic.Bool) { yolo.Store(&refuses) }, terminalhost.ErrYoloRefused},
		{"VMs only", func(_, _, host *atomic.Pointer[func() error], _ *atomic.Bool) { host.Store(&refuses) }, terminalhost.ErrVMOnly},
		{"the lock", func(_, _, _ *atomic.Pointer[func() error], locked *atomic.Bool) { locked.Store(true) }, terminalhost.ErrLocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newGuestChats(t)
			var consent, yolo, host atomic.Pointer[func() error]
			var locked atomic.Bool
			for _, p := range []*atomic.Pointer[func() error]{&consent, &yolo, &host} {
				p.Store(&allows)
			}
			c.sup.opts.Consent = func() error { return (*consent.Load())() }
			c.sup.opts.YoloConsent = func() error { return (*yolo.Load())() }
			c.sup.opts.HostAgents = func() error { return (*host.Load())() }
			c.sup.opts.Locked = locked.Load
			arrive := varsComing(t)
			in := c.guestCreate()
			in.Yolo = true
			opened := make(chan error, 1)
			go func() {
				_, err := c.open("request-vars-000001", swapSession, in, true)
				opened <- err
			}()
			waitedFor(t)
			tc.off(&consent, &yolo, &host, &locked)
			arrive()
			if err := <-opened; !errors.Is(err, tc.want) || len(c.starts) != 0 {
				t.Fatalf("%v, started %d; want %v", err, len(c.starts), tc.want)
			}
		})
	}
}

// An install of the agent's program waits for the starts that hold its gate, and must not wait for a VM's hand-over too.
func TestATerminalThatWaitsForAVMsVarsHoldsUpNoInstall(t *testing.T) {
	var off atomic.Bool
	opts, root := realTmux(t, "#!/bin/sh\nexec sleep 600\n")
	opts.ProjectVars = projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}
	opts.Consent = func() error {
		if off.Load() {
			return errors.New("no")
		}
		return nil
	}
	arrive := varsComing(t)
	sup, out := newChatSupervisor(t.Context(), opts), &sent{}
	headers := http.Header{terminalproto.FeatureHeader: {swapFeatures()}}
	handle, cleanup := FactoryWithChats(opts, &ChatSupervisor{s: sup})(t.Context(), http.DefaultClient, headers, 1, out.send)
	t.Cleanup(cleanup)
	const request = "request-open-000001"
	if err := handle(t.Context(), terminalproto.Message{Version: terminalproto.Version, Generation: 1, RequestID: request, SessionID: swapSession,
		Body: &terminalproto.Create{Title: "Terminal", Cols: 100, Rows: 30, Tool: "opencode", Dir: root}}); err != nil {
		t.Fatal(err)
	}
	waitedFor(t)
	if softwareGate.TryAcquire(softwareGateTokens) {
		softwareGate.Release(softwareGateTokens)
	} else {
		t.Error("the gate is held while it waits")
	}
	off.Store(true)
	arrive()
	body := out.waitFor(t, func(m terminalproto.Message) bool { return m.RequestID == request }).Body
	if got, ok := body.(terminalproto.Result); !ok || got.Code != result(terminalhost.ErrTerminalDisabled).Code {
		t.Fatalf("answered %+v", body)
	}
}

// The controller names the project's variables as they are listed now. One that the VM started without refuses the
// session with what to do, and one that it has and that is no longer listed does not.
func TestASessionInAVMNeedsEachVarThatIsListed(t *testing.T) {
	c := newGuestChats(t)
	in := c.guestCreate()
	in.Vars, in.VarNames = varsProject, "TOKEN"
	if _, err := c.open("request-vars-000001", swapSession, in, true); err != nil {
		t.Fatal(err)
	}
	if got := envOf(c.starts[0].BaseEnv, "TOKEN"); !slices.Equal(got, []string{"TOKEN=" + routedValue}) {
		t.Errorf("given %q", got)
	}
	const want = "reet could not give this session the variables of project " + varsProject + ". The machine that hosts this microVM did not hand it ADDED. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."
	in.VarNames = "ADDED,TOKEN"
	if _, err := c.open("request-vars-000002", "session-other-00001", in, true); chatResult(err).Detail != want {
		t.Error("a new chat:", err)
	}
	shells := newFakeShells()
	sw := &agentSwitch{chats: c.chatHost, shells: shells}
	swap := toTerminal(c.home)
	swap.Vars, swap.VarNames = varsProject, "ADDED,TOKEN"
	if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, swap); chatResult(err).Detail != want || len(shells.creates) != 0 {
		t.Error("a switch:", err)
	}
	if _, err := c.sup.createTerminal(t.Context(), shells, "request-vars-000003", "session-other-00002", in); chatResult(err).Detail != want || len(shells.creates) != 0 {
		t.Error("a terminal:", err)
	}
	// Started again since, without TOKEN and with ADDED: what the chat was recorded with does not matter.
	guestHanded(t, map[string]string{"ADDED": varsMarker, vmhost.ProjectVarsName: "ADDED"})
	c.restart(t)
	c.sup.resumePersisted(c.sup.queueChats())
	if len(c.starts) != 2 || len(envOf(c.starts[1].BaseEnv, "ADDED")) != 1 {
		t.Fatalf("not restored with what the VM has now: %d starts", len(c.starts))
	}
	if _, err := c.end(swapSession); err != nil {
		t.Fatal(err)
	}
	again := terminalproto.ChatReattach{Tool: "opencode", Dir: c.home, ACPSessionID: swapACP, Title: "Chat", Trust: true, Vars: varsProject, VarNames: "ADDED,TOKEN"}
	if _, err := c.reattach("request-vars-000004", swapSession, again); !strings.Contains(chatResult(err).Detail, "did not hand it TOKEN.") {
		t.Error("a reconnect:", err)
	}
	again.VarNames = "ADDED"
	if _, err := c.reattach("request-vars-000005", swapSession, again); err != nil {
		t.Error("a reconnect with what it has:", err)
	}
	noValueIn(t, c.home, c.layout, filepath.Dir(c.store.Dir))
}
