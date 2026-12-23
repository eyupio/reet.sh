## VM-FIRST-SECONDS-1: sessions wait for a VM's sign-ins, and a clone is tried again (23 December 2026)

**Why:** two gaps left from the microVM comparison.

- **Sign-ins.** A VM's agent connects while the VM enrols, before `take-signins` has written `/run/reet/signins.json`.
  A VM the controller asked for is handed over only after that; one started with `reet agent vm start` is listed at
  once, and its first session read no file and started signed out. `handedSignIns`, which every session, chat, clone and
  fetch reads through, now waits while systemd still has a job for `reet-signins.service`. It has one from the boot
  until the unit ends, whether it worked or not, so a VM that is handed nothing is not waited for. The wait is made once
  in a process and is 30 seconds at most.
- **Clones.** `CloneRepo` tries again after 2 and 5 seconds when git's words are a network's (`networkWords`), each time
  in an empty folder and all within the clone's 10 minutes. A full disk, a refusal by the fence (403) and a repository
  the sign-in cannot read are not tried again.
- **Git's reason.** `RepoCloneResult.Detail` carries git's first `fatal:` or `error:` line, 200 bytes at most and
  without a user name or password in an address. It goes only to a controller that advertises `repo-clone-detail-v1`.

**Checked:** systemd 255, started apart with units of the same kind: the job is there while the unit is queued and while
it runs, and gone after. The real git, through a proxy that drops connections: dropped once, the clone works after 3
seconds; dropped each time, three tries and "Proxy CONNECT aborted", which is how that wording came into the list. Each
new test fails without its fix. `go vet`, and the tests of the packages touched.

**Not checked:** a real KVM host.

**Not done:** a plain shell in a VM still has no sign-ins in its environment (MICRO-VM-12); on an ordinary machine
`gh auth status` failing for the network still reads as "isn't signed in to GitHub"; a session's pane is blank while it
waits.
