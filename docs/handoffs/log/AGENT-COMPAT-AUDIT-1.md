## AGENT-COMPAT-AUDIT-1: add an audit of how completely each agent is supported, and a plan to close the gaps (5 December 2026)

Adds two documents and changes no code, test, script or configuration. None of the plan is implemented.

What changed.

- `docs/research/agent-compatibility-audit.md`: what reet does today for Claude Code, Codex, OpenCode, Cline, Google
  Antigravity and GitHub Copilot (and the disabled Pi and Cursor presets), as a capability matrix and as findings with
  a file and line each. It covers switching a session between the Gaffer chat and the agent's TUI, presetting a model
  and an effort, changing them while a session runs, usage figures, where one agent is supported and another is not,
  and what has changed in each agent's published package since reet measured it. Findings are S1 to S3 and marked
  confirmed, suspected or documented.
- `docs/superpowers/plans/2026-12-05-agent-compatibility.md`: the coding plan. Seven workstreams, each its own pull
  request, with the files, the names and signatures, the failing test and the commit for each task; the checks a
  person must run on a signed-in machine before certain tasks merge; and five decisions that are the owner's.
- `docs/handoffs/log/AGENT-COMPAT-AUDIT-1.md`: this entry.

Why. The request was a complete review of how every agent is used by reet, looking for gaps, inconsistencies and
unfinished work, with a plan to address what it found.

What was found, in short. The agent mode shown after a chat goes to its TUI and back is stale (a Cline chat shows
"Plan only" while it runs in act). A failed switch replays the whole conversation into the transcript again. A YOLO
session switched while the machine's YOLO switch is off loses both interfaces. Effort and Cline's source are dropped by
every switch, and Cline's source is stored nowhere. A default effort makes every Cline Gaffer start fail. One refusal
sentence covers three different fixes. Factory totals lose a stage's tokens when it is done again. Upstream, the Claude
adapter can now start in `auto`, which reet refuses, and the Codex adapter's 2.x changed what `read-only` means. Usage
is not double counted: the adapters report per turn. The undercounts found are listed.

What was checked. Every S1 and S2 finding marked confirmed was read a second time at the cited lines. The upstream
claims were read in the published packages' own files (fetched with `npm pack`, never run). After `main` moved from
`61002e2` to `e20c1d3` the branch was merged and the cited lines in the files that changed were found again.

What was not checked. Nothing was run: no agent, no signed-in session, no Go, web or MCP suite (no application code
changed). `mkdocs build --strict` was not run here; both documents are under folders the site excludes. What each
agent's TUI does with a conversation id it is handed is not known for Claude Code, Cline and Antigravity; the plan
lists twelve checks for a person to run, that one among them. S3 findings were read once and spot-checked. Antigravity's
published package was not found, so nothing upstream was read for it.
