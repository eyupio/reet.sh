//go:build linux || darwin

package terminalagent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	hiddenToken = "[hidden: TOKEN]"
	// awkward is a value that JSON, and a cut in the middle of a character, change. Only the marker of it is plain.
	awkward = varsMarker + "\"<\\n>\\ \n/é世𝄞&"
)

func hiding(values ...string) *hider {
	names := []string{"TOKEN", "OTHER", "THIRD"}
	var vars []projectvars.Variable
	for i, value := range values {
		vars = append(vars, projectvars.Variable{Name: names[i], Value: value, Real: true})
	}
	return newHider(vars)
}

// sentText is the text of what the hider sends for a message told in pieces, up to and with the end of its turn.
func sentText(t *testing.T, h *hider, pieces ...string) string {
	t.Helper()
	var out strings.Builder
	for _, piece := range pieces {
		for _, e := range h.event(acpagent.Event{Kind: "agent", MessageID: "message-1", Text: piece}) {
			if e.Kind != "agent" || e.MessageID != "message-1" || !utf8.ValidString(e.Text) || len(e.Text) > 8<<10 {
				t.Errorf("sent %+v", e)
			}
			out.WriteString(e.Text)
		}
	}
	last := h.event(acpagent.Event{Kind: "status", State: "idle"})
	for _, e := range last[:len(last)-1] {
		out.WriteString(e.Text)
	}
	if got := last[len(last)-1]; got.Kind != "status" || got.State != "idle" {
		t.Errorf("the end of the turn came as %+v", got)
	}
	return out.String()
}

// leaves is the way to each text or data in a type. A kind of field that it does not know fails, so that nobody adds one
// that is not hidden.
func leaves(t *testing.T, typ reflect.Type, path string, get func(reflect.Value) reflect.Value, each func(path string, get func(reflect.Value) reflect.Value)) {
	t.Helper()
	switch typ.Kind() {
	case reflect.String:
		each(path, get)
	case reflect.Bool, reflect.Int, reflect.Int64, reflect.Float64:
	case reflect.Pointer:
		leaves(t, typ.Elem(), path, func(v reflect.Value) reflect.Value {
			p := get(v)
			if p.IsNil() {
				p.Set(reflect.New(typ.Elem()))
			}
			return p.Elem()
		}, each)
	case reflect.Slice:
		if typ.Elem().Kind() == reflect.Uint8 {
			each(path, get)
			return
		}
		leaves(t, typ.Elem(), path+"[]", func(v reflect.Value) reflect.Value {
			s := get(v)
			if s.Len() == 0 {
				s.Set(reflect.MakeSlice(typ, 1, 1))
			}
			return s.Index(0)
		}, each)
	case reflect.Struct:
		if typ == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range typ.NumField() {
			leaves(t, typ.Field(i).Type, path+"."+typ.Field(i).Name, func(v reflect.Value) reflect.Value { return get(v).Field(i) }, each)
		}
	default:
		t.Errorf("%s is a %s: say here and in hider.fields how a value in it is hidden", path, typ.Kind())
	}
}

// shown is everything in an event, for a value to be looked for.
func shown(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestHideEveryTextOfAnEvent(t *testing.T) {
	// Each of these is one of a few words, and another is refused rather than sent.
	words := map[string]bool{".Kind": true, ".Status": true, ".State": true, ".ToolKind": true, ".Code": true}
	// These stay on the machine, or are checked elsewhere: TestHideAPictureThatHoldsAValue, and for Usage below.
	apart := map[string]bool{".Preview.Data": true, ".Preview.Path": true, ".Preview.MIME": true, ".Preview.Reason": true, ".Usage.CostCurrency": true}
	kinds := []string{"agent", "user", "tool", "notice", "permission", "permission_resolved", "permission_cancelled",
		"question", "question_resolved", "question_cancelled", "status", "preview"}
	count := 0
	leaves(t, reflect.TypeFor[acpagent.Event](), "", func(v reflect.Value) reflect.Value { return v }, func(path string, get func(reflect.Value) reflect.Value) {
		count++
		if apart[path] {
			return
		}
		for _, kind := range kinds {
			e := acpagent.Event{Kind: kind, MessageID: "message-1", ToolCallID: "call-1", ToolKind: "execute", Status: "completed", State: "idle"}
			get(reflect.ValueOf(&e).Elem()).SetString("before " + routedValue + " after")
			before := shown(t, e)
			h := hiding(routedValue)
			out := append(h.event(e), h.release()...)
			if words[path] {
				for _, e := range out {
					if wire, ok := wireEvent(e); ok && strings.Contains(shown(t, wire), varsMarker) {
						t.Errorf("%s in %s is sent: %s", path, kind, shown(t, wire))
					}
				}
				continue
			}
			if len(out) == 0 {
				t.Errorf("%s in %s: nothing was sent for it", path, kind)
			}
			if got := shown(t, out); strings.Contains(got, varsMarker) {
				t.Errorf("%s in %s is not hidden: %s", path, kind, got)
			}
			if after := shown(t, e); after != before {
				t.Errorf("%s in %s: the agent's own copy was changed to %s", path, kind, after)
			}
		}
	})
	if count < 30 {
		t.Errorf("looked at only %d fields", count)
	}
	if wire, ok := wireEvent(acpagent.Event{Kind: "preview", MessageID: "message-1", Preview: &acpagent.Preview{Path: routedValue}}); ok && strings.Contains(shown(t, wire), varsMarker) {
		t.Errorf("a preview's path is sent: %+v", wire)
	}
}

func TestHideAValueSplitAnywhere(t *testing.T) {
	for _, value := range []string{routedValue, awkward} {
		for name, form := range map[string]string{"plain": value, "JSON": quoted(t, value)} {
			for at := range len(form) + 1 {
				if got := sentText(t, hiding(value), "before "+form[:at], form[at:]+" after"); got != "before "+hiddenToken+" after" {
					t.Fatalf("%s value split at %d was sent as %q", name, at, got)
				}
			}
			if got := sentText(t, hiding(value), strings.Split("before "+form+" after", "")...); got != "before "+hiddenToken+" after" {
				t.Errorf("%s value one character at a time was sent as %q", name, got)
			}
		}
	}
}

// quoted is value inside a JSON string.
func quoted(t *testing.T, value string) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Trim(string(data), `"`)
}

func TestHideInsideJSON(t *testing.T) {
	var loose bytes.Buffer
	enc := json.NewEncoder(&loose)
	enc.SetEscapeHTML(false)
	type output struct {
		Env  map[string]string `json:"env"`
		Tail string            `json:"tail"`
	}
	want := output{Env: map[string]string{"TOKEN": awkward}, Tail: "é \"<"}
	if err := enc.Encode(want); err != nil {
		t.Fatal(err)
	}
	strict, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	ascii := `{"env":{"TOKEN":"` + varsMarker + `\"<\\n>\\ \n/\u00e9\u4e16\ud834\udd1e&"},"tail":"\u00e9 \"<"}`
	for _, text := range []string{loose.String(), string(strict), ascii, strings.ReplaceAll(ascii, "/", `\/`)} {
		var before, after output
		if err := json.Unmarshal([]byte(text), &before); err != nil || !reflect.DeepEqual(before, want) {
			t.Fatalf("the test's own %s: %v", text, err)
		}
		got := hiding(awkward).text(text)
		if err := json.Unmarshal([]byte(got), &after); err != nil || after.Env["TOKEN"] != hiddenToken || after.Tail != want.Tail {
			t.Errorf("sent as %s: %v", got, err)
		}
	}
}

func TestHideOneValueInAnother(t *testing.T) {
	short, long := varsMarker, "postgres://app:"+varsMarker+"@db.example.com/app"
	h := hiding(short, long)
	for text, want := range map[string]string{
		"a " + long + " b " + short + " c":   "a [hidden: OTHER] b [hidden: TOKEN] c",
		"a postgres://app:" + short + "@x b": "a postgres://app:[hidden: TOKEN]@x b",
	} {
		for at := range len(text) + 1 {
			if got := sentText(t, h, text[:at], text[at:]); got != want {
				t.Fatalf("split at %d: sent %q, want %q", at, got, want)
			}
		}
	}
	// Two that overlap leave no part of either.
	h = hiding("abcdefgh-shared", "shared-0123456789")
	if got := h.text("x abcdefgh-shared-0123456789 y"); got != "x [hidden: OTHER] y" {
		t.Errorf("two that overlap: %q", got)
	}
}

func TestHideLeavesTheReplacementAlone(t *testing.T) {
	h := newHider([]projectvars.Variable{{Name: "ONE_TOKEN", Value: "hidden: TWO_TOKEN"}, {Name: "TWO_TOKEN", Value: "[hidden: ONE_TOKEN]"}})
	if got := h.text("[hidden: ONE_TOKEN] and hidden: TWO_TOKEN"); got != "[hidden: TWO_TOKEN] and [hidden: ONE_TOKEN]" {
		t.Errorf("sent %q", got)
	}
	if got := sentText(t, h, "hidden: TWO", "_TOKEN", " x"); got != "[hidden: ONE_TOKEN] x" {
		t.Errorf("in pieces: %q", got)
	}
}

func TestHideLeavesAShortValue(t *testing.T) {
	if hiding("1234567") != nil || hiding() != nil {
		t.Error("a chat with nothing to hide does not take the old way")
	}
	h := hiding("1234567", "12345678", " 12345678 ")
	if got := h.text("1234567 12345678 x12345678x"); got != "1234567 [hidden: OTHER] x[hidden: OTHER]x" {
		t.Errorf("sent %q", got)
	}
	// Seven characters of more bytes are still seven.
	if hiding("ééééééé") != nil || hiding("éééééééé") == nil {
		t.Error("counted bytes")
	}
}

// What is held back comes out as it was, however the text is split and whatever it holds.
func TestHideLosesAndReordersNothing(t *testing.T) {
	random := rand.New(rand.NewSource(8))
	values := []string{"abababac", "babacabaé世", "aaaaaaaaaaab"}
	parts := append([]string{"a", "b", "ab", "aba", "c", "é", "世", "ababab", "aaaaaaaa", " ", "\n"}, values...)
	for round := range 3000 {
		var pieces []string
		for range random.Intn(12) {
			pieces = append(pieces, parts[random.Intn(len(parts))])
		}
		whole, h := strings.Join(pieces, ""), hiding(values...)
		if len(whole) >= shortestCut {
			continue
		}
		if got, want := sentText(t, h, pieces...), h.text(whole); got != want {
			t.Fatalf("round %d: %q was sent as %q, want %q", round, pieces, got, want)
		}
	}
}

func TestHideHoldsNoLongerThanItMust(t *testing.T) {
	h := hiding(routedValue)
	agent := func(id, text string) acpagent.Event {
		return acpagent.Event{Kind: "agent", MessageID: id, Text: text}
	}
	say := func(what string, e acpagent.Event, want ...string) {
		t.Helper()
		got := []string{}
		for _, e := range h.event(e) {
			got = append(got, e.Kind+" "+e.MessageID+e.ToolCallID+": "+e.Text)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: sent %q, want %q", what, got, want)
		}
	}
	say("a start", agent("m1", "see reet-"), "agent m1: see ")
	say("not it after all", agent("m1", "sh"), "agent m1: reet-sh")
	say("a start again", agent("m1", " reet-ma"), "agent m1:  ")
	say("another message", agent("m2", "hello"), "agent m1: reet-ma", "agent m2: hello")
	say("the rest of it after that", agent("m1", routedValue[7:]+" x"), "agent m1: "+hiddenToken+" x")
	say("a start", agent("m2", " reet-ma"), "agent m2:  ")
	say("a tool", acpagent.Event{Kind: "tool", ToolCallID: "c1", ToolKind: "read", Text: "reet-ma"}, "agent m2: reet-ma", "tool c1: reet-ma")
	think := acpagent.Event{Kind: "tool", ToolCallID: "t1", ToolKind: "think", Status: "in_progress", Text: "I see " + routedValue[:20]}
	say("a thought", think, "tool t1: I see ")
	think.Text = routedValue[20:] + "."
	say("the rest of the thought", think, "tool t1: "+hiddenToken+".")
	think.Text, think.Status = "", "completed"
	say("the end of the thought", think, "tool t1: ")
	say("most of a value", agent("m3", routedValue[:len(routedValue)-2]))
	say("an approval", acpagent.Event{Kind: "permission", PermissionID: "p1"}, "agent m3: "+hiddenToken, "permission : ")
	say("the rest of it", agent("m3", routedValue[len(routedValue)-2:]+" y"), "agent m3:  y")
	say("the person", acpagent.Event{Kind: "user", Text: "use reet-ma"}, "user : use reet-ma")
	say("the person again", acpagent.Event{Kind: "user", Text: routedValue}, "user : "+hiddenToken)
}

// hidingChat is a chat that is told what its agent says, and what of it is sent.
func hidingChat(t *testing.T, vars ...projectvars.Variable) (*chatSupervisor, *chatSession, *fakeChat, *sent) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: t.TempDir(), Layout: terminalhost.Layout{Dir: t.TempDir()}})
	out := &sent{}
	sup.attach(ctx, 1, out.send, true, true, true, true)
	process := &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}
	cs := &chatSession{id: "session-hide-0123456789", state: terminalproto.Running, process: process, dir: t.TempDir()}
	process.onEvent = func(e acpagent.Event) { sup.publish(cs, e) }
	sup.sessions[cs.id] = cs
	sup.hideGiven(cs, vars)
	return sup, cs, process, out
}

func token(value string) projectvars.Variable {
	return projectvars.Variable{Name: "TOKEN", Value: value, Real: true}
}

func TestHideBeforeTheCuts(t *testing.T) {
	for field, limit := range map[string]int{"Text": 8 << 10, "Command": 6 << 10, "Diff": 9 << 10, "Path": 1 << 10, "Title": 200, "Detail": 200} {
		for _, start := range []int{limit - 1, limit - 20, limit - len(routedValue) + 1} {
			sup, cs, _, out := hidingChat(t, token(routedValue))
			e := acpagent.Event{Kind: "tool", ToolCallID: "call-1", ToolKind: "execute", Status: "completed"}
			if field == "Detail" {
				e = acpagent.Event{Kind: "status", State: "idle"}
			}
			whole := strings.Repeat("x", start) + routedValue + " after"
			reflect.ValueOf(&e).Elem().FieldByName(field).SetString(whole)
			sup.publish(cs, e)
			// And cut already, by what read it from the agent.
			reflect.ValueOf(&e).Elem().FieldByName(field).SetString(whole[:limit])
			sup.publish(cs, e)
			if got := shown(t, out.msgs); len(out.msgs) < 2 || strings.Contains(got, "reet-mark") || !strings.Contains(got, "xxx") {
				t.Errorf("%s with a value at %d: %d sent, and a part of it is there: %v", field, start, len(out.msgs), strings.Contains(got, "reet-mark"))
			}
		}
	}
	// Streamed text loses nothing to the cut, though what was held is added to it.
	sup, cs, _, out := hidingChat(t, token(routedValue))
	first, second := "a reet-ma", strings.Repeat("é", 4<<10)
	for _, text := range []string{first, second} {
		sup.publish(cs, acpagent.Event{Kind: "agent", MessageID: "message-1", Text: text})
	}
	sup.publish(cs, acpagent.Event{Kind: "status", State: "idle"})
	got := ""
	for _, e := range out.events("agent") {
		got += e.Text
	}
	if got != first+second {
		t.Errorf("sent %d bytes of %d", len(got), len(first+second))
	}
}

func TestHideReleasesWhatItHolds(t *testing.T) {
	const held = "the end is reet-ma"
	for name, end := range map[string]func(*chatSupervisor, *chatSession, *fakeChat){
		"end of turn": func(s *chatSupervisor, cs *chatSession, _ *fakeChat) {
			s.publish(cs, acpagent.Event{Kind: "status", State: "idle"})
		},
		"cancel": func(s *chatSupervisor, cs *chatSession, _ *fakeChat) {
			s.publish(cs, acpagent.Event{Kind: "status", State: "cancelled"})
		},
		"error": func(s *chatSupervisor, cs *chatSession, _ *fakeChat) {
			s.publish(cs, acpagent.Event{Kind: "status", State: "error", Detail: "It failed."})
		},
		"notice": func(s *chatSupervisor, cs *chatSession, _ *fakeChat) {
			s.publish(cs, acpagent.Event{Kind: "notice", Text: "A notice."})
		},
		"agent ended": func(s *chatSupervisor, cs *chatSession, _ *fakeChat) {
			s.publish(cs, acpagent.Event{Kind: "status", State: "ended"})
		},
		"process gone": func(s *chatSupervisor, cs *chatSession, _ *fakeChat) { s.ended(cs, 1) },
		"closed":       func(s *chatSupervisor, cs *chatSession, p *fakeChat) { p.Close(); s.ended(cs, 0) },
	} {
		sup, cs, process, out := hidingChat(t, token(routedValue))
		sup.publish(cs, acpagent.Event{Kind: "agent", MessageID: "message-1", Text: held})
		// Numbers and settings are not part of the conversation.
		sup.publish(cs, acpagent.Event{Kind: "usage", Usage: &acpagent.Usage{}})
		if got := out.events("agent"); len(got) != 1 || got[0].Text != "the end is " {
			t.Fatalf("%s: before it, sent %+v", name, got)
		}
		end(sup, cs, process)
		order := ""
		for _, m := range out.msgs {
			switch body := m.Body.(type) {
			case *terminalproto.ACPEvent:
				order += body.Kind + " " + body.Text + "|"
			case *terminalproto.SessionChanged:
				order += "session|"
			}
		}
		if !strings.HasPrefix(order, "agent the end is |agent reet-ma|") || strings.Count(order, "agent") != 2 || strings.Count(order, "|") < 3 {
			t.Errorf("%s: sent %q", name, order)
		}
	}
}

func TestHideNothingInAChatWithoutValues(t *testing.T) {
	event := acpagent.Event{Kind: "agent", MessageID: "message-1", Text: "it ends reet-ma"}
	for _, vars := range [][]projectvars.Variable{nil, {token("short")}} {
		sup, cs, _, out := hidingChat(t, vars...)
		if cs.hide != nil {
			t.Fatal("it has a hider")
		}
		sup.publish(cs, event)
		if want, _ := wireEvent(event); len(out.msgs) != 1 || shown(t, out.events("agent")[0]) != shown(t, want) {
			t.Errorf("sent %+v", out.msgs)
		}
	}
}

// An approval that YOLO answers is told of on the way, by the same goroutine.
func TestHideWithYolo(t *testing.T) {
	sup, cs, process, out := hidingChat(t, token(routedValue))
	cs.tool, cs.yolo = "opencode", true
	done := make(chan struct{})
	go func() {
		defer close(done)
		sup.publish(cs, acpagent.Event{Kind: "permission", PermissionID: "permission-1", ToolCallID: "call-1", Title: "Run", Command: "echo " + routedValue})
	}()
	<-done
	if len(process.allow) != 1 || len(out.events("permission_resolved")) != 1 || out.events("permission")[0].Command != "echo "+hiddenToken {
		t.Errorf("allowed %v, sent %s", process.allow, shown(t, out.msgs))
	}
}

func TestHideFailsClosed(t *testing.T) {
	// Without its longest value it cannot read a text that is told in pieces.
	broken := func() *hider {
		return &hider{streams: map[string]*told{"agent message-1": nil}, held: "agent message-1"}
	}
	for _, e := range []acpagent.Event{
		{Kind: "agent", MessageID: "message-1", Text: routedValue},
		{Kind: "tool", ToolCallID: "call-1", ToolKind: "execute", Text: routedValue, Command: routedValue},
		{Kind: "status", State: "error", Detail: routedValue},
		{Kind: "permission", PermissionID: "permission-1", Title: routedValue, Command: routedValue},
	} {
		out := broken().event(e)
		notice, end := false, e.Kind != "status" && e.Kind != "permission"
		for _, got := range out {
			notice = notice || got.Kind == "notice" && strings.HasPrefix(got.Text, "reet left out part of this chat")
			end = end || got.Kind == e.Kind && got.State == e.State && got.PermissionID == e.PermissionID
			if wire, ok := wireEvent(got); !ok {
				t.Errorf("%s: not sent: %+v", e.Kind, got)
			} else if strings.Contains(shown(t, wire), varsMarker) {
				t.Errorf("%s: the value was sent", e.Kind)
			}
		}
		if !notice || !end {
			t.Errorf("%s: sent %+v", e.Kind, out)
		}
	}
	// An answer that has to name the value cannot be asked for: publish cancels a question without its form.
	h := hiding(routedValue)
	out := h.event(acpagent.Event{Kind: "question", QuestionID: "question-1", Question: &acpagent.Question{Fields: []acpagent.QuestionField{{Key: routedValue}}}})
	if len(out) != 2 || out[0].Kind != "notice" || out[1].QuestionID != "question-1" || out[1].Question != nil {
		t.Errorf("a question: %+v", out)
	}
}

func TestHideAPictureThatHoldsAValue(t *testing.T) {
	sup, cs, _, out := hidingChat(t, token(routedValue))
	path := filepath.Join(cs.dir, "shot.png")
	picture := append(previewPNG(t), []byte("Comment "+routedValue)...)
	if err := os.WriteFile(path, picture, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []acpagent.Preview{{Data: picture, Name: routedValue + ".png"}, {Path: path}, {Data: previewPNG(t), Name: "clean.png"}, {Data: previewPNG(t), Path: "/tmp/" + routedValue + ".png"}} {
		sup.publish(cs, acpagent.Event{Kind: "preview", ToolCallID: "call-1", Preview: &p})
	}
	got := out.events("preview")
	if len(got) != 4 || got[0].Preview.Reason == "" || got[1].Preview.Reason == "" || got[2].Preview.Reason != "" || got[3].Preview.Reason != "" {
		t.Errorf("sent %s", shown(t, got))
	}
	if strings.Contains(shown(t, got), varsMarker) {
		t.Error("a name holds the value")
	}
	noValueIn(t, sup.previews.dir)
}

// tellingChat is a fake chat whose agent has settings, commands and a name for its conversation of its own.
type tellingChat struct {
	*fakeCommandsChat
	session string
	state   terminalproto.ACPControls
}

func (c *tellingChat) SessionID() string                   { return c.session }
func (c *tellingChat) Controls() terminalproto.ACPControls { return c.state }

func TestHideInSettingsAndCommands(t *testing.T) {
	sup, cs, process, _ := hidingChat(t, token(routedValue))
	h := &chatHost{sup: sup, link: &chatLink{}}
	cs.process = &tellingChat{fakeCommandsChat: &fakeCommandsChat{fakeChat: process, commands: []terminalproto.ACPCommand{
		{Name: "a", Description: "Uses " + routedValue, Hint: routedValue}, {Name: routedValue}}},
		state: terminalproto.ACPControls{Model: routedValue, Options: []terminalproto.ACPSetting{
			{ID: "effort", Current: "low", Values: []string{"low", routedValue, "high"}}, {ID: "mode", Current: routedValue, Values: []string{"a"}}}}}
	for _, action := range []string{"get", "set"} {
		got, err := h.control(t.Context(), cs.id, terminalproto.ACPControl{Action: action, ConfigID: "effort", Value: "low"})
		if err != nil || got.Controls.Model != "" || len(got.Controls.Options) != 1 || fmt.Sprint(got.Controls.Options[0].Values) != "[low high]" {
			t.Errorf("%s: %+v, %v", action, got, err)
		}
	}
	if cs.model != "" {
		t.Error("the chat's own record of its model holds the value")
	}
	got, err := h.control(t.Context(), cs.id, terminalproto.ACPControl{Action: "commands"})
	if err != nil || len(got.Commands) != 1 || got.Commands[0].Description != "Uses "+hiddenToken || got.Commands[0].Hint != hiddenToken {
		t.Errorf("commands: %+v, %v", got.Commands, err)
	}
}

func TestHideInWhyAnAnswerWasRefused(t *testing.T) {
	sup, cs, process, _ := hidingChat(t, token(routedValue))
	h := &chatHost{sup: sup, link: &chatLink{}}
	cs.process = &questionChat{fakeChat: process, err: &acpagent.AnswerError{Field: "name", Reason: "use " + routedValue}}
	got, err := h.question(cs.id, &terminalproto.ACPQuestionAnswer{QuestionID: "question-1", Action: "decline"})
	if err != nil || got.Code != terminalproto.QuestionInvalid || strings.Contains(got.Detail, varsMarker) || !strings.Contains(got.Detail, hiddenToken) {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestHideInWhyAChatDidNotStart(t *testing.T) {
	v := newVarsChats(t)
	for name, err := range map[string]error{
		"version": &acpagent.VersionError{Agent: "OpenCode", Found: "agent name " + routedValue[:20], Reason: "a different agent answered"},
		"trust":   &acpagent.TrustError{Files: []string{routedValue + ".js"}},
		"model":   fmt.Errorf("%w: %s", acpagent.ErrModel, strings.Repeat("x", 180)+routedValue),
		"plain":   fmt.Errorf("it said %s", routedValue),
	} {
		v.sup.start = func(context.Context, acpagent.Options) (chatProcess, error) { return nil, err }
		_, got := v.open("request-hide-"+name, "session-hide-"+name+"-0123456789", v.create(), true)
		if got == nil {
			t.Fatal(name, "started")
		}
		result := chatResult(got)
		if s := shown(t, result); result.Code == terminalproto.OK || strings.Contains(s, "reet-mark") {
			t.Errorf("%s: %s", name, s)
		}
		if plain := chatResult(err); plain.Code != result.Code {
			t.Errorf("%s: the code is %s, and was %s", name, result.Code, plain.Code)
		}
	}
	// The agent's own name for the conversation is kept and shown.
	v.sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		return &tellingChat{fakeCommandsChat: &fakeCommandsChat{fakeChat: &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{}), onEvent: opts.OnEvent}}, session: "ses_" + routedValue}, nil
	}
	if changed, err := v.open("request-hide-named", "session-hide-named-0123456789", v.create(), true); err == nil {
		t.Errorf("started as %+v", changed)
	}
	noValueIn(t, v.layout)
}

// A conversation still holds the value it was started with before.
func TestHideTheValuesAChatHadBefore(t *testing.T) {
	v := newVarsChats(t)
	if _, err := v.open("request-hide-first", swapSession, v.create(), true); err != nil {
		t.Fatal(err)
	}
	first := v.sup.sessions[swapSession]
	const changed = "changed-value-0123456789"
	putVar(t, v.store, "TOKEN", changed)
	if got := first.hide.text(routedValue); got != hiddenToken {
		t.Errorf("after the change, before a new start: %q", got)
	}
	// A terminal in between was given one that no chat was.
	const between = "between-value-0123456789"
	putVar(t, v.store, "TOKEN", between)
	sw := &agentSwitch{chats: v.chatHost, shells: newFakeShells()}
	terminal, chat := toTerminal(v.home), toChat(v.home)
	terminal.Vars, terminal.VarNames, chat.Vars, chat.VarNames = varsProject, "TOKEN", varsProject, "TOKEN"
	if _, err := sw.swap(t.Context(), "request-hide-second", swapSession, terminal); err != nil {
		t.Fatal(err)
	}
	putVar(t, v.store, "TOKEN", changed)
	if _, err := sw.swap(t.Context(), "request-hide-third1", swapSession, chat); err != nil {
		t.Fatal(err)
	}
	now := v.sup.sessions[swapSession]
	if now == first {
		t.Fatal("the switch kept the old chat")
	}
	if got := now.hide.text(routedValue + " " + between + " " + changed); got != hiddenToken+" "+hiddenToken+" "+hiddenToken {
		t.Errorf("after the switch and back: %q", got)
	}
	again := &chatSession{id: swapSession}
	if err := v.store.Remove(varsProject, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	v.sup.hideGiven(again, []projectvars.Variable{token(changed)})
	if got := again.hide.text(routedValue + " " + changed); got != hiddenToken+" "+hiddenToken {
		t.Errorf("after a new start: %q", got)
	}
	last := &chatSession{id: swapSession}
	if v.sup.hideGiven(last, nil).text(routedValue+changed) != hiddenToken+hiddenToken {
		t.Error("after a start with none, the old ones are shown")
	}
	if v.sup.hideGiven(&chatSession{id: "another"}, nil) != nil {
		t.Error("another chat hides them too")
	}
}

func BenchmarkHide(b *testing.B) {
	var vars []projectvars.Variable
	for i := range 16 {
		vars = append(vars, projectvars.Variable{Name: fmt.Sprintf("TOKEN_%d", i), Value: fmt.Sprintf("sk-live-%02d-%s", i, strings.Repeat("0123456789abcdef", 4))})
	}
	long := strings.Repeat("The quick brown fox said sk-live to the lazy dog, and then went home. ", 4000)
	for _, piece := range []int{8, 64, 4 << 10} {
		b.Run(fmt.Sprintf("%dKiB_in_%d", len(long)>>10, piece), func(b *testing.B) {
			b.SetBytes(int64(len(long)))
			for b.Loop() {
				h := newHider(vars)
				for at := 0; at < len(long); at += piece {
					h.event(acpagent.Event{Kind: "agent", MessageID: "message-1", Text: long[at:min(at+piece, len(long))]})
				}
			}
		})
	}
	b.Run("tool_8KiB", func(b *testing.B) {
		h := newHider(vars)
		for b.Loop() {
			h.event(acpagent.Event{Kind: "tool", ToolCallID: "call-1", ToolKind: "execute", Text: long[:8<<10], Diff: long[:9<<10]})
		}
	})
}
