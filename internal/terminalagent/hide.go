//go:build linux || darwin

package terminalagent

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	// minHidden is the fewest characters of a value, or of the start of one, that are hidden: fewer match ordinary text.
	minHidden = 8
	// shortestCut is under the shortest length internal/acpagent cuts a text to (safeRPCText's 200 bytes, less the part of
	// a character it drops). A text this long may end part of the way through a value.
	shortestCut = 196
	// maxPiece is the text wireEvent keeps of one event.
	maxPiece = 8 << 10
	// maxStreams bounds the messages whose last few bytes are remembered.
	maxStreams = 256
)

// secret is one way that a value may be written, and its variable's name.
type secret struct{ text, name string }

// hider replaces the values of a chat's variables in all that its agent says, before any of it leaves the machine: the
// controller keeps chat text. An altered or encoded copy of a value is not found, except as JSON writes it.
//
// Streamed text is held back while its end could be the start of a value. Of each message it remembers that end once it is
// sent too, so that a value split by another event is still found. It holds values: never log one. A nil hider hides nothing.
type hider struct {
	// mu is held from cleaning an event until it is delivered, so that text held back keeps its place.
	mu      sync.Mutex
	secrets []secret // longest first
	streams map[string]*told
	held    string // the key in streams of the text held back, "" for none
	// next is the event that the held text will be sent as.
	next acpagent.Event
}

// told is the end of one text that comes in pieces: buf[:done] has been sent. open is set where the last of that was
// sent as hidden, so that the rest of the same value is dropped and not named again.
type told struct {
	buf  string
	done int
	open bool
}

// span is a stretch of text to hide.
type span struct {
	from, to, longest int
	name              string
}

// newHider is nil where there is nothing to hide.
func newHider(vars []projectvars.Variable) *hider {
	h := &hider{streams: map[string]*told{}}
	for _, v := range vars {
		value := v.Value
		// The program that prints it, or an agent quoting it, may drop the spaces at its ends.
		if trimmed := strings.TrimSpace(value); utf8.RuneCountInString(trimmed) >= minHidden {
			value = trimmed
		}
		if utf8.RuneCountInString(value) < minHidden {
			continue
		}
		for _, text := range written(value) {
			if !slices.ContainsFunc(h.secrets, func(s secret) bool { return s.text == text }) {
				h.secrets = append(h.secrets, secret{text, v.Name})
			}
		}
	}
	if len(h.secrets) == 0 {
		return nil
	}
	slices.SortStableFunc(h.secrets, func(a, b secret) int { return cmp.Compare(len(b.text), len(a.text)) })
	return h
}

// written is a value as it is, and inside a JSON string as the usual writers escape it.
func written(value string) []string {
	var plain bytes.Buffer
	enc := json.NewEncoder(&plain)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value) // a string always encodes
	inner := strings.TrimSuffix(plain.String(), "\n")
	inner = inner[1 : len(inner)-1]
	html, _ := json.Marshal(value)
	var ascii strings.Builder
	for _, r := range inner {
		switch {
		case r < utf8.RuneSelf:
			ascii.WriteRune(r)
		case r > 0xffff:
			high, low := utf16.EncodeRune(r)
			fmt.Fprintf(&ascii, `\u%04x\u%04x`, high, low)
		default:
			fmt.Fprintf(&ascii, `\u%04x`, r)
		}
	}
	return []string{value, inner, string(html[1 : len(html)-1]), ascii.String(), strings.ReplaceAll(ascii.String(), "/", `\/`)}
}

// spans is each stretch of text that values cover. Values that overlap are hidden as one, by the longest one's name.
func (h *hider) spans(text string) []span {
	var found []span
	for _, s := range h.secrets {
		for at := 0; ; at++ {
			i := strings.Index(text[at:], s.text)
			if i < 0 {
				break
			}
			at += i
			found = append(found, span{at, at + len(s.text), len(s.text), s.name})
		}
	}
	return merged(found)
}

func merged(found []span) []span {
	if len(found) < 2 {
		return found
	}
	slices.SortStableFunc(found, func(a, b span) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(b.to, a.to))
	})
	out := found[:1]
	for _, s := range found[1:] {
		last := &out[len(out)-1]
		if s.from >= last.to {
			out = append(out, s)
			continue
		}
		last.to = max(last.to, s.to)
		if s.longest > last.longest {
			last.longest, last.name = s.longest, s.name
		}
	}
	return out
}

// tail is where the longest end of text that could be the start of a value begins, or len(text). With part set, partial is
// the part of it to hide although no more of the value came: most of a value, or in a text that may have been cut, any of
// one, in each case from minHidden characters.
func (h *hider) tail(text string, cut bool) (from int, partial span) {
	from = len(text)
	if text == "" {
		return from, partial
	}
	last := text[len(text)-1]
	for _, s := range h.secrets {
		for n := min(len(s.text)-1, len(text)); n > 0; n-- {
			if s.text[n-1] != last || !strings.HasSuffix(text, s.text[:n]) {
				continue
			}
			from = min(from, len(text)-n)
			if n > partial.longest && (cut || 2*n >= len(s.text)) && utf8.RuneCountInString(s.text[:n]) >= minHidden {
				partial = span{len(text) - n, len(text), n, s.name}
			}
			break
		}
	}
	return from, partial
}

// take adds piece to a stream and is what can be sent of it now: all but an end that could be the start of a value or,
// with all set, everything. cut says that piece may have been cut short.
func (h *hider) take(s *told, piece string, all, cut bool, label string) string {
	s.buf += piece
	buf := s.buf
	hide := h.spans(buf)
	from, partial := h.tail(buf, cut)
	stop := from
	for _, v := range hide {
		// A value that the held end may yet be part of a longer one with.
		if v.from < from && v.to > from {
			stop = v.from
		}
	}
	// Only a value that repeats itself without end is held for this long.
	if len(buf)-max(stop, s.done) > 2*len(h.secrets[0].text) {
		all = true
	}
	if all {
		stop = len(buf)
		if partial.to > 0 {
			hide = merged(append(hide, partial))
		}
	}
	if len(hide) == 0 {
		at := max(stop, s.done)
		keep := min(from, stop)
		text := buf[s.done:at]
		s.buf, s.done, s.open = strings.Clone(buf[keep:]), at-keep, s.open && at == s.done
		return text
	}
	var out strings.Builder
	at, open := s.done, s.open
	for _, v := range hide {
		if v.to <= at {
			continue
		}
		if v.from >= stop {
			break
		}
		if v.from > at {
			out.WriteString(buf[at:v.from])
		}
		if !open || v.from >= s.done {
			fmt.Fprintf(&out, label, v.name)
		}
		at, open = min(v.to, stop), true
	}
	if at < stop {
		out.WriteString(buf[at:stop])
		at, open = stop, false
	}
	keep := min(from, stop)
	s.buf, s.done, s.open = strings.Clone(buf[keep:]), at-keep, open
	return out.String()
}

const (
	hiddenText = "[hidden: %s]"
	// hiddenID keeps an agent's id one that the controller takes.
	hiddenID = "hidden-%s"
)

func (h *hider) whole(s, label string) string {
	if h == nil || s == "" {
		return s
	}
	return h.take(&told{}, s, true, len(s) >= shortestCut, label)
}

// text is s without the values, for a text that is told at once.
func (h *hider) text(s string) string { return h.whole(s, hiddenText) }

// cut is text for one that may end part of the way through a value.
func (h *hider) cut(s string) string {
	if h == nil {
		return s
	}
	return h.take(&told{}, s, true, true, hiddenText)
}

// in says whether s holds a value.
func (h *hider) in(s string) bool { return h.text(s) != s }

// inBytes says whether data, such as an image's own text, holds a value.
func (h *hider) inBytes(data []byte) bool {
	return h != nil && slices.ContainsFunc(h.secrets, func(s secret) bool { return bytes.Contains(data, []byte(s.text)) })
}

// streamed is the key of the text that an event adds to, "" for one that stands alone, and whether more of it may follow.
// The browser and the controller join the same ones (web/src/lib/chat.ts, internal/terminalbroker/chat.go).
func streamed(e acpagent.Event) (key string, more bool) {
	switch {
	case e.Kind == "agent":
		return "agent " + e.MessageID, true
	case e.Kind == "tool" && e.ToolKind == "think":
		return "tool " + e.ToolCallID, e.Status == "in_progress"
	case e.Kind == "user":
		// Each piece is a message of its own to them, so none of it may wait.
		return "user", false
	}
	return "", false
}

// event is what to send for e, in order: first the text that was held back, if e does not carry on from it. An event that
// cannot be cleaned is left out, and the chat says so. The caller holds h.mu until it has delivered them.
func (h *hider) event(e acpagent.Event) (out []acpagent.Event) {
	defer func() {
		if recover() != nil {
			out = append(out, leftOut(e)...)
		}
	}()
	key, more := streamed(e)
	if h.held != key {
		out = h.release()
	}
	clean, err := h.fields(e)
	if err != nil {
		return append(out, leftOut(e)...)
	}
	if key == "" {
		clean.Text = h.text(e.Text)
		return append(out, clean)
	}
	s := h.streams[key]
	if s == nil {
		s = &told{}
	}
	text := h.take(s, e.Text, !more, !more && len(e.Text) >= shortestCut, hiddenText)
	if s.buf == "" {
		delete(h.streams, key)
	} else {
		if len(h.streams) >= maxStreams {
			clear(h.streams)
		}
		h.streams[key] = s
	}
	h.held = ""
	if s.done < len(s.buf) {
		h.held = key
		h.next = acpagent.Event{Kind: clean.Kind, MessageID: clean.MessageID, ToolCallID: clean.ToolCallID, Title: clean.Title, ToolKind: clean.ToolKind, Status: clean.Status}
	}
	if text == "" && e.Text != "" && e.Kind != "tool" {
		return out
	}
	return append(out, pieces(clean, text)...)
}

// release is the text held back, for when nothing more of it is known to come. The caller holds h.mu.
func (h *hider) release() []acpagent.Event {
	if h == nil || h.held == "" {
		return nil
	}
	text := h.take(h.streams[h.held], "", true, false, hiddenText)
	h.held = ""
	if text == "" {
		return nil
	}
	return pieces(h.next, text)
}

// pieces is e with text, in as many events as wireEvent needs to cut none of it.
func pieces(e acpagent.Event, text string) (out []acpagent.Event) {
	for len(text) > maxPiece {
		e.Text = cutText(text, maxPiece)
		text = text[len(e.Text):]
		out = append(out, e)
	}
	e.Text = text
	return append(out, e)
}

var errHeldInAnswer = errors.New("a value is in what the agent must be answered with")

// fields is e with every field but Text clean. Kind, a status's State and Code, and a tool's ToolKind and Status are words
// of the protocol, which drops an event with any other; Usage is numbers and a currency, and does not come here.
func (h *hider) fields(e acpagent.Event) (acpagent.Event, error) {
	for _, id := range []*string{&e.MessageID, &e.ToolCallID, &e.PermissionID, &e.QuestionID} {
		*id = h.whole(*id, hiddenID)
	}
	for _, text := range []*string{&e.Title, &e.Command, &e.Path, &e.Diff, &e.Reason, &e.Detail} {
		*text = h.text(*text)
	}
	if e.Kind != "tool" {
		e.ToolKind, e.Status = h.text(e.ToolKind), h.text(e.Status)
	}
	if e.Kind != "status" {
		e.State = h.text(e.State)
	}
	e.Locations = slices.Clone(e.Locations)
	for i := range e.Locations {
		e.Locations[i] = h.text(e.Locations[i])
	}
	if e.Preview != nil {
		p := *e.Preview
		if p.Name == "" || p.Name == lastOf(p.Path) {
			// Taken from the path, which a value with a / in it would have been cut by.
			p.Name = lastOf(h.text(p.Path))
		}
		p.Name = h.text(p.Name)
		e.Preview = &p
	}
	if e.Question != nil {
		q := *e.Question
		q.Message, q.ToolCallID = h.text(q.Message), h.whole(q.ToolCallID, hiddenID)
		q.Fields = slices.Clone(q.Fields)
		for i := range q.Fields {
			f := &q.Fields[i]
			f.Title, f.Description = h.text(f.Title), h.text(f.Description)
			f.Options = slices.Clone(f.Options)
			for j := range f.Options {
				o := &f.Options[j]
				if h.in(o.Value) {
					return e, errHeldInAnswer
				}
				o.Label, o.Description = h.text(o.Label), h.text(o.Description)
			}
			if h.in(f.Key) || h.in(string(f.Kind)) {
				return e, errHeldInAnswer
			}
		}
		e.Question = &q
	}
	return e, nil
}

// lastOf is the last part of a path, as the preview's own name is made from it.
func lastOf(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// leftOut stands for an event that could not be cleaned: a notice, and of the event only reet's own words, so that a turn
// still ends and an approval can still be refused. A question without its form is one that publish cancels.
func leftOut(e acpagent.Event) []acpagent.Event {
	why := acpagent.Event{Kind: "notice", Bad: true, Text: "reet left out part of this chat: it could not be shown without the value of one of the project's variables."}
	bare := acpagent.Event{Kind: e.Kind, PermissionID: e.PermissionID, QuestionID: e.QuestionID, State: e.State, Code: e.Code,
		Background: e.Background, Allow: e.Allow, Asked: e.Asked, Reason: e.Reason}
	switch e.Kind {
	case "agent", "user", "tool", "notice", "preview":
		return []acpagent.Event{why}
	case "permission":
		bare.Title, bare.Command, bare.Truncated = "A tool call", why.Text, true
	}
	return []acpagent.Event{why, bare}
}

// controls is an agent's settings without any that holds a value: they are ids, so none can be shown in part.
func (h *hider) controls(state terminalproto.ACPControls) terminalproto.ACPControls {
	if h == nil {
		return state
	}
	if h.in(state.Model) {
		state.Model = ""
	}
	options := make([]terminalproto.ACPSetting, 0, len(state.Options))
	for _, o := range state.Options {
		if h.in(o.ID) || h.in(o.Current) {
			continue
		}
		o.Values = slices.DeleteFunc(slices.Clone(o.Values), h.in)
		options = append(options, o)
	}
	state.Options = options
	return state
}

// commands is an agent's commands with the values hidden, without any whose name holds one.
func (h *hider) commands(list []terminalproto.ACPCommand) []terminalproto.ACPCommand {
	if h == nil {
		return list
	}
	out := make([]terminalproto.ACPCommand, 0, len(list))
	for _, c := range list {
		if h.in(c.Name) {
			continue
		}
		c.Description = cutText(h.text(c.Description), terminalproto.MaxACPCommandDescriptionBytes)
		c.Hint = cutText(h.text(c.Hint), terminalproto.MaxACPCommandHintBytes)
		out = append(out, c)
	}
	return out
}

// hiddenError is why a chat did not start, which may be in its agent's words, with what those must not show.
type hiddenError struct {
	error
	hide *hider
}

func (e hiddenError) Unwrap() error { return e.error }

// hiderOf is what to hide in the words of err.
func hiderOf(err error) *hider {
	var hidden hiddenError
	errors.As(err, &hidden)
	return hidden.hide
}
