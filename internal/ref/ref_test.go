package ref

import (
	"strings"
	"testing"
)

func TestParseInstallCommand(t *testing.T) {
	want, _ := Parse("anthropics/skills/mcp-builder")
	for _, input := range []string{
		"npx skills add https://github.com/anthropics/skills --skill mcp-builder",
		"  npx skills add anthropics/skills --skill mcp-builder  ",
		`npx skills add "https://github.com/anthropics/skills" --skill "mcp-builder"`,
		"npx -y skills@latest add 'https://github.com/anthropics/skills.git/' --skill 'mcp-builder' --global --yes",
		"npx --yes skills add anthropics/skills --skill=mcp-builder -g",
		"npx\tskills\tadd\tanthropics/skills\t--skill\tmcp-builder",
	} {
		got, err := Parse(input)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", input, got, err, want)
		}
	}
}

func TestParseRejectsInvalidInstallCommand(t *testing.T) {
	for _, input := range []string{
		"npx",
		"npx skills add anthropics/skills",
		"npx skills add anthropics/skills --skill",
		"npx skills remove anthropics/skills --skill mcp-builder",
		"npx other add anthropics/skills --skill mcp-builder",
		"npx skills add https://example.com/anthropics/skills --skill mcp-builder",
		"npx skills add https://github.com/anthropics/skills/tree/main --skill mcp-builder",
		"npx skills add https://github.com/anthropics/skills?x=1 --skill mcp-builder",
		"npx skills add anthropics/skills --skill '*'",
		"npx skills add anthropics/skills --skill ../mcp-builder",
		"npx skills add anthropics/skills --skill mcp-builder another-skill",
		"npx skills add anthropics/skills --skill mcp-builder --skill pptx",
		"npx skills add anthropics/skills --skill 'mcp-builder",
		"npx skills add anthropics/skills --skill mcp-builder && echo hello",
		"npx skills add anthropics/skills --skill $(echo mcp-builder)",
		"npx skills add anthropics/skills --skill `whoami`",
	} {
		if got, err := Parse(input); err == nil {
			t.Errorf("Parse(%q) = %+v; want error", input, got)
		}
	}
}

func TestParseGithubURL(t *testing.T) {
	r, err := Parse("https://www.skills.sh/vercel-labs/skills/find-skills")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "vercel-labs/skills/find-skills" || r.SourceType != "github" ||
		r.Source != "vercel-labs/skills" || r.Slug != "find-skills" {
		t.Fatalf("unexpected ref: %+v", r)
	}
	if r.URL != "https://www.skills.sh/vercel-labs/skills/find-skills" {
		t.Fatalf("unexpected url: %s", r.URL)
	}
}

func TestParseVariants(t *testing.T) {
	want := "vercel-labs/skills/find-skills"
	for _, in := range []string{
		"https://www.skills.sh/vercel-labs/skills/find-skills/",
		"https://skills.sh/vercel-labs/skills/find-skills?x=1",
		"https://www.skills.sh/vercel-labs/skills/find-skills#h",
		"https://www.skills.sh/vercel-labs/skills/find-skills/security/socket",
		"vercel-labs/skills/find-skills",
		"skills.sh/vercel-labs/skills/find-skills",
		"  www.skills.sh/vercel-labs/skills/find-skills  ",
	} {
		r, err := Parse(in)
		if err != nil || r.ID != want {
			t.Errorf("Parse(%q) = %+v, %v; want id %s", in, r, err, want)
		}
	}
}

func TestParseWellKnown(t *testing.T) {
	for _, in := range []string{
		"https://www.skills.sh/site/open.feishu.cn/lark-doc",
		"open.feishu.cn/lark-doc",
	} {
		r, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if r.ID != "open.feishu.cn/lark-doc" || r.SourceType != "well-known" ||
			r.URL != "https://www.skills.sh/site/open.feishu.cn/lark-doc" {
			t.Errorf("Parse(%q) = %+v", in, r)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{
		"https://github.com/vercel-labs/skills/find-skills",
		"",
		"find-skills",
		"owner/skill",
	} {
		if r, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %+v; want error", in, r)
		}
	}
}

func TestParseHostedInstallCommand(t *testing.T) {
	for _, in := range []string{"https://reet.sh/alice/demo", "npx skills add https://reet.sh/alice/demo", `npx -y skills add "https://reet.sh/alice/demo" --skill demo --yes`} {
		r, err := ParseAt(in, "reet.sh")
		if err != nil || r.ID != "hosted/reet.sh/alice/demo" || r.Source != "reet.sh/alice" || r.Slug != "demo" || r.SourceType != "hosted" || r.URL != "https://reet.sh/alice/demo" {
			t.Errorf("ParseAt(%q) = %+v %v", in, r, err)
		}
	}
	for _, in := range []string{"https://other.example/alice/demo", "npx skills add https://reet.sh/alice/demo --skill other", "npx skills add https://reet.sh/alice/demo && echo bad", "https://reet.sh/alice/../demo", "https://reet.sh@other.example/alice/demo"} {
		if r, err := ParseAt(in, "reet.sh"); err == nil {
			t.Errorf("accepted %q: %+v", in, r)
		}
	}
}

// The install command reet copies out offers a skill's own name after its
// slug, because the skills CLI matches on the name. Pasting that command back
// into reet must still find the skill by its slug.
func TestParseAcceptsACommandThatAlsoNamesTheSkill(t *testing.T) {
	for _, input := range []string{
		"npx skills add https://github.com/rknall/claude-skills --skill svg-logo-designer 'SVG Logo Designer'",
		`npx skills add https://github.com/rknall/claude-skills --skill svg-logo-designer "SVG Logo Designer" --global`,
		"npx skills add rknall/claude-skills --skill c 'C++' -y",
		// Reet copies its commands out pinned to the CLI version it tests with.
		"npx " + SkillsCLI + " add https://github.com/rknall/claude-skills --skill svg-logo-designer 'SVG Logo Designer'",
		"npx -y skills@2.0.0-beta.1 add rknall/claude-skills --skill svg-logo-designer",
	} {
		got, err := Parse(input)
		if err != nil || (got.ID != "rknall/claude-skills/svg-logo-designer" && got.ID != "rknall/claude-skills/c") {
			t.Errorf("%s: %+v %v", input, got, err)
		}
	}
	for _, input := range []string{
		"npx skills add rknall/claude-skills --skill 'SVG Logo Designer'",
		"npx skills add rknall/claude-skills --skill svg-logo-designer SVG Logo Designer -y",
		"npx skills add rknall/claude-skills --skill svg-logo-designer 'SVG Logo Designer",
		"npx skills add rknall/claude-skills --skill svg-logo-designer 'SVG Logo' && echo hello",
		"npx skills add rknall/claude-skills --skill svg-logo-designer --unknown",
		"npx skills add rknall/claude-skills --skill",
		"npx skills@ add rknall/claude-skills --skill svg-logo-designer",
		"npx skills@1.7.4;x add rknall/claude-skills --skill svg-logo-designer",
		"npx skillsX@1.7.4 add rknall/claude-skills --skill svg-logo-designer",
	} {
		if got, err := Parse(input); err == nil {
			t.Errorf("%s: accepted as %+v", input, got)
		}
	}
}

func TestParseListEntry(t *testing.T) {
	page, err := Parse("https://www.skills.sh/vercel-labs/skills/find-skills")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ParseListEntry("https://www.skills.sh/vercel-labs/skills/find-skills"); err != nil || got != page {
		t.Errorf("a skills page = %+v, %v; want %+v", got, err, page)
	}

	want := Ref{
		ID: "skills.example.org/mia/checkout-flow/checkout-flow", Source: "skills.example.org/mia/checkout-flow",
		Slug: "checkout-flow", SourceType: "well-known", URL: "https://skills.example.org/mia/checkout-flow",
	}
	for _, in := range []string{
		"https://skills.example.org/mia/checkout-flow",
		"  https://skills.example.org/mia/checkout-flow/  ",
		"https://Skills.Example.ORG/mia/checkout-flow",
	} {
		if got, err := ParseListEntry(in); err != nil || got != want {
			t.Errorf("ParseListEntry(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}

	withPort, err := ParseListEntry("https://skills.example.org:8443/mia/checkout-flow")
	if err != nil || withPort.Source != "skills.example.org:8443/mia/checkout-flow" ||
		withPort.ID != "skills.example.org:8443/mia/checkout-flow/checkout-flow" || withPort.URL != "https://skills.example.org:8443/mia/checkout-flow" {
		t.Errorf("a host with a port = %+v, %v", withPort, err)
	}

	for _, in := range []string{
		"",
		"http://skills.example.org/mia/checkout-flow",
		"ftp://skills.example.org/mia/checkout-flow",
		"https://github.com/a/b",
		"https://skills.sh/a/b",
		"https://www.skills.sh/a/b",
		"https://skills.example.org/mia/checkout-flow/extra",
		"https://skills.example.org/mia",
		"https://skills.example.org/",
		"https://skills.example.org",
		"https://user@skills.example.org/mia/checkout-flow",
		"https://user:pass@skills.example.org/mia/checkout-flow",
		"https://skills.example.org/mia/checkout-flow?x=1",
		"https://skills.example.org/mia/checkout-flow?",
		"https://skills.example.org/mia/checkout-flow#top",
		"https://skills.example.org/mia/checkout-flow#",
		"https://localhost/mia/checkout-flow",
		"https://skills.example.org./mia/checkout-flow",
		"https://skills..example.org/mia/checkout-flow",
		"https://[::ffff:10.0.0.1]/mia/checkout-flow",
		"https://skills.example.org/mia/..",
		"https://skills.example.org/../checkout-flow",
		"https://skills.example.org/mia/check%2Fout",
		"https://skills.example.org/mia/check%3Fout",
		"https://skills.example.org/mia/check out",
		"https://skills.example.org/mia/@checkout",
	} {
		if got, err := ParseListEntry(in); err == nil {
			t.Errorf("ParseListEntry(%q) = %+v; want an error", in, got)
		}
	}
}

// A skill hosted on another reet is stored under an id of four parts whose first has a dot. A GitHub skill has
// three parts and a hosted one starts with "hosted", so no input can give one the id of another, and parsing the
// stored id again (a backup restore and a refresh both do) must give the same skill back.
func TestParseListEntryIDIsStableAndApartFromOtherIDs(t *testing.T) {
	r, err := ParseListEntry("https://skills.example.org/mia/checkout-flow")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Parse(r.ID); err != nil || got != r {
		t.Errorf("Parse(%q) = %+v, %v; want %+v", r.ID, got, err, r)
	}
	gh, _ := Parse("anthropics/skills/mcp-builder")
	hosted, _ := ParseAt("https://reet.sh/alice/demo", "reet.sh")
	site, _ := Parse("open.feishu.cn/lark-doc")
	first, _, _ := strings.Cut(r.ID, "/")
	if strings.Count(r.ID, "/") != 3 || !strings.Contains(first, ".") {
		t.Errorf("id %q is not four parts with a dotted first", r.ID)
	}
	for _, other := range []Ref{gh, hosted, site} {
		if other.ID == r.ID {
			t.Errorf("id %q is also the id of %+v", r.ID, other)
		}
	}
	for _, in := range []string{"a.b/c/d/e", "skills.example.org/mia/one/two", "localhost/mia/x/x", "github.com/a/b/b", "hosted/reet.sh/alice/demo"} {
		if got, err := Parse(in); err != nil || got.SourceType != "github" {
			t.Errorf("Parse(%q) = %+v, %v; want a github ref as before", in, got, err)
		}
	}
	if got, err := ParseAt("https://reet.sh/alice/demo", "reet.sh"); err != nil || got.SourceType != "hosted" || got.ID != "hosted/reet.sh/alice/demo" {
		t.Errorf("a skill on the current host = %+v, %v; want hosted", got, err)
	}
}

// https://host and https://host:443 are one address, so a skill named both ways is one catalogue row; any other port
// is part of the host, and the id a row is stored under still parses back to the same skill.
func TestReetSkillTreatsTheDefaultHTTPSPortAsAbsent(t *testing.T) {
	plain, err := ParseListEntry("https://r.example/mia/x")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"https://r.example:443/mia/x", "https://R.Example:443/mia/x/"} {
		if got, err := ParseListEntry(in); err != nil || got != plain {
			t.Errorf("ParseListEntry(%q) = %+v, %v; want %+v", in, got, err, plain)
		}
	}
	if got, err := Parse("r.example:443/mia/x/x"); err != nil || got != plain {
		t.Errorf("Parse of an id with :443 = %+v, %v; want %+v", got, err, plain)
	}
	other, err := ParseListEntry("https://r.example:8443/mia/x")
	if err != nil || other.ID != "r.example:8443/mia/x/x" || other.URL != "https://r.example:8443/mia/x" {
		t.Errorf("a port that is not 443 = %+v, %v; want it kept", other, err)
	}
	for _, r := range []Ref{plain, other} {
		if got, err := Parse(r.ID); err != nil || got != r {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", r.ID, got, err, r)
		}
	}
}
