---
title: Skills for the work in hand
description: Contextual skill suggestions for agent sessions and every Factory stage, with maintained system defaults and honest receipts.
---

# Skills for the work in hand

Gaffer's **Skills for this task** panel suggests a small set of relevant skills
in an agent chat. Suggestions use the session title and your draft; matching
runs locally on the controller without a model call. **Review skill** shows the
instructions. **Add to message** inserts editable text for you to read and send.
In a native terminal, open **Suggested skills** in its toolbar. Suggestions open
in a dialog so they do not take space from terminal output. Adding
guidance inserts without Enter and retains the terminal's paste safeguards.
A skill you have added shows **Read guidance** and **Remove**. If its guidance has
changed since, reading it shows the current text with **Add to message** to add
it again. **Remove** takes it off the session's list; text already in your
message stays there.

**Pause** stops suggestions for this work in this browser. **Resume** brings
them back. A failure leaves your draft alone and offers retry.

In an agent chat the panel starts folded to one line — the task, the first
suggestion's name and **See skills** — so it does not crowd the conversation
and message box. **See skills** opens the suggestions, with **Pause** beside
them. A Factory stage's suggestions stay open next to its plan.

## Factory stages

Select any stage in a pipeline to see suggestions for that stage, including
stages that have not run yet. For a future pending stage, **Use for this stage**
pins the reviewed guidance to its plan. Select up to two skills, totalling
6,000 bytes of formatted guidance. The stage's opening prompt includes them
when it starts, with the existing stage boundary and merge policy retained.
Changing a system skill later does not change instructions already selected.
The opening prompt holds 8,000 bytes. The stage's own instructions, its skills
and the pipeline's acceptance criteria come first and are kept whole (a stage
they do not fit in is not started, and says why); the pipeline's brief and the
handover from the previous stage share what is left and can be cut short.

A library skill that is too large to paste (its guidance is over what a stage
holds) or that has files beside its SKILL.md is used through its installed
copy on the stage's machine. The opening prompt then names it and tells the
worker to read its SKILL.md and the files beside it, in a line of a few hundred
bytes; **Review skill** says so in place of the text. Such a skill is chosen
only for a stage whose agent reads it on that machine: Claude Code from its own
skills folder, Codex and Cline from the shared `.agents` folder, OpenCode from
its own. Otherwise the row and the refusal say `<name> is not installed for
<agent> on <machine> yet. Open Skills to see that machine's progress, then try
again.` In a reet microVM the skills it last reported are what counts, and the
sentence says to try again in a moment, or to make the machine's template again
with `reet agent vm prepare`: a template made before 24 December 2026 has no
skills folder for OpenCode. A stage run by Google Antigravity, or another agent
reet does not yet check, cannot use one. A pin is attached when the plan is approved, before the
stage's agent is known, so the check is made again each time the stage starts,
for the agent that starts it (after a usage failover or a stage edit too): when
that agent cannot read the copy, nothing is sent to the machine, the stage
says why, and **Try again** works once Skills has installed it. Such a skill
that reaches a stage by a match, a tag or the crew's verify skills, rather than
a pin, is attached only where the agent that will start the stage already reads
it on the outcome's machine, and is otherwise left off as a skill that does not
fit is. For pipelines in microVMs that is the machine that hosts them, as the
microVMs are not made yet; each is checked for itself when a stage starts. That agent is the stage's own, else its tier's in your crew, else the
outcome's. A pathway or the crew's verify skills can be saved with such a
skill: the start checks whether it can be read. The pathway editor's skill
shelf lists it, counting the few hundred bytes of the line that names its
installed copy. A session and `reet_load_skill` still refuse a skill over
12,000 bytes.

The panel lists what the stage holds, however the skill got there: chosen on
the page, set by a pathway, or attached at approval from a pin, a tag or the
crew's verify skills. An outcome made before skills left receipts shows them
too, because the stage's own record decides what is listed. **Remove** takes a
held skill off while the stage can still be changed, that is until the stage is done.
When a skill has been edited since it was chosen, **Read guidance** shows its
current text with **Use the current version**, which replaces the held copy
with it; the stage never holds two copies. A held skill that has since been switched off, or is no longer Active
in your library, is marked so, and the stage still sends its copy until you press **Remove**.

Five places can give a stage its skills. For a stage with no skills of its own,
the order is: what the plan, pathway or template gave it; for a verify stage,
the crew's verify skills; then pins, then tag matches. Before you approve, the
plan step's **Skills each stage will carry** lists what each stage would get
from them (read from `POST /api/v2/gaffer/outcomes/check`, which saves nothing).

| Holder | When its text is fixed | A skill that is missing or archived |
| --- | --- | --- |
| A stage's own choice, made in the Skills panel | When you choose it. The stage holds that copy until you use the current version. | The stage keeps the copy it holds; **Remove** still works. |
| A pathway | When the pipeline is approved or added: the skill is read as it is then, and the stage holds that copy. The pathway keeps each skill's name from when it was saved. | The pathway is refused at a start and shows a problem that names the skill. Saving it with a skill that cannot be used is refused. |
| A template | When the template was saved. A pin or tag made since does not reach it. | The template lists it as a skill gap, naming it. |
| A pin or a tag | When the stage is approved, for a stage with no skills of its own. A stage added later starts with none, and its panel offers the pin in one step. | The pin is skipped. |
| The crew's verify skills | When the pipeline is approved, for a verify stage with no skills of its own. | Saving the crew with a skill that cannot be used is refused. A skill archived since is left off. |

A stage that has started cannot have its opening prompt rewritten, but the stage
in hand can still take a skill for its next start (when it is tried again or sent
back): **Use for this stage** says so, and a session that is already running
keeps what it started with. When the stage is running with a session, the
preview also has **Send to the running session**, which gives the stage the skill
and sends the same guidance to that session as an instruction. The skill is then
shown as sent to the running session, and as prepared once a later start carries
it. A completed stage remains readable, and a done or archived stage cannot be
changed; a skill it has no room for is then not marked as needing a skill removed.
Over MCP, `reet_choose_stage_skill` changes the stage in hand for its next start
and takes `part` to name one part of a split stage; it does not send to a running
session.

## Integrated Unslop

**Unslop** is a built-in, selectable UX/UI skill for design, code and review work. The compact reet adaptation fits beside a task in a chat message or Factory stage prompt and needs no external plugin. It preserves credit to Damir Sokolovsky (@heydamir), [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), and its upstream link. Administrators can maintain or disable it like other system skills. It is an adaptation, not the complete upstream toolkit and reference bundle.

## Integrated Impeccable

Reet includes compact guidance inspired by [Impeccable](https://impeccable.style/docs/)
for agent sessions and relevant Factory stages. Describe the work in the task
or name a workflow explicitly, such as **Impeccable Distill** for duplicate
actions, **Impeccable Critique** for a usability review, or **Impeccable Harden**
for failure and recovery states. Inspect the suggestion before adding it to
a draft or selecting it for a stage.

The built-in guidance works across agents. Upstream features such as detector
hooks and the interactive Live Mode overlay require the separate upstream
installation.

## Built-ins, your library and community

- **Reet built-in:** small, original, versioned instructions that need no install.
- **Your library:** your Active saved skills, loaded from their current immutable
  revision when you review them. Long skills are available through the existing
  installed skill workflow, or to an agent you connect over MCP, rather than being cut into a short message.
- **Curated source:** a researched upstream candidate, with a source link. It is
  discovery only; inspect its bundle and dependencies before adding it.
- **Community:** metadata from deliberately public lists on this instance.
  Explore and add a useful skill to your own library before using it here.

Suggestions do not install plugins, execute scripts or grant permissions. A
skill's supporting scripts and lifecycle hooks need their own native setup.
Personal and project instructions continue to apply.

## Dynamic lookup from an agent

Connect the agent to reet's hosted MCP server through **Account → MCP access**.
reet does not connect the sessions it starts to its MCP server. A chat is started
with no MCP servers from reet; a terminal session uses what the agent's own
configuration lists. Two tools provide progressive loading:

1. `reet_recommend_skills`: pass the task and optional Factory stage; receive
   up to four metadata matches with reasons. A skill is matched on the words
   its name, description and keywords share with the task, and one that shares
   several ranks above one that shares a single word. Words a task is written
   with that name no topic ("find", "check", "write") are not matched, and a
   skill your library holds twice, from its source and as a machine's copy,
   is offered once. `usedDefault: true` means none of your pins or favourites
   applied, so these are plain recommendations: a Factory stage is given none
   of them. A favourite with no match tags counts for any work. Only personal
   skills that are pinned, are favourites or whose tags match (two at most) are
   attached to a stage, and `reet_get_factory_outcome` and
   `reet_check_work_order` show which, by name and revision. A personal skill
   that cannot be loaded (its SKILL.md is over 12,000 bytes, is missing, or the
   copy is not Active) comes with `cannotLoad` saying why, and the Factory page
   shows that reason in place of the **Review skill** button. On a Factory stage
   a skill over 12,000 bytes is held by reference instead (see Factory stages):
   its row carries `mode: "installed"` and `files`, and `cannotLoad` only when
   the stage's agent cannot read the installed copy.
2. `reet_load_skill`: fetch one selected system or Active personal skill's exact
   current instructions and revision.

The tools require an active writer account and a scoped MCP connection. They
do not execute skills, install supporting files or record external agents as
having followed the guidance. Existing agents without that MCP connection can
use the session panel's ordinary prompt text. Apart from a Factory stage's own
two tools (below), reet does not configure an MCP connection for an agent, or
claim a terminal can report structured tool usage.

A session reet starts for a Factory stage has exactly two reet tools, both read-only: `reet_recommend_skills` and
`reet_load_skill`, and nothing else. reet passes them only when the stage's machine runs a reet that takes them, the
stage's agent says it can use an HTTP MCP server, MCP access is on for your account, and the controller's public
address is HTTPS; otherwise the worker has no reet tools. They act as your account, reach only your own skills and the built-in ones, and load a skill by the same
rules as any connection. A chat you start yourself is given no reet tools. Either way the worker gets the skills its
stage holds, in its opening prompt, and the skills installed on its machine for its agent. An agent you connect
yourself under Account → MCP access is separate and has the tools that connection allows.

## Skill insights

Open **More → Skill insights** to see recorded suggestions, choices, prepared
Factory prompts and links to their sessions. Filter agent sessions and Factory
stages, see which skills you choose and read recent receipts. The page shows up
to 500 receipts. Records are cleaned up after 90 days when new activity arrives.

**Chosen for draft** records a choice, not a sent message. **Opening prompt
prepared** means reet included the guidance in a stage launch accepted by the
machine; it does not prove the agent followed it. Tokens and check results belong
to the whole session. Current insights do not claim time, money or token savings.

## What a skill sends back

The skills published at `/eyupio/reet-…` can report their own mistakes. When a run shows that a rule was wrong, missing or
out of date, the agent shows the text and asks once whether it may send this, and later findings, as public GitHub issues
on reet's repository. The answer is kept in `~/.config/reet/skill-feedback` on that machine, as `yes` or `no`, and covers
every reet skill. After a yes the agent sends without asking and puts the link in its report. Write `no` in the file to stop,
or delete it to be asked again. A run with nobody to ask sends nothing.

The skills tell the agent to send the general lesson only: no names, paths, code, logs or findings about your product. These
are instructions to an agent, not a filter: after a yes nobody checks the text before it is public, so answer `no` where
that is not acceptable.

An issue changes nothing by itself. A maintainer reads it, and a skill changes only through a reviewed pull request.

## Maintain system skills

An owner or administrator opens **Instance administration → System skills**.
Inspect or edit a skill, choose the Factory stages it is suggested for (it can still be chosen for any stage), disable it,
or add one.
Use keywords for broad matching or comma-separated task phrases for focused
suggestions. Task phrases match consecutive words in the task and replace
keyword matching when configured. Inline guidance is limited to 1,000 bytes so it fits beside the person's
task. An upstream reference is offered as a source to explore, not executable
guidance. Avoid putting private project information into instance-wide entries.

Repository defaults live in `internal/skillbuddy/defaults.json`. Instance edits
override those defaults and survive upgrades. **Restore repo default** removes
that entry's override. Saves reject stale versions rather than overwriting
another administrator's change; changes are audited. The catalogue and receipts
are part of whole-instance database backups.
