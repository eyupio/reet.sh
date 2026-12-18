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

Second fix wave. A re-review and a comparison with another sandbox proxy's design found these, and the owner ruled on
each.
- The controller's private-address exemption let through any address its name resolved to. It now refuses unspecified
  (`0.0.0.0`, `::`), link-local (`169.254.0.0/16`, the metadata service, and `fe80::/10`) and multicast addresses even
  for the controller and the relays on its host, and takes loopback only when the controller was enrolled as a loopback
  address or `localhost`. Spec section 4, step 2.
- `sudo` dropped the proxy settings and apt never read them, so `sudo apt-get install` failed inside the guest without
  reaching the proxy. A fenced guest now has `/etc/sudoers.d/reet-fence` (0440, keeping every proxy and certificate
  variable) and `/etc/apt/apt.conf.d/90reet-fence` (apt's proxy); an unfenced start removes both. The base list gains
  `archive.ubuntu.com`, `*.archive.ubuntu.com` and `security.ubuntu.com`, and `index.crates.io` and `static.crates.io`
  so cargo works. A machine fenced earlier keeps its own list.
- A fake key keeps only the vendor's tag: words of 1 to 10 letters of one case, maybe ending in up to two digits
  (`sk-ant-api03-`, `ghp_`, `github_pat_`), up to the first word that looks random.
- A kept VM keeps its fake keys across restarts, so a saved `gh auth login` or git credential still works. Each fenced
  start records name and fake in the VM's `vm.json` (never a real value) and the next start hands the same fake, also
  when the real key has changed. An unfenced start keeps them for the next fenced one.
- The proxy bounds what a guest can make it hold: 256 tunnels and requests in flight per VM (one more is refused with
  429 and logged), 100 streams per opened HTTP/2 connection (272 on the channel, so the 257th reaches that refusal),
  64 KiB of request headers, a 10-second header wait and a 5-minute idle close on opened connections, and upstream a
  10-second TLS handshake, 1 MiB of response headers and 10 minutes for them to start. Nothing caps a stream's whole life. The channel itself has no idle close, which would only make
  the guest's bridge reconnect.
- A 1xx response (such as 103 Early Hints) carried a real key back to the guest, as ReverseProxy writes those headers
  without ModifyResponse. They are now put back to the fake too.

Checked: `go vet ./...`, and the vmegress, vmhost, scan, privateconn and terminalhost tests, and vmegress under
`-race`. Not checked: the ten KVM checks in the spike record; the tenth, `sudo apt-get install -y jq` in a fenced VM, is
new.

Left for later.
- Keys with dots (JWT-shaped tokens) cannot be faked, so such a key needs `--plain`.
- A spliced tunnel has no half close: a client that half closes after its request (`nc -N`, HTTP/1.0) loses the answer.
- Refusals are plain text, which `gh` and git do not show; JSON or git's own error form would reach the agent.
- `egress.log` is one line per stream, written when it ends, and a guest can flood it: per-request lines for keyed
  hosts and repeat refusals counted per host.
- The agent in the VM cannot read why it was refused; a guest command served over `reet.0` could list them.
- A real value that comes back escaped or re-encoded in a response header (a query value in `Location`) is not put
  back to the fake.
- A random word that reads as a tag word just before a separator in a key's first 16 characters is still kept in its
  fake (`sk-ant-api03-ab-…`).
- A guest can hold an opened connection at its TLS handshake with no time limit; the 256 places bound how many.
- Ideas from the comparison:
  - Hand the guest the authority restated with name constraints for the routed hosts only.
  - Watch keyed requests for real values, in plain, base64 and escaped forms, as a guard against a leaked key.
  - Apply allow-list and key changes to running VMs, and close connections an old rule allowed.
  - Record an upstream's 401 and 403 on keyed requests, and have `status` say which key was refused where.
  - Peek at a spliced tunnel's TLS ClientHello and record a server name that differs from the CONNECT host.
  - Serve plain HTTP inside a CONNECT to a keyed host, upgrading to TLS upstream.
  - A host-side name lookup for tools that resolve names before using the proxy, rate-limited and logged.
  - Let the owner pin a certificate for a keyed host on a private authority.
  - Count model tokens per VM on keyed agent hosts.
