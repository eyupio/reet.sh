## VM-FENCE-1: building the machine side of fenced microVMs (18 December 2026)

Why. The fenced microVM design (VM-FENCE-SPEC-1, `docs/superpowers/specs/2026-12-18-micro-vm-fence-design.md`) keeps
real keys out of a VM and limits where it can connect. Its plan, `docs/superpowers/plans/2026-12-18-micro-vm-fence.md`,
builds the machine side in 13 tasks. Tasks 1 to 3 landed with the design. This entry covers the rest, and tasks 4 to 13 are all on this pull request.

What changed (tasks 4 to 9). All in `internal/vmegress` and `internal/scan`.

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

Tasks 10 to 12 (starting a VM fenced, the guest side). The host starts a fenced VM with no NIC and a second serial port,
`reet.1`. QEMU owns `egress.sock` as a server and binds it before dropping to `nobody`; the per-VM egress process runs
as the agent's user, dials it, serves a fresh connection each time and dials again every 200 ms. This turns round the
spec's and the spike's design, which had QEMU dial the proxy; the spec and spike now say so. The guest has no NIC, so its resolver has no
upstream and nothing is emptied. The spec's wording on the resolver was changed to match.

Task 13. `reet agent vm setup` has a fifth step, Fence VMs: yes by default on a machine with no VMs, no where VMs exist,
and each sign-in with no route is asked for its hosts first (a bad host is refused and asked again). `docs/reet-microvms.md`
has a Fenced VMs section and `SECURITY.md` the limits, both with "What this does not defend against" as the spec has it.
The spike record has an "On the built feature" section.

Not checked. The eight checks in that section, which need a KVM machine; none has been run. The machine this was built on
has none. Also still to come is part 2, the controller side (per-repository hosts, refused-host reports, Waiting for you).

Final review fixes. The final whole-branch review found that the proxy swapped a fake wherever it appeared, so a guest
could put its fake `GH_TOKEN` in a release asset's name or label on `uploads.github.com` and read the real token back.
The owner decided swaps happen only where a sign-in goes: `Authorization` (Basic included) and `X-Api-Key`, plus a
header or query parameter the key's route names (`host?header=NAME&query=NAME`). A fake anywhere else, the path
included, refuses the request; spec section 4, `SECURITY.md` and `docs/reet-microvms.md` say so. The egress process now
ends once QEMU has gone (its socket refuses or is gone), and listing VMs, which `status`, `StopAll`, `reet agent lock`
and the agent's report all do, stops whichever of QEMU or its proxy is left. `fence on` makes a new template when the
current one cannot run fenced, and a new VM from such a template is refused with a sentence naming `prepare`. The
controller's own host and port may resolve to a private, tailnet or host address (that host and port only), and a
plain `http://` controller refuses a fenced start. The owner decided relays are capped and shown: at most 8, one on the
host's network only on the controller's host, the rest named in `egress.log`, and `status` lists them.
`REET_EGRESS_CA` no longer counts towards the 16 sign-ins. The docs and spike checks name `reet agent vm status`,
which takes no name, and the spike has a ninth check, for a slow fenced first boot. Not checked: the nine KVM checks.
