## SKILL-COPY-WITHOUT-FILE-1: a skill whose copy a refused file stopped can be copied without it from the Skills page (5 December 2026)

Why. A skill whose original (or whose copy on a machine) held a file reet will not hold, such as `assets/settings.json`
or a `.env`, said which file and offered Retry, which met the same file again. There was no way to keep the rest of
the skill.

What changed.

- New column `library_items.copy_skip` (`internal/store/store_skill_content.go`, added as `origin_ref` is): 0 nothing to
  choose, 1 a refused file (not the SKILL.md) stopped the copy, 2 the person chose to leave such files out. Recording a
  refused file sets 1 unless it is 2 (`SetSkillCopyRefusedFor`, `tellLibraryCopyProblem`); any other problem, and a copy
  landing, take 1 back to 0. 2 stays, so a later copy or Update from original leaves the same files out.
- `RetrySkillCopiesFor(uid, items, withoutBlocked)` moves 1 to 2 before clearing the problem; `SkillCopyPlanFor` fills
  `SkillCopyNeed.WithoutBlocked`; `SkillCopySkipFor` reads the column; `SkillHealth.CanSkipFile` is set on a held skill
  with a problem and 1.
- `skillfetch.checked`: on a `*skillimport.BlockedError` the outcome keeps the error and holds only the files
  `skillimport.BlockedReason` accepts, so refused content never leaves the fetcher.
- `internal/api/skill_copies.go`: `withoutBlocked` turns such an outcome into the accepted files when the person chose
  it; the background copy and `fetchOriginal` call it, and a copy from a page on this reet drops refused files too.
  `POST /api/v2/skills/retry` takes `withoutBlocked`.
- `RecordRemotePreviewFor`: a capture for a library skill with 2 takes the refused paths as its exclusions, and when the
  rest is allowed it is approved with that digest; the machine then sends the rest.
- Skills page: `Copy without it` beside Retry (`canCopyWithout` in `skillsPage.ts`), same look and 44 px target as Retry;
  it calls `retrySkill(id, true)` and says `Copying <name> without the files reet will not copy.`
- The choice is offered only when the files in hand hold a SKILL.md that `skillimport.BlockedReason` accepts
  (`hasCopyableSkillMd`): the error names only the first refused file, so a refused SKILL.md behind a refused `.env`
  was offered the button although the copy could never succeed.

Checked.

- `TestCopyWithoutARefusedFile` did not compile (`h.CanSkipFile undefined`), and passes: the saved revision holds only
  SKILL.md and the original then compares equal. `TestAPlainRetryOfARefusedFileStillRefusesIt` passes.
- `TestACaptureLeavesOutTheRefusedFilesOnceAsked` and `TestAPlainRetryOrAnotherProblemDoesNotOfferToLeaveAFileOut` did
  not compile, and pass: the second capture is approved with `Excluded == [assets/settings.json]` and the committed
  revision holds SKILL.md alone.
- `TestFetchRefusesCredentials` failed with an empty result beside the refusal, and passes.
- The web unit tests for `canCopyWithout` and `retrySkill(id, true)` failed, and pass. `tests/skills-prune.e2e.mjs`
  section `copy without` (light at 1440 px, dark on a 390 px phone) failed with no button, and passes; the whole suite
  and `tests/skill-card.e2e.mjs` pass. The suite's `retry` section expected the generic fetch line for a row that has
  a reason, which the page shows instead; it failed before this change too and now expects the reason.
- `TestARefusedSkillMdNeverOffersToLeaveFilesOut` (a `.env` and a SKILL.md holding a token) failed with `CanSkipFile`
  true, and passes. A page published on this reet has no test fixture for this; it takes the same check on its
  unfiltered files.

Not checked.

- reet keeps no list of the files it left out; the Skills page shows the files it holds.
- A skill whose SKILL.md is the refused file offers no choice.
