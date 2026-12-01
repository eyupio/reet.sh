package scan

import (
	"context"
	"io"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// RunAgentInput is RunAgent with an explicit input stream, for callers that
// must not prompt on the process terminal.
func RunAgentInput(args []string, in io.Reader, out io.Writer, version string) error {
	return runAgentInput(args, in, out, version)
}

// reconcileSkills is reconcileWith with nothing the agent adds.
func reconcileSkills(ctx context.Context, home string, d store.DesiredState, installed map[string]string, fetch bundleFetcher, now time.Time) (store.SkillReport, map[string]string) {
	return reconcileWith(ctx, home, d, installed, fetch, now, reconcileOptions{})
}
