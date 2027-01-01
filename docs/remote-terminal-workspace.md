---
title: "A remote terminal workspace across multiple machines · reet.sh"
description: "Keep a development shell and staging logs side by side in a browser. Set up a saved Reet Desk, switch machines and reconnect to your terminals."
layout: article
topic: REMOTE WORK
category: remote
art: remote
art_icon: monitor
art_label: YOUR MACHINES
card_title: "One browser desk for terminals on several machines."
hero_title: "Different machines."
hero_accent: "One terminal desk."
related:
  - remote-agents-without-a-vpn.md
  - run-codex-in-a-browser.md
---

# A remote terminal workspace across multiple machines

A development task rarely stays in one terminal. You might edit or test on a development server,
watch application logs on staging, and check a separate build machine. Each has its own files,
processes and permissions. Switching between three independent remote connections makes it easy
to lose track of where a command will run.

Reet's **Desks** let you arrange those terminals side by side in a browser, name the panes and save
the layout to your account. You can work entirely in ordinary shells; a coding agent is optional.

## What you need

- A Reet controller reachable from your working machines. Use HTTPS when accessing it remotely.
- The Reet connector running on each machine, enrolled separately, with remote terminal access
  enabled and consented to locally.
- A signed-in account allowed to start terminals, and access to the folders you want to use.

Follow the [quick start](quick-start.md) to connect your first machine. Repeat its machine enrolment
steps on the second machine. Neither connector needs its own inbound port for the Reet connection.

## Make a desk for development and staging

This example uses two machines called `dev` and `staging`. Use your own machine names and authorised directories.

1. Open **Desks** and choose **New desk**. Name the desk after the work, such as **Release checks**.
2. Open a shell on `dev` using the machine list, or the **New shell…** option in the tab menu.
   Choose the repository folder. Rename the pane **Development**.
3. From the desk's **⋯** menu, choose **Split on another machine**, select `staging` and its
   application folder. Name that pane **Staging logs**.
4. Run the test or build command you normally use in Development. In Staging logs, use the
   read-only log command appropriate to that service. Keep **Type in all panes** off: the two
   machines have different jobs.
5. Click each pane before typing. Its header names the machine and folder; the status bar shows
   that machine's reported CPU, memory and disk usage. A stale reading is not a current measurement.

The split does not join the machines' filesystems or share their command histories. Each shell
runs on its own host with the connector's OS account permissions. A terminal on staging is not
an isolated sandbox just because it appears beside one on development.

## Return from another device

Close the browser without ending the shells, then open the same controller and desk on another
device. The saved layout is still there, and shells that remain running can be reattached.
A terminal can have one active keyboard at a time; use **Use it here** if it is attached elsewhere.

A machine restart is different from a lost browser connection. If the original shell ended
or was lost, **Reopen** starts a new shell in the last known folder, with the pane's saved command
history on supported, updated machines. It does not restore the old process, unsaved shell
variables or running commands. If the machine is offline, wait for it to reconnect rather than
assuming its processes stopped.

## Where coding agents fit

Stay in Desks when you want to drive the terminal yourself. You can also start an agent in a pane
on a machine where that agent is installed and authenticated. Start an agent-led task from
**Sessions** when the conversation and result are the work you want to follow. For simultaneous
agent edits to one repository, use [separate Git worktrees](parallel-coding-agents-git-worktrees.md)
rather than relying on multiple terminal panes to keep the work separate.

See [Desks](desks.md) for the full controls, layouts, templates, keyboard shortcuts and recovery
states, or [Terminal workspace](terminal-workspace.md) for terminal behaviour and permissions.
