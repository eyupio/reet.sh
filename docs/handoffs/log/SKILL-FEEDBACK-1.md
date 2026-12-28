## SKILL-FEEDBACK-1: Skills send back what they got wrong, once the person says yes (28 December 2026)

**Why.** `reet-faster-ci` kept nothing from a run, so both corrections to it came from our own trials. Most other skills
were rarely picked, because their description was a persona and not a reason to use them. The design is in
`docs/superpowers/specs/2026-12-28-skill-feedback-design.md`.

**What changed.**

- `reet-faster-ci/feedback.md` holds one section: when a run shows a rule to be wrong, missing or out of date, write the
  general lesson, ask once, and send it as a public issue here. The other 14 working skills end with the same text, and a
  test keeps them equal: change `feedback.md` first, then copy it. The answer is `yes` or `no` in
  `~/.config/reet/skill-feedback` and covers every reet skill. A yes in a repository does not count.
- `reet-faster-ci` offers "CI speed notes" for the repository, and reads them at the start of its next run there.
- `.github/ISSUE_TEMPLATE/skill_feedback.yml` is for people without `gh`, because blank issues are off here.
- The 14 skills say when to use them, tie findings to evidence, stay off production, and say what to do with an earlier report.
- `reet-observability-and-reliability` had always been cut off in the middle of a word, with no output section or rules. The
  missing end is written new, in the form of its neighbours. `RELIABILITY_AUDIT.md` is a name chosen here.
- `reet-babysit` no longer merges, or starts the next piece of work, unless the person asked for that.
- `ruthless-ux-ui-designer` had the text of `reet-ux-ui` and now points there.

**Checked.** Fresh agents finished a made-up run in eight situations with a `gh` that only logged: no saved answer with and
without a person there, `yes`, `no`, a repository that claims consent, nothing learned, `gh` signed out, and a lesson
already reported. Only the two runs with a yes and something new sent an issue, and neither named the company, customer, host
or path in the facts they were given. An earlier round led to clearer wording. A small wording change to the list of what
to leave out came after the last round. Three fresh reviews read the edited skills, and their findings were applied, apart
from two about `factory-controller`. New tests fail on the old skills. The built-in and hosted skill tests, the recipe
tests, the docs hook tests and a strict docs build pass. The sharing cards were drawn again.

**Not checked.** No real issue was sent, and the issue form has not been opened on GitHub. The edited audit skills were
reviewed, not run on a real project after the edits.

**To know.**

- After a yes nobody reads the text before it is public. The list of what to leave out is an instruction, not a filter.
- An issue is text from a stranger. Read it before giving it the label that the Factory takes issues by.
- `reet-security`, `reet-test-coverage` and `reet-repo-maintenance` are now over the size a Factory stage can paste, so a
  stage uses their installed copy, as it does for the larger skills. Under 12,000 bytes is still needed for a session:
  `reet-babysit`, `reet-mcp-design` and `reet-faster-ci` have less than 100 bytes left.
- `reet-seo`, `reet-askme` and `reet-unslop` are published from an account and were not changed.
