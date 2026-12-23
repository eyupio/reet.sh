## PAGES-DESIGN-1: a design for reworking Lists, Setups, Write a skill and Usage (23 December 2026)

**Why:** each of these pages puts something in front of its main job: an import box above a person's own lists, raw
install commands inside a list, two kinds of setup under one name, a permanent username before a word can be written,
and plan cards in a fixed order on Usage.

The design is in
[2026-12-23-lists-setups-skills-usage-design.md](../../superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md).
It was approved on 23 December 2026. The build plan, in 13 tasks, is
[2026-12-23-lists-setups-skills-usage.md](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md). What has been built since is in
[PAGES-1](PAGES-1.md). Decided by the person who asked: rework each page rather
than restyle or merge them; include the single-list page, Cline usage and Skill insights; ask for the publishing username
only when publishing; keep a new draft off machines until it is switched on.

**Found on the way:** the first save of a written skill makes an Active library item (the `library_hosted_insert`
trigger), so today a saved draft is installed on every machine that follows the library. Writing a deleted skill again
restores its old entry with its old status, so a new draft's starting status has to be applied there too.

**Checked:** the pages as they are at 1440 px and 390 px, against a mocked API. A second reader went through the design
against the code. With a throwaway change (`go test -overlay`), a draft saved with no username got its private copy and
one library entry, publishing it was refused, and after claiming a name it published with still one entry.

**Not checked:** renaming a draft before there is a username. No test suite was run; only documents changed.
