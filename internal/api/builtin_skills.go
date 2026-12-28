package api

import (
	"embed"
	"io/fs"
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

// Every built-in skill by its slug, read once: a skill can hold more than a megabyte of images. Do not change what it returns.
var builtins = sync.OnceValue(func() map[string]store.HostedSkill {
	skills := map[string]store.HostedSkill{}
	err := fs.WalkDir(builtinSkills, "builtin_skills", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		slug, name, ok := strings.Cut(strings.TrimPrefix(path, "builtin_skills/"), "/")
		if !ok {
			return nil
		}
		b, err := builtinSkills.ReadFile(path)
		if err != nil {
			return err
		}
		sk := skills[slug]
		if name == "SKILL.md" {
			sk.Slug, sk.Content, sk.Description, sk.Published = slug, string(b), builtinDescription(string(b)), true
		} else { // a topic, image or script the skill links to, at its path in the skill's folder
			if sk.Files == nil {
				sk.Files = map[string][]byte{}
			}
			sk.Files[name] = b
		}
		skills[slug] = sk
		return nil
	})
	if err != nil {
		panic(err) // embedded in the binary
	}
	return skills
})

func builtinDescription(content string) string {
	desc := ""
	if front, _, ok := strings.Cut(strings.TrimPrefix(content, "---\n"), "\n---"); ok {
		for _, line := range strings.Split(front, "\n") {
			if v, found := strings.CutPrefix(line, "description:"); found {
				desc = strings.TrimSpace(v)
			}
		}
	}
	return desc
}

// builtinSkill returns a skill shipped in the binary, so /eyupio/<slug> resolves without a stored publication.
func builtinSkill(username, slug string) (store.HostedSkill, bool) {
	if username != builtinOwner {
		return store.HostedSkill{}, false
	}
	sk, ok := builtins()[slug]
	return sk, ok && sk.Published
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
