## SESSION-SKILLS-6: every pin and tag choice can match, and preferences lead the suggestions instead of replacing them (5 December 2026)

Why. The pin form and the match tags offer four scenarios, six design types and seven test types, but a task's words
could only ever name four of those values, and a chat has no stage at all, so most pins and tags could never apply
outside the Factory. Once any preference did apply, it replaced the text matches, so one skill tagged for any work hid
every system suggestion in every chat. "go ahead" suggested the Go skill. And a chat sends its whole draft as the task,
so guidance already added to the draft steered the next suggestions.

What changed.

- `phraseFields` (`internal/skillbuddy/resolve.go`) carries the value each word names and has a word for every value
  in `Scenarios`, `DesignTypes` and `TestTypes`. The first four entries and their order are as before.
- `stageFromTask` is the one stage a task's words name, and nothing for none or for two different ones. `Resolve` uses
  it for pins and tags only, and only when the caller gave no stage; `Recommend` still gets the caller's stage.
- A skill matched by `match:any` alone ranks after every specific match: class 3 for a favourite, class 4 ("Tagged for
  any work.") otherwise. Before, a tagged-for-any skill that was not a favourite ranked with the specific tag matches.
- `Resolution.Fill` is the text matches not already in `Skills`; `Resolution.Shown()` is `Skills` then `Fill`, at most
  four. The recommendations route and `reet_recommend_skills` answer `Shown()`. The Factory still reads `Skills` and
  `UsedDefault`, so a text match never enters a stage on its own.
- `words()` (`recommend.go`) skips `go` before `ahead`, `through`, `to`, `on`, `back`, `over` and `into`.
- The session branch of `buddyScope` (`internal/api/skill_buddy.go`) takes out of the task the guidance text of every
  `drafted` receipt of that session, as the receipt holds it, so the old text is still ignored after the skill changed.

Checked.

- `TestAStagePinAppliesInAChatThatNamesTheStage`, `TestEverySelectorThePageOffersCanBeInferred` (twelve lines),
  `TestPreferencesLeadAndTextMatchesFill` and `TestTheVerbGoNamesNoTopic` (three lines) failed first and pass.
  `TestATaskNamingTwoStagesNamesNone` and `TestEveryTaxonomyValueHasAWordThatInfersIt` were added beside them.
- `TestGuidanceAlreadyInTheDraftDoesNotSteerSuggestions` failed with one more suggestion after the draft held guidance,
  and passes.
- The whole `internal/skillbuddy` and `internal/api` packages pass, the Factory tests untouched.

Not checked.

- Not tried in the browser. The Suggested skills panel lists whatever the route answers.
- The Factory fills an empty stage from more pins and tags than before, because more of them can now match its task.
  That is the point of the change, but no Factory run was watched with real preferences.
