## MICRO-VM-11: a VM's clone uses the GitHub sign-in it was handed (15 December 2026)

Why. The eleventh slice of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, and the machine's half of
what MICRO-VM-10 left owed: a controller could make a VM and ask it to clone, and no real VM could. The VM's agent
runs `gh` and the git calls that reach github.com with a bare environment (`HOME`, `PATH`, `LANG`), and a VM's only
GitHub sign-in is a value its host hands it into `/run/reet/signins.json`, which nothing read. The plan is
`docs/superpowers/plans/2026-12-15-micro-vm-clone-sign-in.md`.

What changed.

- `handedSignIn` (`internal/terminalhost/handed_signins.go`) reads one named value from the guest's sign-ins file. It
  reads the file on every call and keeps nothing. It believes only a regular file of this user's with no access for
  anyone else, at most 512 KiB, holding a value the host's own rule (`vmhost.ValidSignIn`) would have stored. Anything
  else reads as no sign-in, and it reports no reason, so no error can repeat a value.
- `ExecGH`, `ExecGHList` and `networkGitEnv` add `GH_TOKEN` from that file to the environment they already build. So
  `gh auth status`, the repository list, the clone, the fetch before a session and the branch sync all see it, and
  git gets it from gh's credential helper, which answers from `GH_TOKEN`. Only that name is read, only from the file:
  a `GH_TOKEN` in the agent's own environment still reaches neither.
- A VM with no GitHub sign-in can clone a public repository. `CloneRepo` refused before git ran whenever
  `gh auth status` failed; on a VM (`inVM`: the guest's channel device is there) it now goes on to try. A clone git
  cannot read then answers `not_signed_in`, and any other failure answers `failed` as before.
- The controller's sentence for that answer names the fix: "NAME has no GitHub sign-in that can read REPO. Give
  HOST's VMs one with reet agent vm signin set GH_TOKEN there, then try again."
- `vmhost.SignInsFile` and `vmhost.GuestPort` name the file and the device once; `reet agent vm take-signins` takes
  its defaults from them.

Checked. Tests written first and seen to fail (`internal/terminalhost/handed_signins_test.go`,
`internal/terminalhost/repo_clone_test.go`, `internal/api/vm_clone_test.go`): the value is read and a missing file
or name reads as none; a file readable by its group or by anyone, a link, a folder, text that is not sign-ins, a
two-line value, an empty value and a file too long each read as none; gh run by `ExecGH` and by `ExecGHList` sees the
handed value and not the one the agent was started with; network git carries it, and carries nothing with no file; a
VM with no sign-in clones a public repository, is told `not_signed_in` for one git cannot read, and `failed` for a
clone that fails another way, with nothing left on disk; a VM whose token GitHub rejects is told `not_signed_in`; an
ordinary signed-out machine is still refused before git
runs (the existing test, unchanged). The mode and file-kind checks, and the `not_signed_in` branch, were each switched
off to see their tests fail. The real `gh` (2.89) was asked as git's credential helper with a made-up `GH_TOKEN` and
answered with it. A fresh review of the whole branch found two things, each fixed with a test seen to fail first: a
rejected token answered `failed`, with nothing pointing at the token; and the package's own tests, run inside a VM
by a session working on reet, would have read the VM's real sign-in and printed it on a failure, so the suite now
points both paths nowhere unless a test sets them. `go vet ./...`, `gofmt`, and the suites named in the plan's closing
checks.

Not checked. No real VM: nothing here has KVM, so a real guest's file, its owner and a real clone with a real token
have not been seen together.

Known and left.

- Sessions in a VM still get no sign-in: an agent there cannot push, and an agent CLI has no key. That is the next
  slice (MICRO-VM-7 noted it).
- An ordinary machine is unchanged on purpose: signed out, it still clones nothing, a public repository included.
- A handed token that GitHub no longer accepts (expired, or mistyped when it was set) fails `gh auth status` as none
  does: public repositories clone, others answer `not_signed_in`, which also reads git's "Authentication failed".
  Sign-ins are handed when a VM starts, so a new value reaches VMs started after it is set.
- The guest says it has its sign-ins a moment before it writes the file. A clone asked for in that instant would not
  see them; the controller asks only after the host has answered and the VM's own agent has connected.
- `GH_TOKEN` is in git's environment for the clone and the fetches, so a filter or helper named in the VM's own git
  settings would see it. Those settings are the VM's sessions' to write, and sessions are to hold the same sign-in.
- Only `GH_TOKEN` is read, not `GITHUB_TOKEN`.
- The start dialog does not yet say "only a public repository can be cloned and nothing can be pushed" (the spec's
  part 2). The host already reports the names it hands out (`SignIns` in `internal/terminalproto/vm_host.go`), so
  the web choice can say it from whether `GH_TOKEN` is among them.
- For a repository that does not exist, a VM with no sign-in is told to give it one: GitHub answers a missing
  repository and a private one the same way.
- A signed-out VM that cannot reach github.com now waits for git to give up, where it was refused at once.
- `docs/projects.md` is left as it is: it describes the dialog, which does not offer a VM yet.
- What MICRO-VM-10 left still stands, but for its second item.

Next. A VM's sessions hold the sign-ins it was handed (the agent CLIs' keys, and `GH_TOKEN` for a push), by a way
that puts no value in a process's arguments. Then keep a destroyed VM's record marked as gone, and the choice at
start in the web client.
