//go:build linux || darwin

package terminalagent

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	// minHidden is the fewest characters of a value that are hidden: fewer match ordinary text.
	minHidden = 8
	// minStart is the fewest characters of the start of a value that are hidden where a text ended.
	minStart = 4
	// maxPiece is the text wireEvent keeps of one event.
	maxPiece = 8 << 10
	// maxStreams bounds the messages whose last few bytes are remembered.
	maxStreams = 256
)

// secret is a value to hide, and its variable's name.
type secret struct{ text, name string }

// hider replaces the values of a chat's variables in all that its agent says, before any of it leaves the machine: the
// controller keeps chat text. An altered or encoded copy of a value is not found, except as JSON escapes it.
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
// sent as hidden, so that the rest of the same value is dropped and not named again. buf never starts inside an escape.
type told struct {
	buf  string
	done int
	open bool
}

// ending is what is known of where a text ends.
type ending int

const (
	more     ending = iota // the rest of it may follow
	complete               // it ends as its writer ended it: `rm -r /srv/data` is not the start of /srv/data-backup
	cut                    // its reader cut it, perhaps in a value
	ended                  // no more of it came, and it may have been about to tell a value
)

// span is a stretch of text to hide. size is the length of the value, or of the part of it that is there with start set.
type span struct {
	from, to, size int
	name           string
	start          bool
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
		if utf8.RuneCountInString(value) >= minHidden && !slices.ContainsFunc(h.secrets, func(s secret) bool { return s.text == value }) {
			h.secrets = append(h.secrets, secret{value, v.Name})
		}
	}
	if len(h.secrets) == 0 {
		return nil
	}
	slices.SortStableFunc(h.secrets, func(a, b secret) int { return cmp.Compare(len(b.text), len(a.text)) })
	return h
}

// reading is a text as JSON would read it inside a string, and where each part of that stands in the text.
type reading struct {
	text    string
	escapes []escape
	// rest is where an escape begins that the end of the text leaves unfinished, or the text's length.
	rest int
}

// escape is raw[from:to], read as text[at:end].
type escape struct{ from, to, at, end int }

func read(raw string) reading {
	i := strings.IndexByte(raw, '\\')
	if i < 0 {
		return reading{text: raw, rest: len(raw)}
	}
	var out strings.Builder
	r := reading{rest: len(raw)}
	for at := 0; ; {
		out.WriteString(raw[at:i])
		char, n := unescape(raw[i:])
		if n < 0 {
			r.rest = i
			break
		}
		if n == 0 { // no escape, as in a text that is not JSON
			out.WriteByte('\\')
			at = i + 1
		} else {
			start := out.Len()
			out.WriteRune(char)
			at = i + n
			r.escapes = append(r.escapes, escape{i, at, start, out.Len()})
		}
		next := strings.IndexByte(raw[at:], '\\')
		if next < 0 {
			out.WriteString(raw[at:])
			break
		}
		i = at + next
	}
	r.text = out.String()
	return r
}

// unescape reads the escape that s starts with. n is its length, 0 for none, or -1 if s ends within it.
func unescape(s string) (char rune, n int) {
	if len(s) == 1 {
		return 0, -1
	}
	if i := strings.IndexByte(`"\/bfnrt`, s[1]); i >= 0 {
		return rune("\"\\/\b\f\n\r\t"[i]), 2
	}
	char, n = hex4(s)
	if n <= 0 || !utf16.IsSurrogate(char) {
		return char, n
	}
	low, m := hex4(s[n:])
	if m < 0 && char < 0xdc00 {
		return 0, -1
	}
	if pair := utf16.DecodeRune(char, low); m > 0 && pair != utf8.RuneError {
		return pair, n + m
	}
	return utf8.RuneError, n
}

// hex4 reads \uXXXX, as unescape does.
func hex4(s string) (rune, int) {
	for i := range 6 {
		switch {
		case i == len(s):
			return 0, -1
		case i == 0 && s[i] != '\\', i == 1 && s[i] != 'u', i > 1 && !strings.ContainsRune("0123456789abcdefABCDEF", rune(s[i])):
			return 0, 0
		}
	}
	v, _ := strconv.ParseUint(s[2:6], 16, 16)
	return rune(v), 6
}

// raw is where in the text the character at i of the reading stands.
func (r reading) raw(i int) int {
	n, _ := slices.BinarySearchFunc(r.escapes, i, func(e escape, i int) int {
		if e.end <= i {
			return -1
		}
		return 1
	})
	if n > 0 {
		i += r.escapes[n-1].to - r.escapes[n-1].end
	}
	return i
}

// round is from and to moved out of any escape that they fall in, which half of would be another character, or no JSON.
func (r reading) round(from, to int) (int, int) {
	outside := func(at int, end bool) int {
		n, _ := slices.BinarySearchFunc(r.escapes, at, func(e escape, at int) int {
			if e.to <= at {
				return -1
			}
			return 1
		})
		if n == len(r.escapes) || r.escapes[n].from >= at {
			return at
		}
		if end {
			return r.escapes[n].to
		}
		return r.escapes[n].from
	}
	return outside(from, false), outside(to, true)
}

// spans is each stretch of text that values cover, as they are or escaped. Values that overlap are hidden as one, by the
// longest one's name.
func (h *hider) spans(text string, r reading) []span {
	var found []span
	for _, s := range h.secrets {
		for at := 0; ; at++ {
			i := strings.Index(text[at:], s.text)
			if i < 0 {
				break
			}
			at += i
			from, to := r.round(at, at+len(s.text))
			found = append(found, span{from: from, to: to, size: len(s.text), name: s.name})
		}
		for at := 0; len(r.escapes) > 0; at++ {
			i := strings.Index(r.text[at:], s.text)
			if i < 0 {
				break
			}
			at += i
			found = append(found, span{from: r.raw(at), to: r.raw(at + len(s.text)), size: len(s.text), name: s.name})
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
		// A whole value names it before the start of a longer one.
		if last.start && !s.start || last.start == s.start && s.size > last.size {
			last.start, last.size, last.name = s.start, s.size, s.name
		}
	}
	return out
}

// tail is where the longest end of text that could be the start of a value begins, or len(text), and all of the end that is
// to be hidden as the start of one, by the longest one's name.
func (h *hider) tail(text string, r reading, end ending) (from int, part span) {
	from = r.rest
	look := func(in string, raw func(int) int) {
		if in == "" {
			return
		}
		last := in[len(in)-1]
		for _, s := range h.secrets {
			for n := min(len(s.text)-1, len(in)); n > 0; n-- {
				if s.text[n-1] != last || !strings.HasSuffix(in, s.text[:n]) {
					continue
				}
				at := raw(len(in) - n)
				from = min(from, at)
				if hidesStart(s.text, n, end) {
					if !part.start {
						part = span{from: at, to: len(text), start: true}
					}
					part.from = min(part.from, at)
					if n > part.size {
						part.size, part.name = n, s.name
					}
				}
				break
			}
		}
	}
	look(text, func(i int) int { i, _ = r.round(i, i); return i })
	if len(r.text) != len(text) {
		look(r.text, r.raw)
	}
	return from, part
}

// hidesStart says whether value[:n], with which a text ends, is hidden: most of a value is. In a text that was cut, so is
// what is long enough to be a value.
func hidesStart(value string, n int, end ending) bool {
	if end != cut && end != ended {
		return false
	}
	size := utf8.RuneCountInString(value[:n])
	return size >= minStart && 2*n >= len(value) || end == cut && size >= minHidden
}

// take adds piece to a stream and is what can be sent of it now: all but an end that could be the start of a value, or
// everything if no more is to follow.
func (h *hider) take(s *told, piece string, end ending, label string) string {
	s.buf += piece
	buf := s.buf
	r := read(buf)
	hide := h.spans(buf, r)
	from, part := h.tail(buf, r, end)
	stop := from
	if end != more {
		stop = len(buf)
		if part.start {
			hide = merged(append(hide, part))
		}
	}
	for _, v := range hide {
		// A value that the held end may yet be part of a longer one with. One that repeats itself could go on without end,
		// so past twice the longest value, each byte of it an escape, it is told of.
		if v.from < stop && v.to > stop {
			if stop = v.from; len(buf)-stop > 2*len(`\u0000`)*len(h.secrets[0].text) {
				stop = v.to
			}
		}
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
			name := v.name
			if v.start {
				name = "start of " + name
			}
			fmt.Fprintf(&out, label, name)
		}
		at, open = v.to, true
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

func (h *hider) once(s string, end ending, label string) string {
	if h == nil || s == "" {
		return s
	}
	return h.take(&told{}, s, end, label)
}

// text is s without the values, for a text that is told at once.
func (h *hider) text(s string) string { return h.once(s, complete, hiddenText) }

// upTo is text for one that was cut to limit bytes, or a little under so as to split no character, if it was longer.
func (h *hider) upTo(s string, limit int) string {
	if len(s) > limit-utf8.UTFMax {
		return h.once(s, cut, hiddenText)
	}
	return h.text(s)
}

// in says whether s holds a whole value.
func (h *hider) in(s string) bool { return h != nil && len(h.spans(s, read(s))) > 0 }

// cutTo is cutText without leaving part of a replacement.
func (h *hider) cutTo(s string, limit int) string {
	out := cutText(s, limit)
	if h == nil || len(out) == len(s) {
		return out
	}
	const open, longest = "[hidden: ", len("[hidden: start of ]") + 64 // with the longest name
	from := max(0, len(out)-longest)
	if at := strings.LastIndex(s[from:min(len(s), len(out)+len(open)-1)], open); at >= 0 && from+at < len(out) && !strings.Contains(out[from+at:], "]") {
		return out[:from+at]
	}
	return out
}

// streamed is the key of the text that an event adds to, "" for one that stands alone, and whether more of it may follow.
// The browser and the controller join the same ones (web/src/lib/chat.ts, internal/terminalbroker/chat.go).
func streamed(e acpagent.Event) (key string, goesOn bool) {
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
	key, goesOn := streamed(e)
	if h.held != key {
		out = h.release()
	}
	clean, err := h.fields(e)
	if err != nil {
		return append(out, leftOut(e)...)
	}
	if key == "" {
		end := complete
		if e.Kind == "tool" { // its output may have broken off
			end = ended
		}
		clean.Text = h.once(e.Text, end, hiddenText)
		return append(out, clean)
	}
	s := h.streams[key]
	if s == nil {
		s = &told{}
	}
	end := complete
	if goesOn {
		end = more
	} else if e.Kind == "tool" {
		end = ended
	} else if len(e.Text) > maxPiece-utf8.UTFMax {
		end = cut
	}
	text := h.take(s, e.Text, end, hiddenText)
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
	if !goesOn {
		// The person's one message stays one.
		clean.Text = text
		return append(out, clean)
	}
	return append(out, pieces(clean, text)...)
}

// release is the text held back, for when nothing more of it is known to come. The caller holds h.mu.
func (h *hider) release() []acpagent.Event {
	if h == nil || h.held == "" {
		return nil
	}
	text := h.take(h.streams[h.held], "", ended, hiddenText)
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
		*id = h.once(*id, complete, hiddenID)
	}
	for _, text := range []*string{&e.Title, &e.Path, &e.Reason} {
		*text = h.text(*text)
	}
	// What internal/acpagent has cut by now: an error, and what an approval is for, which it marks.
	e.Detail = h.upTo(e.Detail, 200)
	for _, text := range []*string{&e.Command, &e.Diff} {
		if e.Kind == "permission" && e.Truncated {
			*text = h.upTo(*text, 10<<10)
		} else {
			*text = h.text(*text)
		}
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
		q.Message, q.ToolCallID = h.cutTo(h.text(q.Message), terminalproto.MaxACPQuestionMessage), h.once(q.ToolCallID, complete, hiddenID)
		q.Fields = slices.Clone(q.Fields)
		for i := range q.Fields {
			f := &q.Fields[i]
			f.Title, f.Description = h.cutTo(h.text(f.Title), terminalproto.MaxACPQuestionLabel), h.cutTo(h.text(f.Description), terminalproto.MaxACPQuestionDescription)
			f.Options = slices.Clone(f.Options)
			for j := range f.Options {
				o := &f.Options[j]
				if h.in(o.Value) {
					return e, errHeldInAnswer
				}
				o.Label, o.Description = h.cutTo(h.text(o.Label), terminalproto.MaxACPQuestionLabel), h.cutTo(h.text(o.Description), terminalproto.MaxACPQuestionDescription)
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
		c.Description = h.cutTo(h.text(c.Description), terminalproto.MaxACPCommandDescriptionBytes)
		c.Hint = h.cutTo(h.text(c.Hint), terminalproto.MaxACPCommandHintBytes)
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
