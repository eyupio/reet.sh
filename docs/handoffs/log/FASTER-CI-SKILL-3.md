## FASTER-CI-SKILL-3: Teach the faster CI skill about slow images and slow checkouts (29 December 2026)

**Why.** Work on the CI of `eyupio/zoomies` took a push to `main` from 68 minutes to 26, though runners were also freer in the
later run. Most of it came from places `reet-faster-ci` said little about: image layers uploaded again on every push, a
layer cache nothing read, a program compiled twice, and checkouts of all history.

**What changed.** `recipes.md` has two new sections. "Images" says to compile once and hand the files to the image, to drop a
layer cache that saves nothing, to use the last published image as the cache for gigabytes of toolchains, and to keep a
version argument out of the stages that images share, because a stage inherits it and every later `RUN` is then new.
"Checkouts" says how to take history without old files, and that the short name of a commit then changes length. `SKILL.md`
points at both, says how to measure publishing, and was shortened elsewhere to stay under 12,000 bytes. The Docker notes in
`stacks.md` now point at "Images".

**Checked.** The Dockerfile in `recipes.md` was built as it stands, with a local registry and a fresh builder each time: a
second build with another version reused both `RUN` steps. With `full` built on the stamped stage it reused neither.
Agents were also given a made-up project with these faults. Before, two that had to keep publishing its large image found the
reuse and the checkouts by themselves, but left the second compile for later, and one let the version change length. After,
both of two did all four, and used the published image as the cache. That is four runs, so a sign and not a proof. The
built-in skill and recipe tests pass.

**Not checked.** The figures come from one repository. Nothing runs the new Dockerfile in CI, which would need Docker.
