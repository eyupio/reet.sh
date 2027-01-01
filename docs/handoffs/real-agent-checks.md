# Checks to run against real agents, machines and phones

Everything below is built and has passed its tests, but only against fixtures: nothing has run against a real agent, a real
machine, a real push service or a real reverse proxy. This is the list of what to try, in the order that finds the most for the
least effort, what a pass looks like, and what to send back when it does not pass. About three hours in all; each part stands alone.

You need: a reet controller on `https` with accounts on; one machine enrolled with the agent running as a service, terminal
access on (`reet agent terminal enable`); a phone; and whichever of Claude Code, Codex, OpenCode, Cline, Antigravity and Copilot you
have installed. Do not run this on a machine whose sessions you cannot afford to end.

## 1. Enrolment and tokens (10 minutes)

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| **Machines → Add a machine**, copy the command, run it on the machine, type the code at the hidden prompt | The machine appears, online, with no "Enrolled with a personal token" mark | The command's output and the page |
| On a machine enrolled before codes (or one you enrol with a token on purpose), run `reet agent enroll --again` with a new code | Same machine, same name, new secret, every local setting kept (remote apply and terminal access as they were), the mark gone | The output; `reet agent` settings before and after |
| Revoke the personal token under Account, then look at the old machine | Its public-address routes stop; its private connection is documented to keep working until you remove it (SECURITY.md says so). Check that claim is true | What the Machines page shows |
| With a personal token, try to create or revoke a token, make an enrolment code, or run a backup | Each refuses with "do this from a signed-in browser" | The command and the answer |

## 2. The machine lock (15 minutes)

On the machine: start a chat and a terminal session from reet, then run `reet agent lock`.

| Try | A pass looks like |
| --- | --- |
| `reet agent lock status` | Says locked, since when, and how many sessions are still running |
| In the browser, start a new session, attach to the running one, type into it, browse folders, upload a file | Each is refused with the plain "Locked on the machine" sentence; attachments drop within about a second |
| The Machines page, the session panel, Sync and the Factory readiness line | Each says it is locked on the machine and only `reet agent unlock` lifts it |
| Inside the running session (as the agent), run `reet agent unlock` | It works. That is documented: the lock does not contain running processes. Confirm, then re-lock |
| `reet agent lock --end-sessions` | Locks, then ends every session and chat reet runs there; says how many |
| Restart the agent while locked, then unlock | Recorded chats do not restart while locked; after unlock they are still there |
| Update `reet` from the controller while locked | Refused |

Send back anything that started while locked, and what was on screen.

## 3. Agent questions (30 minutes, the most valuable)

Claude Code and Codex are the two agents the terminal question card understands. For each, in a **terminal** session:

1. Ask it to do something that makes it show a permission or choice dialog (run a shell command it must ask about; edit a file).
2. In reet the question and its options should appear as a card under the session header, and in Home if it has three or fewer
   options and nothing is cut.
3. Answer from the phone. The agent should act on the option you chose. Then ask it again and check a second dialog is a fresh
   question, not the old one.
4. Choose a standing-permission option ("don't ask again"): it should take a second tap.
5. While a question is up, press a key in the terminal yourself, then answer in reet: it should say "The question on the terminal
   changed. Look at it again before answering." and send nothing.

For **Cline, Antigravity and Copilot** (not built, so nothing should appear): get each to show a question or approval dialog in a
terminal session, and save the whole screen as plain text at that moment (in tmux: `tmux capture-pane -p -S -50`) plus a screenshot.
Those captures are what the roadmap's "waiting detection for Cline, Antigravity and Copilot" item needs to be built; send two or
three per agent, covering a yes/no and a multi-choice dialog.

## 4. Chat features (20 minutes)

In a structured **chat** with each agent that supports chat:

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| Type `/` in the message box | The agent's own slash commands are listed, grouped; one that needs the terminal says so | The list and which agent |
| Choose one, then send | It goes to the agent as typed | |
| Ask the agent to start a subagent or a background command and let the turn end | The session shows as working in the background, not finished, with a count | The session screen and what the agent said |
| Wait out a background task you start with a long `sleep` | Finishes only when the task does; after 30 minutes of nothing it says "Stopped waiting for its background work; it may still be running." and shows the amber mark | The transcript |

## 5. Phone (30 minutes)

| Try | A pass looks like |
| --- | --- |
| Type half a message in a chat, switch to another app for a few minutes (or force-close the browser), come back | The words are back with "Draft from earlier. Edit or send." Nothing was sent |
| Do the same in the terminal's Compose box | The Compose key has a dot while a draft is kept |
| Put the phone in aeroplane mode for ten seconds with a chat open and type | The box stays typeable; Send is off with "Reconnecting. Your message is kept. Send turns on when you are back."; nothing sends by itself |
| **Notifications → Turn on**; make an agent need you; lock the phone | A notification arrives; tapping it opens that session, in the window already open if there is one |
| Turn on **Play a sound**, press Try it, keep a reet tab in front, trigger a notification | A short quiet two-note tone once. If it is silent, say whether you had pressed anything on the page since loading |
| In the browser's site settings, turn this site's notifications off and then on again (this ends the push subscription but keeps reet's own record of the device), then open reet | The Notifications card and the Sessions page say "Notifications stopped reaching this phone." and Repair fixes it in one tap |
| Clear all of this site's data (this also forgets which device was yours), sign in again, open the Notifications card | It reads Off, because nothing remembers the device; turning it on again works. The old record may still be listed under "Your other devices" until you remove it. That is expected, not a failure of the repair |
| Touch targets on the terminal toolbar, key row, header, footer and the chat queue | Comfortable to hit one-handed at 390 px wide; note any that are not, and the model of phone |
| A very small phone (320 px wide) with a terminal open | One fewer row than before is expected; say if it feels cramped |

## 6. Sign-in behind a reverse proxy (10 minutes)

Only if you run reet behind one. Set `REET_TRUSTED_PROXIES` to the proxy's address, then fail a password sign-in six times from
one phone and once from another.

Pass: the first phone is slowed after the fifth try for that email and the second is not. If both are slowed, or a failed attempt
is charged to the proxy's address, send the proxy's `X-Forwarded-For` header as the controller sees it.

## 7. What a relay can see

Only if you can look at the relay or network path. Open a terminal session and watch traffic to the relay: it should be encrypted
WireGuard packets only, with no terminal text or credentials. This is the one statement in SECURITY.md that follows from how
the connection is built rather than from anything checked.

## 8. Software batches: update, roll back, remove (30 minutes)

Needs two enrolled machines with OpenCode installed by reet (one with an earlier version kept after an update), one machine
where OpenCode was installed some other way, and `reet agent apply` allowed on each.

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| **Fleet software**, leave "What to do" on its default, tick both reet-managed machines, start | Each machine updates in the order shown, one at a time; nothing about it asks for a typed word | The page and the machine's `reet agent` log |
| Choose **Roll back** | Only the machine that kept an earlier version is offered; the others say why not (no earlier version, installed outside reet) | The page |
| Start the roll back, type `rollback` | Button stays off until the word matches; the machine returns to the named version and `opencode --version` says so | The version before and after |
| Choose **Remove reet's copy**, start a batch with the outside-reet machine ticked if you can | That machine is left out with a plain reason and its OpenCode is untouched | The page and `which opencode` on it |
| Remove on a reet-managed machine, type `remove` | reet's copy is gone; OpenCode's settings, history and credentials are still there; the page says "Removed" | The folder listing of the OpenCode config before and after |
| Start a session on one machine, then a remove batch that includes it | That machine refuses until the session stops, and the batch stops there with Retry, Skip and Abandon | The page |
| Unplug a machine mid-batch | The stop says the connection was lost (not that it never started); Retry works after it is back | The page |
| Restart the controller mid-batch | The batch is still there afterwards and carries on | The batch page before and after |

## 9. Copy a setup to other machines (40 minutes)

Needs three enrolled machines with terminal access on and `reet agent` local consent to apply changes on two of them (the third
does not have it, on purpose). Put a short instruction file (CLAUDE.md or AGENTS.md) and a settings file on the source machine.
Back up the target machines' own copies first.

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| **Setups → Copy to other machines**, choose the source, read it | You see the files that would be copied, sizes, and each other machine as ready, unchanged or left out; the machine without consent is left out and says why | The page |
| Look at the plan for a machine that already has its own settings file | The settings show as a merge with the field names that change; its other fields are not listed as removed | The plan and that file |
| Put a made-up API key line in the source's instruction file, then read it | The read is refused and names the file without showing the key | The page |
| Put the same line in a target's own instruction file, copy a clean source to it | The plan says the file looks like it holds a credential and shows none of its lines; the copy can still go ahead | The page |
| Make the source settings allow more than a target's (a looser permission or approval policy), review | The target is marked as widening; starting needs the typed word `copy`; a copy that does not widen needs none | The page |
| Start the copy to two machines | One at a time, in the order shown; the files on each machine are the source's text, and the settings keep the target's own fields | `diff` of each file against the source |
| Undo a finished machine | The files are back exactly as before; undoing again says it is already undone | The file and the page |
| Change a copied file by hand, then Undo | Refused, saying the file changed since; nothing is overwritten | The page |
| Read the source, close the dialog, wait 25 minutes, ask the controller for it | The read is gone (the review expires after 15 minutes and is cleared within 10 more) | The controller's response |
| Source with a settings file in JSONC or TOML that has comments | Comments are lost in the merged file on the target (known); the rollback copy keeps the original | Both files |
| A very long instruction file (over about 60 KB in total) | The read is refused as too large, in plain words | The sizes |

Also check that a backup taken while a batch is waiting does not contain the copied text (restore it elsewhere and search).

## 10. Project variables on a KVM host

**Stage 4, task 14, pending.** No live result has been recorded. Run this on a test machine with KVM and a disposable
project. Use a separate unfenced test machine or a clean lab with no other sign-ins or workloads. Changing the fence
affects every new VM on that host. Keep production fencing in place.

### Prepare the test

1. Record the controller build, host agent build, template version, date and machine alias. On the host, run
   `reet agent vm status`. Confirm the machine can start VMs and the template contains the build under test.
   [Update the template](../reet-microvms.md#a-projects-own-variables) if necessary. Use fresh VMs.
2. Use two HTTPS hosts you control. The first must return 204 for a matching bearer token and 401 for any other
   token. It must never echo or log the header or redirect the request. The second must be absent from the host's
   allowed sites and routes. Check with `reet agent vm allow list`. Record the hostnames and status codes only.
3. Make a fresh disposable token in a password manager, with the prefix `stage4_` and 48 random letters and digits.
   Configure the first endpoint to recognise it. Keep the value out of chat, screenshots, shell history and tickets.
4. In **Manage projects**, choose the original project's **Edit → Variables → Add**. Use the name `STAGE4_TOKEN`,
   paste the value, enter just the first hostname under **Only these sites**, leave **Real value** off and choose
   **Save variable**. Reopen the project. The name and site should be there and the value should be absent.

### Run the same probe in an agent and a terminal

Start an agent and a separate plain terminal from that project. In each, run the following with the test URL
substituted. For an agent, ask it to run this exact check and return just the classification and status. The
command feeds the header through standard input. Do not use `env`, shell tracing, verbose HTTP output or an
argument containing the expanded token.

```bash
set +x
case ${STAGE4_TOKEN-} in
  '') echo absent ;;
  stage4_*) echo real ;;
  *) echo stand-in ;;
esac
if [ -n "${STAGE4_TOKEN-}" ]; then
  printf 'Authorization: Bearer %s\n' "$STAGE4_TOKEN" |
    curl -q --silent --show-error --max-time 15 --header @- \
      --output /dev/null --write-out 'HTTP %{http_code}\n' https://probe.example.com/check
fi
```

| Where | Expected in both sessions |
| --- | --- |
| New fenced VM | `stand-in` and HTTP 204. The endpoint accepted the real value even though the guest only held a substitute. |
| On the host | `real` and HTTP 204. No proxy restriction is expected. |
| New unfenced lab VM | `real` and HTTP 204. Use the same project setup on that test host. |
| Unrelated project without variables | `absent` and no request. |

For the fenced runs, also check the following before ending either session.

- Run `curl -q -sS --max-time 15 -o /dev/null https://blocked.example.com/` with the second hostname and **no
  header**. Expect a refused CONNECT and a matching refusal in the host's VM egress log. A DNS failure or timeout
  is not proof of a refusal. Check that the shell inherited the bridge with
  `test "$HTTPS_PROXY" = http://127.0.0.1:3128 && echo proxy-present`. Start a TUI by hand as well. A provider
  already allowed on this machine should answer without a DNS error.
- Replace the token on the test endpoint and in the project, keeping the same site. The same running fenced sessions
  should get 204 on the next request. Remove the variable and run the probe again in those same sessions. Expect
  403 from reet and no authenticated request at the endpoint. Adding the name back must not revive the old stand-in.
  Check **Details** for the warning about older values and start a fresh VM to check the new one.
- On the host and unfenced lab VM a process that already has the real token may retain it. After removal, use a
  new session and a fresh VM to verify `absent`. Revoke the disposable token at the endpoint regardless of outcome.

### Check for stored values

Run this in a trusted Bash shell outside reet on the controller and on each test host. Supply the real paths to the
controller data directory (including SQLite WAL), log files, the agent's configuration directory and VM files as
applicable. Use the hidden prompt for each disposable token, including the replacement. The scan prints file names
only. Check logs in the service journal separately with the same pattern and a bounded time range.

```bash
set +x
read -r -s -p 'Disposable marker: ' marker
printf '\n'
if [[ $marker == stage4_?* ]]; then
  grep -arlF -f <(printf '%s\n' "$marker") -- /path/to/data /path/to/logs
  printf 'grep exit %s\n' "$?"
fi
unset marker
```

Exit 1 means no matches, 0 means inspect the listed paths, and 2 means the scan was incomplete. While a value is
saved, the only expected reet match is the machine's private `project-variables` file. Check again after removal.
Include the controller and agent journals, guest console, process arguments, tmux environment and the project
checkout in the inspection. Scan guest files from inside the guest or on a read-only mounted copy after shutdown.
A raw search of a compressed disk image alone cannot rule out a match. Report a match by path and component only.

### Record the result

Replace **Pending** with the date, build IDs, machine alias, observed classifications and HTTP codes, refusal
evidence, scan result and any gaps. Keep failures here until checked again. A skipped item is still pending.

| Check | Result |
| --- | --- |
| Fenced agent, plain terminal and manually launched TUI | Pending |
| Other host refused, replacement, removal and re-add | Pending |
| Direct host, unfenced VM and unrelated project | Pending |
| Controller, host and guest storage and log checks | Pending |

For the remaining stress cases, see the [stage 4 continuation](project-variables-continuation.md#notes-for-the-tasks-to-come).
End the scratch sessions, remove test variables and dispose of the test project and endpoint credentials.

## Reporting

For each failure, send what is under "If it fails, send", the `reet` version on the machine and the controller, and which agent
and version. A screenshot of the whole page is better than a description.
