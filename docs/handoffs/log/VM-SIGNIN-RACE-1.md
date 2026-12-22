## VM-SIGNIN-RACE-1: a VM says it has its sign-ins once they are written (22 December 2026)

**Why:** on a real machine, a new fenced VM could not clone a private repository: "vm-… has no GitHub sign-in that can
read OWNER/REPO", with a sign-in that worked on the machine, set again or not.

- **Cause:** the guest answered `reet-signins ok` as it read its sign-ins, and only then installed the fence's
  authority, ran `git config` and wrote `/run/reet/signins.json`. The host answers for the VM on that word, its agent
  is connected by then, and the clone starts at once: `gh auth status` finds no sign-in and git is asked for a user name.
- **Fix:** `vmhost.TakeSignIns` no longer answers. `take-signins` calls `vmhost.SaySignInsKept` once the file is in place.
  The channel's lines are the same, so an older template works with this host, and still has the fault until
  `reet agent vm prepare` puts this reet in it.
- A guest that cannot install the authority or write the file now says nothing, so a VM the controller asked for is
  destroyed after two minutes with "enrolled and did not take its sign-ins", where it was handed over broken before.

**Checked:** the real clone code, git and gh (2.89, and 2.45 as in the template) were run through the real bridge and
proxy to a stand-in GitHub: with the sign-ins in place the clone works; with the authority there and the file not yet
written it gives the same refusal. `TestAGuestSaysItHasItsSignInsOnceTheyAreWritten` fails without the fix.

**Not checked:** a real KVM host.
