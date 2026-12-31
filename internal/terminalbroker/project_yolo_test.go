package terminalbroker

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// yoloMachine is a machine that takes YOLO, keeps its sessions when it connects again and records what it is told.
type yoloMachine struct {
	t     *testing.T
	b     *Broker
	uid   int64
	agent string
	caps  terminalproto.Capabilities

	mu       sync.Mutex
	peer     *Peer
	sessions []terminalproto.SessionSnapshot
	told     []string
	working  bool
	// answer replaces a reply, nil for the usual one; false holds the reply back.
	answer func(terminalproto.Message) (terminalproto.Body, bool)
}

// yoloFixture connects a machine to an account that allows YOLO, with the project Site saved in /srv/site.
func yoloFixture(t *testing.T) (*yoloMachine, store.FolderProject) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := st.DefaultOwner()
	a, _, err := st.EnrollSyncAgent(uid, "yolo", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("terminal_allow_yolo", "1"); err != nil {
		t.Fatal(err)
	}
	m := &yoloMachine{t: t, b: New(st), uid: uid, agent: a.ID, caps: terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", HealthEnabled: true, TerminalEnabled: true, TerminalControl: true,
		Launch: true, Tools: []string{"opencode"}, Readiness: terminalproto.Ready, ACP: true, ACPHistory: true, ACPApproval: true, ACPModel: true, ACPLiveControls: true,
		Yolo: true, AgentsV2: true, With: true, SessionMode: true, ChatReattach: true, NativeView: true}}
	t.Cleanup(m.b.Close)
	m.connect(ID())
	site, err := st.CreateFolderProjectFor(uid, store.FolderProject{Host: a.ID, Dir: "/srv/site", Name: "Site"})
	if err != nil {
		t.Fatal(err)
	}
	return m, site
}

// connect is a new connection: from the same process with the same instance, or from a restarted one.
func (m *yoloMachine) connect(instance string) {
	m.t.Helper()
	record, err := m.b.st.BeginRemoteConnectionFor(m.uid, m.agent, instance, m.caps)
	if err != nil {
		m.t.Fatal(err)
	}
	var p *Peer
	p, err = m.b.Connect(m.uid, m.agent, record.Generation, true, func(_ context.Context, msg terminalproto.Message) error {
		data, err := terminalproto.Encode(msg)
		if err != nil {
			return err
		}
		if msg, err = terminalproto.Decode(data); err != nil {
			return err
		}
		reply, deliver := m.reply(msg)
		if !deliver {
			return nil
		}
		msg.Body = reply
		if data, err = terminalproto.Encode(msg); err != nil {
			return err
		}
		if msg, err = terminalproto.Decode(data); err != nil {
			return err
		}
		return p.Receive(msg)
	})
	if err != nil {
		m.t.Fatal(err)
	}
	if err := p.Synchronize(m.t.Context()); err != nil {
		m.t.Fatal(err)
	}
	m.peer = p
}

func (m *yoloMachine) reply(msg terminalproto.Message) (terminalproto.Body, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var body terminalproto.Body = terminalproto.Result{Code: terminalproto.OK}
	told := ""
	switch op := msg.Body.(type) {
	case *terminalproto.Reconcile:
		body = terminalproto.Reconcile{Complete: true, Sessions: append([]terminalproto.SessionSnapshot{}, m.sessions...)}
	case *terminalproto.Create:
		told = "create"
		changed := terminalproto.SessionChanged{State: terminalproto.Running}
		if op.Structured {
			changed.ACPSessionID = switchACPID
		}
		m.sessions = append(m.sessions, terminalproto.SessionSnapshot{ID: msg.SessionID, Title: op.Title, State: terminalproto.Running, ACPSessionID: changed.ACPSessionID})
		body = changed
	case *terminalproto.ACPMode:
		told = "ask"
		if op.Yolo {
			told = "yolo"
		}
	case *terminalproto.ACPPrompt:
		told = "prompt"
	case *terminalproto.ACPControl:
		answer := terminalproto.ACPControlResult{Controls: terminalproto.ACPControls{Working: m.working, Steering: true, Options: []terminalproto.ACPSetting{}}}
		if op.Action == "steer" {
			told, answer.Outcome = "steer", "injected"
		}
		body = answer
	case *terminalproto.SessionMode:
		told = "switch to " + op.To
		body = terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: op.ACPSessionID}
	case *terminalproto.ChatReattach:
		told = "reattach"
		body = terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: op.ACPSessionID}
	}
	if told != "" {
		m.told = append(m.told, told)
	}
	if m.answer != nil {
		if other, deliver := m.answer(msg); other != nil || !deliver {
			return other, deliver
		}
	}
	return body, true
}

func (m *yoloMachine) answers(answer func(terminalproto.Message) (terminalproto.Body, bool)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.answer = answer
}

// heard is what the machine was told since the last call, and forgets it.
func (m *yoloMachine) heard() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := strings.Join(m.told, ", ")
	m.told = nil
	return out
}

func (m *yoloMachine) chat(dir string) store.TerminalSession {
	m.t.Helper()
	s, err := m.b.Create(m.t.Context(), m.uid, m.agent, ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: dir, Yolo: true})
	if err != nil {
		m.t.Fatal(err)
	}
	if !s.Yolo {
		m.t.Fatalf("not on YOLO: %+v", s)
	}
	m.heard()
	return s
}

func (m *yoloMachine) row(session string) store.TerminalSession {
	m.t.Helper()
	return row(m.t, m.b, m.uid, session)
}

// notices is what the chat was told in the page.
func (m *yoloMachine) notices(session string) []string {
	events, _, _, cancel := m.b.SubscribeChat(m.uid, session)
	defer cancel()
	var out []string
	for _, e := range events {
		if e.Kind == "notice" {
			out = append(out, e.Text)
		}
	}
	return out
}

// settled is how the first queued message of the chat ended, once it has. One that was sent leaves the queue.
func (m *yoloMachine) settled(session string) store.TerminalQueuedMessage {
	m.t.Helper()
	var last store.TerminalQueuedMessage
	if !eventually(m.t, func() bool {
		m.b.stepChatQueue(m.uid, session)
		q, err := m.b.st.TerminalQueueFor(m.uid, session)
		if err != nil {
			return false
		}
		last = store.TerminalQueuedMessage{State: "sent"}
		if len(q) > 0 {
			last = q[0]
		}
		return last.State != "queued" && last.State != "sending"
	}) {
		m.t.Fatalf("still waiting: %+v", last)
	}
	return last
}

func (m *yoloMachine) enqueue(session, intent string) {
	m.t.Helper()
	id := ID()
	if err := m.b.st.EnqueueTerminalFor(m.uid, session, id, "carry on with it", nil); err != nil {
		m.t.Fatal(err)
	}
	if intent == "wait" {
		return
	}
	q, _ := m.b.st.TerminalQueueFor(m.uid, session)
	if err := m.b.st.ChangeTerminalQueueFor(m.uid, session, id, q[0].Revision, intent, "", false); err != nil {
		m.t.Fatal(err)
	}
}

func (m *yoloMachine) noYolo(p store.FolderProject, on bool) {
	m.t.Helper()
	p, err := m.b.st.FolderProjectFor(m.uid, p.ID)
	if err != nil {
		m.t.Fatal(err)
	}
	p.NoYolo = on
	if _, err := m.b.st.UpdateFolderProjectFor(m.uid, p, 0); err != nil {
		m.t.Fatal(err)
	}
}

// exec changes the account's database behind the store's back.
func (m *yoloMachine) exec(query string, args ...any) {
	m.t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(m.b.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		m.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		m.t.Fatal(err)
	}
}

// unreadable makes every read of the setting fail.
func (m *yoloMachine) unreadable() {
	m.t.Helper()
	m.exec(`ALTER TABLE folder_projects RENAME TO folder_projects_away`)
}

func wantRefusal(t *testing.T, err error, unread bool, sentence string) {
	t.Helper()
	var no *ProjectNoYoloError
	if !errors.As(err, &no) || no.Unread != unread || no.Sentence != sentence {
		t.Fatalf("got %#v (%v), want %q, unread %v", no, err, sentence, unread)
	}
}

func TestACreateOnYoloIsRefusedWhereAProjectForbidsIt(t *testing.T) {
	m, site := yoloFixture(t)
	create := func(request string, change func(*terminalproto.Create)) error {
		in := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "opencode", Dir: "/srv/other", Yolo: true}
		change(&in)
		_, err := m.b.Create(t.Context(), m.uid, m.agent, request, in)
		return err
	}
	earlier := ID()
	inSite := func(in *terminalproto.Create) { in.Dir = "/srv/site/web" }
	if err := create(earlier, inSite); err != nil {
		t.Fatal(err)
	}
	m.noYolo(site, true)
	m.heard()
	before, _ := m.b.st.TerminalSessionsFor(m.uid)

	start := "Site does not allow YOLO. Start on Ask me instead."
	wantRefusal(t, create(ID(), inSite), false, start)
	wantRefusal(t, create(ID(), func(in *terminalproto.Create) { in.ProjectID = site.ID }), false, start)
	for _, label := range []string{terminalproto.WithChange, terminalproto.WithReference} {
		wantRefusal(t, create(ID(), func(in *terminalproto.Create) {
			in.With = terminalproto.EncodeWith([]terminalproto.WithDir{{Dir: "/srv/more", Label: label}, {Dir: "/srv/site", Label: label}})
		}), false, "Site does not allow YOLO. Start on Ask me, or leave it out of this session.")
	}
	wantRefusal(t, m.b.CheckCreate(m.uid, m.agent, ID(), terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "opencode", Dir: "/srv/site", Yolo: true}), false, start)
	after, _ := m.b.st.TerminalSessionsFor(m.uid)
	if heard := m.heard(); heard != "" || len(after) != len(before) {
		t.Fatalf("a refused start told the machine %q and left %d sessions of %d", heard, len(after), len(before))
	}

	if err := create(earlier, inSite); err != nil {
		t.Fatal("a start already recorded lost its answer:", err)
	}
	if err := create(ID(), func(in *terminalproto.Create) { in.Dir, in.Yolo = "/srv/site", false }); err != nil {
		t.Fatal("Ask me was refused:", err)
	}
	if err := create(ID(), func(*terminalproto.Create) {}); err != nil {
		t.Fatal("another folder was refused:", err)
	}

	m.unreadable()
	wantRefusal(t, create(ID(), func(*terminalproto.Create) {}), true, "reet could not read whether this project allows YOLO, so nothing was started. Try again.")
	// Ask me passes the rule, and is stopped as whether the project has variables cannot be read either.
	var vars *ProjectVarsError
	if err := create(ID(), func(in *terminalproto.Create) { in.Yolo = false }); !errors.As(err, &vars) || vars.Sentence != "reet could not read whether this project has variables, so nothing was started. Try again." {
		t.Fatal("Ask me while projects could not be read:", err)
	}
}

func TestTurningYoloOnAsksTheProjectAndTurningItOffNeverDoes(t *testing.T) {
	m, site := yoloFixture(t)
	s := m.chat("/srv/site")
	m.noYolo(site, true)
	if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil); err != nil || m.heard() != "prompt" || !m.row(s.ID).Yolo {
		t.Fatal("a chat already on YOLO was not left to go on:", err)
	}
	if err := m.b.SetChatYolo(t.Context(), m.uid, s.ID, false); err != nil {
		t.Fatal(err)
	}
	m.heard()
	wantRefusal(t, m.b.SetChatYolo(t.Context(), m.uid, s.ID, true), false, "Site does not allow YOLO. This chat stays on Ask me.")
	if heard := m.heard(); heard != "" || m.row(s.ID).Yolo {
		t.Fatalf("a refused YOLO told the machine %q", heard)
	}
	m.noYolo(site, false)
	if err := m.b.SetChatYolo(t.Context(), m.uid, s.ID, true); err != nil {
		t.Fatal(err)
	}
	m.unreadable()
	if err := m.b.SetChatYolo(t.Context(), m.uid, s.ID, false); err != nil || m.row(s.ID).Yolo {
		t.Fatal("YOLO could not be turned off while the setting could not be read:", err)
	}
	wantRefusal(t, m.b.SetChatYolo(t.Context(), m.uid, s.ID, true), true, "reet could not read whether this project allows YOLO, so nothing was changed. Try again.")
}

// A chat with no create on record is judged by its own row, and one of another folder is left alone.
func TestAChatIsJudgedByItsOwnFolderAndProject(t *testing.T) {
	m, site := yoloFixture(t)
	s := m.chat("/srv/other")
	m.noYolo(site, true)
	m.exec(`UPDATE terminal_operations SET parameters='{' WHERE session_id=? AND kind='create'`, s.ID)
	if err := m.b.SetChatYolo(t.Context(), m.uid, s.ID, true); err != nil {
		t.Fatal(err)
	}
	m.exec(`UPDATE terminal_sessions SET project_id=? WHERE id=?`, site.ID, s.ID)
	wantRefusal(t, m.b.SetChatYolo(t.Context(), m.uid, s.ID, true), false, "Site does not allow YOLO. This chat stays on Ask me.")
}

func TestAChatOnYoloIsNotReconnectedWhereTheProjectForbidsIt(t *testing.T) {
	m, site := yoloFixture(t)
	s := m.chat("/srv/site")
	lose := func() {
		t.Helper()
		if err := m.b.st.ObserveTerminalStateFor(m.uid, m.agent, s.ID, m.peer.Generation, terminalproto.Lost, nil); err != nil {
			t.Fatal(err)
		}
	}
	m.connect(ID())
	lose()
	m.noYolo(site, true)
	wantRefusal(t, m.b.ReattachChat(t.Context(), m.uid, s.ID, false), false, "Site does not allow YOLO, and this chat was on it. Continue it on Ask me as a new session.")
	if heard := m.heard(); heard != "" || m.row(s.ID).State != terminalproto.Lost {
		t.Fatalf("a refused reconnect told the machine %q", heard)
	}
	m.noYolo(site, false)
	if err := m.b.ReattachChat(t.Context(), m.uid, s.ID, false); err != nil {
		t.Fatal(err)
	}
	// The reconnect asked, so this is a chat already on YOLO again.
	m.noYolo(site, true)
	m.heard()
	if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil); err != nil || !m.row(s.ID).Yolo {
		t.Fatal(err)
	}
	if heard := m.heard(); heard != "prompt" {
		t.Fatalf("told %q", heard)
	}
}

func TestASessionOnYoloIsNotMovedBetweenChatAndTerminalWhereTheProjectForbidsIt(t *testing.T) {
	m, site := yoloFixture(t)
	s := m.chat("/srv/site")
	m.connect(ID())
	m.noYolo(site, true)
	wantRefusal(t, m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeTerminal, false), false, "Site does not allow YOLO. Choose Ask me for this chat, then switch.")
	m.noYolo(site, false)
	if heard := m.heard(); heard != "" {
		t.Fatalf("a refused switch told the machine %q", heard)
	}
	if err := m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatal(err)
	}
	if m.row(s.ID).YoloRecheck {
		t.Fatal("the switch asked the project, and the session is still to be asked about")
	}
	m.heard()
	m.noYolo(site, true)
	wantRefusal(t, m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeChat, false), false, "Site does not allow YOLO. End this session, then continue it on Ask me.")
	if heard := m.heard(); heard != "" || m.row(s.ID).Structured {
		t.Fatalf("a refused switch told the machine %q", heard)
	}
}

const restartNotice = "reet restarted on this machine, and Site does not allow YOLO. This chat now asks you first."

// Whatever first starts a restored chat working, the machine hears Ask me before it.
func TestAChatRestoredOnYoloIsPutOnAskMeBeforeAnythingIsSent(t *testing.T) {
	for _, tc := range []struct {
		name, heard string
		do          func(m *yoloMachine, session string) error
	}{
		{"message", "ask, prompt", func(m *yoloMachine, session string) error {
			return m.b.PromptChat(t.Context(), m.uid, session, "carry on", nil)
		}},
		{"queued message", "ask, prompt", func(m *yoloMachine, session string) error {
			m.enqueue(session, "wait")
			if q := m.settled(session); q.State != "sent" {
				return errors.New(q.State + ": " + q.Note)
			}
			return nil
		}},
		{"message during a turn", "ask, steer", func(m *yoloMachine, session string) error {
			_, err := m.b.ChatControl(t.Context(), m.uid, session, terminalproto.ACPControl{Action: "steer", Text: "carry on"})
			return err
		}},
		{"terminal view", "ask", func(m *yoloMachine, session string) error {
			_, err := m.b.Ticket(m.uid, "login", session, Options{Cols: 80, Rows: 24, NativeView: true})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, site := yoloFixture(t)
			s := m.chat("/srv/site")
			m.noYolo(site, true)
			m.connect(ID())
			m.heard()
			if err := tc.do(m, s.ID); err != nil {
				t.Fatal(err)
			}
			if heard := m.heard(); heard != tc.heard {
				t.Fatalf("told %q, want %q", heard, tc.heard)
			}
			if got := m.row(s.ID); got.Yolo || got.YoloRecheck {
				t.Fatalf("row %+v", got)
			}
			if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "and again", nil); err != nil {
				t.Fatal(err)
			}
			if heard, notices := m.heard(), m.notices(s.ID); heard != "prompt" || !slices.Equal(notices, []string{restartNotice}) {
				t.Fatalf("then told %q, notices %q", heard, notices)
			}
		})
	}
}

// A ticket taken before the restart does not open the view past the check.
func TestTheTerminalViewIsCheckedAgainAsItOpens(t *testing.T) {
	m, site := yoloFixture(t)
	s := m.chat("/srv/site")
	ticket, err := m.b.Ticket(m.uid, "login", s.ID, Options{Cols: 80, Rows: 24, NativeView: true})
	if err != nil {
		t.Fatal(err)
	}
	m.noYolo(site, true)
	m.exec(`UPDATE terminal_sessions SET yolo_recheck=1`)
	m.answers(func(msg terminalproto.Message) (terminalproto.Body, bool) {
		switch msg.Body.(type) {
		case *terminalproto.ACPMode:
			return terminalproto.Result{Code: terminalproto.NotFound}, true
		case *terminalproto.Attach:
			t.Error("the view was attached")
		}
		return nil, true
	})
	err = m.b.Serve(t.Context(), m.uid, "login", ticket, nil, func() bool { return true }, false)
	wantRefusal(t, err, true, "Site does not allow YOLO, and reet could not turn it off in this chat, so the terminal view was not opened. Try again.")
}

func TestAChatStaysOnYoloWhenItsProjectAllowsItOrItsMachineDidNotRestart(t *testing.T) {
	m, site := yoloFixture(t)
	other, err := m.b.st.CreateFolderProjectFor(m.uid, store.FolderProject{Host: m.agent, Dir: "/srv/strict", Name: "Strict", NoYolo: true})
	if err != nil {
		t.Fatal(err)
	}
	s := m.chat("/srv/site")
	send := func(what string) {
		t.Helper()
		m.heard()
		if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil); err != nil {
			t.Fatal(what, err)
		}
		got := m.row(s.ID)
		if heard := m.heard(); heard != "prompt" || !got.Yolo || got.YoloRecheck || len(m.notices(s.ID)) != 0 {
			t.Fatalf("%s: told %q, row %+v", what, heard, got)
		}
	}
	m.connect(ID())
	send("another project forbids it")
	m.noYolo(other, false)
	m.connect(ID())
	send("no project forbids it")
	same := ID()
	m.connect(same)
	send("settled")
	m.noYolo(site, true)
	m.connect(same)
	send("the connection only dropped")

	m.noYolo(site, false)
	m.allowYolo("0")
	m.connect(same)
	send("Settings forbids it, and the connection only dropped")
}

// When YOLO cannot be settled nothing is sent, the chat stays marked and a queued message fails with the reason.
func TestNothingIsSentWhileARestoredChatCannotBePutOnAskMe(t *testing.T) {
	refuse := func(code terminalproto.ResultCode) func(*yoloMachine) {
		return func(m *yoloMachine) {
			m.answers(func(msg terminalproto.Message) (terminalproto.Body, bool) {
				if _, mode := msg.Body.(*terminalproto.ACPMode); mode {
					return terminalproto.Result{Code: code}, true
				}
				return nil, true
			})
		}
	}
	notOff := "Site does not allow YOLO, and reet could not turn it off in this chat, so your message was not sent. Try again."
	for _, tc := range []struct {
		name     string
		before   func(*yoloMachine)
		after    func(*yoloMachine)
		heard    string
		unread   bool
		sentence string
	}{
		{"unread", nil, (*yoloMachine).unreadable, "", true, "reet could not read whether this project allows YOLO, so your message was not sent. Try again."},
		{"refused", nil, refuse(terminalproto.Failed), "ask", true, notOff},
		{"lost reply", nil, func(m *yoloMachine) {
			m.answers(func(msg terminalproto.Message) (terminalproto.Body, bool) {
				_, mode := msg.Body.(*terminalproto.ACPMode)
				return nil, !mode
			})
		}, "ask", true, notOff},
		{"unsupported", func(m *yoloMachine) { m.caps.ACPApproval = false }, nil, "", false,
			"Site does not allow YOLO, and this chat cannot be put on Ask me while it runs, so your message was not sent. End the chat, then continue it on Ask me."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := chatCallTimeout
			chatCallTimeout = 300 * time.Millisecond
			t.Cleanup(func() { chatCallTimeout = old })
			m, site := yoloFixture(t)
			t.Cleanup(m.b.Close) // before the timeout goes back, which its queue still reads
			s := m.chat("/srv/site")
			m.noYolo(site, true)
			if tc.before != nil {
				tc.before(m)
			}
			m.connect(ID())
			if tc.after != nil {
				tc.after(m)
			}
			m.heard()
			wantRefusal(t, m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil), tc.unread, tc.sentence)
			_, err := m.b.ChatControl(t.Context(), m.uid, s.ID, terminalproto.ACPControl{Action: "steer", Text: "carry on"})
			wantRefusal(t, err, tc.unread, tc.sentence)
			_, err = m.b.Ticket(m.uid, "login", s.ID, Options{Cols: 80, Rows: 24, NativeView: true})
			wantRefusal(t, err, tc.unread, strings.Replace(tc.sentence, "your message was not sent", "the terminal view was not opened", 1))
			for _, working := range []bool{false, true} {
				m.mu.Lock()
				m.working = working
				m.mu.Unlock()
				intent := "wait"
				if working {
					intent = "send"
				}
				m.enqueue(s.ID, intent)
				q := m.settled(s.ID)
				if q.State != "failed" || q.Note != tc.sentence {
					t.Fatalf("working %v: queued message %s: %q", working, q.State, q.Note)
				}
				m.exec(`DELETE FROM terminal_chat_queue`)
			}
			for _, told := range strings.Split(m.heard(), ", ") {
				if told != tc.heard {
					t.Fatalf("told %q, want %q", told, tc.heard)
				}
			}
			if got := m.row(s.ID); !got.Yolo || !got.YoloRecheck || len(m.notices(s.ID)) != 0 {
				t.Fatalf("row %+v, notices %q", got, m.notices(s.ID))
			}
		})
	}
}

// A machine still opening the chat answers busy: a queued message keeps waiting, and a steer says that nothing went.
func TestAMessageWaitsWhileARestoredChatIsStillOpening(t *testing.T) {
	m, site := yoloFixture(t)
	s := m.chat("/srv/site")
	m.noYolo(site, true)
	m.connect(ID())
	opening := true
	m.answers(func(msg terminalproto.Message) (terminalproto.Body, bool) {
		if _, mode := msg.Body.(*terminalproto.ACPMode); mode && opening {
			return terminalproto.Result{Code: terminalproto.Conflict}, true
		}
		return nil, true
	})
	if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil); !errors.Is(err, ErrACPBusy) {
		t.Fatal(err)
	}
	_, err := m.b.ChatControl(t.Context(), m.uid, s.ID, terminalproto.ACPControl{Action: "steer", Text: "carry on"})
	wantRefusal(t, err, true, "reet is still opening this chat again, so your message was not sent. Try again.")
	m.enqueue(s.ID, "wait")
	m.b.stepChatQueue(m.uid, s.ID)
	if q, _ := m.b.st.TerminalQueueFor(m.uid, s.ID); len(q) != 1 || q[0].State != "queued" {
		t.Fatalf("queue %+v", q)
	}
	m.heard()
	m.mu.Lock()
	opening = false
	m.mu.Unlock()
	if q := m.settled(s.ID); q.State != "sent" {
		t.Fatalf("%s: %s", q.State, q.Note)
	}
	if heard := m.heard(); !strings.HasSuffix(heard, "ask, prompt") || strings.Count(heard, "prompt") != 1 {
		t.Fatalf("told %q", heard)
	}
}

// Two messages at once turn YOLO off once, and neither goes before it is off.
func TestTwoMessagesAtOnceSettleARestoredChatOnce(t *testing.T) {
	m, site := yoloFixture(t)
	s := m.chat("/srv/site")
	m.noYolo(site, true)
	m.connect(ID())
	m.heard()
	asked, release := make(chan struct{}, 2), make(chan struct{})
	send := m.peer.send
	m.peer.send = func(ctx context.Context, msg terminalproto.Message) error {
		if _, mode := msg.Body.(*terminalproto.ACPMode); mode {
			asked <- struct{}{}
			<-release
		}
		return send(ctx, msg)
	}
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- m.b.PromptChat(context.WithoutCancel(t.Context()), m.uid, s.ID, "carry on", nil) }()
	}
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("YOLO was not turned off")
	}
	select {
	case <-asked:
		t.Error("both turned YOLO off")
	case <-time.After(200 * time.Millisecond):
	}
	if heard := m.heard(); heard != "" {
		t.Errorf("told %q before YOLO was off", heard)
	}
	close(release)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if heard, notices := m.heard(), m.notices(s.ID); heard != "ask, prompt, prompt" || !slices.Equal(notices, []string{restartNotice}) {
		t.Fatalf("told %q, notices %q", heard, notices)
	}
}

// allowYolo saves the Allow YOLO setting.
func (m *yoloMachine) allowYolo(v string) {
	m.t.Helper()
	if err := m.b.st.SetSetting("terminal_allow_yolo", v); err != nil {
		m.t.Fatal(err)
	}
}

// unreadSetting makes only the Allow YOLO setting unreadable.
func (m *yoloMachine) unreadSetting() {
	m.exec(`ALTER TABLE settings RENAME TO settings_away`)
	m.exec(`CREATE VIEW settings AS SELECT key, CASE key WHEN 'terminal_allow_yolo' THEN NULL ELSE value END AS value FROM settings_away`)
}

// each gives f everything that can set a restored chat working, and what is said not to have happened when refused.
func (m *yoloMachine) each(f func(name, undone, sent string, do func(session string) error)) {
	f("message", "your message was not sent", "prompt", func(s string) error { return m.b.PromptChat(m.t.Context(), m.uid, s, "carry on", nil) })
	f("steer", "your message was not sent", "steer", func(s string) error {
		_, err := m.b.ChatControl(m.t.Context(), m.uid, s, terminalproto.ACPControl{Action: "steer", Text: "carry on"})
		return err
	})
	f("view", "the terminal view was not opened", "", func(s string) error {
		_, err := m.b.Ticket(m.uid, "login", s, Options{Cols: 80, Rows: 24, NativeView: true})
		return err
	})
	f("queue", "your message was not sent", "prompt", func(s string) error {
		m.enqueue(s, "wait")
		q := m.settled(s)
		m.exec(`DELETE FROM terminal_chat_queue`)
		if q.State == "sent" {
			return nil
		}
		if q.State != "failed" {
			m.t.Fatalf("%+v", q)
		}
		return errors.New(q.Note)
	})
}

// Allow YOLO turned off reaches a chat that reet brought back on YOLO: it asks first from the next thing it is told on.
func TestARestoredChatAsksFirstOnceSettingsForbidYolo(t *testing.T) {
	m, site := yoloFixture(t)
	for _, both := range []bool{false, true} {
		m.each(func(name, _, sent string, do func(string) error) {
			m.allowYolo("1")
			m.noYolo(site, false)
			s := m.chat("/srv/site")
			m.allowYolo("0")
			m.noYolo(site, both)
			m.connect(ID())
			m.heard()
			want := "reet restarted on this machine, and YOLO is turned off in Settings. This chat now asks you first."
			if both {
				want = restartNotice
			}
			if err := do(s.ID); err != nil {
				t.Fatal(name, err)
			}
			got := m.row(s.ID)
			if h := m.heard(); h != strings.TrimSuffix("ask, "+sent, ", ") || got.Yolo || got.YoloRecheck || !slices.Equal(m.notices(s.ID), []string{want}) {
				t.Fatalf("%s both=%v told %q row %+v notices %q", name, both, h, got, m.notices(s.ID))
			}
		})
	}
}

// While that cannot be settled nothing is sent, and the next message asks again.
func TestNothingIsSentWhileTheYoloSettingCannotBeSettled(t *testing.T) {
	for _, tc := range []struct {
		name, start, end string
		unread           bool
	}{
		{"unread", "reet could not read whether Settings allows YOLO, so ", ". Try again.", true},
		{"refused", "YOLO is turned off in Settings, and reet could not turn it off in this chat, so ", ". Try again.", true},
		{"old", "YOLO is turned off in Settings, and this chat cannot be put on Ask me while it runs, so ", ". End the chat, then continue it on Ask me.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := yoloFixture(t)
			s := m.chat("/srv/site")
			if tc.name == "old" {
				m.caps.ACPApproval = false
			}
			if tc.name == "refused" {
				m.answers(func(msg terminalproto.Message) (terminalproto.Body, bool) {
					if _, ok := msg.Body.(*terminalproto.ACPMode); ok {
						return terminalproto.Result{Code: terminalproto.Failed}, true
					}
					return nil, true
				})
			}
			m.allowYolo("0")
			m.connect(ID())
			if tc.name == "unread" {
				m.unreadSetting()
			}
			m.heard()
			m.each(func(name, undone, _ string, do func(string) error) {
				err, want := do(s.ID), tc.start+undone+tc.end
				if err == nil || err.Error() != want {
					t.Errorf("%s: %v, want %s", name, err, want)
				}
				if name != "queue" {
					wantRefusal(t, err, tc.unread, want)
				}
				if h := m.heard(); strings.Contains(h, "prompt") || strings.Contains(h, "steer") {
					t.Errorf("%s told %q", name, h)
				}
			})
			if got := m.row(s.ID); !got.Yolo || !got.YoloRecheck || len(m.notices(s.ID)) != 0 {
				t.Fatalf("%+v", got)
			}
		})
	}
}

// The way from the agent's own terminal to the chat starts the agent on YOLO again, so it is refused too.
func TestSettingsForbiddingYoloRefusesTheWayBackToTheChat(t *testing.T) {
	m, _ := yoloFixture(t)
	s := m.chat("/srv/site")
	if err := m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatal(err)
	}
	m.exec(`UPDATE terminal_sessions SET yolo_recheck=1`)
	m.allowYolo("0")
	m.heard()
	refused := func(unread bool, want string) {
		t.Helper()
		wantRefusal(t, m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeChat, false), unread, want)
		if h, got := m.heard(), m.row(s.ID); h != "" || got.Structured || !got.YoloRecheck {
			t.Fatalf("told %q row %+v", h, got)
		}
	}
	refused(false, "YOLO is turned off in Settings. End this session, then continue it on Ask me.")
	m.unreadSetting()
	refused(true, "reet could not read whether Settings allows YOLO, so nothing was changed. Try again.")
}

// A machine whose own switch is off brings the chat back asking and does not say so: the page stops saying YOLO as that
// machine connects, and the next thing the chat is told has the machine confirm it, with a notice.
func TestARestoredChatSaysAskMeOnceItsMachineForbidsYolo(t *testing.T) {
	m, _ := yoloFixture(t)
	m.each(func(name, _, sent string, do func(string) error) {
		m.caps.Yolo = true
		m.connect(ID())
		s := m.chat("/srv/site")
		m.caps.Yolo = false
		m.connect(ID())
		m.heard()
		if err := do(s.ID); err != nil {
			t.Fatal(name, err)
		}
		got, want := m.row(s.ID), "reet restarted on this machine, and YOLO was turned off on this machine. This chat now asks you first."
		if h := m.heard(); h != strings.TrimSuffix("ask, "+sent, ", ") || got.Yolo || got.YoloRecheck || !slices.Equal(m.notices(s.ID), []string{want}) {
			t.Fatalf("%s told %q row %+v notices %q", name, h, got, m.notices(s.ID))
		}
	})
	// A report that cannot be read is not taken for either answer.
	m.caps.Yolo = true
	m.connect(ID())
	s := m.chat("/srv/site")
	m.connect(ID())
	m.heard()
	m.exec(`UPDATE remote_agent_capabilities SET capabilities='x'`)
	wantRefusal(t, m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil), true, "reet could not read whether this machine allows YOLO, so your message was not sent. Try again.")
	if h := m.heard(); h != "" {
		t.Fatalf("told %q", h)
	}
}

// What counts is the machine's switch as it brought the chat back, not what it is by the next message.
func TestARestoredChatStaysOnAskMeWhenItsMachineAllowsYoloAgain(t *testing.T) {
	m, _ := yoloFixture(t)
	for _, again := range []string{"the same process", "a restart"} {
		m.each(func(name, _, sent string, do func(string) error) {
			m.caps.Yolo = true
			m.connect(ID())
			s := m.chat("/srv/site")
			m.caps.Yolo = false
			back := ID()
			m.connect(back)
			if got := m.row(s.ID); got.Yolo || !got.YoloRecheck {
				t.Fatalf("%s: idle, it says YOLO %v, marked %v", name, got.Yolo, got.YoloRecheck)
			}
			m.caps.Yolo = true
			if again == "a restart" {
				back = ID()
			}
			m.connect(back)
			m.heard()
			if err := do(s.ID); err != nil {
				t.Fatal(name, err)
			}
			got, want := m.row(s.ID), "reet restarted on this machine, and YOLO was turned off on this machine. This chat now asks you first."
			if h := m.heard(); h != strings.TrimSuffix("ask, "+sent, ", ") || got.Yolo || got.YoloRecheck || !slices.Equal(m.notices(s.ID), []string{want}) {
				t.Fatalf("%s, %s: told %q row %+v notices %q", again, name, h, got, m.notices(s.ID))
			}
		})
	}
	// The person can still choose YOLO again, and that is the end of it.
	s := m.chat("/srv/site")
	m.caps.Yolo = false
	m.connect(ID())
	m.caps.Yolo = true
	m.connect(ID())
	m.heard()
	if err := m.b.SetChatYolo(t.Context(), m.uid, s.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil); err != nil {
		t.Fatal(err)
	}
	if h, got := m.heard(), m.row(s.ID); h != "yolo, prompt" || !got.Yolo || got.YoloRecheck {
		t.Fatalf("told %q row %+v", h, got)
	}
}

// Moved to the agent's own terminal, such a chat starts there asking. The mark goes only once it has.
func TestARestoredChatThatAsksMovesToTheTerminalAsking(t *testing.T) {
	m, _ := yoloFixture(t)
	s := m.chat("/srv/site")
	m.caps.Yolo = false
	m.connect(ID())
	m.caps.Yolo = true
	m.connect(ID())
	fail, asked := true, []bool{}
	m.answers(func(msg terminalproto.Message) (terminalproto.Body, bool) {
		if op, ok := msg.Body.(*terminalproto.SessionMode); ok {
			asked = append(asked, op.Yolo)
			if fail {
				return terminalproto.Result{Code: terminalproto.Failed}, true
			}
		}
		return nil, true
	})
	if err := m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeTerminal, false); err == nil || !m.row(s.ID).YoloRecheck {
		t.Fatalf("a switch that failed: %v, marked %v", err, m.row(s.ID).YoloRecheck)
	}
	fail = false
	if err := m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeTerminal, false); err != nil {
		t.Fatal(err)
	}
	if got := m.row(s.ID); got.YoloRecheck || got.Yolo || !slices.Equal(asked, []bool{false, false}) {
		t.Fatalf("started on YOLO %v, row %+v", asked, got)
	}
}

// Reconnect tells the machine Ask me, but the machine may never apply it: one that cannot start the agent keeps its own
// record on YOLO, and one that runs the chat already takes it as it is. So the next message still has it confirmed.
func TestReconnectingARestoredChatThatAsksKeepsTheRecheck(t *testing.T) {
	m, _ := yoloFixture(t)
	for _, fails := range []bool{true, false} {
		m.caps.Yolo = true
		m.connect(ID())
		s := m.chat("/srv/site")
		m.caps.Yolo = false
		m.connect(ID())
		m.exec(`UPDATE terminal_sessions SET state='exited' WHERE id=?`, s.ID)
		var asked []bool
		m.answers(func(msg terminalproto.Message) (terminalproto.Body, bool) {
			if op, ok := msg.Body.(*terminalproto.ChatReattach); ok {
				asked = append(asked, op.Yolo)
				if fails {
					return terminalproto.Result{Code: terminalproto.Failed}, true
				}
			}
			return nil, true
		})
		if err := m.b.ReattachChat(t.Context(), m.uid, s.ID, false); (err != nil) != fails || !slices.Equal(asked, []bool{false}) {
			t.Fatalf("fails %v: %v, asked on YOLO %v", fails, err, asked)
		}
		if got := m.row(s.ID); got.Yolo || !got.YoloRecheck {
			t.Fatalf("fails %v: reconnected, YOLO %v, marked %v", fails, got.Yolo, got.YoloRecheck)
		}
		if fails {
			// With its switch on again, the machine's next restart brings the chat back from its own record.
			m.caps.Yolo = true
			m.connect(ID())
			m.exec(`UPDATE terminal_sessions SET state='running' WHERE id=?`, s.ID)
		}
		m.heard()
		if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil); err != nil {
			t.Fatal(err)
		}
		if h, got := m.heard(), m.row(s.ID); h != "ask, prompt" || got.Yolo || got.YoloRecheck {
			t.Fatalf("fails %v: told %q, YOLO %v, marked %v", fails, h, got.Yolo, got.YoloRecheck)
		}
	}
}

// A machine that restarts with its switch off while Reconnect is under way marks the chat anew: that mark is not the one
// Reconnect has just settled.
func TestAMachineRestartingDuringReconnectKeepsTheRecheck(t *testing.T) {
	m, _ := yoloFixture(t)
	s := m.chat("/srv/site")
	m.connect(ID())
	m.exec(`UPDATE terminal_sessions SET state='lost' WHERE id=?`, s.ID)
	m.b.OnChatReattach(func(int64, store.TerminalSession) error {
		m.caps.Yolo = false
		m.connect(ID())
		return nil
	})
	if err := m.b.ReattachChat(t.Context(), m.uid, s.ID, false); err == nil {
		t.Fatal("reconnected through a connection that was gone")
	}
	if got := m.row(s.ID); got.Yolo || !got.YoloRecheck {
		t.Fatalf("YOLO %v, marked %v", got.Yolo, got.YoloRecheck)
	}
}

// Codex decides for itself outside the two modes that ask the person, so there the notice does not promise a question.
func TestTheRestartNoticeSaysWhatCodexDoesOffYolo(t *testing.T) {
	m, site := yoloFixture(t)
	m.caps.Tools = []string{"codex", "opencode"}
	m.caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5", Model: true, Approval: true, History: true},
		{Tool: "codex", Adapter: "codex-acp", State: "available", MinimumVersion: "2.6.0", Model: true, Approval: true, History: true}}
	profile, err := m.b.st.ProfileFor(m.uid)
	if err != nil {
		t.Fatal(err)
	}
	profile.ChatAgents = map[string]bool{"codex": true}
	if err := m.b.st.SaveProfileFor(m.uid, profile); err != nil {
		t.Fatal(err)
	}
	asks, decides := "This chat now asks you first.", "This chat is off YOLO. In “Let Codex decide”, Codex still decides what needs your approval."
	for mode, want := range map[string]string{"read-only": asks, "workspace-write": asks, "agent": decides, "": decides} {
		m.noYolo(site, false)
		m.connect(ID())
		s := m.chat("/srv/site")
		m.exec(`UPDATE terminal_sessions SET tool='codex',agent_mode=? WHERE id=?`, mode, s.ID)
		m.noYolo(site, true)
		m.connect(ID())
		if err := m.b.PromptChat(t.Context(), m.uid, s.ID, "carry on", nil); err != nil {
			t.Fatal(mode, err)
		}
		if got := m.notices(s.ID); !slices.Equal(got, []string{"reet restarted on this machine, and Site does not allow YOLO. " + want}) {
			t.Errorf("%q: %q", mode, got)
		}
	}
}

// A setting that could not be read is not one an owner has to turn on: nothing is done, and trying again can help.
func TestAnUnreadYoloSettingIsNotTakenForOff(t *testing.T) {
	m, _ := yoloFixture(t)
	s := m.chat("/srv/site")
	m.unreadSetting()
	create := terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: "/srv/site", Yolo: true}
	started := "reet could not read whether Settings allows YOLO, so nothing was started. Try again."
	wantRefusal(t, m.b.CheckLaunch(create), true, started)
	wantRefusal(t, m.b.CheckCreate(m.uid, m.agent, ID(), create), true, started)
	changed := "reet could not read whether Settings allows YOLO, so nothing was changed. Try again."
	wantRefusal(t, m.b.SetChatYolo(t.Context(), m.uid, s.ID, true), true, changed)
	wantRefusal(t, m.b.SwitchSessionMode(t.Context(), m.uid, s.ID, terminalproto.SessionModeTerminal, false), true, changed)
	m.exec(`UPDATE terminal_sessions SET state='exited' WHERE id=?`, s.ID)
	wantRefusal(t, m.b.ReattachChat(t.Context(), m.uid, s.ID, false), true, changed)
	if h := m.heard(); h != "" {
		t.Fatalf("told %q", h)
	}
}
