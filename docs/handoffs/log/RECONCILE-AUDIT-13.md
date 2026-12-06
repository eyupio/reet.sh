## RECONCILE-AUDIT-13: the sync doc says when a deleted skill is new again, how agents reload and which updates leave a backup (5 December 2026)

Why. The sync doc said a Deleted skill that reappears is treated as new at once, said nothing of how a running agent sees
a changed skill, and still said every replacement is backed up (A-12, A-15, A-10, H-5).

What changed.
- `docs/sync-skills-between-machines.md`: a Deleted skill that reappears is removed again until every connected machine
  has confirmed the deletion, or for 30 days; a new section "When a running agent sees a change" (which agents reload
  alone, which need a restart or a command, the Antigravity, Copilot and OpenCode notes); an update of reet's own
  unedited copy leaves no backup.
- `docs/controller-sync.md`: what `reet agent restore` does and when it refuses; only removals and replaced edits are backed up.
- `README.md`, `docs/binary-installation.md` and the five retired `docs/skill-content-*.md` pages: the same backup
  wording, and the folders reet makes on a blank machine.

Checked.
- `mkdocs build --strict -q -d <scratch>` with `DOCS_SITE_URL=https://reet.sh/`, then `python3 scripts/check-docs.py <scratch>`: passed.

Follow-up in the same pull request. The one-word backup change to the five retired pages `docs/skill-content-*.md` was
taken back out: those pages belong to the clean-up of retired routes and docs, and are left for it.
