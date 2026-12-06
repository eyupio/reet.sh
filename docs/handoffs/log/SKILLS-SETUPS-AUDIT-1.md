## SKILLS-SETUPS-AUDIT-1: an audit of machines, skills and setups, with seven coding plans for what it found (5 December 2026)

Docs only. No product code, test or changelog fragment changes.

**Why.** The ask was a deep review of how reet handles machines, skills and setups: gaps, inconsistencies, unfinished
parts, how skills and setups move between machines and the instance, how skills are used across sessions and in the
Factory, and how they can be changed while work runs. And a coding plan for the findings.

**What was done.** Eight read-only passes over the code at `61002e2`, one per area (reconcile loop, library, setups,
skills in sessions, skills in the Factory, machines, the four surfaces, and what each agent's own client reads), plus a
read-only look at one running controller through its MCP endpoint. Findings a test can show were reproduced with scratch
tests kept outside the repository (`go test -overlay`). Every High finding was re-run or re-read a second time before
it was accepted. The agents' clients were unpacked and read, never run.

**What it found.** About 130 findings, 18 of them High. The audit opens with the short answer to each question asked.
The ones that decide whether the features work at all:

- In single-token or open mode no machine can install any skill (A-1).
- Claude Code gets no skills on a machine where `~/.claude/skills` does not exist yet, and reads "In sync" (A-2).
- Keeping a skill found on a machine fails for most real names (B-1) and for a name kept once before (A-3).
- The controller keeps no setup at all; a new machine gets none and nothing detects drift (C-1).
- `reet setup restore --on-conflict replace` drops every field the snapshot does not carry (C-2).
- The session picker and the start dialog offer skills the session's agent cannot see (D-1, D-2, D-3).
- A Factory stage's prompt can silently lose a skill's end and the whole brief (E-2); a skill over 12,000 bytes or with
  supporting files cannot be used in the Factory at all (E-3).
- Four chat features the controller advertises never reach the connector's dispatcher, so chats send no token usage and
  tool rows lose their details (F-1).
- A code enrolment under another machine's name or alias takes that machine over (F-2).

Findings that concern security are not in these files. They were reported privately, as `SECURITY.md` asks.

**Files.**

- `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md`: the audit. Every finding with its evidence,
  how it was checked, the tables (what each agent reads against what reet writes, every setup mechanism, what each
  Factory action does to a stage's skills, a new machine step by step), what was found sound, what was not checked, and
  the eight decisions the plans assume.
- `docs/superpowers/plans/2026-12-05-audit-a-skills-reach-machines.md` to `…-audit-g-surfaces-and-clean-up.md`: one
  plan per area, each able to ship alone, each task naming the findings it closes.

**Decisions.** The plans are written for a default answer to each of eight questions (D1 to D8 in
the audit), and on 5 December 2026 the owner chose that answer for every one: whether the controller keeps setups, where a reviewed machine import lands, which folders reet writes, how
large skills reach a session or stage, whether sessions get reet's skill tools, skill sync outside accounts mode, the
`/library` page, and moving a library with its content. Each plan marks the tasks that change with the other answer.

**What was not checked.** The web app was read, not built or run. No macOS or Windows host. F-1 is proved on the code
and by a test, not seen on a deployment. Agent facts come from each client's code, embedded docs and changelog; Copilot's
loader is compiled and Antigravity's shared folder rests on one changelog sentence. Controller move, software install
and binary update were not audited. The plans' paths and names were checked against the source at `61002e2`; main has
moved since (two merges that touch none of the cited files).
