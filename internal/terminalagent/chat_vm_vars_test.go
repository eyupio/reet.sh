//go:build linux || darwin

package terminalagent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
		t.Skip("noted all the same")
	}
	if _, err := c.open("request-vars-000001", swapSession, c.guestCreate(), true); !errors.Is(err, errWithoutVarsNotSaved) || len(c.starts) != 0 {
		t.Error("a chat:", err)
	}
	shells := newFakeShells()
	if _, err := c.sup.createTerminal(t.Context(), shells, "request-terminal-1", "session-terminal-01", terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30}); !errors.Is(err, errWithoutVarsNotSaved) || len(shells.creates) != 0 {
		t.Error("a terminal:", err)
	}
}
