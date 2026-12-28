//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestInspectNegotiationAndLocalConsent(t *testing.T) {
	for _, tc := range []struct {
		name, features string
		denied         bool
	}{{"old", "", false}, {"denied", terminalproto.InspectFeature, true}, {"allowed", terminalproto.InspectFeature, false}} {
		t.Run(tc.name, func(t *testing.T) {
			handle, got, home := browseConnector(t, tc.features, func(opts *terminalhost.ManagerOptions) {
				if tc.denied {
					opts.BrowseConsent = func() error { return errors.New("off") }
				}
			})
			req := &terminalproto.Inspect{Dir: filepath.Join(home, "site"), View: "files"}
			err := handle(t.Context(), message("inspect-request-0001", req))
			if tc.features == "" {
				if !errors.Is(err, terminalproto.ErrInvalid) {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			result := next(t, got, "inspect-request-0001").Body.(terminalproto.InspectResult)
			if tc.denied && result.Reason != "denied" {
				t.Fatal(result)
			}
			if !tc.denied && result.Reason != "" {
				t.Fatal(result)
			}
		})
	}
}

func TestGitHubInspectionDoesNotBlockLocalViews(t *testing.T) {
	original := inspectWorkspace
	started, release := make(chan struct{}), make(chan struct{})
	inspectWorkspace = func(ctx context.Context, home string, req terminalproto.Inspect) terminalproto.InspectResult {
		if req.View == "github" {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		return terminalproto.InspectResult{CheckedAt: 1}
	}
	defer func() { inspectWorkspace = original }()
	handle, got, home := browseConnector(t, terminalproto.InspectFeature, nil)
	if err := handle(t.Context(), message("inspect-github-0001", &terminalproto.Inspect{Dir: home, View: "github"})); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("GitHub lookup did not start")
	}
	if err := handle(t.Context(), message("inspect-local-00001", &terminalproto.Inspect{Dir: home, View: "status"})); err != nil {
		t.Fatal(err)
	}
	local := next(t, got, "inspect-local-00001").Body.(terminalproto.InspectResult)
	close(release)
	if local.Reason != "" {
		t.Fatalf("GitHub blocked local view: %+v", local)
	}
	next(t, got, "inspect-github-0001")
}

// A GitHub inspect that names required checks needs inspect-required-v1 as
// well, and reaches the machine's reader with its names; without the feature
// it is refused, and the same request naming none is served as before.
func TestInspectNamingRequiredChecksNeedsItsFeature(t *testing.T) {
	original := inspectWorkspace
	var asked []string
	inspectWorkspace = func(_ context.Context, _ string, req terminalproto.Inspect) terminalproto.InspectResult {
		asked = req.Required
		return terminalproto.InspectResult{CheckedAt: 1}
	}
	defer func() { inspectWorkspace = original }()
	for _, tc := range []struct {
		name, features string
		required       []string
		refused        bool
	}{
		{"older peer", terminalproto.InspectFeature, []string{"deploy"}, true},
		{"older peer, none named", terminalproto.InspectFeature, nil, false},
		{"newer peer", terminalproto.InspectFeature + "," + terminalproto.InspectRequiredFeature, []string{"deploy"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asked = nil
			handle, got, home := browseConnector(t, tc.features, nil)
			err := handle(t.Context(), message("inspect-required-001", &terminalproto.Inspect{Dir: home, View: "github", Required: tc.required}))
			if tc.refused {
				if !errors.Is(err, terminalproto.ErrInvalid) {
					t.Fatalf("not refused: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			next(t, got, "inspect-required-001")
			if !slices.Equal(asked, tc.required) {
				t.Fatalf("asked with %v, want %v", asked, tc.required)
			}
		})
	}
}

// Naming a pull request by number needs inspect-pull-v1 as well; an older
// controller naming one is refused and one naming none is served as before.
func TestInspectNamingAPullNumberNeedsItsFeature(t *testing.T) {
	original := inspectWorkspace
	var asked int
	inspectWorkspace = func(_ context.Context, _ string, req terminalproto.Inspect) terminalproto.InspectResult {
		asked = req.Pull
		return terminalproto.InspectResult{CheckedAt: 1}
	}
	defer func() { inspectWorkspace = original }()
	for _, tc := range []struct {
		name, features string
		pull           int
		refused        bool
	}{
		{"older peer", terminalproto.InspectFeature, 7, true},
		{"older peer, none named", terminalproto.InspectFeature, 0, false},
		{"newer peer", terminalproto.InspectFeature + "," + terminalproto.InspectPullFeature, 7, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asked = -1
			handle, got, home := browseConnector(t, tc.features, nil)
			err := handle(t.Context(), message("inspect-pull-00001", &terminalproto.Inspect{Dir: home, View: "github", Pull: tc.pull}))
			if tc.refused {
				if !errors.Is(err, terminalproto.ErrInvalid) {
					t.Fatalf("not refused: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			next(t, got, "inspect-pull-00001")
			if asked != tc.pull {
				t.Fatalf("asked with %d, want %d", asked, tc.pull)
			}
		})
	}
}

// A request naming a session needs its feature. One whose session is not
// running here is read in the folder it began in.
func TestInspectFollowingASessionNeedsItsFeature(t *testing.T) {
	session := "0123456789abcdef0123456789abcdef"
	for _, features := range []string{terminalproto.InspectFeature, terminalproto.InspectFeature + "," + terminalproto.InspectFollowFeature} {
		handle, got, home := browseConnector(t, features, nil)
		site := filepath.Join(home, "site")
		err := handle(t.Context(), message("inspect-follow-0001", &terminalproto.Inspect{Dir: site, View: "files", Session: session}))
		if features == terminalproto.InspectFeature {
			if !errors.Is(err, terminalproto.ErrInvalid) {
				t.Fatalf("not refused: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if r := next(t, got, "inspect-follow-0001").Body.(terminalproto.InspectResult); r.Reason != "" || r.Dir != site {
			t.Fatalf("%+v", r)
		}
	}
}
