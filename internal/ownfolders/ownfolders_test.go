package ownfolders

import (
	"strings"
	"testing"
)

func TestValidNameTakesOnePlainPathElement(t *testing.T) {
	for _, name := range []string{"review", "my skill", "a.b", "é", strings.Repeat("a", 255)} {
		if !ValidName(name) {
			t.Errorf("%q was refused", name)
		}
	}
	for _, name := range []string{"", ".", "..", ".hidden", "a/b", "/a", `a\b`, "../a", "a\x00b", strings.Repeat("a", 256)} {
		if ValidName(name) {
			t.Errorf("%q was taken", name)
		}
	}
}

func TestHasKnowsOnlyTheOwnFoldersThemselves(t *testing.T) {
	for _, f := range All {
		if !Has(f.Dir) || !Has("~/"+f.Dir) {
			t.Errorf("%s is not known", f.Dir)
		}
		for _, dir := range []string{"/" + f.Dir, f.Dir + "/", f.Dir + "/review", f.Dir + "/..", "~/~/" + f.Dir} {
			if Has(dir) {
				t.Errorf("%s was taken for one", dir)
			}
		}
	}
	if Has("") || Has("~/") || Has(".claude/skills") {
		t.Error("a folder that is not an agent's own was taken for one")
	}
}
