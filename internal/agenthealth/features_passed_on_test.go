package agenthealth

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The dispatcher sees only the list terminalFeatures builds: a feature it reads and that list cannot carry is dead.
func TestEveryFeatureTheDispatcherReadsIsPassedOn(t *testing.T) {
	files, err := filepath.Glob("../terminalagent/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no dispatcher files found: %v", err)
	}
	name := regexp.MustCompile(`terminalproto\.([A-Za-z0-9]+Feature)\b`)
	read := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range name.FindAllStringSubmatch(string(text), -1) {
			read[m[1]] = true
		}
	}
	source, err := os.ReadFile("agent.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(source)
	start := strings.Index(body, "func terminalFeatures(")
	if start < 0 {
		t.Fatal("terminalFeatures not found in agent.go")
	}
	body = body[start:]
	if end := strings.Index(body, "\nfunc "); end >= 0 {
		body = body[:end]
	}
	var missing []string
	for feature := range read {
		if !strings.Contains(body, "terminalproto."+feature) {
			missing = append(missing, feature)
		}
	}
	sort.Strings(missing)
	if len(missing) != 0 {
		t.Errorf("the dispatcher reads features the connector never passes on: %v", missing)
	}
}

func TestChatFeaturesFollowTheControllerAdvertisement(t *testing.T) {
	names := []string{terminalproto.ACPToolDetailsFeature, terminalproto.ACPModelCatalogueFeature, terminalproto.ACPUsageFeature, terminalproto.ACPBackgroundFeature, terminalproto.ACPRequestAgeFeature}
	for _, advertised := range []string{strings.Join(names, ","), ""} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		got := terminalproto.ParseFeatures(terminalFeatures(cfg))
		for _, f := range names {
			if got.Has(f) != (advertised != "") {
				t.Errorf("advertised %q: %s passed on = %v", advertised, f, got.Has(f))
			}
		}
	}
}
