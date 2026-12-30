package cliui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestOutputLinesWrapStripAndIndent(t *testing.T) {
	lines := outputLines("\x1b[31mone\x1b[0m\r\ntwo\tthree\n", 8)
	for _, line := range lines {
		if ansi.StringWidth(line) > 8 {
			t.Fatalf("%q is wider than 8", line)
		}
		if strings.ContainsAny(line, "\x1b\r") {
			t.Fatalf("escape or carriage return survived: %q", line)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "one") {
		t.Fatal(lines)
	}
}

func TestOutputModelShowsStreamedOutputAndFinalStatus(t *testing.T) {
	buf := newOutputBuffer()
	buf.Write([]byte("checking binary\n"))
	m := outputModel{label: "reet doctor", width: 60, height: 12, running: true, follow: true, buf: buf}
	m, _ = updateOutput(m, tea.WindowSizeMsg{Width: 60, Height: 12})
	view := m.View().Content
	if !strings.Contains(view, "reet doctor") || !strings.Contains(view, "Working") || !strings.Contains(view, "checking binary") {
		t.Fatal(view)
	}
	m, _ = updateOutput(m, outputResult{code: 3})
	view = m.View().Content
	if !strings.Contains(view, "Failed (exit 3)") || !strings.Contains(view, "Enter / Esc home") {
		t.Fatal(view)
	}
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.stop || m.quit {
		t.Fatalf("finished output did not return home on Escape: stop=%v quit=%v", m.stop, m.quit)
	}
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if !m.stop || !m.quit {
		t.Fatal("q did not ask to exit home")
	}
}

func TestOutputScrollKeepsEarlierLinesVisible(t *testing.T) {
	buf := newOutputBuffer()
	for i := 0; i < 30; i++ {
		buf.Write([]byte("line\n"))
	}
	m := outputModel{label: "x", width: 30, height: 8, running: true, follow: true, buf: buf}
	m, _ = updateOutput(m, tea.WindowSizeMsg{Width: 30, Height: 8})
	if !strings.Contains(m.View().Content, "line") {
		t.Fatal("no output")
	}
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyUp})
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyUp})
	if m.follow || m.offset != 2 {
		t.Fatalf("offset=%d follow=%v", m.offset, m.follow)
	}
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	if !m.follow || m.offset != 0 {
		t.Fatalf("end did not follow output: offset=%d follow=%v", m.offset, m.follow)
	}
}

func updateOutput(m outputModel, msg tea.Msg) (outputModel, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(outputModel), cmd
}

func TestCancellingOutputWorkKeepsTheRendererAlive(t *testing.T) {
	original := runOutputProgram
	defer func() { runOutputProgram = original }()
	started := make(chan struct{})
	runOutputProgram = func(ctx context.Context, _ io.Reader, _ io.Writer, m outputModel) (outputModel, error) {
		next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		next, _ = next.(outputModel).Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
		m = next.(outputModel)
		if err := ctx.Err(); err != nil {
			t.Fatalf("renderer context was cancelled with the work: %v", err)
		}
		select {
		case result := <-m.done:
			next, _ = m.Update(result)
			m = next.(outputModel)
		case <-time.After(5 * time.Second):
			t.Fatal("work did not stop after cancellation")
		}
		return m, nil
	}
	code, quit, _, err := RunOutput(context.Background(), strings.NewReader(""), io.Discard, "x", false, func(ctx context.Context, _ io.Writer) (int, error) {
		close(started)
		<-ctx.Done()
		return 130, nil
	})
	if err != nil || quit || code != 130 {
		t.Fatalf("code=%d quit=%v err=%v", code, quit, err)
	}
}

func TestARunningCommandIsCancelledOnlyWhenAsked(t *testing.T) {
	esc, enter := tea.KeyPressMsg{Code: tea.KeyEscape}, tea.KeyPressMsg{Code: tea.KeyEnter}
	letter := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	for _, tc := range []struct {
		name      string
		keys      []tea.KeyPressMsg
		cancelled bool
		quits     bool // once the command has stopped
	}{
		{"Enter", []tea.KeyPressMsg{enter}, false, false},
		{"Escape alone", []tea.KeyPressMsg{esc}, false, false},
		{"Escape, Enter", []tea.KeyPressMsg{esc, enter}, false, false},
		{"Escape, y", []tea.KeyPressMsg{esc, letter('y')}, true, false},
		{"q, n", []tea.KeyPressMsg{letter('q'), letter('n')}, false, false},
		{"q, y", []tea.KeyPressMsg{letter('q'), letter('y')}, true, true},
		{"Ctrl+C", []tea.KeyPressMsg{ctrlC}, true, false},
	} {
		cancelled := false
		m := outputModel{width: 60, height: 12, running: true, buf: newOutputBuffer(), cancel: func() { cancelled = true }}
		for _, k := range tc.keys {
			var cmd tea.Cmd
			if m, cmd = updateOutput(m, k); cmd != nil {
				t.Fatalf("%s: left the view while the command was running", tc.name)
			}
		}
		if cancelled != tc.cancelled {
			t.Fatalf("%s: cancelled=%v", tc.name, cancelled)
		}
		m, cmd := updateOutput(m, outputResult{})
		if m.asking != "" || (cmd != nil) != tc.quits || m.quit != tc.quits {
			t.Fatalf("%s: asking=%q quit=%v", tc.name, m.asking, m.quit)
		}
	}
	m := outputModel{width: 60, height: 12, running: true, buf: newOutputBuffer()}
	m, _ = updateOutput(m, esc)
	if !strings.Contains(m.View().Content, "Cancel it?") {
		t.Fatal(m.View().Content)
	}
}

func TestScrollingStopsAtTheEndsAndHoldsStillAsOutputArrives(t *testing.T) {
	buf := newOutputBuffer()
	for i := range 100 {
		fmt.Fprintf(buf, "line %d\n", i)
	}
	m := outputModel{running: true, buf: buf}
	m, _ = updateOutput(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	top := func() string { return strings.TrimSpace(strings.Split(m.View().Content, "\n")[1]) }
	for range 300 {
		m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyUp})
	}
	if top() != "line 0" {
		t.Fatal(top())
	}
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if top() != "line 1" {
		t.Fatalf("one Down after the top shows %q", top())
	}
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyHome})
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if top() != "line 1" {
		t.Fatalf("one Down after Home shows %q", top())
	}
	fmt.Fprint(buf, strings.Repeat("new\n", 10))
	if m, _ = updateOutput(m, outputUpdate{}); top() != "line 1" {
		t.Fatalf("new output moved the page to %q", top())
	}
	m, _ = updateOutput(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	fmt.Fprint(buf, "last\n")
	if m, _ = updateOutput(m, outputUpdate{}); !strings.Contains(m.View().Content, "last") {
		t.Fatal("End does not follow new output")
	}
}

func TestOnlyACommandThatMayAskOffersTheTerminal(t *testing.T) {
	press := tea.KeyPressMsg{Code: 't', Text: "t"}
	for _, mayAsk := range []bool{true, false} {
		for _, width := range []int{80, 40} {
			m := outputModel{width: width, height: 12, running: true, mayAsk: mayAsk, buf: newOutputBuffer()}
			if m, cmd := updateOutput(m, press); m.again || cmd != nil {
				t.Fatal("ran it again while it was running")
			}
			m, _ = updateOutput(m, outputResult{code: 1})
			if strings.Contains(m.View().Content, "terminal   q quit") != (mayAsk && width == 80) || strings.Contains(m.View().Content, "in the terminal") != mayAsk {
				t.Fatal(m.View().Content)
			}
			if m, cmd := updateOutput(m, press); m.again != mayAsk || (cmd != nil) != mayAsk || m.quit {
				t.Fatalf("mayAsk=%v again=%v quit=%v", mayAsk, m.again, m.quit)
			}
		}
	}
}
