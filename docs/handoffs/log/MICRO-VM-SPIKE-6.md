## MICRO-VM-SPIKE-6: sign-ins in a guest, task 5 of the micro VM spike (14 December 2026)

Why. Part 0 of the micro VM design asks how an agent's sign-in reaches a VM. The owner ran it on their own machine
with their own sign-ins for Claude Code and GitHub; Codex was left out at their choice.

What was found.

- A file goes from the host into a running guest over the guest's own channel (`feed.py` on the host, `take` in the
  guest), from a shell session opened in Sessions. With nothing being sent, `take` fails and writes nothing.
- The host's Claude Code was signed in with an API key kept in its settings file, with a header that names the
  workspace. The design's first way (hand out the access token, keep the renewal token) has nothing to hand out for
  that. The key alone was refused; the key and the header together worked, on the command line and from the guest's
  own settings file.
- The file the plan took for the sign-in held the agent's saved connector sign-ins instead. It went into the guest by
  mistake and was deleted there.
- The host's GitHub CLI token signed `gh` in in the guest; a private repository cloned, and a branch was pushed and
  deleted.
- reet did not list Claude Code on the guest after it was installed and linked onto the search path, so no session
  was started with it from Sessions.
- A guest that installs reet at first boot had its agent connected about 34 seconds after start.

What changed. `docs/research/micro-vm-spike.md`: question 5, the agents table, the time to connected, question 4's
verdict and what is still unknown. The design (`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`): what
was seen, and three things it did not say: an API key takes the second way, what goes into a VM is the named values
of a sign-in and never a whole file, and the template's agents are installed where reet finds them before it starts.

Checked. The machine list read from the controller showed each guest online with terminal access on, and no agents
on the guest. Everything typed and printed in the guest and on the host is the owner's report, pasted as it appeared;
no credential was pasted.

Not checked. The access token alone for a subscription login (the host had none). A credential made for VMs: the key
used was the host's own. Any agent but Claude Code. A session reet starts with an agent. Why one three-line paste
into the browser terminal ran only its first line. That every copy was removed afterwards: the steps were given, and
the owner's confirmation had not come when this was written.
