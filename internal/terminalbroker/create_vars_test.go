package terminalbroker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// varsLaunch is a machine that keeps variables, serves saying whether it gives them to a start, and that has the project
// Site, with one, in /srv/site.
func varsLaunch(t *testing.T, serves bool) (*launchPeer, store.FolderProject) {
	t.Helper()
	caps := launchCapabilities("claude")
	caps.ShellDir, caps.DeskShell, caps.ProjectVars, caps.ProjectVarsStart = true, true, true, serves
	f := launchFixture(t, caps)
	site, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/srv/site", Name: "Site"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: site.ID, Host: f.agent, Name: "TOKEN", Real: true, SetAt: 1}); err != nil {
		t.Fatal(err)
	}
	return f, site
}

func TestATerminalInAProjectIsSentItsVars(t *testing.T) {
	f, site := varsLaunch(t, true)
	// Named only where they are live and on this machine.
	for _, v := range []store.ProjectVariable{{Host: f.agent, Name: "DATABASE_URL"}, {Host: f.agent, Name: "GONE"}, {Host: "elsewhere", Name: "THERE"}} {
		v.ProjectID, v.Real, v.SetAt = site.ID, true, 1
		if err := f.st.SaveProjectVariableFor(f.uid, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.st.RemovingProjectVariablesFor(f.uid, site.ID, f.agent, "GONE"); err != nil {
		t.Fatal(err)
	}
	agent := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/site"}
	inProject := agent
	inProject.ProjectID = site.ID
	forged := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/other", Vars: site.ID, VarNames: "TOKEN"}
	for i, c := range []struct {
		what string
		in   terminalproto.Create
		want string
	}{
		{"an agent", inProject, site.ID},
		{"an agent whose start names no project", agent, site.ID},
		{"a plain terminal", terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24, Dir: "/srv/site/docs"}, site.ID},
		{"a desk's shell", terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24, Desk: terminalproto.DeskRef{Pane: ID(), Dir: "/srv/site"}}, site.ID},
		{"somewhere else", terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24, Dir: "/srv"}, ""},
		{"home", terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}, ""},
		{"a caller that names a project itself", forged, ""},
	} {
		if _, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, ID(), c.in); err != nil || !started {
			t.Fatal(c.what, started, err)
		}
		names := ""
		if c.want != "" {
			names = "DATABASE_URL,TOKEN"
		}
		if sent := f.sent(); len(sent) != i+1 || sent[i].Vars != c.want || sent[i].VarNames != names || sent[i].ProjectID != "" {
			t.Errorf("%s: sent %+v, want %q", c.what, sent[len(sent)-1], c.want)
		}
	}
}

// The same request is the same one whatever became of the project's variables since.
func TestARepeatedStartKeepsItsVars(t *testing.T) {
	f, site := varsLaunch(t, true)
	in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/site"}
	with, without := ID(), ID()
	first, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, with, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.ForgetProjectVariableFor(f.uid, site.ID, f.agent, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if again, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, with, in); err != nil || started || again.ID != first.ID {
		t.Error("with them, once they went:", again.ID, started, err)
	}
	if first, _, err = f.b.CreateSession(t.Context(), f.uid, f.agent, without, in); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: site.ID, Host: f.agent, Name: "TOKEN", Real: true, SetAt: 2}); err != nil {
		t.Fatal(err)
	}
	if again, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, without, in); err != nil || started || again.ID != first.ID {
		t.Error("without, once there were some:", again.ID, started, err)
	}
	if sent := f.sent(); len(sent) != 2 {
		t.Errorf("sent %+v", sent)
	}
}

// Refused, never sent without them: the machine would start it and say nothing.
func TestAMachineTooOldForVarsIsNotAsked(t *testing.T) {
	f, _ := varsLaunch(t, false)
	want := "fixture's reet is too old to give this session Site's variables. Update it."
	for _, in := range []terminalproto.Create{
		{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/site"},
		{Title: "Shell", Cols: 80, Rows: 24, Dir: "/srv/site"},
	} {
		request := ID()
		_, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in)
		var refused *ProjectVarsError
		if !errors.As(err, &refused) || refused.Sentence != want {
			t.Errorf("%s: %v", in.Title, err)
		}
		if err := f.b.CheckCreate(f.uid, f.agent, request, in); !errors.As(err, &refused) {
			t.Errorf("%s, only checked: %v", in.Title, err)
		}
		if _, err := f.st.TerminalOperationFor(f.uid, f.agent, "create", request); !errors.Is(err, store.ErrRemoteNotFound) {
			t.Errorf("%s was recorded: %v", in.Title, err)
		}
	}
	if sent := f.sent(); len(sent) != 0 {
		t.Errorf("sent %+v", sent)
	}
	if _, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, ID(), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24, Dir: "/srv"}); err != nil || !started {
		t.Error("a terminal with none:", started, err)
	}
}

// The machine knows a project's id only, so its sentence is given the name, now and when the start is asked for again.
func TestAMachineThatCannotGiveVarsIsQuoted(t *testing.T) {
	f, site := varsLaunch(t, true)
	in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/site"}
	for want, reply := range map[string]terminalproto.Result{
		"reet could not give this session the variables of project Site. Add it again.": {Code: terminalproto.ACPUnavailable, Detail: "reet could not give this session the variables of project " + site.ID + ". Add it again."},
	} {
		f.reply = func(terminalproto.Create) terminalproto.Body { return reply }
		request := ID()
		for _, what := range []string{"at once", "asked again"} {
			_, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in)
			var refused *ProjectVarsError
			if started || !errors.As(err, &refused) || refused.Sentence != want {
				t.Errorf("%s: %v, %v; want %q", what, started, err, want)
			}
		}
	}
	// A refusal of something else keeps its own words: a machine that agreed to give them is not too old to.
	f.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
	}
	var vars *ProjectVarsError
	if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, ID(), in); err == nil || errors.As(err, &vars) {
		t.Error("an option refused:", err)
	}
	f.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "This machine is set to VM only."}
	}
	var own *ACPUnavailableError
	if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, ID(), in); !errors.As(err, &own) {
		t.Error("a machine for VMs only:", err)
	}
}

// What a machine has still to delete goes before a start of the project there, and a start waits for no other project's.
func TestAStartWaitsForItsProjectsRemovedVars(t *testing.T) {
	f, site := varsLaunch(t, true)
	if err := f.st.RemovingProjectVariablesFor(f.uid, site.ID, f.agent, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	var asked []string
	var fails error
	f.b.OnProjectStart(func(_ context.Context, uid int64, projectID, agent string) error {
		if uid != f.uid || agent != f.agent {
			t.Error("asked of another machine", uid, agent)
		}
		asked = append(asked, projectID)
		return fails
	})
	in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/site"}
	fails = errors.New("still there")
	request := ID()
	if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in); !errors.Is(err, fails) || len(f.sent()) != 0 {
		t.Error("a removal that failed:", err, f.sent())
	}
	if err := f.b.CheckCreate(f.uid, f.agent, request, in); err != nil || len(asked) != 1 {
		t.Error("a check asked for it:", err, asked)
	}
	fails = nil
	for range 2 {
		if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, ID(), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(asked, " "); got != site.ID+" "+site.ID {
		t.Errorf("asked %q, want it once for each start that was not on record", got)
	}
	if sent := f.sent(); len(sent) != 2 || sent[0].Vars != "" {
		t.Errorf("sent %+v", sent)
	}
}

// More than a machine keeps can be listed once it has lost some and been given others.
func TestAStartOfAProjectWithTooManyVarsSaysSo(t *testing.T) {
	f, site := varsLaunch(t, true)
	for i := range terminalproto.MaxProjectVars {
		if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: site.ID, Host: f.agent, Name: fmt.Sprintf("OTHER_%d", i), Real: true, SetAt: 1}); err != nil {
			t.Fatal(err)
		}
	}
	var refused *ProjectVarsError
	if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, ID(), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24, Dir: "/srv/site"}); !errors.As(err, &refused) || !strings.HasPrefix(refused.Sentence, "Site lists more than the 16 variables") || len(f.sent()) != 0 {
		t.Error(err, f.sent())
	}
}

// A start may wait while a variable is saved or removed, and gets what there is after the wait.
func TestAStartThatWaitedUsesWhatIsThereNow(t *testing.T) {
	in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/srv/site"}
	save := func(t *testing.T, f *launchPeer, id, name string) {
		if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: id, Host: f.agent, Name: name, Real: true, SetAt: 2}); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(t *testing.T, f *launchPeer, id string) {
		if err := errors.Join(f.st.RemovingProjectVariablesFor(f.uid, id, f.agent, ""), f.st.ForgetProjectVariableFor(f.uid, id, f.agent, "")); err != nil {
			t.Fatal(err)
		}
	}
	for what, c := range map[string]struct {
		before, during func(*testing.T, *launchPeer, string)
		names          string
	}{
		"the first saved":  {remove, func(t *testing.T, f *launchPeer, id string) { save(t, f, id, "TOKEN") }, "TOKEN"},
		"another saved":    {nil, func(t *testing.T, f *launchPeer, id string) { save(t, f, id, "OTHER") }, "OTHER,TOKEN"},
		"the last removed": {nil, remove, ""},
	} {
		t.Run(what, func(t *testing.T) {
			f, site := varsLaunch(t, true)
			if c.before != nil {
				c.before(t, f, site.ID)
			}
			f.b.OnProjectStart(func(context.Context, int64, string, string) error { c.during(t, f, site.ID); return nil })
			if _, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, ID(), in); err != nil || !started {
				t.Fatal(started, err)
			}
			id := site.ID
			if c.names == "" {
				id = ""
			}
			if sent := f.sent(); len(sent) != 1 || sent[0].Vars != id || sent[0].VarNames != c.names {
				t.Errorf("sent %+v, want %q", sent, c.names)
			}
		})
	}
	// The machine is judged again too: one that needed nothing of it before the wait may need it now.
	f, site := varsLaunch(t, false)
	remove(t, f, site.ID)
	f.b.OnProjectStart(func(context.Context, int64, string, string) error { save(t, f, site.ID, "TOKEN"); return nil })
	request := ID()
	var refused *ProjectVarsError
	if _, _, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in); !errors.As(err, &refused) || len(f.sent()) != 0 {
		t.Error("an older machine:", err, f.sent())
	}
	if _, err := f.st.TerminalOperationFor(f.uid, f.agent, "create", request); !errors.Is(err, store.ErrRemoteNotFound) {
		t.Error("it was recorded:", err)
	}
}
