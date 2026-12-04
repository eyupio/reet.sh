# Installing a list from its address

4 December 2026. Two changes, in the order they will be built. Each can ship alone; the second needs the fetcher change
that the first does not.

## Why

A list already has a public address, `/l/<slug>` (`web/src/lib/ListView.svelte:49`, linked from Community). That page offers
Add all and one copyable install command per skill. Two things stop the address being the way to install a list:

- **The skills CLI cannot use it.** Given a URL, the CLI looks for `<url>/.well-known/agent-skills/index.json`. Nothing is
  served there, so installing a list means one command per skill.
- **Another reet cannot use it.** Add all works only for a list on the same instance (`AddListToShelf`,
  `internal/store/store_lists.go:599`). A skill hosted on another reet cannot be fetched: the well-known fetcher refuses a
  source with a path (`internal/skillfetch/fetch.go:446`) and `ref.hostedURL` accepts only the current host
  (`internal/ref/ref.go`).

Reet already serves one skill in the shape the CLI reads (`hostedIndex`, `internal/api/hosted.go:374`: `name`,
`description`, `files`, no `$schema`). A list is the same thing with several entries.

## Goals

1. `npx skills@1.7.4 add <list address>` offers the list's published skills, and `--skill '*'` installs them all.
2. A signed-in writer on any reet pastes a list address from another reet and adds the whole list to their library,
   after a preview.

Not goals: serving files for a skill that is not published (decided: the index re-hosts nothing the owner has not already
chosen to publish); reaching instances on a private network, saved peers, searching other instances, or following a list;
a favourites list, profiles, Top picks or starter lists; commands in the `reet` binary; changing who can read a list or
what a public list shows; any list change reaching a machine the person did not add it to.

Would make this a failure: a skill in the index that is not published or not on this instance; a personal, private or team
list answering at all; one bad entry making the CLI reject the whole index; a fetch that reaches a private address or follows
a redirect off the host; a list that changed between preview and add being added anyway.

## 1. The list address serves an agent-skills index

**Change.** Two routes beside `publicList` (`internal/api/lists.go:451`), registered with the hosted routes:

- `GET /l/{slug}/.well-known/agent-skills/index.json`
- `GET /l/{slug}/.well-known/agent-skills/{name}/{file...}`

The SPA owns `/l/` (`internal/webroute/routes.go:20`), so these two suffixes must reach the API first, as `WithHostedPages`
does for hosted skills; every other path under `/l/` stays the SPA's.

- **Who can read.** The rule `publicList` uses: `public`, or `link` while `linkListsEnabled()`. Anything else is 404, with
  `Cache-Control: no-store`.
- **What is in the index.** A list skill whose source type is `hosted`, whose stored host is this instance's own (its
  public address, else the host of the request) and whose page is still published. The username is the second part of its
  `source`, the slug is its slug. A hosted skill stored with any other host, such as an old alias, is a reference to another
  reet and is left out, so the index never serves a local skill that merely shares a username. Each entry is what
  `hostedIndex` writes for that skill, and its files come from the same code as `hostedFile`.
- **One count.** The same function builds the index and a new `installable` count on the list's JSON (0 for a list that is
  not public or link), so the page and the index cannot disagree.
- **What is left out, never half-listed.** A skill whose page was unpublished; a hosted skill on another reet; a second
  skill whose name repeats an earlier entry (the CLI installs by name, so the first wins). Every entry is checked before it
  is written, because the CLI throws away the whole index if one entry is invalid.
- **Nothing to install** (no entry qualifies) answers 404, not an empty index.
- A file the index does not list is 404, even if the skill is published elsewhere.

**The page.** `ListView.svelte`, for a public or link list with at least one entry, shows the plain command
`npx skills@1.7.4 add <address>` (the CLI then asks which skills and which agents), and `npx skills@1.7.4 add <address>
--skill '*'` for every skill. Not `--all`: in the pinned CLI it means `--skill '*' --agent '*' -y`, every supported agent with
no questions. The version comes from `SKILLS_CLI` (`web/src/lib/install.ts`). It says "N of M install with one command", N
being `installable`, so it needs no second request. The existing per-skill commands stay for the rest, so a list of mostly
GitHub skills is still honest about what it covers.

**Tests.** Public and link lists answer; a link list is 404 while link sharing is off; personal, private and team lists are
404 (the `internal/api/audiences_test.go` cases); an unpublished, foreign or duplicate-named skill is left out; an empty
result is 404; a file of an unlisted skill is 404; the index bytes have the same shape as `hostedIndex`'s. Web: the command
appears only when the index has entries.

## 2. Another reet can add the list

**Fetcher.** `skillfetch.wellKnown` accepts a `Source` made of a host and safe path segments, so a skill hosted on another
reet (`https://host/user/slug`) is a well-known source whose root is `https://host/user/slug/.well-known/agent-skills/`. No
new source type. `ref` parses such a URL on any other host instead of refusing it. https only, public addresses only,
redirects stay on the host and every body is capped, all unchanged (`internal/skillfetch/guard.go`).

**Reading a list.** A new `skillfetch` function takes `https://host/l/<slug>` (or the `/api/v2/public/lists/<slug>` form),
reads `https://host/api/v2/public/lists/<slug>` through the same guarded client under a 1 MiB cap, and returns the name,
description, origin host and one `ref` per skill.

- **Every ref is rebuilt from the skill's `url` alone**, through `ref.Parse`. The other server's `id`, source type and name
  are ignored. This is a security rule: `upsertForRevive` writes to the instance-wide `skills` table with
  `ON CONFLICT(id) DO NOTHING` (`internal/store/store_users.go:712`), so the first writer of an id wins for every person,
  and an id taken from another server could poison a catalogue row such as `anthropics/skills/x`.
- **A hosted skill's URL is used as stored**, https only, under the same guard. It is not rewritten to the address the list
  was read from, because a list can name a hosted skill from a third reet.
- **A skill that does not parse, or is not https, is reported as one that cannot be added and skipped**, never fatal.
- **More than 200 skills is refused at the preview**, not cut short, so the hash always covers every ref shown.

**API and flow.**

- `POST /api/v2/lists/import/preview {address}` answers the list's name, description, origin host and its skills with source
  type, and which are already on the shelf, plus a hash of the ordered refs it showed.
- `POST /api/v2/lists/import {address, status, hash}` adds them as Active or Archived, as Add all does. It is refused if the
  list now hashes differently ("This list changed. Review it again."). The loop in `AddListToShelf` is lifted out so a list on
  this instance and a list from an address share it, then `kickSkillCopies` has the controller fetch the files as for any
  added skill.
- An address on this instance's own host is read locally by slug, with the person's own access and no network request.
  Otherwise a public instance would read itself and make a second `well-known` id for a skill that already exists as
  `hosted`, and a private-network instance would refuse its own address.
- Writers only (`requireWriter`), as Add all is. Errors say "could not read that list": nothing from the other server is
  echoed beyond the name, description and refs. The exception is an address the guard refuses, which shows the sentence add
  by link already shows for one, so a person on a private network learns why.

**UI.** Lists (`/shared`) gets one control, "Add a list from an address". It opens the preview (list name, where it comes from,
the skills, how many are new), then the same Active or Archived choice Add all asks, with the machine count.

```
Add a list from an address
[ https://skills.example.org/l/design-ui-picks-4f2a9c1e      ] [Preview]

Design UI picks                         from skills.example.org
7 skills · 5 new · 2 already in your library
  ui-polish        GitHub        anthropics/skills
  mcp-builder      GitHub        anthropics/skills
  checkout-flow    another reet  skills.example.org/mia
  ...
( ) Active: put them on every machine    ( ) Archived: keep in my library only
                                                       [Cancel] [Add 5 skills]
```

**Tests.** Fetcher: a path source against the fake server in `fetch_test.go`; a redirect off the host and a private address
refused (the `unreachable_test.go` cases). Reading: valid, over the cap, not JSON, one skill that does not parse, more than
200 skills, and a list whose `id` and source type lie (the catalogue row it makes must come from the `url`). Flow: an
address on this instance's own host reads locally with no request; preview then add; a changed list refused; skills already
on the shelf skipped; Active and Archived; a viewer refused. Web: the control and the preview, in a browser suite
(`web/tests/*.e2e.mjs`), and `web/src/lib/api.ts` takes no new import (the transpile trap in AGENTS.md).

## Approaches

1. **One index at the list address, read by the CLI and by reet; reet imports the whole list by reference.** Chosen. The CLI
   half needs files, so it serves only published skills. The reet half carries references, so GitHub and well-known skills
   still come from their own sources and nothing extra is re-hosted.
2. Reference manifest only. No re-hosting, but the CLI cannot install by address, which was the point.
3. Fetch and keep every skill so the index is complete. Rejected: it re-hosts all third-party files.
4. Saved peers, which also covers private-network reets. A later step; the guard stays as it is until then.

The person chose the address-for-anyone goal and the "only already-published skills" rule for what the index serves.

## Calls made without asking

- The existing `/l/<slug>` is the address; no new one.
- "Published" means a list skill with source type `hosted`, its page on this instance, still published. A GitHub skill the
  owner also published is a separate hosted skill, and the owner adds that one to the list.
- Reet's import takes the whole list by reference, as Add all does, not only what the index serves.
- A hosted skill on another reet becomes a well-known source with a path, not a new source type.
- The preview is pinned by a hash of the refs shown, so a changed list is reviewed again. Nothing updates on its own.
- The page offers the plain command and `--skill '*'`, never `--all`.
- A hosted skill counts as "on this instance" only when its stored host is this instance's own, so an old alias or a
  look-alike username is left out rather than served.
- A list from another reet is rebuilt from each skill's `url` only; its ids and source types are ignored.
- 200 skills is the ceiling for one import, refused rather than truncated. It is a number to change if it proves wrong.
- An address on this instance's own host is read locally, never over the network.
- The preview names the kind as this reet will store it: GitHub, another reet or a web index.
- The list's JSON gains `installable`, so the page needs no extra request.

## Left to the builder

The id for a path source, so it cannot collide with an `owner/repo/skill` id; the rate limit on the preview (the same as add by
link, if there is one); wording; where the two new routes and the new API handlers live. No new `REET_*` setting, so the
settings checklist trap in AGENTS.md does not apply. A changelog fragment and a handoff entry go with the change, and
`docs/sharing.md` ("Publishing and revoking publication") says the address installs.
