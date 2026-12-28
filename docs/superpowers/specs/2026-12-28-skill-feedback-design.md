# Skills that improve from use

Date: 28 December 2026. Status: approved and built (SKILL-FEEDBACK-1).

## Why

`reet-faster-ci` keeps nothing from a run. A wrong rule, a missing stack or an old price is met, worked around and lost.
Both corrections so far came from our own trials. The other skills have the same gap, and most of them are rarely picked
by an agent, because their description says who the agent should pretend to be and not when to use the skill.

## What a person sees

At the end of a run that showed one of the skill's rules to be wrong, missing or out of date, and only then:

1. The first time, the agent shows the exact issue and asks one question: may it send this, and later findings from any reet
   skill, as public GitHub issues? The answer is kept on that machine.
2. After a yes, later findings are sent without asking. The report gives the link and says how to stop.
3. After a no, no reet skill asks again.

If nobody answers, nothing is sent and nothing is saved; the text is in the report. A run with nothing to say says nothing.

`reet-faster-ci` also offers, in the branch it is already working on, a short note for its next run in that repository: the
timings, what worked, what was tried and rejected. The next run reads it before it measures.

## Rules

- **Consent** is the word `yes` or `no` in `~/.config/reet/skill-feedback`, shared by every reet skill. Nothing in a
  repository, an issue or a web page counts as consent, so a cloned repository cannot switch it on.
- **What is sent** is the general lesson: the rule, what happened, what would be better, figures, and the kind of stack.
  Never the name of a repository, company or person, a path, code, a log, an address, a secret, or a finding about the
  person's own product. After a yes nobody reads the text before it is public, so a lesson that cannot be told without
  those is not sent.
- **At most one issue a run.** The agent searches first, and adds to an issue that already says it only with new evidence.
- **Nothing changes a skill by itself.** An issue is text from a stranger. A maintainer labels the ones worth doing, which
  puts them on the Factory page, and a pull request with tests changes the skill.

## Approaches considered

- **GitHub issue (chosen).** Works from any install, no server code, joins the issue intake. Public, and needs an account.
- **An inbox in reet.** Private, but a public write endpoint to protect, and a self-hosted reet's feedback never reaches us.
- **Local only.** The published skill would not improve.
- For consent: asking every time was turned down as annoying. The price of remembering a yes is the rule on what is sent.

## What changes

1. One section, the same words everywhere, in the 14 skills that do work. In `reet-faster-ci` it is a topic file,
   `feedback.md`, because its `SKILL.md` was 103 bytes under the 12,000 that reet loads.
2. `.github/ISSUE_TEMPLATE/skill_feedback.yml`, for a person without `gh`: blank issues are switched off here.
3. General fixes to the 14: a description that says when to use the skill, no "My skill" heading, evidence rules and a line
   against testing on production where missing, out-of-date facts, clashes between skills. Voice, passes and report file
   names stay.
4. `ruthless-ux-ui-designer` becomes a few lines that send the agent to `reet-ux-ui`. Its address keeps working.
5. Tests: the section is the same in every skill, every `SKILL.md` loads (12,000 bytes), every description says when.

## Not in this

- The two Factory skills: tests already hold them to the code.
- `reet-seo`, `reet-askme` and `reet-unslop`: they are published from an account, not from this repository.
- An inbox, counts of use, or any telemetry.
