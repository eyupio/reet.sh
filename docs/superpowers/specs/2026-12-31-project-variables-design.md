# Project variables: a project's own secrets, given to its sessions

Date: 2026-12-31. Status: approved by the person on 31 December 2026. Checked by a reviewer
reading it as its builder; what that found is answered below.

Lines marked **(decided)** are the person's choices, made on 31 December 2026. Lines marked **(my call)** are the
author's proposals and can be changed without reopening the design.

## Intent

An agent working on a project often needs a token of that project's own. The person set one in the machine's shell, and
an agent in a reet microVM could not read it. The way round it today is a command on the host
(`reet agent vm signin set NAME --to HOST`), which gives the value to agents in every VM on that machine, never to a
plain terminal, and does nothing for a session on the machine itself.

A project should hold its own variables. reet adds them to every session it opens for that project, in a microVM or in
the project's folder on the machine. Security comes before convenience wherever the two pull apart.

## Goals

- A **Variables** section on a project: add, replace and remove a named value. A value is typed once and never shown
  again.
- Values are kept on the project's machine. The controller passes a value on and stores none. **(decided)**
- Agents and plain terminals that reet opens for the project get them. **(decided)**
- reet adds them as each session starts. It writes no `.env` and puts nothing in the project's folder. **(decided)**
- A fenced VM gets a stand-in, swapped for the real value only on the hosts the person named.
- A project's variables reach no VM but the ones made from it.

## Non-goals

- Sharing variables between projects or machines. The same repository on a second machine needs them entered there.
- Importing a `.env`, and reading values from a password manager. **(my call)**
- Sessions opened outside reet, such as over SSH.
- Choosing per variable whether terminals get it. The person was offered this and chose agents and terminals alike.
- Keeping projects apart on the machine itself. See "What this does not protect".

## Anti-goals (a failure even if it works)

- A value in the controller's database, its backups, its logs or an event; in a command line; in tmux's stored
  environment; in an error; in the machine's session registry or receipts; or in the project's folder.
- A way for the controller to have a stored, swapped value sent to a new host. See "Changing where a value goes".
- One project's values given to a session because the projects look alike. When reet is not certain, it gives none.
- A session that starts without a variable it should have had, and says nothing.

## Approaches

1. **reet reads the values on the machine as each session starts.** Nothing lands in the folder, a change applies to the
   next session, and it extends what VMs already do (`reet session-env`, `internal/terminalhost/session_env.go`). It
   costs a new control message and a wrapper round plain shells. **Picked. (decided)**
2. **Write a `.env` in the project's folder.** Simple, and works outside reet. It can be committed by accident, anything
   in the folder can read it, and a copied folder leaves ignored files out of the VM.
3. **Send the values from the controller at each start.** Enter once, use anywhere. It means storing them on the
   controller, which the person ruled out.

## What a variable is

- **Name:** the sign-in rule, `^[A-Z][A-Z0-9_]{0,63}$` (`vmhost.ValidSignIn`).
- **Value:** the sign-in rule: one line of valid text, 1 to 8192 bytes. Keys with line breaks are not supported yet.
  Allowing them would also need each line hidden in chat text by itself, as an agent often quotes one line of a key.
- **Where it goes**, chosen when it is added:
  - **Only these sites:** one or more routes, in the form `--to` takes today. This is the first choice on the form.
  - **Real value:** for what cannot be swapped, such as a database password. It needs its own tick, whose words say that
    an agent in a fenced microVM will hold the real value.
- At most 16 per project. A VM is handed at most 16 sign-ins and variables in all, the limit it has today
  (`vmhost.MaxSignIns`). **(my call)**

**Names refused (my call)**, with the reason in the refusal:

- Names that change how programs are found or loaded: `PATH`, `HOME`, `SHELL`, `USER`, `LOGNAME`, `TMPDIR`, `TERM`, `ENV`,
  `BASH_ENV`, `IFS`, `PROMPT_COMMAND`, `PYTHONPATH`, `PYTHONSTARTUP`, `PERL5OPT`, `RUBYOPT`, `NODE_OPTIONS`,
  `BUN_OPTIONS`, `JAVA_TOOL_OPTIONS`, and any starting `LD_`, `DYLD_`, `GIT_`, `SSH_`, `TMUX` or `REET_`.
- Names that choose which start-up files or sign-in a session uses: `ZDOTDIR`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`
  and `GH_CONFIG_DIR`.
- The proxy and certificate names a fenced VM relies on (`vmhost.FenceEnv` and its usual relatives).
- The names agents and GitHub sign in with: `GH_TOKEN`, `GITHUB_TOKEN`, `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`,
  `ANTHROPIC_BASE_URL`, `ANTHROPIC_CUSTOM_HEADERS`, `CLAUDE_CODE_OAUTH_TOKEN`, `OPENAI_API_KEY`, `OPENAI_BASE_URL`,
  `CODEX_API_KEY`, `CLINE_API_KEY`, `CLINEPASS_API_KEY` and the OpenCode providers' keys. A project setting one would quietly change which account an agent bills. They stay machine
  sign-ins.
- The names an agent reads to choose its account, provider or settings: any starting `CLAUDE_`, `ANTHROPIC_`, `CODEX_`,
  `OPENCODE_`, `CLINE_`, `ANTIGRAVITY_`, `AGY_`, `COPILOT_` or `XDG_`, and `DEFAULT_AUTH_REQUEST`, `INITIAL_AGENT_MODE` and
  `GOOGLE_GEMINI_BASE_URL`. One could turn an agent's approvals off, or send its sign-in to another host.

Each start checks the names again, in a terminal and a chat alike. One saved before its name was refused stops the start,
with the name and why, until it is removed from the project. Removing it checks no name.

The machine checks all of this again. The page's own check is only for a quick answer.

## Where the values live

- On the machine, one file per project beside the enrolment file: `<config dir>/reet/project-variables/<project id>.json`,
  mode 0600 in a 0700 folder, written with a temporary file and a rename. reet refuses to read one that is a symlink,
  belongs to someone else, or can be read by group or others, as it does for `agent.json`.
- It holds names, values, routes, the real-value choice and when each was set. It is not encrypted: a key beside it would
  be readable by the same user, so encryption would promise something it does not give.
- The controller stores, per project, each variable's name, routes, real-value choice and when it was set. It stores
  them once the machine has answered that it saved, with its own clock for when, as the answer carries no time. The page
  reads these, so it works while the machine is away.
- The project's machine is the one its folder is on. For a project whose own folder is inside a VM, the section says to
  add variables to the project the VM was made from. **(my call)**

## Saving, replacing and removing

- `GET`, `PUT` and `DELETE` on a project's variables, for the signed-in owner of the project, through `browserOnly`: a
  same-origin request with an account's browser session. API tokens, MCP, session MCP tokens, Gaffer and Factory cannot
  list, set or remove them. With `REET_AUTH=token` there is no such session, so the section is not offered. **(my call)**
- A new control message, `project_vars`, and its answer, under a new feature `project-vars-v1`, added to the lists in
  `internal/api/private_control.go`. It is refused before anything is sent when the machine is offline, locked, has
  terminal access off, or runs a reet without the feature. The page says which. Its answer is added to `isPeerReply`.
- The value is in the request body and the control message only. Neither is logged, stored as a receipt or retried from a
  queue. If no answer comes back the page says the save is not known to have worked, and offers to try again.
- Where the controller has nothing on record for the project on that machine, the machine is first asked to delete all
  that it holds for it: values that the controller has forgotten, as after a machine is removed and enrolled again, must
  not come back into use. The save is refused if it does not answer that it did.
- Before the value is sent, the name is recorded as being removed, where the machine has none of that name on record. If
  that cannot be recorded, nothing is sent. The machine's answer that it saved makes the variable live, and its refusal
  drops the record. When the answer is lost, the save cannot be recorded or the controller stops meanwhile, the record
  stays, so that whatever the machine did save is listed and deleted. Saving it again makes it live. A live variable of
  that name stays as it was until the machine answers that it saved the new one.
- Each change is an event with the project, the variable's name and its hosts, never the value. A save whose answer is
  lost is one too, marked unconfirmed.

**Changing where a value goes needs the value again.** The machine accepts new routes, or a move to **Real value**, only
with a new value in the same message. This keeps the promise the fence made: a controller that has been taken over cannot
point a stored value at a new host. The fence design said that keys and their hosts are set only by a command on the
machine. This relaxes that for a project's own variables, and only for a value typed at that moment. Machine sign-ins
are untouched.

**Removing** deletes the value on the machine. When the machine is away the variable is shown as **Being removed**, and
the removal is sent as soon as the machine connects, before any start. A chat the machine brings back by itself while it
is still cut off can get the value once more; the page says the value is there until the machine is back. Removing a
project does the same for all of its variables. A pending removal outlives the project's own record.

A removal that a connected machine did not answer is sent again every five minutes.

**Removing a machine** from reet asks it to delete all of its projects' variables first. If it is away they stay on its
disk, so the page says so and gives the command that clears them there, `reet agent vars clear`. Deleting an account
does the same for each of its machines, all at once, and tells the admin which may still hold some.

**Moving a project** to another folder on the same machine keeps its variables: they belong to its id. Moving it to
another machine leaves them behind: the old ones are removed and the page says to enter them again. Until the old
machine has deleted its own, the page names it as still holding them.

## Which sessions get them

The controller decides which project a session belongs to and sends that project's id with the start, and the names of the
variables it lists as live there, in two new fields (`vars` and `varNames`) sent only where a second feature,
`project-vars-start-v1`, was agreed. A machine that did not agree it is refused such a start before anything is sent;
saving, listing and removing need only `project-vars-v1`. The machine reads the values itself. Where it has no value for
one of the names it refuses the start before anything is made, and names the first; one that it holds and was not told of
is never given. The messages that switch a session between its chat and its terminal and that reconnect a chat have the
same two.

The message that makes or starts a VM has them as well (`project` and `varNames`), under a third feature,
`project-vars-vm-v1`, as a machine that gives them to sessions may be from before it could give them to a VM. Such a
machine is refused before it is asked, with "Update it". Under the same feature the machine says in its answer whether it
booted the VM for that request (`booted`): never for a VM that ran already, nor for one that failed.

A start that waited for the project's variables to be saved or removed works out both again afterwards.

The lookup is its own and strict. It must not reuse the No YOLO rule (`WorkPlace.In`): that one matches a worktree of
unknown origin by its repository's name, and any project at a home-shaped path. Matching too much is right for a rule
that forbids and wrong for one that hands out secrets.

- **A session started for a project** gets that project's variables, where its folder is the project's, inside it, or a
  worktree reet recorded as made from it. A folder that is none of these gets none.
- **A session started by folder alone** gets the project whose folder holds it, the deepest where projects are nested, or
  the recorded source of its worktree. With no folder, or a worktree whose source is not recorded, it gets none.
- **A session given extra folders** gets the variables of the project it starts in only. **(my call)**
- **In a VM:** every session in a VM made from the project, by the project's id as recorded when it was made. A VM made
  by typing a repository's name gets the variables of the one project of that repository on the machine, and none when
  more than one matches. A repository cloned into the VM later brings none. A VM the owner starts by hand with
  `reet agent vm start` gets none, unless it is a kept VM that reet made from a project. That one gets the names it
  was last given, with their values as they are now. Where one has gone it is not started, and the reason says to start it
  on Machines. A VM whose record names no project, as it had no variables when the VM was last started, gets none by hand
  until reet has started it once.
- **In a VM that already runs** a session is asked for with the names that are listed now, and the VM's own reet refuses it
  where one of them was not handed to the VM, with its name and what to do: stop the VM and then start it on
  Machines in reet, as a start by hand gives only the names last asked for. Only the VM
  knows, whichever side was restarted since and whoever started the VM. One that was replaced or removed since refuses
  nothing. A repository's VM that may still hold another project's variables starts no session for the one that is the
  repository's now, whether or not that has any. It does once its host has booted it since. The host boots it for no other
  project's variables, so where the new project has some the person starts in a new microVM, and where it has none they can
  stop this one and start it on Machines. Machines offers that once the VM has not answered for about five minutes, as the
  refusals say. A VM is not made or woken before the machine has deleted what was removed, and a failure of that refuses.
- **Every way of starting counts:** a chat, an agent in its own terminal, a plain terminal, a desk's shell, a queued
  task, Factory and Gaffer's sessions, a chat brought back after a restart, and a switch between a chat and its terminal.
  Each reads the values as they are then.

A session that is started again is judged as a new one, each time that reet takes part:

- **A switch, and a reconnect.** What the machine has still to delete goes first, then the project and its names are looked
  up again. Where the project has variables and the machine did not agree `project-vars-start-v1`, it is refused and the
  session stays as it was. The machine checks that both sides of a switch could have the values before it stops either.
  There is one exception to a refused switch leaving the session as it was: a variable removed in the moment between that
  check and the start. Neither side can then be started, so the session ends. The reason still names the variable, and
  says that the session has ended and can be continued with its history. **(accepted)**
  A chat that was still running is not started again by a reconnect: it keeps what it has, and the machine says so (`kept`).
- **A restart of reet on the machine.** The machine brings its chats back by itself, perhaps with no controller to ask, so
  its own record of a chat (`structured-chats.json`) holds the project's id and the names the controller last gave, and no
  value. Those chats are under a key of their own in the file (`varsChats`), which a reet from before variables does not
  read. If one is put back on the machine it reports them as lost, and does not start them without their variables. It
  leaves them out when it next writes the file, so they stay lost after an upgrade. A chat is under one key only. The
  machine reads the values again. Where one of those names is no longer there, removed on purpose or lost, the chat is
  not started: only the controller knows which it was. Its notice names the project and the variable, and **Reconnect**
  looks both up again. One added since the chat started is not given until then.
- **A switch cut short by a restart** leaves a chat with the names that the switch was given.

The list of sessions that hold an old value follows a session that is started again. Until the machine's answer it counts
as having both what it had and what it may now have. Where the answer is lost, refuses, or says that the chat was kept, it
goes on counting so: it may be listed without need, and is never missed.

An MCP connection with management access, Factory and Gaffer can start agents, so an agent they start gets the variables
though they cannot list or change them. The MCP access page says so.

The start sheet says **Gets 2 variables from Example**, with the names, or **Gets no project variables** where the project
has some and this start would not get them. The session's own page says the same after it starts.

If the machine cannot give a session its variables (an unreadable file, a value that cannot be stood in for, too many for
the VM, a reet too old), the session does not start and the reason names the variable, never its value.

## How they are given

**On the machine.** tmux is given `reet session-env --project <id> --vars <names> --store <folder> -- program args...`,
so a command line holds an id and names, and no value. That process reads the file, sets those variables and becomes the
program. A plain terminal is wrapped only when its project has variables, and becomes the login shell it would have been.
A desk's shell keeps its history wrapper. A chat's process gets them through the path that hands sign-ins to a VM's chats (`withHanded`), which lets those names past
the agent's own list. A name that reet sets for that agent itself, or keeps from it, is refused for a chat, by name, as the
agent would not see it. The project's value replaces one already in the environment, unlike a sign-in (`HandedEnv` skips a
name that is set). Where reet cannot find its own program to wrap with, the start is refused; `handedArgv` today goes on
without.

**In a VM.** The make and start-again messages carry the project's id and names. The host records them with the VM and, at each start,
adds the project's variables to what the VM is handed. A name the project and the machine both set takes the project's
value. The hand-over also carries the names that came from the project, under one of reet's own reserved names
(`REET_...`), which sessions never see. A plain terminal in the VM is given those names and no machine sign-in, so today's
rule for sign-ins stands. A guest from an older template would give the names to agents and say nothing of terminals, so
`reet agent vm prepare` records which template file it made with a reet that knows them, and every disk made from that file
is marked. Another file put in its place gives no mark. The host refuses variables to a disk without the mark, and says to
make the template again. A VM recorded for one project is not started for another.

The record says that the variables were handed over only once the guest has said that it has them. Asked to start a VM that
already runs, the host refuses, and names the first variable asked for that is not on record as handed over: the VM may run
for another project or for none, have fewer, or still be starting.

The host also tells the guest as it boots that variables are coming, without a name or a value: such a VM has one more
virtio port (`reet.2`). While the guest has the port and not the variables, a session waits for as long as the guest's unit
is still taking them, and is then refused, with what to do. A VM without the port waits for nothing new. Only root in the
guest could hide the port or make one up. That changes its own VM's sessions only, which are refused or start without the
variables, and gives it no value.

The values sit where the VM's sign-ins do: in the memory of the host's reet while it starts the VM, on the VM's private
channel, and in a file in the guest's memory (`/run/reet`), which each start replaces whole. The host reads them last, once a
copied folder is packed and only the boot is left. Neither the VM's record on the
host nor its disk is given one. A VM started by hand that does not take its variables is shut down again.

**In a fenced VM.** A variable with routes becomes a key with a stand-in and those routes in that VM's proxy only. Its
hosts are allowed for that VM. A **Real value** variable is handed as it is. A value too short or plain to stand in for
is refused when it is saved, not at the start. A route here must be a full host name: no IP address, no `*`, no
`localhost` and no single-label name. The start checks both again, and refuses by name a variable that has neither sites
nor **Real value**, or a stand-in for which cannot be made. A stand-in is random and is another in each VM. It keeps no
word of the value, which may be a phrase that a person made up. What it shows is a public tag that some tools look for,
where the value begins with one of a short list (`ghp_`, `sk-ant-`: `publicTags` in `internal/vmegress/fake.go`), the
value's length, and whether the rest is all hexadecimal. A project's variable takes the place of a machine sign-in of
its name, whose key that VM's proxy is then not given. At most 4 per variable. **(my call)** A name that resolves to a
private address is refused when it is dialled, as now. A site that is the controller, or one of its relays, is passed
through unread before keys are looked at, so its stand-in goes out unchanged and nothing says why. The guide says so. `--project-cap` is not used: it is for hosts with no key, and
nothing enforces it yet.

**In an unfenced VM** every variable is the real value and routes limit nothing. The page says so beside each variable
when the machine's VMs are not fenced.

**A change while things run.** A VM takes its values once, when it starts. Handing them again to a running VM would need
a new channel into the guest, so this design does not. **(my call)**

| Where | A replaced value | A removed value |
| --- | --- | --- |
| On the machine | New sessions get it | Gone for new sessions; a running one keeps it until it ends |
| Fenced VM, only these sites | Used from the next request | Requests that carry it are refused at once |
| Fenced VM, only these sites, saved without an id by a reet from before a microVM was given variables | It gets an id, so requests from a VM that runs are refused until its next start | Requests that carry it are refused at once |
| Fenced VM, real value | At the VM's next start | Stays in the VM until it stops |
| Unfenced VM | At the VM's next start | Stays in the VM until it stops |

A new variable reaches a VM at its next start. After any change the page lists the microVMs and sessions that
may still hold the old value, so the person can end them. For a VM the controller records the names it asked for, from
just before it asks, with when each variable was set. Only the VM's host changes that record: nothing that the VM says
takes it off the list. The host does so with its word on one of two things:

- **It booted the VM** for the controller's request: the VM was not running, and has been handed all that was asked for.
  What was asked for before then goes. The request itself stays and is compared as before, so a value replaced between the
  request and the boot lists the VM, as the host may have given either. A request made meanwhile stays too. Each has its
  own place in the order, also in one millisecond.
- **It shut the VM down.** The VM is off the list until it connects or is asked for again. One that somebody then starts by
  hand gets the values of that moment, so from the shutdown on it is held to those. reet hears of such a start only by the
  VM's own connection: a VM that was started by hand and stays silent is not listed.

An answer that the VM runs, without the word that it was booted, changes nothing, as it may have run all along with the
old values. A lost answer changes nothing either, nor does one that a start failed: the VM may have started and stayed.
What a VM that never enrolled was asked for is forgotten after an hour, once its host is connected: a host removes what it
did not finish making, also as its reet starts.
Doubt lists a VM without need rather than misses one, until reet has started it again: also one that is away and not
known to be shut down, one stopped by hand, and one that is fenced and holds only a stand-in, which the controller does
not know. A session in a VM is not listed beside it. When a token has leaked, the page says to revoke it at its own
service: removing it here is not enough.

For the second row the VM's proxy is given a variable's name, sites and stand-in, and no value. It reads the value from
the machine's own file for each request that carries the stand-in, and holds it in memory while it sends that request. A
sign-in whose settings cannot be read goes on with the value it started with. A variable does not: the request is
refused, and nothing reaches the site, unless the file is private, whole and of a form this reet knows, and has under
that project and name the same variable for the same sites. Each variable has a random id in the file, which stays when
it is replaced, so one that is removed and added again is a new one, and reaches a VM at its next start.

What a removal or a change of sites stops, on a connection that is already open too (kept alive, HTTP/2 or a tunnel):

- The next request, and one that is waiting for its body or would be sent again after a refusal.
- A body that is still being sent, within a quarter of a second, as the file is not read for each piece. It never finishes,
  with one exception: over HTTP/2, the last piece of a long body whose length was given can still go out within that time.
  The site has had the sign-in and what came before.

What it does not stop: a request that is already on its way, an answer that is still coming, a
WebSocket that is already open, as the value went only when it was opened, and other traffic to the variable's sites, which
stay allowed for that VM until it stops. A request without a body is last checked before the site is dialled and the TLS
handshake made, which can take up to 20 seconds. A cookie or token that the site gave in exchange for the value goes on
working: only the site can end it.

A site that sends the value back in a header has it replaced by the stand-in, as for sign-ins: as it is, percent-escaped by
the usual rules or in base64. A header that has it in another encoding, which the base64 of an escaped value is too, and any
body, is not changed, so the guest reads it there. A `TRACE` or `TRACK` request that carries a stand-in is refused, as its
answer is the request.

## Keeping values out of what the controller stores

Chat text is stored on the controller, unencrypted. An agent that runs `env` would put a real value there. So before a
chat event leaves the machine or any VM, reet replaces each exact real value of the session's project variables with
`[hidden: NAME]`. Fenced VMs are included, as they hold **Real value** variables. This covers every text field of an event,
runs before `wireEvent` cuts long fields (a cut value would no longer match), and holds when a value is split across two
pieces of streamed text. Values under 8 characters are not replaced, as they would match ordinary text; the
form says so. An encoded or altered copy of a value is not caught, except as JSON escapes it inside a string, in whichever way. Terminals are
not changed: their output is not stored on the controller, though a pane's own log file on the machine will hold what was
printed.

`internal/terminalagent/hide.go` does this, for all that comes from a chat's agent:

- Streamed text is held back only while its end could be the start of a value. The next piece, any other event, the end of
  the turn and the agent's exit each release it, in its place.
- The start of a value is hidden only where a text broke off, and reads `[hidden: start of NAME]`: at the end of a streamed
  message or a tool's output, where half of the value is there, and at the end of a text that was cut, from 8 characters
  too. Never fewer than 4. A complete text that ends like the start of a value is sent as it is.
- An approval shows what will really be done. The start of a value is hidden there only where the command or change was cut,
  and that approval cannot be allowed once. A whole value in it reads `[hidden: NAME]`.
- In settings, commands, ids and a question's choices only a whole value counts. The machine's own record of a chat's model
  keeps what the agent said, as a restart needs it.
- Why a chat did not start, an agent's settings and commands, and the reason an answer was refused do not come as events,
  and are cleaned too. A picture whose file holds a value is not sent. A chat whose agent names its conversation after a
  value is not started.
- A chat hides the values it was started with, and those that its session or the conversation it continues was given before,
  as a chat or a terminal, in this session or another. It also hides those of terminals opened in the same folder, as a
  person can open the conversation there and reet is not told. All these are remembered only while reet runs.
- A chat that continues a conversation, or takes over from a terminal, shows what was said before. Where reet does not know
  every value it gave that conversation, because reet has restarted since or the conversation began elsewhere, that
  history is left out and the chat says so. The agent still has it.
- It is not left out where reet has given the conversation none, or the machine has never kept a variable. The machine records
  the chats and their conversations that it has only started without variables (`sessions-without-variables.json`: session,
  conversation and folder, the last 500). One leaves the record before anything that could reach it is given variables: the
  session or conversation itself, or a terminal in its folder. Where the machine can neither write the record nor delete it,
  what would be given variables is not started, and the reason says what to check. What is not in the record is unknown.
- A chat in a VM hides the values the VM was handed, by the same rules. The VM keeps no variable of its own, so its reet
  notes that some were given (an empty `project-variables` folder) before it gives the first. From then on what it does not
  know is left out there too, also after the VM is started again.
- In a fenced VM that is the stand-in, which is hidden in the same way. The guest does not know the real value, so it cannot
  hide one that a site shows it in an answer's body and the agent then repeats.
- What cannot be cleaned is left out, and the chat says so.

## What the person sees

In the project's Edit dialog, under its settings:

```
Variables                                              + Add
Added to agents and terminals reet opens for this project.
Each is saved or removed at once, not with Save changes.

Outside a fenced microVM an agent holds the real value, and on
the machine itself it could read other projects' variables too.

OWTON_TOKEN     In a fenced microVM, only sent to owton.io   Replace  Remove
DATABASE_URL    ! Real value, in a fenced microVM too        Replace  Remove
```

A row says "In a fenced microVM, only sent to …", and not only "only sent to …", because the controller does not know
whether a machine's microVMs are fenced: the machine does not report it. To say of a machine that its microVMs are not,
it would have to, under a new feature of the terminal protocol.

The form has a name, a value (a password field, with autocomplete off), and the two choices for where it goes. It follows
`AGENTS.md`: design tokens, 44 px targets, light and dark, 390 px and desktop.

On the machine, `reet agent vars list` prints projects and names, and `reet agent vars clear` deletes them all, for
someone who no longer trusts the controller. Neither prints a value. **(my call)**

## What this does not protect

These go in `SECURITY.md` and, in plain words, beside the feature.

- **An agent on the machine itself holds real values**, and runs as the user reet runs as. It can read other projects'
  variables from their files or from running programs. Only microVMs keep projects apart.
- **The controller sees a value as it is saved.** One that has been taken over could keep what is typed from then on. It
  can also open a terminal on any machine that allows them, and read the files there. `reet agent lock` stops that.
- **It could also open a way out of a fenced VM**, by adding a variable routed to a host of its own. A **Real value** in
  that VM could then be sent there. A swapped one could not. `SECURITY.md` already trusts the controller with the machines
  enrolled with it, so this is written down, not prevented.
- **Use of a value where it is allowed.** An agent can do whatever the token can do on the sites it is routed to. A
  read-only token is the limit that matters.
- **Data sent out through an allowed site.**
- **A site that shows the value in the body of its answer** gives it to the agent, in a fenced VM too, and so perhaps to the
  chat that is stored on the controller. The VM does not know the value, so it cannot hide it.
- **A backup of the machine's own disk** holds the values.
- **A value split across two messages** is only partly hidden in chat text: each message is read by itself.
- **What an agent itself sends to reet**, with a reet connection or token that the person gave it, is not chat text and is
  not hidden.
- **An old value quoted after reet restarts on the machine.** The values given before are remembered only while reet runs. The
  earlier conversation is then left out of a chat, but an agent can still repeat a replaced value from it.
- **A conversation opened in a terminal of another folder**, such as another worktree, or in **an old terminal that outlives a
  restart of reet**, also in the same folder. reet cannot tell that this terminal's variables may be in it.
- **A microVM whose own reet was put back to an older one.** The host goes by the reet that the disk was made with. An older
  reet in the guest gives the variables to agents and hides none of them in its chats.

## Tests that must exist

- No value in: the controller's database after a save, an event, any log line, tmux's arguments and environment, the
  session registry, an error, or a chat event. Each uses a marker value and searches for it.
- New routes without a new value are refused by the machine, whatever the controller sends.
- An API token, an MCP token and a session token are each refused on every variables route.
- Project A's variables are absent from project B's VM, and from B's session on the machine. That includes two projects
  whose folders share a name, a worktree with no recorded source, nested projects and a session with no folder.
- After a variable is removed, or its routes are narrowed, a running fenced VM's request that carries it is refused.
- A plain terminal in a VM has the project's variables and no machine sign-in.
- In a fenced VM the guest holds only the stand-in; the real value reaches the routed host and no other.
- An older machine, and an older VM template, each refuse or say so. Neither starts a session quietly without them.
- A file with loose permissions, or a symlink, is refused.
- Each refused name; and in a chat, a value split across two streamed pieces, and one lying across a field's cut.

A run on a real KVM host is needed before this is called done, for both a fenced and an unfenced VM.

## Order of work

Each part can be merged by itself, and the page appears only with the last one. **(my call)**

1. The machine's store, the control message and the routes, with no way yet to use a value.
2. Sessions on the machine: agents, terminals, chats and hiding values in chat text.
3. MicroVMs, unfenced and fenced.
4. The page, the start sheet, `docs/projects.md`, `docs/reet-microvms.md` and `SECURITY.md`.

## Left to the builder

- The names of routes, messages and fields, and the store's exact JSON.
- How a fenced VM's proxy finds a project's values when it re-reads them.
- How streamed chat text is held back long enough to hide a split value.
- The wording of refusals, within the house style.
