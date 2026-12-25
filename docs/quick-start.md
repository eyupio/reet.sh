---
title: "reet.sh quick start — install and connect your first machine"
description: "Install Reet on Linux or macOS, start your control room, connect a machine and run your first AI coding agent session."
label: GET STARTED
---

# A proper start.

Connect the machine where your coding agent runs, ask it a question and read the reply in reet. You can start with one machine and a folder. A project is optional for a direct session.

!!! abstract "Before you start"
    You need **Linux or macOS**, on **amd64 or arm64**, and a terminal. The binary includes the web UI and local scanner: no Go or Node installation is needed to run Reet.

## 1. Install the binary

```sh
curl -fsSL https://raw.githubusercontent.com/eyupio/reet.sh/main/scripts/install.sh | sh
```

The installer verifies the download’s SHA-256 checksum and installs `reet` into `~/.local/bin`, without sudo. Add that directory to your shell’s `PATH` if it is not already there, then check:

```sh
reet --version
```

[Read the installer first](https://github.com/eyupio/reet.sh/blob/main/scripts/install.sh), or see [binary installation](binary-installation.md) for manual downloads, version selection and updates.

## 2. Open your control room

Choose a data directory and start the server:

```sh
REET_DATA_DIR="$HOME/.local/share/reet" reet serve
```

Open `http://localhost:8080` and create the owner account. Keep the data directory when you update Reet: it holds your SQLite database.

!!! tip "Putting it on the internet?"
    Serve the controller over HTTPS through your reverse proxy and set `REET_PUBLIC_URL` to its public origin. Keep the data directory private. The [installation guide](binary-installation.md) covers deployment options; [backups](backups.md) covers recovery.

## 3. Connect your first machine

Install the Reet binary on the machine where the work will run. This can be the controller’s own host or a different laptop, VPS or lab machine.

1. Open **Machines → Add a machine** in your instance.
2. Copy the enrolment command it gives you and run it on the machine you want to connect. It asks for the enrolment code the dialog shows; a code works once, for 15 minutes.
3. Start its connector:

    ```sh
    reet agent run
    ```

The machine makes an outbound connection to the controller. Reet does not need an inbound port on that machine. For a persistent connection, run the connector under the machine’s normal process supervisor so it survives logout.

[Remote agents without a VPN](remote-agents-without-a-vpn.md) explains enrolment and the machine’s local controls. Remote terminal access needs both server enablement and the machine’s consent; follow the readiness instructions shown by your instance.

## 4. Put an agent to work

Install and authenticate your chosen coding agent on the connected machine. Reet can start **Claude Code**, **Codex**, **OpenCode**, **Cline**, **Google Antigravity** or **GitHub Copilot** when the machine reports it as available. Its own OpenCode copy can also be managed on [supported Linux machines](agent-software.md).

Add a project with **Add** in the project rail on Home: a folder on a machine, or **From GitHub**, a repository the machine clones for you into `~/reet/repos/owner/name`, chosen from the repositories its GitHub sign-in reaches or typed (that machine needs terminal access on, git and the GitHub CLI signed in with `gh auth login`; see [Projects](projects.md#adding-from-github)).

**Work with an agent.** Start an agent session on Home. Choose your project or **No project — start in a folder**, select the machine and agent, then press **Start**. The session's page opens at once, shows each step while the agent starts, and then becomes the session. Try “Which command runs the tests in this folder? Explain it without changing any files.” Read the reply in the session. Return to **Waiting for you** on Home when an agent needs a decision. Your coding tool’s provider access and approval rules still apply.

**Deliver a change.** When you want a plan and checks, open [Factory](factory.md) and choose **New Factory outcome**. Try “Fix the failing retry test, run the suite and show me the changes.” Gaffer, reet’s assistant, can draft the steps for your approval. Factory needs a project and a configured Gaffer provider.

A started terminal means the program started; it does not prove the tool is signed in or making progress. If the session needs attention, use the reason shown in the UI and check the tool on the machine.

### Your first session

Once your first machine is connected and you have no sessions yet, Home shows **Your first session**. It is optional: Factory, Sessions, terminals and **Work with an agent** stay where they are. **Not now** puts it away in that browser, and **Show the first-session guide** on Home brings it back until you have had a first reply through it. **Done** after a reply is for good.

1. **Agents on the machine.** Only agents that run as a chat on that machine are offered, because reet can see when their turn ends. Each is one line: a ✓ and who it is signed in as on that machine, in the same words the Factory uses before it approves a run. A line says more only when something is wrong, such as no sign-in or a model list reet could not read. Agents that only run in a terminal are named in one quiet line; start them from **Work with an agent**.
2. **One question that changes nothing.** The guide suggests asking the agent to say which folder it is in and list what it can see, and to change, create or delete nothing. It starts a normal agent session without YOLO, in the machine’s home folder or in a project folder you pick from the ones you already have. The session is named **First look**. An agent that asks you to trust its folder shows the same tick box as **Work with an agent**, naming the folder.
3. **The reply.** When the agent has answered, the guide says it was asked to change nothing and ran without YOLO, and gets out of the way. **Read the reply** opens the session. If the reply takes over a minute the guide says so and points to the session. If the session ended first, it says so, shows the exit code when there is one, and you can **Try again** or ask another ready agent instead.
4. **A useful task next.** Under the reply, **Next, give it a useful task** offers **Explain what this project does**, **Explain how to run its tests** and **Suggest improvements**, each asking the agent to change no files, and **Describe my own task**. Each opens **Start an agent** with the task filled in, on the same machine and, if the guide looked in one of your projects, that project. You can edit the task and choose the project there; nothing is sent, and nothing costs anything, until you press **Start**. To skip the look altogether, **Describe my own task** beside **Ask** opens the same dialog empty.
5. **Signed out?** That is not an error. The guide shows the agent’s own line, such as “No Claude Code sign-in was found on studio”, and says to sign in in that agent’s own program on the machine; **Open terminal** is the way to do that. If another installed agent is ready, **Use … instead** switches to it. While a sign-in is missing, reet asks the machine again every 15 seconds, and **Check again** asks at once, so the guide moves on when the sign-in is there. With nothing missing it stops asking.
6. **Use reet on your phone.** Open this controller’s address in your phone’s browser, sign in, and use the browser’s **Add to Home Screen**. To be told when a session needs you, turn on notifications on the phone; see [notifications on a device](push-notifications.md), which needs accounts and https. On a phone the guide offers only the notifications link.

Someone who already has sessions never sees the guide.

## Where to go next

<div class="grid cards" markdown>

- **Take it remote**

    [Run Claude Code on a VPS from your browser](run-claude-code-on-a-vps.md).

- **Bring some order**

    [Sync skills between machines](sync-skills-between-machines.md): choose which machines follow your library.

- **Keep the work separate**

    [Use worktrees for parallel coding agents](parallel-coding-agents-git-worktrees.md).

- **Look after your instance**

    [Run through the self-hosting checklist](self-hosted-ai-agents-checklist.md).

</div>
