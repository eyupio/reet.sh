## VM-FENCE-1: building the machine side of fenced microVMs (18 December 2026)

Why. The fenced microVM design (VM-FENCE-SPEC-1, `docs/superpowers/specs/2026-12-18-micro-vm-fence-design.md`) keeps
real keys out of a VM and limits where it can connect. Its plan, `docs/superpowers/plans/2026-12-18-micro-vm-fence.md`,
builds the machine side in 13 tasks. Tasks 1 to 3 landed with the design. This entry covers the rest.

What changed so far (tasks 4 to 9). All in `internal/vmegress` and `internal/scan`. Nothing starts a fenced VM yet.

- A certificate authority per machine (ECDSA P-256, one year) mints 24-hour leaf certificates for the hosts whose TLS
  the proxy opens.
- The host dials only public addresses. A name that resolves to loopback, a private range or one of the host's own
  addresses is refused unless the machine lists that address, and the check fails closed if the host's addresses
  cannot be read.
- The proxy serves one HTTP/2 connection per channel. It splices allowed hosts unread, opens TLS only where a key is
  routed, swaps fakes for real keys there, and refuses everything else with the spec's lines. A plain `http://`
  request never carries a real key.
- The guest's bridge listens on `127.0.0.1:3128` and carries every connection over one channel, waiting for a `PING`
  before use and opening the channel again when it breaks.
- `reet agent vm egress` will run the proxy as a process of its own, configured over a pipe, with a log capped at
  1 MiB.
- `reet agent vm fence on|off`, `allow add|remove|list|--project-cap N` and `signin set NAME --to ROUTE | --plain`
  set the machine's rules. `ANTHROPIC_CUSTOM_HEADERS` is plain by default. A fenced machine refuses a key with no
  route.

Checked. Each task had its own review. They found and fixed: a plain request that would have sent a real key unencrypted
to a routed host's port 443; a host-address check that failed open; key routes as broad as `*` or `*.com`; and a date
test that would have failed from March 2027.

Not checked. Tasks 10 to 13 (starting a VM fenced, the guest side, set-up and docs) are still to come, as are the
KVM checks.
