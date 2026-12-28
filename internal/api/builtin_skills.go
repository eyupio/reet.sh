package api

import (
	"embed"
	"net/http"
	"strings"
	"sync"

	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/store"
)

// builtinOwner is the namespace the reet-* skills are published under on skills.sh.
const builtinOwner = "eyupio"

//go:embed builtin_skills
var builtinSkills embed.FS

// builtinSkill returns a skill shipped in the binary, so /eyupio/<slug> resolves without a stored publication.
func builtinSkill(username, slug string) (store.HostedSkill, bool) {
	if username != builtinOwner || !store.ValidHostedName(slug) {
		return store.HostedSkill{}, false
	}
	b, err := builtinSkills.ReadFile("builtin_skills/" + slug + "/SKILL.md")
	if err != nil {
		return store.HostedSkill{}, false
	}
	content := string(b)
	desc := ""
	if front, _, ok := strings.Cut(strings.TrimPrefix(content, "---\n"), "\n---"); ok {
		for _, line := range strings.Split(front, "\n") {
			if v, found := strings.CutPrefix(line, "description:"); found {
				desc = strings.TrimSpace(v)
			}
		}
	}
	// Every other file in the skill's directory is a topic the skill links to.
	var files map[string][]byte
	if entries, err := builtinSkills.ReadDir("builtin_skills/" + slug); err == nil {
		for _, e := range entries {
			if topic, err := builtinSkills.ReadFile("builtin_skills/" + slug + "/" + e.Name()); err == nil && !e.IsDir() && e.Name() != "SKILL.md" {
				if files == nil {
					files = map[string][]byte{}
				}
				files[e.Name()] = topic
			}
		}
	}
	return store.HostedSkill{Slug: slug, Description: desc, Content: content, Files: files, Published: true}, true
}

type builtinSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Source      string `json:"source"`
}

// Only the metadata is common to all requests. Hosted identities include
// the controller's address, which can differ between visits.
var builtinMetadata = sync.OnceValue(func() []builtinSummary {
	entries, err := builtinSkills.ReadDir("builtin_skills")
	if err != nil {
		panic(err) // directory required by go:embed
	}
	var summaries []builtinSummary
	for _, entry := range entries {
		if sk, ok := builtinSkill(builtinOwner, entry.Name()); ok {
			summaries = append(summaries, builtinSummary{Name: sk.Slug, Description: sk.Description})
		}
	}
	return summaries
})

func builtinCatalogue(r *http.Request) []builtinSummary {
	base := requestOrigin(r) + "/" + builtinOwner + "/"
	out := make([]builtinSummary, 0, len(builtinMetadata()))
	for _, sk := range builtinMetadata() {
		rf, err := ref.ParseAt(base+sk.Name, r.Host)
		if err == nil && rf.SourceType == "hosted" {
			sk.ID, sk.URL, sk.Source = rf.ID, rf.URL, rf.Source
			out = append(out, sk)
		}
	}
	return out
}

// A public list can already contain a built-in. Keep its real counts and
// position, but always show the description shipped with this controller.
func withBuiltins(skills []store.ListSkill, catalogue []builtinSummary) []store.ListSkill {
	positions := make(map[string]int, len(skills))
	for i, sk := range skills {
		positions[sk.ID] = i
	}
	for _, sk := range catalogue {
		i, exists := positions[sk.ID]
		if !exists {
			i = len(skills)
			skills = append(skills, store.ListSkill{})
		}
		row := &skills[i]
		row.Builtin = true
		row.ID, row.Source, row.SourceType, row.URL = sk.ID, sk.Source, "hosted", sk.URL
		row.Slug, row.Name, row.Description = sk.Name, sk.Name, sk.Description
	}
	return skills
}
