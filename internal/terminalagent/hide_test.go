//go:build linux || darwin

package terminalagent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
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
					if wire, ok := wireEvent(e, nil); ok && strings.Contains(shown(t, wire), varsMarker) {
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
	if wire, ok := wireEvent(acpagent.Event{Kind: "preview", MessageID: "message-1", Preview: &acpagent.Preview{Path: routedValue}}, nil); ok && strings.Contains(shown(t, wire), varsMarker) {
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
	say("an approval", acpagent.Event{Kind: "permission", PermissionID: "p1"}, "agent m3: [hidden: start of TOKEN]", "permission : ")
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
			if field == "Detail" { // which what read it from the agent has cut already
				reflect.ValueOf(&e).Elem().FieldByName(field).SetString(whole[:limit])
				sup.publish(cs, e)
			}
			if got := shown(t, out.msgs); len(out.msgs) == 0 || strings.Contains(got, "reet-mark") || !strings.Contains(got, "xxx") {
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
		if want, _ := wireEvent(event, nil); len(out.msgs) != 1 || shown(t, out.events("agent")[0]) != shown(t, want) {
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
	// It holds back a text that it no longer has.
	broken := func() *hider { return &hider{held: "agent gone"} }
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
			if wire, ok := wireEvent(got, nil); !ok {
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
		"version": &acpagent.VersionError{Agent: "OpenCode", Found: "agent name " + strings.Repeat("x", 60) + routedValue[:20], Reason: "a different agent answered"},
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

// An approval says what will really be done: `rm -rf /srv/data/customers` is not the backup beside it.
func TestHideKeepsAnApprovalTrue(t *testing.T) {
	const backup = "/srv/data/customers-backup"
	for _, live := range []string{"/srv/data/customers", backup[:len(backup)-1]} {
		sup, cs, _, out := hidingChat(t, token(backup))
		sup.publish(cs, acpagent.Event{Kind: "permission", PermissionID: "permission-1", Title: "rm -rf " + live, Command: "rm -rf " + live, Path: live, Diff: "--- " + live, Locations: []string{live}})
		got := out.events("permission")[0]
		if got.Command != "rm -rf "+live || got.Path != live || got.Diff != "--- "+live || got.Title != "rm -rf "+live || got.Locations[0] != live || got.Truncated {
			t.Errorf("the card for %s says %s", live, shown(t, got))
		}
	}
	// One that was cut in a value says so, and cannot be allowed once.
	for _, field := range []string{"Command", "Diff"} {
		sup, cs, _, out := hidingChat(t, token(strings.Repeat("0123456789", 700)))
		e := acpagent.Event{Kind: "permission", PermissionID: "permission-1", Truncated: true}
		reflect.ValueOf(&e).Elem().FieldByName(field).SetString((strings.Repeat("x", 4<<10) + strings.Repeat("0123456789", 700))[:10<<10])
		sup.publish(cs, e)
		got := out.events("permission")[0]
		if text := got.Command + got.Diff; text != strings.Repeat("x", 4<<10)+"[hidden: start of TOKEN]" || !got.Truncated {
			t.Errorf("a cut %s ends %q, truncated %v", field, text[4<<10:], got.Truncated)
		}
	}
}

func TestHideLeavesACompleteTextThatOnlyStartsAValue(t *testing.T) {
	h := hiding("https://api.example.com/v1")
	const text = "See https://api.example.com"
	e := acpagent.Event{Kind: "tool", ToolCallID: "call-1", ToolKind: "execute", Status: "completed", Title: text, Command: text, Path: text}
	if got := h.event(e); len(got) != 1 || shown(t, got[0]) != shown(t, e) {
		t.Errorf("sent %s", shown(t, got))
	}
	if got := h.event(acpagent.Event{Kind: "status", State: "error", Detail: text}); got[0].Detail != text {
		t.Errorf("a status: %q", got[0].Detail)
	}
	// A tool's output may have broken off there.
	if got := h.event(acpagent.Event{Kind: "tool", ToolCallID: "call-1", ToolKind: "execute", Status: "failed", Text: text}); got[0].Text != "See [hidden: start of TOKEN]" {
		t.Errorf("a tool's output: %q", got[0].Text)
	}
	// A thought ends with an event of its own, which may say nothing more.
	thought := acpagent.Event{Kind: "tool", ToolCallID: "thought-1", ToolKind: "think", Title: "Thinking", Status: "in_progress", Text: text}
	told := h.event(thought)
	thought.Status, thought.Text = "completed", ""
	said := ""
	for _, e := range append(told, h.event(thought)...) {
		said += e.Text
	}
	if said != "See [hidden: start of TOKEN]" {
		t.Errorf("a thought that ended there: %q", said)
	}
	// Only a stream that ended there, or a text that was cut there, may have held more of it.
	if got := sentText(t, h, text); got != "See [hidden: start of TOKEN]" {
		t.Errorf("a reply that ended there: %q", got)
	}
	detail := strings.Repeat("x", 200-20) + "https://api.example.com"[:20]
	if got := h.event(acpagent.Event{Kind: "status", State: "error", Detail: detail}); got[0].Detail != strings.Repeat("x", 180)+"[hidden: start of TOKEN]" {
		t.Errorf("a cut status: %q", got[0].Detail)
	}
}

func TestHideHowEverJSONEscapesIt(t *testing.T) {
	for _, c := range []struct{ value, form string }{
		{"abc+defghijk==", `abc\u002Bdefghijk==`},
		{"postgres://h/db?a=b&c=d", `postgres://h/db?a\u003db\u0026c\u003dd`},
		{"sécret-value", `s\u00E9cret-value`},
		{"é/secret-value", `é\/secret-value`},
		{"secret\"val\u2028ue99", "secret\\\"val\u2028ue99"},
		{"key-𝄞-0123456", `key-\uD834\udd1E-0123456`},
		{"key-𝄞-0123456", `\u006b\u0065\u0079-𝄞-012345\u0036`},
		{"nabcdefgh", `\nabcdefgh`},
		{"abcdefgh\\", `abcdefgh\\`},
	} {
		h := hiding(c.value)
		text := `{"a":"x` + c.form + `y","b":"\n\\"}`
		if !json.Valid([]byte(text)) {
			t.Fatalf("the test's own %s", text)
		}
		const want = `{"a":"x[hidden: TOKEN]y","b":"\n\\"}`
		if got := h.text(text); got != want {
			t.Errorf("%s: sent as %s", c.form, got)
		}
		for at := range len(text) + 1 {
			if got := sentText(t, h, text[:at], text[at:]); got != want {
				t.Fatalf("%s split at %d: sent as %s", c.form, at, got)
			}
		}
		if got := sentText(t, h, strings.Split(text, "")...); got != want {
			t.Errorf("%s one at a time: sent as %s", c.form, got)
		}
	}
	// What only looks like an escape is sent as it is, once it is known to be none.
	for _, text := range []string{`C:\`, `C:\use`, `a \u12`, `\ud834`, `\ud834\u12`, `\q\x41`, `50%\`} {
		if got := sentText(t, hiding(routedValue), strings.Split(text, "")...); got != text {
			t.Errorf("%q was sent as %q", text, got)
		}
	}
}

func TestHideOnlyWholeValuesInWhatMustBeAnswered(t *testing.T) {
	sup, cs, process, out := hidingChat(t, token("claude-opus-4-5-20251101"))
	h := &chatHost{sup: sup, link: &chatLink{}}
	telling := &tellingChat{fakeCommandsChat: &fakeCommandsChat{fakeChat: process, commands: []terminalproto.ACPCommand{{Name: "claude-opus-4-5"}}},
		state: terminalproto.ACPControls{Model: "claude-opus-4-5", Options: []terminalproto.ACPSetting{{ID: "model", Current: "claude-opus-4-5", Values: []string{"claude-opus-4-5"}}}}}
	cs.process = telling
	got, err := h.control(t.Context(), cs.id, terminalproto.ACPControl{Action: "get"})
	if err != nil || got.Controls.Model != "claude-opus-4-5" || len(got.Controls.Options) != 1 || len(got.Controls.Options[0].Values) != 1 {
		t.Errorf("settings %+v, %v", got.Controls, err)
	}
	if got, err := h.control(t.Context(), cs.id, terminalproto.ACPControl{Action: "commands"}); err != nil || len(got.Commands) != 1 {
		t.Errorf("commands %+v, %v", got.Commands, err)
	}
	sup.publish(cs, acpagent.Event{Kind: "question", QuestionID: "question-1", Question: &acpagent.Question{Message: "Which?", Fields: []acpagent.QuestionField{
		{Key: "model", Kind: acpagent.QuestionSingle, Options: []acpagent.QuestionOption{{Value: "claude-opus-4-5", Label: "claude-opus-4-5"}}}}}})
	if asked := out.events("question"); len(asked) != 1 || asked[0].Question.Fields[0].Options[0].Value != "claude-opus-4-5" {
		t.Errorf("asked %s", shown(t, out.msgs))
	}
	// The machine's own record is what the agent is started with again, so it is as the agent told it.
	telling.state.Model = "claude-opus-4-5-20251101"
	if _, err := h.control(t.Context(), cs.id, terminalproto.ACPControl{Action: "set", ConfigID: "model", Value: "x"}); err != nil || cs.model != "claude-opus-4-5-20251101" {
		t.Errorf("recorded as %q, %v", cs.model, err)
	}
}

func TestHideOfAShortValueSendsLessThanHalf(t *testing.T) {
	const value = "abcdefgh"
	for n := 1; n < len(value); n++ {
		want := "x " + value[:n]
		if n >= 4 {
			want = "x [hidden: start of TOKEN]"
		}
		if got := sentText(t, hiding(value), "x "+value[:n]); got != want {
			t.Errorf("%d of 8: %q", n, got)
		}
	}
}

// A replacement is longer than a short value, and what is then too long is cut, not lost, and not in a replacement.
func TestHideCutsWhatGrew(t *testing.T) {
	const value = "abcdefgh"
	sup, cs, process, out := hidingChat(t, projectvars.Variable{Name: "A_LONG_NAME_FOR_A_TOKEN", Value: value})
	sup.publish(cs, acpagent.Event{Kind: "status", State: "error", Detail: strings.Repeat(value+" ", 22)})
	if got := out.events("status"); len(got) != 1 || len(got[0].Detail) > 500 || !strings.HasSuffix(strings.TrimSpace(got[0].Detail), "]") {
		t.Errorf("an error is sent as %+v", got)
	}
	process2 := &questionChat{fakeChat: process}
	cs.process = process2
	long := func(n int) string { return strings.Repeat(value+" ", n/9) }
	ask := func(id string, fields int) {
		q := &acpagent.Question{Message: long(1000)}
		for i := range fields {
			f := acpagent.QuestionField{Key: fmt.Sprintf("k%d", i), Title: long(200), Description: long(500), Kind: acpagent.QuestionSingle}
			for j := range 12 {
				f.Options = append(f.Options, acpagent.QuestionOption{Value: fmt.Sprint(j), Label: long(200), Description: long(100)})
			}
			q.Fields = append(q.Fields, f)
		}
		sup.publish(cs, acpagent.Event{Kind: "question", QuestionID: id, Question: q})
	}
	ask("question-1", 1)
	asked := out.events("question")
	if len(asked) != 1 {
		t.Fatalf("the question was not asked: %s", shown(t, out.msgs))
	}
	q := asked[0].Question
	for _, text := range []string{q.Message, q.Fields[0].Title, q.Fields[0].Description, q.Fields[0].Options[0].Label} {
		if !strings.HasSuffix(strings.TrimSpace(text), "]") {
			t.Errorf("cut in a replacement: %q", text)
		}
	}
	// One that no longer fits is cancelled, and the person is told.
	ask("question-2", 8)
	if got := out.events("notice"); len(out.events("question")) != 1 || len(got) != 1 || !strings.Contains(got[0].Text, "question") {
		t.Errorf("the notices are %+v", got)
	}
	out.msgs = nil
	sup.publish(cs, acpagent.Event{Kind: "user", Text: strings.Repeat(value+" ", 800)})
	if got := out.events("user"); len(got) != 1 || len(got[0].Text) > 8<<10 || !got[0].Bad || !strings.HasSuffix(strings.TrimSpace(got[0].Text), "]") {
		t.Errorf("%d messages of the person's one", len(got))
	}
}

// A value that overlaps itself may go on without end: it is named once, nothing after it is lost, and little is kept.
func TestHideAValueThatRepeatsWithoutEnd(t *testing.T) {
	h := hiding(strings.Repeat("ab", 10))
	var sent strings.Builder
	tell := func(text string) {
		for _, e := range h.event(acpagent.Event{Kind: "agent", MessageID: "message-1", Text: text}) {
			sent.WriteString(e.Text)
		}
	}
	tell("x")
	for range 2000 {
		tell("aba")
		tell("b")
		if kept := len(h.streams["agent message-1"].buf); kept > 1000 {
			t.Fatalf("%d bytes are kept", kept)
		}
	}
	tell(" and more")
	if got := sent.String(); got != "x[hidden: TOKEN] and more" {
		t.Errorf("sent %.200q", got)
	}
}

// What an agent says leaves here in few places. A new one must clean it as these do, then be added.
func TestHideCoversEveryPlaceThatTellsWhatAnAgentSaid(t *testing.T) {
	known := map[string]string{
		"wireEvent":               "is given events that hide.event has cleaned",
		"pass":                    "a preview whose bytes were searched, or reet's own words",
		"sendUsage":               "numbers",
		"settleChatWaitingStatus": "a state",
		"flush":                   "sends again what was cleaned",
		"control":                 "hide.controls and hide.commands",
		"question":                "hide.text",
		"chatResult":              "hide.text, by hiddenError",
		"result":                  "reet's own words",
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	found := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(gotoken.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		named := func(e ast.Expr, names ...string) bool {
			s, ok := e.(*ast.SelectorExpr)
			return ok && slices.Contains(names, s.Sel.Name)
		}
		for _, d := range tree.Decls {
			name := "a declaration in " + file
			if f, ok := d.(*ast.FuncDecl); ok {
				name = f.Name.Name
			}
			ast.Inspect(d, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit: // an empty one says nothing until it is filled, which the next cases see
					found[name] = found[name] || len(n.Elts) > 0 && named(n.Type, "ACPEvent", "ACPControlResult")
					for _, e := range n.Elts {
						kv, ok := e.(*ast.KeyValueExpr)
						if !ok || !named(n.Type, "Result") {
							continue
						}
						_, fixed := kv.Value.(*ast.BasicLit)
						key, _ := kv.Key.(*ast.Ident)
						found[name] = found[name] || key != nil && key.Name == "Detail" && !fixed && !named(kv.Value, "ConflictStarting", "FolderGone")
					}
				case *ast.AssignStmt:
					for _, r := range n.Rhs {
						lit, ok := r.(*ast.CompositeLit)
						found[name] = found[name] || ok && len(n.Lhs) == 1 && named(lit.Type, "ACPEvent", "ACPControlResult") && n.Tok == gotoken.DEFINE
					}
				case *ast.ValueSpec:
					found[name] = found[name] || named(n.Type, "ACPEvent", "ACPControlResult")
				case *ast.CallExpr:
					f, _ := n.Fun.(*ast.Ident)
					found[name] = found[name] || f != nil && f.Name == "new" && named(n.Args[0], "ACPEvent", "ACPControlResult")
				}
				return true
			})
		}
	}
	for name, is := range found {
		if is && known[name] == "" {
			t.Errorf("%s tells the controller something: hide the variables' values in what comes from an agent, then list it here", name)
		}
	}
	for name := range known {
		if !found[name] {
			t.Errorf("%s is listed and tells nothing", name)
		}
	}
}

func TestHideCutsNoOrdinaryText(t *testing.T) {
	text := strings.Repeat("x", 3000) + "[hidden: " + strings.Repeat("y", 9000)
	near := strings.Repeat("x", 8<<10-20) + "[hidden: " + strings.Repeat("y", 200)
	for name, c := range map[string]struct {
		vars []projectvars.Variable
		text string
		want int
	}{
		"no variables":             {nil, text, 8 << 10},
		"no variables, at the cut": {nil, near, 8 << 10},
		"far from the cut":         {[]projectvars.Variable{token(routedValue)}, text, 8 << 10},
	} {
		sup, cs, _, out := hidingChat(t, c.vars...)
		sup.publish(cs, acpagent.Event{Kind: "user", Text: c.text})
		if got := out.events("user"); len(got) != 1 || len(got[0].Text) != c.want {
			t.Errorf("%s: %d bytes are kept, want %d", name, len(got[0].Text), c.want)
		}
	}
}

// unhidden is text without what the hider must hide of it, worked out slowly and another way than hide.go does: each
// character of text as JSON writes it, one by one, against each value.
func unhidden(text string, values []string) string {
	type mark struct {
		raw, read string
		hide      bool
	}
	var marks []*mark
	escape := regexp.MustCompile(`^(?:\\u[dD][89abAB][0-9a-fA-F]{2}\\u[dD][c-fC-F][0-9a-fA-F]{2}|\\u[0-9a-fA-F]{4}|\\["\\/bfnrt])`)
	for rest := text; rest != ""; {
		m := &mark{}
		if m.raw = escape.FindString(rest); m.raw != "" {
			_ = json.Unmarshal([]byte(`"`+m.raw+`"`), &m.read)
		} else {
			_, n := utf8.DecodeRuneInString(rest)
			m.raw, m.read = rest[:n], rest[:n]
		}
		marks, rest = append(marks, m), rest[len(m.raw):]
	}
	unfinished := len(marks)
	if at := regexp.MustCompile(`(?:\\u[dD][89abAB][0-9a-fA-F]{2})?(?:\\|\\u[0-9a-fA-F]{0,3})$|\\u[dD][89abAB][0-9a-fA-F]{2}$`).FindStringIndex(text); at != nil {
		n := len(text)
		for unfinished > 0 && n > at[0] {
			unfinished--
			n -= len(marks[unfinished].raw)
		}
		if n < at[0] {
			unfinished = len(marks) // it is the end of a whole escape
		}
	}
	for _, value := range values {
		most := func(s string) bool {
			return len(s) < len(value) && strings.HasPrefix(value, s) && 2*len(s) >= len(value) && utf8.RuneCountInString(s) >= 4
		}
		for i := range marks {
			raw, read := "", ""
			for j := i; j < len(marks); j++ {
				raw += marks[j].raw
				read += marks[j].read
				end := j == len(marks)-1
				whole := read == value
				part := j+1 == unfinished && most(read)
				for k := range marks[i].raw {
					whole = whole || strings.HasPrefix(raw[k:], value) && k+len(value) > len(raw)-len(marks[j].raw)
					part = part || end && most(raw[k:])
				}
				if whole || part {
					for _, m := range marks[i : j+1] {
						m.hide = true
					}
				}
				if part {
					for _, m := range marks[j+1:] {
						m.hide = true
					}
				}
			}
		}
	}
	var out strings.Builder
	for _, m := range marks {
		if !m.hide {
			out.WriteString(m.raw)
		}
	}
	return out.String()
}

// Random values and texts, written by random writers of JSON and split anywhere: the same is sent as for the whole at once,
// it holds no value, and it loses nothing else. It runs for longer with REET_HIDE_ROUNDS set.
func TestHideAgainstRandomTexts(t *testing.T) {
	rounds := 4000
	if n, err := strconv.Atoi(os.Getenv("REET_HIDE_ROUNDS")); err == nil {
		rounds = n
	}
	random := rand.New(rand.NewSource(1481))
	pick := func(from ...string) string { return from[random.Intn(len(from))] }
	write := func(text string) string { // as some writer of JSON may
		var out strings.Builder
		for _, r := range text {
			plain, _ := json.Marshal(string(r))
			switch random.Intn(5) {
			case 0:
				if high, low := utf16.EncodeRune(r); high != utf8.RuneError {
					fmt.Fprintf(&out, `\u%04x\u%04X`, high, low)
				} else {
					fmt.Fprintf(&out, pick(`\u%04x`, `\u%04X`), r)
				}
			case 1:
				if r == '/' {
					out.WriteString(`\/`)
					continue
				}
				fallthrough
			default:
				if r < ' ' || r == '"' || r == '\\' {
					out.WriteString(strings.Trim(string(plain[:len(plain)-1]), `"`))
					if r == '"' {
						out.WriteString(`"`)
					}
				} else {
					out.WriteRune(r)
				}
			}
		}
		return out.String()
	}
	hostile := []string{"a", "b", "ab", "aba", "n", "u", "0", "\"", "\\", "/", "<", "&", "+", "=", "é", "世", "𝄞", "\u2028", "u0061", "\\u0061", "\\n"}
	for round := range rounds {
		var values []string
		for len(values) < 1+random.Intn(3) {
			value := ""
			if len(values) > 0 && random.Intn(3) == 0 {
				value = values[0][:len(values[0])/2]
				for !utf8.ValidString(value) {
					value = value[:len(value)-1]
				}
			}
			unit := pick(hostile...)
			for utf8.RuneCountInString(value) < 8+random.Intn(6) {
				if random.Intn(3) > 0 {
					unit = pick(hostile...) // or the same again, so that it overlaps itself
				}
				value += unit
			}
			values = append(values, value)
		}
		h := hiding(values...)
		values = values[:0] // as it looks for them, without spaces at their ends
		for _, s := range h.secrets {
			values = append(values, s.text)
		}
		inJSON := random.Intn(3) > 0
		text := ""
		for range 1 + random.Intn(8) {
			part := pick(hostile...)
			switch random.Intn(4) {
			case 0:
				part = pick(values...)
			case 1:
				part = pick(values...)
				for part = part[:random.Intn(len(part))]; !utf8.ValidString(part); {
					part = part[:len(part)-1]
				}
			}
			if inJSON {
				part = write(part)
			}
			text += part
		}
		var pieces []string
		for rest := text; rest != ""; {
			n := 1 + random.Intn(min(len(rest), 9))
			for n < len(rest) && !utf8.RuneStart(rest[n]) {
				n++
			}
			pieces, rest = append(pieces, rest[:n]), rest[n:]
		}
		got, want := sentText(t, h, pieces...), h.take(&told{}, text, ended, hiddenText)
		if got != want {
			t.Fatalf("round %d: values %q, pieces %q: sent %q, and at once %q", round, values, pieces, got, want)
		}
		if inJSON {
			var before, after string
			if err := json.Unmarshal([]byte(`"`+text+`"`), &before); err != nil {
				t.Fatalf("round %d: the test's own %q: %v", round, text, err)
			}
			if err := json.Unmarshal([]byte(`"`+got+`"`), &after); err != nil {
				t.Fatalf("round %d: values %q: %q was sent as %q: %v", round, values, text, got, err)
			}
		}
		// All but the values is there, in its order, and nothing of them.
		left := regexp.MustCompile(`\[hidden: (start of )?[A-Z]+\]`).ReplaceAllString(got, "")
		if want := unhidden(text, values); left != want {
			t.Fatalf("round %d: values %q: of %q, %q is left, want %q", round, values, text, left, want)
		}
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
