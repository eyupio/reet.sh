# Reet.sh skills and enrolled machines

Machines set to **Follow library** follow the account's library: Active skills are installed, Archived skills are kept off them, and Deleted skills are removed. The controller sends saved revisions and digests; the connector reconciles the supported home folders and reports each result. See [the everyday workflow](sync-skills-between-machines.md).

## Connect a machine

Use **Machines → Connect a machine**. Install the binary, make an enrolment code and copy the connection command shown by your instance. The code works once, for 15 minutes, and only to enrol a machine. Enrolment asks for it at a hidden prompt, or reads `REET_ENROL_CODE`. (`--code` also works, but a command line is visible to other users of the machine.)

For an installation with `REET_URL` and `REET_TOKEN` already set privately:

```sh
reet agent enroll --env work-laptop
# Enrolment code (hidden): paste the code
reet agent run
```

Enrollment binds the installation to its controller, actual hostname and home, and saves private credentials locally: the machine's id and its own secret, never a personal API token. After enrolment the agent authenticates with that secret alone, and it opens only the routes the agent uses (its poll, results, update stages, skills report, content observations, skill imports, private skill downloads, its own inventory scan and the private control connection); removing the machine under Machines revokes it. A machine enrolled from a signed-in browser works the same way.

A personal token from `--token`, `REET_TOKEN`, an env file or the saved token still enrols, with a warning. A machine enrolled that way, and every machine enrolled before codes, sends the token on every connection it makes, public address and private connection alike, so revoking the token cuts it off everywhere; revoking any of the account's tokens reconnects such machines, and one whose token is still valid comes straight back. The Machines page marks it. To give it its own credential, make an enrolment code and on the machine run:

```sh
reet agent enroll --again
# Enrolment code (hidden): paste the code
```

With `--again` it is enrolled again in place: the same machine under the same name, a new secret (the old one stops working), the personal token removed from its enrolment, and no mark. Every local setting is kept exactly as it was: remote apply on or off, terminal access, projects, following moves. A refused code changes nothing. If the machine's hostname has changed since it was enrolled, the same command keeps the enrolment and records the new hostname. Without `--again`, a code never replaces a machine that is already enrolled; choose another name or remove the old machine first. The agent is restarted, and the command ends by saying what changed; then revoke the old token under **Account → API tokens**. It never takes a personal token, and `--server`, `--env`, `--project` and `--allow-apply` are refused with it. Use `--config PATH` and `--service-prefix` as the other agent commands do.

Then revoke the old personal token from **Account → API tokens** in a signed-in browser (tokens cannot be listed, made or revoked with a token). Do not copy its configuration to another machine. A running agent polls the controller and refreshes inventory; it does not start another web server. Use the installer or your process supervisor to keep it running after logout.

## Allow local writes

New enrolments start in **Scan only**, even if local `--allow-apply` was given. A machine that already followed your library keeps doing so until you switch it. On **Machines**, open the machine and its **Skills** tab, then choose one of four modes:

- **Scan only** reports the skills there and changes none.
- **Backup only** also lets you save reviewed private copies. These are not scheduled backups.
- **Follow Core** previews the set saved under Skills → Core skills. Separate confirmations can add up to eight missing skills, or update one unchanged previously installed skill with a local backup.
- **Follow library** installs, replaces and removes skills by itself. Its first pass can replace or take off skills already there: see [what Follow library does first](sync-skills-between-machines.md#what-follow-library-does-first).

Changing the mode applies to the next poll. It does not interrupt a pass already underway, change local consent, or undo past changes: leaving Follow library leaves the files as they are, and you can choose it again. An older controller does not recognise these modes; turn off local skill writes before rolling back to it.

A machine set to Follow library must also consent locally to file changes. `--allow-apply` records that consent at enrollment; to change it later, run on the machine:

```sh
reet agent allow-apply status
reet agent allow-apply on
# Stop managed writes locally:
reet agent allow-apply off
```

The web UI cannot grant this permission. A running connector reads changes to its local consent. **Pause sync** in a machine's settings is the controller-side way to leave it alone temporarily.

## Check progress and retry

Open **Sync** for the fleet sentence, each machine and recent activity. **Retry** clears a failed machine's wait so it tries on its next poll. Offline, paused, unsupported and failed states remain visible rather than being counted as successful.

```sh
reet agent status
reet doctor
```

If a machine needs an update, use its update control or the normal binary upgrade instructions. A connector below skills protocol 2 cannot receive skill work from the new controller. `reet scan` remains an inventory command; it does not select skills for the library.

## Recover a machine copy

Removals, and replacements of a copy that someone edited or reet did not install, are backed up under a dated `.reet-backups` directory beside each managed skills folder. An update of a copy that reet installed and nobody edited leaves no backup. Backups are retained for 30 days. List them on the machine:

```sh
reet agent restore --list
reet agent restore skill-name
reet agent restore skill-name --date 2026-11-19
```

`reet agent restore` puts back a skill that reet removed. It refuses while reet's own copy of that skill is installed; to bring an edit back, use **Use this version** on the Skills page.

An older job backup can also be restored with `reet agent restore --backup PATH`, using the exact path from the listing. Use the same `--config PATH` when an installation has a custom enrollment file.

A local restore does not change the library. If the machine still follows your library, the next reconcile puts back what reet has. To keep an edit across machines, adopt it with **Use this version** in the opened skill; to recover an earlier library revision, use **History → Put back**. Pause sync before investigating a local backup if you need it left in place.

## What replaced plans and previews

Follow library shows what it would do when you choose it, then has no prompt for each change. Add to the library, Archive, Restore and Delete express the desired state. Lists and tags organise it. Unknown skills require **Keep** or **Archive** before they join that state.

The former per-machine pins, ownership adoption and preview APIs are retired. Historical design contracts are not instructions for the current controller. The old `reet sync` and `reet agent library-import` commands explain their replacement without changing files.

## Follow a controller that has moved

When a controller moves (see [backups](backups.md#moving-a-controller-the-order-of-it)), machines follow it on their own; nothing has to be run on them.

1. The old controller is fenced and given the new address, at the fence or later (the address can be given or changed while the fence stands, without lifting it).
2. A running agent's next request is refused by the fence, which names the address. The agent saves it in its enrollment as `movingTo`, so a restart, or the old controller being switched off, does not lose it.
3. Once a minute the agent asks the new address to prove it holds this machine's record. When the new controller is up and passes both checks below, the agent saves the new address, clears `movingTo` and restarts itself.
4. It tells the old controller it has gone (`POST /api/v2/sync/moved`, with its own credentials, to the controller it already uses). The old controller's Move page counts it as moved. A report the old controller does not answer is kept in the enrollment (`leftFrom`) and sent again once a minute, across restarts, until the old controller answers or a week has passed.

A machine switched off during the move catches up when its agent next starts: if it already heard the address it uses the saved one; if not, it hears it from the old controller, so keep that one fenced and running until every machine shows as moved. If the fence is lifted instead, the agent forgets the saved address as soon as the controller answers it without the fence, and a fence that stops naming an address, or names one this machine will not follow, replaces it too. The saved address only stands in for the old controller when that controller does not answer at all (the connection fails, or a proxy in front of it reports it down), never because of a failure on the machine itself.

**The machine does not hand its credentials to just any address.** The address is a hint and nothing more. Before it trusts the new controller the machine runs two checks, in order, and changes nothing unless both pass:

1. **The controller proves it holds this machine's record, and that it answers on this address.** The machine sends its id, a fresh random nonce and the address it dialled, with no credential. A controller stores only a hash of a machine's secret, so it answers with an HMAC of the nonce and its own public address, keyed by that hash (`POST /api/v2/sync/agent-proof`). The machine hashes its own secret and checks the answer against the address it dialled. A controller that does not hold the record cannot make it, an answer recorded earlier cannot be replayed because the nonce is new each time, and the answer reveals neither the hash nor the secret. A server that only passes the request on to the real controller is refused: the real controller signs only for the public address it is set up with (`REET_PUBLIC_URL`, or the public address in the admin settings), so the proof it hands back does not match the address the machine dialled. A redirect is not followed. A controller with no public address, or one older than this check, cannot give this proof, and the machine says so and sends no credential. Machines older than this check still get the unbound proof they know how to check, and update to the current release to get the stronger one.
2. **The controller accepts the credentials.** Only now are the machine's credentials sent, once, to ask who they belong to; the answer must be this machine.

A place that cannot prove the record is sent no credential, and the enrollment keeps its address. That is the normal state for a while: the fence usually goes up before the new controller has the copy. While it waits, the agent's log says once that the controller has moved, not every cycle. An address that is not an HTTPS origin (one with a path, or plain HTTP anywhere but this machine itself) is not followed on its own; the machine tells the old controller so, and its Move page shows it as needing a hand.

### Moving a machine by hand

For a machine with following turned off, or to point a machine at a controller yourself:

```sh
reet agent set-server https://reet.new.example
```

It runs the same two checks, keeps the machine's identity, secret and settings, changes only its saved address, clears any saved `movingTo`, tells the old controller it has gone, and restarts the agent as `reet agent restart` does. The address must be an origin (no path, query or credentials) over HTTPS; plain HTTP is accepted only for this machine itself. Use `--config PATH` for a non-default enrollment file and `--service-prefix` as the other agent commands do. If a check fails, the command says which one and why (for example that the controller has no record of this machine, has itself moved, or does not support the proof request yet), and the enrollment file is left exactly as it was.

To stop a machine following on its own:

```sh
reet agent follow-moves off      # on | off | status; on by default
```

Like `allow-apply`, this can only be changed by a command on the machine. Restart a running agent for it to take effect. A machine with following off tells the fenced controller once, so the Move page shows it as needing a hand.
