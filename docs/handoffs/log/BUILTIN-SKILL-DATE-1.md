## BUILTIN-SKILL-DATE-1: a built-in skill's public page no longer says it was updated in 1970 (5 December 2026)

Found while reading `/eyupio/factory-contract` on dev.reet.sh for the next Factory test round: the page said "updated 1 Jan 1970" and its structured data said `"dateModified":"1970-01-01T00:00:00Z"`. The same was true of every skill shipped in the binary (`reet-babysit` and the rest), because `builtinSkill` (`internal/api/builtin_skills.go`) builds a `store.HostedSkill` with no `UpdatedAt`, and `hostedPublic` formatted that zero as a date.

What changed.

- `hostedPublic` (`internal/api/hosted.go`) formats the update date only when `UpdatedAt` is set. The page shows "Published by eyupio" with no date otherwise, and the structured data has no `dateModified`. Published skills are unchanged.
- No build date is invented for a built-in skill: a real date would need the binary's build time or a per-skill date kept in step with its files, and nothing here has either.

Checked.

- `TestBuiltinSkillsServedPublicly` now fails on both built-in pages ("claims an update date it does not have") before the change and passes after it. `TestHostedSkillsPublicationAndOwnership` now also asserts a published skill's page still carries `dateModified` and "updated <time>" with a year starting 20.
- The related tests in `internal/api` (`Builtin`, `Hosted`, `IntegrationSkill`, `SkillAlias`, `Community`) pass, and `go vet ./internal/api` is clean.

Not checked.

- Not looked at in a browser, and the deploy is not retested: the change is a template condition and a map key. Search engines that already read 1970 will keep it until they crawl again.
- Searched: `builtinSkill` is called only from `publicHosted`, and `hosted.go` is the only file in `internal/api` that turns a skill's `UpdatedAt` into a date, so no other page shows the zero. The community list was not opened in a browser.
