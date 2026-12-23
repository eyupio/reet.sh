## WORKSPACE-IMAGES-TIDY-1: two superseded Gaffer screenshots are gone from docs/images/workspace (23 December 2026)

`docs/images/workspace/` holds the pictures `scripts/capture-docs-workspace.mjs` takes, each named with a hash of its
contents and listed in `manifest.json`. Two files there were older captures of pictures the manifest now names under a
different hash: `gaffer-desktop-dark-334d43cc33e1.png` and `gaffer-desktop-light-4a58471fa2f8.png` (308 KB together).
Nothing referred to either: not the manifest, not `README.md`, not a page under `docs/`, not a script or a test. They
are deleted. The current `gaffer-desktop-*` pictures are untouched.

The script rewrites the old file name to the new one where a page uses it, but does not delete the old file, so a
retaken picture leaves its predecessor behind. Not done: making the script remove it.

Checked: every other file in the folder is named in `manifest.json`; a search of the repository for both hashes finds
nothing; `mkdocs build --strict` was not run.
