package terminalbroker

import (
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func yoloCreate() terminalproto.Create {
	return terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Prompt: "fix the tests", Yolo: true}
}

func TestCheckCreateRefusesWhatCreateRefuses(t *testing.T) {
	yoloOn := func(f *launchPeer) {
		if err := f.st.SetSetting("terminal_allow_yolo", "1"); err != nil {
			t.Fatal(err)
		}
	}
	missing := worktreeCreate()
	missing.Tool = "codex"
	for name, tc := range map[string]struct {
		edit func(*launchPeer)
		in   terminalproto.Create
		want error
	}{
		"YOLO off for the account":        {func(*launchPeer) {}, yoloCreate(), ErrYoloNotAllowed},
		"YOLO refused by the machine":     {yoloOn, yoloCreate(), ErrYoloRefused},
		"agent missing":                   {func(*launchPeer) {}, terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "codex"}, ErrToolNotInstalled},
		"worktree unsupported":            {func(*launchPeer) {}, worktreeCreate(), ErrWorktreeUnsupported},
		"worktree before a missing agent": {func(*launchPeer) {}, missing, ErrWorktreeUnsupported},
		"no agent reet starts":            {func(*launchPeer) {}, terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "pi"}, ErrToolUnavailable},
		"offline": {func(f *launchPeer) {
			p, err := f.b.peer(f.uid, f.agent, false)
			if err != nil {
				t.Fatal(err)
			}
			p.Close()
		}, worktreeCreate(), ErrOffline},
	} {
		t.Run(name, func(t *testing.T) {
			f := launchFixture(t, launchCapabilities("claude"))
			tc.edit(f)
			request := ID()
			if err := f.b.CheckCreate(f.uid, f.agent, request, tc.in); !errors.Is(err, tc.want) {
				t.Errorf("the check: %v, want %v", err, tc.want)
			}
			if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, tc.in); !errors.Is(err, tc.want) {
				t.Errorf("the create: %v, want %v", err, tc.want)
			}
			if _, err := f.st.TerminalOperationFor(f.uid, f.agent, "create", request); !errors.Is(err, store.ErrRemoteNotFound) {
				t.Errorf("a refused request was recorded: %v", err)
			}
		})
	}
}

// A create the check passes is still only checked: nothing is reserved or sent. One already recorded passes whatever
// was switched off since, as its resend does, because the agent may be running.
func TestCheckCreateReservesNothingAndPassesARecordedRequest(t *testing.T) {
	caps := launchCapabilities("claude")
	caps.AgentsV2, caps.Yolo = true, true
	f := launchFixture(t, caps)
	if err := f.st.SetSetting("terminal_allow_yolo", "1"); err != nil {
		t.Fatal(err)
	}
	request := ID()
	if err := f.b.CheckCreate(f.uid, f.agent, request, yoloCreate()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.TerminalOperationFor(f.uid, f.agent, "create", request); !errors.Is(err, store.ErrRemoteNotFound) || len(f.sent()) != 0 {
		t.Fatal("the check recorded or sent something", err, f.sent())
	}
	first, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, yoloCreate())
	if err != nil || !started {
		t.Fatal(first, started, err)
	}
	if err := f.st.SetSetting("terminal_allow_yolo", "0"); err != nil {
		t.Fatal(err)
	}
	record, err := f.st.RemoteCapabilitiesFor(f.uid, f.agent)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.UpdateRemoteCapabilitiesFor(f.uid, f.agent, record.InstanceID, record.Generation, legacyCapabilities()); err != nil {
		t.Fatal(err)
	}
	if err := f.b.CheckCreate(f.uid, f.agent, request, yoloCreate()); err != nil {
		t.Error("a recorded request was refused", err)
	}
	if err := f.b.CheckCreate(f.uid, f.agent, ID(), yoloCreate()); !errors.Is(err, ErrYoloNotAllowed) {
		t.Error("a new request was not refused", err)
	}
}

func TestCheckLaunchNeedsNoMachine(t *testing.T) {
	f := launchFixture(t, launchCapabilities("claude"))
	p, err := f.b.peer(f.uid, f.agent, false)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	chat := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "copilot", Structured: true}
	word, relative := worktreeCreate(), worktreeCreate()
	word.Prompt, relative.Dir = "update", "site"
	for name, tc := range map[string]struct {
		in   terminalproto.Create
		want error
	}{
		"no agent reet starts":     {terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "pi"}, ErrToolUnavailable},
		"an agent without a chat":  {chat, ErrNoChatForTool},
		"a malformed launch":       {relative, terminalproto.ErrInvalid},
		"a one-word prompt":        {word, ErrPromptUnsupported},
		"YOLO off for the account": {yoloCreate(), ErrYoloNotAllowed},
		"a good launch":            {worktreeCreate(), nil},
	} {
		if err := f.b.CheckLaunch(tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if err := f.st.SetSetting("terminal_allow_yolo", "1"); err != nil {
		t.Fatal(err)
	}
	if err := f.b.CheckLaunch(yoloCreate()); err != nil {
		t.Error("YOLO the account allows:", err)
	}
}
