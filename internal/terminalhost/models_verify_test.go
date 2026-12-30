//go:build linux || darwin

package terminalhost

import (
	"context"
	"os"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// fakeOpenCode answers `models` with a list and `acp` with a session that starts on the
// configured model unless it is named gone, which falls back to opencode/big-pickle as the real one does.
const fakeOpenCode = `if [ "$1" = models ]; then
printf '%s\n' opencode/big-pickle opencode/gone-free opencode/fine-free anthropic/claude-sonnet-4-5
exit 0
fi
while read -r line; do
case "$line" in
*'"initialize"'*) printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}\n' ;;
*'"session/new"'*)
m=$(printf '%s' "$OPENCODE_CONFIG_CONTENT" | sed 's/.*"model":"\([^"]*\)".*/\1/')
[ "$m" = opencode/gone-free ] && m=opencode/big-pickle
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s","configOptions":[{"id":"model","currentValue":"%s"}]}}\n' "$m" ;;
esac
done
`

func TestListModelsDropsAnOpenCodeModelItWillNotStartOn(t *testing.T) {
	r := listModelsForTest(t, fakeOpenCode)
	got := map[string]bool{}
	for _, m := range r.Models {
		got[m.ID] = true
	}
	if got["opencode/gone-free"] {
		t.Fatalf("a model OpenCode starts elsewhere is still listed: %+v", r.Models)
	}
	for _, id := range []string{"opencode/big-pickle", "opencode/fine-free", "anthropic/claude-sonnet-4-5"} {
		if !got[id] {
			t.Fatalf("%s was dropped: %+v", id, r.Models)
		}
	}
}

func TestListModelsKeepsAModelItCouldNotTry(t *testing.T) {
	// The program lists models but answers nothing on acp, so no model is proven gone.
	r := listModelsForTest(t, `if [ "$1" = models ]; then printf '%s\n' opencode/a-free opencode/b-free; exit 0; fi
exit 1
`)
	if len(r.Models) != 2 {
		t.Fatalf("an untried model was dropped: %+v", r.Models)
	}
}

func TestListModelsChecksWithCachedAndFreshModelsTogether(t *testing.T) {
	// A second listing finds some verdicts kept and some not; run under -race this fails on an unguarded write.
	path := fakeModelBinary(t, fakeOpenCode)
	home := shortTempDir(t)
	ListModels(t.Context(), "opencode", modelLookPath(path), home)
	modelVerdictsMu.Lock()
	delete(modelVerdicts, path+"\x00opencode/fine-free")
	modelVerdictsMu.Unlock()
	r := ListModels(t.Context(), "opencode", modelLookPath(path), home)
	for _, m := range r.Models {
		if m.ID == "opencode/gone-free" {
			t.Fatalf("still listed: %+v", r.Models)
		}
	}
}

func TestListModelsCheckStaysWithinTheListingDeadline(t *testing.T) {
	spent, cancel := context.WithCancel(t.Context())
	cancel()
	listed := terminalproto.ModelsResult{Tool: "opencode", Models: []terminalproto.ModelEntry{{ID: "opencode/gone-free", Provider: "opencode"}}}
	if r := verifyOpenCodeModels(spent, fakeModelBinary(t, fakeOpenCode), os.Environ(), listed); len(r.Models) != 1 {
		t.Fatalf("no time left to check, so nothing may be dropped: %+v", r.Models)
	}
}
