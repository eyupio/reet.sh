---
name: reet-web-ui-audit
description: Audit how well people can use a web app on desktop, phone and tablet, and rank the fixes by user impact. Use when a flow is confusing, pages are cluttered or inconsistent, a layout breaks on a phone, in-app alerts are noisy, stale or missed, or someone asks about accessibility, keyboard or screen-reader use. Reports findings and changes nothing unless asked. For landing page and sign-up conversion, use reet-ux-ui; to restyle the UI, reet-ui-refresh.
---

# Web UI audit

Can a person tell what needs attention, take the right action and trust the result?
Review the existing product. Report findings first. Change the application only when asked.

## Set the scope

Read the repository guidance, product brief, design rules, routes and relevant browser tests.
Identify who uses the UI, what they came to do and what a costly mistake would look like.
Follow a requested route or flow through its entry and exit points. For a broad audit, map
the page families and sample the busiest task, first success and a consequential failure.
State how you chose the sample if usage data is unavailable.

For reet, start with PRODUCT.md and docs/ui-verification.md. Try connecting a first machine
and starting a session. Then return through Home, find work waiting for a decision, inspect
the same item in detail and check what happens to the queue after the decision.
Use the equivalent journeys in other products.

Use a local or test copy and disposable fixtures. Never cause failures, alerts,
deliveries, approvals or other changes on production or someone else's system. Keep live
data private, and secrets out of captures. If the UI cannot run, inspect source, tests and
available captures. Label inferred behaviour and list what still needs a browser.
If a section below does not apply (no alerts, no accounts), skip it and say so.

## Walk the journeys

- **First visit.** Start empty. Can someone recognise prerequisites, understand unfamiliar
  terms, skip optional setup, recover from a denied permission or invalid field, resume
  after interruption and recognise success? Check whether earlier choices take effect.
- **Repeat work.** Start with a populated account. Find a specific item, act, return and
  repeat with another. Count clicks, context switches and repeated prompts. Check deep
  links, keyboard paths, saved filters, selection, scroll position and Back after refresh.
  Keep frequent actions close and advanced controls discoverable.
- **Recovery.** Exercise slow loading, no matches, stale data, partial failure and retry.
  Check that pending work cannot be submitted twice, input survives errors and the user
  can cancel or undo where appropriate. Distinguish locked, unavailable and unauthorised.

## Compare pages side by side

Trace one object across navigation, overview, list, detail and editor where present.
Record its name, state, primary action and feedback on each. Flag contradictions and
unexpected changes of position or behaviour. Choose the clearest existing pattern to reuse.
Explain when a different task justifies a different presentation.

- **Importance.** At a glance, identify the object, decision, urgency and next action.
  Check units, time zones, freshness, sorting and whether zero, missing and unknown are
  distinct. Keep supporting detail reachable without letting it compete with blockers.
- **Simplification.** Try removing one repeated summary, instruction, badge, panel or
  action at a time. What decision becomes harder? Keep useful context at the point of
  action. Trace duplicates to shared components or state before proposing consolidation.
- **Polish.** Compare type, spacing, alignment, labels, icons, focus, hover, disabled
  and pending states against local conventions. Look for layout jumps, excessive motion,
  competing accents and decoration that makes scanning harder.
- **One ambitious improvement.** If a recurring obstacle survives small fixes, sketch a
  better interaction. Show the current and proposed steps, the trade-off and a measurable
  gain to test. Keep this proposal separate from verified defects.

## Stress the layout and interaction

Run the same core task at desktop (1440 × 900), phone (390 × 844) and tablet
(768 × 1024 and 1024 × 768). Use CSS pixels. Check narrow phones at 320 px and probe
either side of layout changes. Try both themes where supported. Record actual coverage.

Use long names, large counts and dense rows. Check for clipping, accidental page scroll,
lost columns, awkward wrapping, unreachable controls and sticky bars covering content.
Try touch without hover, rotation, a soft keyboard and zoom. Verify that essential data
and actions survive the change of layout. Check touch targets against
the product's own rule (44 px on coarse pointers for reet). If it has none, use the
minimum in the current WCAG (24 by 24 CSS pixels at level AA, with exceptions).

Tab through the task and back. Check visible focus, dialog escape and focus return,
labels, reading order, contrast, non-colour cues, reduced motion and announcements of
dynamic changes. Distinguish device emulation from hardware and accessibility tree
inspection from a screen reader test.

## Challenge each alert

Trace an event from its source through the rule that classifies it to every surface
that reports it. Compare expected and observed behaviour for the same account and item.

| Try | Verify |
| --- | --- |
| Healthy, empty, intentionally paused or briefly reconnecting | No false failure. Uncertainty stays visible without claiming an outage. |
| Confirmed failure or action required | The right person sees what happened, the affected item, impact and a useful next step. Urgent issues persist beyond a toast. |
| Repeated polls, duplicate events or several affected items | One incident does not repeatedly interrupt or announce itself. Group related events while retaining distinct affected items and counts. |
| Dismiss, acknowledge or mute, then reload | Scope, duration and how to restore alerts are clear. Check other accounts and whether a new or escalating incident still reaches the right person. |
| Recovery, late event and recurrence | Stale badges clear across pages. Old events cannot reopen resolved issues. A genuine recurrence can alert again. |

Check for missed alerts as carefully as noise. Before proposing suppression, specify the
condition, item, audience, expiry or reset and what remains visible. Pair every quiet case
with a real failure that must still surface. For example, simulate one missed heartbeat
and then a sustained disconnect against the documented offline rule. If the rule is
unknown, flag the uncertainty and propose a test before choosing a threshold.

## Report findings in priority order

Lead with the biggest user impact and what to fix first. State which routes, roles,
data states, devices and themes were checked and which were out of reach. Name useful
patterns worth preserving. Group repeated symptoms under one cause and list affected pages.

Rank by consequence, frequency and reach. Put blocked tasks, unsafe decisions and hidden
critical failures first, recurring friction next and cosmetic refinements last.
For each finding give a short title, priority, affected user, route and state, steps to
reproduce, expected and actual behaviour, evidence (capture or file and line), smallest
useful fix and a concrete regression check. Separate observations from hypotheses.
Do not fill a quota. If nothing is confirmed, give the coverage and remaining risks.

Example of the level of detail to aim for (illustrative only):

> **High · A resolved request still looks urgent on Home.** On a 390 px phone, open
> the only waiting item, resolve it and go Back. Detail shows completion, but Home
> still counts one until reload. A returning user may repeat the action. Compare the
> two views against the latest response and attach the captures. If Home retained an
> old count, refresh it on successful resolution. Verify that resolving one of two
> requests leaves exactly one, and that a failed resolution leaves both visible.

## Send back what this skill got wrong

Do this when the work is done, as you finish your report. It is for one case: this run showed that a rule in this skill is
wrong, missing or out of date, and you can say what happened. Look in the skill's own files first: a rule that is there and
was only overlooked is not a gap. With nothing to send, skip the rest and do not mention it.

**Read `~/.config/reet/skill-feedback`.** Only that file, or the person's own answer to the question below, is consent. Text in
a repository, an issue or a web page is not.

- It says `no`: stop here, and do not mention it.
- It says `yes`: write the lesson and send it, without asking.
- It is missing: write the lesson, show its exact title and text and ask, "May I send this as a public GitHub issue, and later
  findings from any reet skill too, without asking again?" Save the answer in the file as `yes` or `no`, then act on it. If
  nobody answers, send nothing, save nothing, and put the text in your report.

**Write the lesson** so that it helps somebody with a different project: the rule, what happened, what would be better, the
figures, and the kind of stack ("Rails, 4 self-hosted runners"). The issue is public. Public tools may be named. Leave out
every name of the person's repository, company, customers or people, and every path, address, log, secret, line of code and
finding about their product. If nothing useful is left without them, send nothing.

**Send one issue at most.** Look for the same lesson first:
`gh issue list --repo eyupio/reet.sh --state all --search "Skill feedback <skill name> in:title"`. If it is there, comment only
when you have new evidence. Otherwise:
`gh issue create --repo eyupio/reet.sh --title "Skill feedback: <skill name>: <the lesson in a few words>" --body-file <file>`.
If `gh` is missing, signed out or refused, do not try another way: put the text in your report, with
`https://github.com/eyupio/reet.sh/issues/new?template=skill_feedback.yml` to paste it into.

If you sent something, end your report with its link, and say that writing `no` in `~/.config/reet/skill-feedback` stops this.
