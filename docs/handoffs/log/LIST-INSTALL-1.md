## LIST-INSTALL-1: A design for installing a list from its address (2026-12-04)

Nothing is built. This is the written design for making a list's public address (`/l/<slug>`) installable, by the skills
CLI and by another reet, in `docs/superpowers/specs/2026-12-04-install-a-list-from-its-address-design.md`. It came from
asking how a list of skills could be installed from this reet or from one running elsewhere.

**What the design settles**

- The address already exists (`web/src/lib/ListView.svelte:49`). It gets an agent-skills index beneath it, in the shape
  `hostedIndex` already writes for one skill, so the CLI can install from it.
- The index serves only published skills hosted on this instance, so no third-party file is re-hosted.
- Another reet adds the whole list by reference, after a preview, through the existing add path. That needs the well-known
  fetcher to accept a source with a path, which is also what lets it fetch a skill hosted on another reet.

**Checked**

- Read the pinned CLI (`skills@1.7.4`, unpacked and read, not run): a URL is a base, its index is looked up beneath it, and
  an entry in the simple format (`name`, `description`, `files`) is accepted. One invalid entry makes the CLI reject the
  whole index. `--all` means `--skill '*' --agent '*' -y`, so the page should not offer it.
- `l` is already a reserved publishing username (`ReservedUsername`), and `/l/` is already a page prefix
  (`internal/webroute/routes.go:20`).

**Not checked / left**

- No install was run against the CLI, and no code was written. The mapping from a list's catalogue skills to published
  hosted skills was read in the store, not tested.
- Reaching reets on a private network, saved peers, following a list and a favourites list were left out on purpose.
