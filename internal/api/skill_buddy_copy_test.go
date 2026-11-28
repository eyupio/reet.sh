package api

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

// A skill the library holds twice, from its source and as a machine's copy,
// is recommended once.
func TestSkillBuddyRecommendsOneCopyOfASkillHeldTwice(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	if err := f.st.ClaimPublishingUsername(f.uid, "writer"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.SaveHostedSkill(f.uid, store.HostedSkill{Slug: "reet-seo", Content: "---\nname: reet-seo\ndescription: Search audit\n---\nBody\n"}); err != nil {
		t.Fatal(err)
	}
	// A copy left from before names were unique, as the store's own tests make one.
	base := ""
	if _, err := f.st.SavePrivateSkillRevisionFor(f.uid, "", store.PrivateSkillWrite{RequestID: "legacy_duplicate_0001", ExpectedBase: &base, Name: "reet-seo",
		Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: reet-seo\ndescription: Search audit\n---\nBody\n")}}}); err != nil {
		t.Fatal(err)
	}
	if all, err := f.st.LibraryFor(f.uid); err != nil || len(all) != 2 {
		t.Fatalf("the library should hold both copies: %v %v", all, err)
	}
	out, err := f.srv.s.executeMCPBuddy(mcpAccess{User: store.User{ID: f.uid, Role: "owner"}}, "reet_recommend_skills", map[string]any{"task": "Run the reet seo audit on the site"})
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, sk := range out["skills"].([]skillbuddy.Skill) {
		if sk.Name == "reet-seo" {
			named++
		}
	}
	if named != 1 {
		t.Fatalf("reet-seo recommended %d times: %+v", named, out["skills"])
	}
}
