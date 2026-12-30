//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const modelsFeatures = terminalproto.ModelsFeature

// modelsConnector builds a connector from a private temp layout and home. No
// tmux server or session is needed: a Models request never launches an agent.
func modelsConnector(t *testing.T, features string, edit func(*terminalhost.ManagerOptions)) (func(context.Context, terminalproto.Message) error, replies) {
	t.Helper()
	base, err := os.MkdirTemp("/tmp", "reet-models-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	if base, err = filepath.EvalSymlinks(base); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	config := filepath.Join(base, "agent.json")
	if err := os.WriteFile(config, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := "enrollment-0123456789"
	layout, err := terminalhost.NewEnrollmentLayout(config, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := terminalhost.Ensure(layout); err != nil {
		t.Fatal(err)
	}
	opts := terminalhost.ManagerOptions{EnrollmentID: id, Layout: layout, Home: home, Consent: func() error { return nil }, ModelsConsent: func() error { return nil }}
	if edit != nil {
		edit(&opts)
	}
	headers := http.Header{}
	if features != "" {
		headers.Set(terminalproto.FeatureHeader, features)
	}
	got := make(replies, 64)
	handle, cleanup := Factory(opts)(t.Context(), http.DefaultClient, headers, 1, got.send)
	t.Cleanup(cleanup)
	return handle, got
}

func replaceListModels(t *testing.T, fn func(*terminalhost.Manager, context.Context, string) terminalproto.ModelsResult) {
	t.Helper()
	original := listModels
	listModels = fn
	t.Cleanup(func() { listModels = original })
}

func waitModelsIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for modelsRunning.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("models work still running")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// requireTmux skips a test whose request needs the host manager. The manager
// cannot start without tmux, so without it the Models request answers "exited"
// before any listing runs and the test would fail with a misleading message.
// Continuous integration installs tmux, so these cases still run there.
func requireTmux(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed, so the host manager cannot run a listing")
	}
}

func TestModelsNeedsNegotiation(t *testing.T) {
	replaceListModels(t, func(*terminalhost.Manager, context.Context, string) terminalproto.ModelsResult {
		t.Fatal("ran without models-v1")
		return terminalproto.ModelsResult{}
	})
	for _, features := range []string{"", terminalproto.BrowseFeature} {
		handle, got := modelsConnector(t, features, nil)
		if err := handle(t.Context(), message("models-guard-000001", &terminalproto.Models{Tool: "opencode"})); !errors.Is(err, terminalproto.ErrInvalid) {
			t.Fatalf("features %q: %v", features, err)
		}
		nothingSent(t, got)
	}
}

func TestModelsSwitchOff(t *testing.T) {
	replaceListModels(t, func(*terminalhost.Manager, context.Context, string) terminalproto.ModelsResult {
		t.Fatal("ran while switched off")
		return terminalproto.ModelsResult{}
	})
	for name, consent := range map[string]func() error{
		"off": func() error { return errors.New("models disabled locally") },
		"nil": nil,
	} {
		t.Run(name, func(t *testing.T) {
			handle, got := modelsConnector(t, modelsFeatures, func(opts *terminalhost.ManagerOptions) {
				opts.ModelsConsent = consent
			})
			if err := handle(t.Context(), message("models-off-0000001", &terminalproto.Models{Tool: "opencode"})); err != nil {
				t.Fatal(err)
			}
			body := next(t, got, "models-off-0000001").Body
			want := terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsOff}
			if !reflect.DeepEqual(body, want) {
				t.Fatalf("body: %+v", body)
			}
		})
	}
}

// A controller without models-detail-v1 ends the connection over the fields it
// adds, so both the fresh answer and the kept one go without them.
func TestModelsDetailsAreOnlyForAControllerThatNegotiatedThem(t *testing.T) {
	requireTmux(t)
	replaceListModels(t, func(_ *terminalhost.Manager, _ context.Context, tool string) terminalproto.ModelsResult {
		if tool == "codex" {
			return terminalproto.ModelsResult{Tool: tool, Reason: terminalproto.ModelsSignedOut}
		}
		return terminalproto.ModelsResult{Tool: tool, Models: []terminalproto.ModelEntry{{ID: "a/b", Provider: "a", Name: "B", Efforts: []string{}, Sources: []string{"a"}}}}
	})
	for features, want := range map[string]struct {
		entry  terminalproto.ModelEntry
		reason terminalproto.ModelsReason
	}{
		modelsFeatures: {terminalproto.ModelEntry{ID: "a/b", Provider: "a"}, terminalproto.ModelsExited},
		modelsFeatures + "," + terminalproto.ModelsDetailFeature: {terminalproto.ModelEntry{ID: "a/b", Provider: "a", Name: "B", Efforts: []string{}, Sources: []string{"a"}}, terminalproto.ModelsSignedOut},
	} {
		handle, got := modelsConnector(t, features, nil)
		for _, id := range []string{"models-detail-00001", "models-detail-00002"} {
			if err := handle(t.Context(), message(id, &terminalproto.Models{Tool: "opencode"})); err != nil {
				t.Fatal(err)
			}
			if body := next(t, got, id).Body.(terminalproto.ModelsResult); !reflect.DeepEqual(body.Models, []terminalproto.ModelEntry{want.entry}) {
				t.Fatalf("%s %s: %+v", features, id, body)
			}
		}
		if err := handle(t.Context(), message("models-signed-00001", &terminalproto.Models{Tool: "codex"})); err != nil {
			t.Fatal(err)
		}
		if body := next(t, got, "models-signed-00001").Body.(terminalproto.ModelsResult); body.Reason != want.reason {
			t.Fatalf("%s: %+v", features, body)
		}
	}
	waitModelsIdle(t)
}

// A page asks for every agent's list at once: each runs beside the others.
func TestModelsListsEveryAgentAtOnce(t *testing.T) {
	requireTmux(t)
	waitModelsIdle(t)
	tools := terminalproto.LaunchTools()
	started := make(chan string, len(tools))
	release := make(chan struct{})
	replaceListModels(t, func(_ *terminalhost.Manager, _ context.Context, tool string) terminalproto.ModelsResult {
		started <- tool
		<-release
		return terminalproto.ModelsResult{Tool: tool, Models: []terminalproto.ModelEntry{{ID: tool + "-model"}}}
	})
	handle, got := modelsConnector(t, modelsFeatures+","+terminalproto.ModelsDetailFeature, nil)
	for i, tool := range tools {
		if err := handle(t.Context(), message(fmt.Sprintf("models-every-%06d", i), &terminalproto.Models{Tool: tool})); err != nil {
			t.Fatal(err)
		}
	}
	for range tools {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("the listings did not all run at once")
		}
	}
	close(release)
	listed := map[string]bool{}
	for range tools {
		select {
		case m := <-got:
			if r, ok := m.Body.(terminalproto.ModelsResult); ok && r.Reason == "" {
				listed[r.Tool] = true
			}
		case <-time.After(5 * time.Second):
			t.Fatal("an answer is missing", listed)
		}
	}
	if len(listed) != len(tools) {
		t.Fatal(listed)
	}
	waitModelsIdle(t)
}

func TestModelsOneAtATime(t *testing.T) {
	requireTmux(t)
	waitModelsIdle(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	replaceListModels(t, func(_ *terminalhost.Manager, ctx context.Context, tool string) terminalproto.ModelsResult {
		started <- struct{}{}
		<-release
		return terminalproto.ModelsResult{Tool: tool, Models: []terminalproto.ModelEntry{{ID: "a/b", Provider: "a"}}}
	})
	handle, got := modelsConnector(t, modelsFeatures, nil)
	if err := handle(t.Context(), message("models-first-000001", &terminalproto.Models{Tool: "opencode"})); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the first listing never started")
	}
	if err := handle(t.Context(), message("models-second-00001", &terminalproto.Models{Tool: "opencode"})); err != nil {
		t.Fatal(err)
	}
	want := terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsConflict}
	if body := next(t, got, "models-second-00001").Body; !reflect.DeepEqual(body, want) {
		t.Fatalf("second: %+v", body)
	}
	close(release)
	if body := next(t, got, "models-first-000001").Body.(terminalproto.ModelsResult); body.Reason != "" || len(body.Models) != 1 {
		t.Fatalf("first: %+v", body)
	}
	waitModelsIdle(t)
}

func TestModelsFloorReturnsTheLastResult(t *testing.T) {
	requireTmux(t)
	original := modelListFloor
	modelListFloor = 100 * time.Millisecond
	t.Cleanup(func() { modelListFloor = original })
	var calls atomic.Int32
	replaceListModels(t, func(_ *terminalhost.Manager, _ context.Context, tool string) terminalproto.ModelsResult {
		n := calls.Add(1)
		return terminalproto.ModelsResult{Tool: tool, Models: []terminalproto.ModelEntry{{ID: "a/" + string(rune('0'+n)), Provider: "a"}}}
	})
	handle, got := modelsConnector(t, modelsFeatures, nil)
	if err := handle(t.Context(), message("models-floor-000001", &terminalproto.Models{Tool: "opencode"})); err != nil {
		t.Fatal(err)
	}
	first := next(t, got, "models-floor-000001").Body.(terminalproto.ModelsResult)
	if err := handle(t.Context(), message("models-floor-000002", &terminalproto.Models{Tool: "opencode"})); err != nil {
		t.Fatal(err)
	}
	second := next(t, got, "models-floor-000002").Body.(terminalproto.ModelsResult)
	if !reflect.DeepEqual(first, second) || calls.Load() != 1 {
		t.Fatalf("within the floor: first %+v second %+v calls %d", first, second, calls.Load())
	}
	time.Sleep(150 * time.Millisecond)
	if err := handle(t.Context(), message("models-floor-000003", &terminalproto.Models{Tool: "opencode"})); err != nil {
		t.Fatal(err)
	}
	third := next(t, got, "models-floor-000003").Body.(terminalproto.ModelsResult)
	if reflect.DeepEqual(first, third) || calls.Load() != 2 {
		t.Fatalf("after the floor: first %+v third %+v calls %d", first, third, calls.Load())
	}
}

// A person who signs in or installs the agent asks again at once, so those two
// answers are not held under the floor, whatever the controller is told of them.
func TestModelsFloorDoesNotHoldSignedOutOrNotInstalled(t *testing.T) {
	requireTmux(t)
	for _, reason := range []terminalproto.ModelsReason{terminalproto.ModelsSignedOut, terminalproto.ModelsNotInstalled} {
		for name, features := range map[string]string{"with detail": modelsFeatures + "," + terminalproto.ModelsDetailFeature, "without": modelsFeatures} {
			t.Run(string(reason)+" "+name, func(t *testing.T) {
				var calls atomic.Int32
				replaceListModels(t, func(_ *terminalhost.Manager, _ context.Context, tool string) terminalproto.ModelsResult {
					if calls.Add(1) == 1 {
						return terminalproto.ModelsResult{Tool: tool, Reason: reason}
					}
					return terminalproto.ModelsResult{Tool: tool, Models: []terminalproto.ModelEntry{{ID: "a/b", Provider: "a"}}}
				})
				handle, got := modelsConnector(t, features, nil)
				for _, id := range []string{"models-fixed-000001", "models-fixed-000002"} {
					if err := handle(t.Context(), message(id, &terminalproto.Models{Tool: "opencode"})); err != nil {
						t.Fatal(err)
					}
					res := next(t, got, id).Body.(terminalproto.ModelsResult)
					if second := id == "models-fixed-000002"; second != (len(res.Models) == 1) {
						t.Fatalf("%s answered %+v after %d listings", id, res, calls.Load())
					}
					waitModelsIdle(t)
				}
			})
		}
	}
}

func TestModelsReplyShapeAndOperation(t *testing.T) {
	requireTmux(t)
	var gotTool atomic.Value
	replaceListModels(t, func(_ *terminalhost.Manager, _ context.Context, tool string) terminalproto.ModelsResult {
		gotTool.Store(tool)
		return terminalproto.ModelsResult{Tool: tool, Models: []terminalproto.ModelEntry{{ID: "anthropic/x", Provider: "anthropic"}}, More: true}
	})
	handle, got := modelsConnector(t, modelsFeatures, nil)
	if err := handle(t.Context(), message("models-shape-000001", &terminalproto.Models{Tool: "opencode"})); err != nil {
		t.Fatal(err)
	}
	body := next(t, got, "models-shape-000001").Body
	if gotTool.Load() != "opencode" {
		t.Fatalf("listing ran for %v", gotTool.Load())
	}
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "models-shape-000001", Generation: 1, Body: body}); err != nil {
		t.Fatalf("reply is not a valid message: %+v %v", body, err)
	}
	want := terminalproto.ModelsResult{Tool: "opencode", Models: []terminalproto.ModelEntry{{ID: "anthropic/x", Provider: "anthropic"}}, More: true}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("body: %+v", body)
	}
	waitModelsIdle(t)
}

func TestModelsLateRunAnswersTimedOut(t *testing.T) {
	requireTmux(t)
	waitModelsIdle(t)
	original := modelsAnswerAfter
	modelsAnswerAfter = 100 * time.Millisecond
	t.Cleanup(func() { modelsAnswerAfter = original })
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	replaceListModels(t, func(_ *terminalhost.Manager, _ context.Context, tool string) terminalproto.ModelsResult {
		started <- struct{}{}
		<-release
		return terminalproto.ModelsResult{Tool: tool}
	})
	handle, got := modelsConnector(t, modelsFeatures, nil)
	if err := handle(t.Context(), message("models-late-0000001", &terminalproto.Models{Tool: "opencode"})); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the listing never started")
	}
	want := terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsTimedOut}
	if body := next(t, got, "models-late-0000001").Body; !reflect.DeepEqual(body, want) {
		t.Fatalf("body: %+v", body)
	}
	close(release)
	waitModelsIdle(t)
}
