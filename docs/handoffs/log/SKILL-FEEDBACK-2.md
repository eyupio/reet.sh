## SKILL-FEEDBACK-2: reet-seo, reet-askme and reet-unslop come with reet (28 December 2026)

**Why.** These three lived only in one account on dev.reet.sh, so reet.sh did not have them and no test held them to the
rules of the other `reet-*` skills. `reet-unslop` was 31 KB, and a session loads at most 12,000 bytes, so it could not be loaded.

**What changed.**

- The three are built in. They say when to use them and end with the shared feedback text, which the test from SKILL-FEEDBACK-1 checks.
- `reet-unslop` is split: `SKILL.md` has the run and the direction, `references/passes.md` the nine passes and the checklist, and
  `references/story-video.md` the video. It keeps the credit to Damir Sokolovsky, with links to the source and to CC BY 4.0.
  New rules: reduced motion, 44 px touch rows, checks at 390 px and near the stacking width, and a green that is readable as text on light.
- `reet-askme` has its numbered example back, asks one real decision at a time, and never takes silence as a yes to something
  outward-facing, destructive or irreversible.
- `reet-seo` asks for a source for every figure and for a yes before a tool spends money, and covers AI crawlers, encoding and sites that are not live yet.
- A built-in skill can hold folders and images (`internal/api/builtin_skills.go`, `hooks/docs.py`). They are read once.
- A public list serves a built-in as its own page does, where it used to serve a copy published under the same name.

**Checked.** New tests fail on the old code. The built-in, hosted, list and docs hook tests and a strict docs build pass. Fresh agents
used each skill on small made-up projects, and fresh reviews compared the text with the originals; their findings were applied.

**Not checked.** The story video and image generation in `reet-unslop` were not run. `reet-seo` was not run on a live site.

**To know.**

- The built-in pages take the place of the copies that `eyupio` published on dev.reet.sh. Saving those in Write a skill still works
  but no longer changes the public page. The copies there were read on 28 December 2026 and hold nothing that is not covered here.
- The images add about 1.3 MB to the binary. `reet-seo` has less than 100 bytes left under the limit.
