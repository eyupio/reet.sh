# Personal, shared and public collections

Reet keeps your personal shelf separate from lists. Adding a skill to a list does not publish your personal notes, tags, likes, usage history or machine inventories. **Add all to my library** copies the list's skill references into your own shelf; it does not enrol you in another person's machine sync.

## Find the right collection

- **Personal shelf** contains your own skills and private notes.
- **Lists → Mine** shows collections you own, with an audience badge on each.
- **Lists → Shared with me** shows lists shared directly with your account.
- **Lists → Teams** shows accessible group collections.
- **Community** is a public directory of deliberately published lists and their unique skills. It can be browsed without signing in. It covers this reet site, not a federated search across other installations.

New lists default to **Personal**. The creation form and list settings include an audience preview before you save. Signed-in writers can save a community skill directly to their personal shelf, or open a public list in their account to add all its skills.

| Audience | Who can read | Discovery |
| --- | --- | --- |
| Personal | The list owner | Mine |
| Selected people | Individually invited accounts, minus exclusions | Their shared lists |
| Team or organisation | Current group members plus individually invited accounts, minus exclusions | Their group lists |
| Public community | Anyone, including signed-out visitors | Community lists and skills, plus a public URL |
| Unlisted link | Anyone who has the URL | Hidden from community discovery |
| Legacy instance audience | Signed-in accounts on this server | The Legacy filter |

Instance owners and admins retain administrative access, including to personal/private lists. They do not count as invited participants merely because they are administrators. An account's viewer role stays read-only even when a group or individual grant asks for editor access.

The legacy audience preserves existing `members` lists. It is not renamed or migrated into public access, and it is offered only when editing an existing list using it. Existing private and link lists also retain their current access. Creating a new list no longer defaults to everyone signed in.

## Read and arrange one list

A list opens on its skills: what each is for, the list's note about it, how many people use it and whether it, or another skill of its name, is already in your library. Search it, show only the skills **Not in my library**, or sort it by name, use or when each joined. The sort you choose is remembered for your account in that browser and is in the address; the search and the filter start fresh.

- **Prepare a machine** and **Add all to my library** are at the top. The **⋯** beside them has **Copy install commands**, **Copy link** (when anyone with the address can open the list), and, for those who manage the list, **Settings**, **People** and **Delete list**.
- **⋯** on a skill adds it to your library, copies its install command (or a prompt, once it is in your library), moves it, edits its note or removes it. Removing one skill can be undone from the message that follows.
- Tick several skills, or choose **Select** first on a phone, to add them to your library, copy their install commands or remove them together. Removing several asks first and can't be undone.
- Owners and editors set the order everyone sees: drag a skill by its handle, or use **Move up**, **Move down** and **Move to top** in its **⋯**. This works in **List order** with no search or filter. If somebody else changed the list first, the skill goes back and reet offers to reload the list.

## Teams and organisations

Open **Teams** to create an independent team or an organisation, optionally with teams inside it. Add existing account emails as members or managers. Group owners/managers can rename groups and manage members; owners appoint managers and delete groups. Read-only accounts cannot create or administer groups. Invitations to create new reet accounts remain under Admin.

Each group has explicit membership: joining an organisation does not automatically join every team, and joining a team does not enrol someone in its organisation's audience. An organisation list is shared with that organisation's members; a team list is shared with that team's members. Organisations organise teams within one reet server; they do not establish separate database tenants, SSO directories or independent instance administrators.

A group's owner or managers choose what that group is emailed about under its **Notifications** details: people joining, leaving or changing role, and lists shared with the group. Notices go to the owner and managers by default, or to every member, and any extra addresses the managers add (who receive the email but no access). The instance owner sets the mail server under **Admin → Email**; see [email](email.md).

A group's owner and managers can also read and answer support tickets opened for the group. Other members cannot see them unless they opened the ticket. See [support](support.md).

For a list, choose **Team or organisation**, select a group, then choose **View only** or **Edit skills and notes** for inherited access. Add named collaborators outside the group when needed. New group members automatically gain inherited list access; removed members lose it immediately. A separate direct invitation continues to grant access until it is removed or excluded.

Use **People & exceptions** to exclude individual account emails. Exclusions override both group and direct grants for ordinary accounts, so a directly invited editor who is excluded cannot read, edit, discover the list or see its name attached to a skill card. Owners/admins retain administrative access. Read access cannot be excluded from public or unlisted audiences; choose a private audience if you need that restriction.

Deleting a group revokes its inherited grants and retains its lists, skills and direct invitations. Delete child teams before deleting their organisation. Lists whose group was deleted remain accessible to their owner and directly invited accounts; choose another group in list settings to restore inherited access.

## Publishing and revoking publication

Choose **Public community** and use **Publish to public community** to publish a list. The list name, description, skill metadata and **list notes** become public. Review the list notes first. Local-only skills must be linked to an install source before publication. The public directory does not show collaborator names/emails, group membership, exclusions, account IDs, personal notes, personal adoption counts or machines.

Public publication is separate from unlisted links. The existing owner-controlled **link sharing** switch still controls unlisted URLs; it does not turn a list public or list it in the community. Only explicit public publication does that.

A published list's address (`https://your-reet/l/<slug>`, copied with **Copy link** in the list's **⋯**) also installs with the skills command-line tool. `npx skills@1.7.4 add <address>` asks which of the list's skills and which agents to use, and `npx skills@1.7.4 add <address> --skill '*'` installs every skill the address offers. An unlisted link list answers the same way while link sharing is on. Only skills published on this reet are offered: one for each name (the first on the list wins), and only the first 200 skills on a list are looked at. Every other skill on the list, such as one from GitHub or published on another reet, keeps its own install command, in the skill's **⋯** on the list's page. That page says how many of the list install with one command, and holds the two commands under it. A list with nothing to offer answers 404, not an empty list. Unpublishing a skill's page takes it out of the address and stops its files being served at once; publishing it again puts it back.

To add a list from another reet's address, open **Lists**, choose **Add from an address**, paste the address into **Address of the list** and choose **Preview**. The preview shows the list's name, which reet it comes from and each skill with where it lives (GitHub, this reet, another reet or a web index), marks the ones already in your library and says how many are new. Choose **Add N skills**, where N is how many are new, then **Active** (put them on machines that follow your library) or **Archived** (keep them in your library only). The skills are added to your library by reference, as **Add all to my library** does, and each is fetched from its own source; this does not create a copy of the list. If the list changed after you previewed it, the add is refused with "This list changed. Review it again." and nothing is added. A skill your library already has from the same source is simply not added again, and the preview marks it as already in your library. A skill whose name your library already has under another source is left alone, and the result says how many were. Read-only accounts cannot use it.

Only public addresses are reached. Reet fetches over https only, will not connect to an address on a private network and does not follow a redirect to another host, so a reet that can be reached only on a private network cannot be added this way. One import is at most 200 skills; a list with more is refused, not cut short. An address on this reet is read here, with your own access, instead of being fetched. Any skill of this reet that a list names must be published here, or it is shown as one that cannot be added; a skill from anywhere else is added as it is.

Changing a public list back to a private audience removes it from discovery and makes its public URL, and its install address, unavailable. People who already read or copied published content may retain their own copies. Deleting a list also removes its public projection. Public responses use `Cache-Control: no-store`; private list metadata is checked against the same audience rules as list contents.

## API additions

- `GET /api/community` is anonymous and returns only published list summaries and their public skill metadata.
- `GET /api/v2/public/lists/{slug}` reads a public or enabled unlisted list without exposing people or personal shelf state.
- A list's JSON, in its detail and in the public read above, carries `installable`: how many of its skills the install address below offers. It is 0 unless the list is public, or a link list while link sharing is on.
- `GET /l/{slug}/.well-known/agent-skills/index.json` is anonymous. For a public list, or a link list while link sharing is on, it answers 200 with `{"skills": [{"name", "description", "files"}]}` for the list's skills that are published on this reet (one per name, first wins, at most 200 examined). It answers 404 for any other list and when no skill qualifies.
- `GET /l/{slug}/.well-known/agent-skills/{name}/{file...}` serves one file, as plain text, of a skill that index lists. It answers 404 for anything else.
- `POST /api/v2/lists/import/preview` takes `{address}`, the https address of a list on another reet (`https://host/l/<slug>`) or on this one, and adds nothing. It answers 200 with `{name, description, origin, skills: [{name, kind, source, onShelf}], rejected: [name], newCount, hash}`: `kind` is `GitHub`, `this reet`, `another reet` or `web index`, `rejected` names skills that cannot be added, and `hash` pins the skills shown.
- `POST /api/v2/lists/import` takes `{address, status, hash}`, where `status` is `active` (the default) or `archived` and `hash` is the preview's. It reads the list again and adds its skills to the caller's library as Add all does. It answers 200 with `{added, skipped}`, where `skipped` counts skills whose name the library already had under another source (a skill already in the library from the same source is simply not added again, and is in neither count), or 409 "This list changed. Review it again." when the list no longer matches `hash`.
- Both import endpoints are for writers (403 for a read-only account). They answer 400 for an address that is not a list's, one that may not be connected to (the sentence add by link gives, "Couldn't get the files: ...") and a list of more than 200 skills; 404 or 502 with the constant "could not read that list" when the list is not there or cannot be read; and the add answers 400 for a `status` other than the two.
- `PUT /api/v2/lists/{id}/order` takes `{ids}`, every skill of the list in the new order, and answers with the list. Editors only. It answers 409 with the code `list_changed` when the ids are not the list as it stands, and nothing moves.
- `DELETE /api/v2/lists/{id}/skills` takes `id` once for each skill, 100 at most. All of them come off, or none when one is not on the list (404).
- `POST /api/v2/lists/{id}/add-to-shelf` takes `{status, ids}`. Without `ids` it adds the whole list; with them, 1 to 100 of its skills.
- `GET/POST /api/v2/groups`, `PATCH /api/v2/groups/{id}` and `POST /api/v2/groups/{id}/members` manage caller-accessible groups and membership.
- Create/update list requests accept `audience: { groupId, groupRole, people: [{email, role}], excluded: [email] }`. List audience and settings changes are committed together. Only list owners/admins may change them.

Existing scanner, sync target IDs, shelves and list member endpoints remain compatible. Personal lists reject direct collaborator additions until the owner changes their audience to Selected people or Team/organisation.
