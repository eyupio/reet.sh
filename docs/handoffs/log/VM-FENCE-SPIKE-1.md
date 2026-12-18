## VM-FENCE-SPIKE-1: spike questions 2 to 5 of the fenced microVM design, run on a KVM machine (18 December 2026)

Why. Section 10 of the fence design wants its spike run on real KVM before a plan is written. Question 1 was answered
without a VM; the other four needed one.

What changed. Only `docs/research/micro-vm-fence-spike.md`: the results of questions 2 to 5, in the same table and "Not
shown" style as question 1. No code in the repository, no behaviour change, so no changelog fragment. The proxy and the
guest bridge were a throwaway prototype in a scratch folder on the test machine, not committed.

- Claude Code answered in a guest with no NIC with a fake key, swapped on `api.anthropic.com` only. The key alone is
  refused by the service until the workspace header is added, by the guest or by the proxy.
- `git clone`, `git push`, `gh` and `gh pr create` worked with a fake `GH_TOKEN`, git's Basic login swapped through
  base64.
- `npm`, `pip` and `go` installed through the proxy, spliced unread.
- With no NIC and the bridge stopped, nothing the guest tried left it. No real value was found in the proxy log, the
  serial log, the first-boot disc or the guest's disk in any run.

Found, and not yet in the design (the research file has the detail):

- A refused `CONNECT`'s one-line message is not shown by curl, git, npm, pip or go, so section 7's message does not
  reach the person or the agent that way.
- A restarted guest bridge cannot reuse the channel. QEMU's `reconnect=1` on a path chardev plus a retrying bridge
  fixed it. A socketpair-end chardev, which section 1 allows, was not tried.
- The host's HTTP/2 server gets no absolute URL for a plain request and has to rebuild it.
- A fenced guest needs its hostname in `/etc/hosts`, or `sudo` warns.
- The host's real Anthropic key starts `sk-ant-usr-`, not `sk-ant-api03-`. Claude Code did not care about the fake's
  shape.

Not checked. Enrolment of a guest and reet itself in the guest; a subscription login; QEMU as an ordinary user;
sustained load. The design is not edited: these findings are for the person to take back into it.

Left behind. Pull request 1226 on this repository, a draft opened from the guest and closed at once (GitHub does not
delete pull requests). Its branch was deleted.
