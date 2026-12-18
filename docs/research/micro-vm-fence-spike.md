# Fenced micro VM spike: what was run

18 December 2026. This is the record of the spike in section 10 of
[the fence design](../superpowers/specs/2026-12-18-micro-vm-fence-design.md). Questions are added as they are run.

| Question | State |
| --- | --- |
| 1. The guest's private connection through the bridge | Answered, without a VM (below) |
| 2. Claude Code with a fake API key through the proxy | Answered, in a VM with no NIC (below) |
| 3. `git` and `gh` with a fake `GH_TOKEN` | Answered, in a VM with no NIC (below) |
| 4. Package installs through the proxy, spliced | Answered, in a VM with no NIC (below) |
| 5. A guest with no NIC boots, enrols, and reaches nothing without the bridge | Answered except enrolment, which was not run (below) |

## Question 1: the private connection through an HTTP CONNECT proxy

**Short answer.** The private connection's relay client can already reach its relay through a plain HTTP `CONNECT`
proxy. It reads the proxy from `HTTPS_PROXY`, but only in a binary that links Tailscale's `useproxy` feature, and
reet does not link it today. With the feature linked, a client whose relay is at a non-loopback address got its
answer with every relay connection passing through the proxy. Without it, the same client went direct, which in a
fenced VM would mean no connection at all.

**Where.** A Claude Code cloud session with no KVM: Linux amd64, Go 1.27.1, `github.com/tailscale/tailcat` v0.7.0 and
`tailscale.com` v1.103.0-pre (reet's `go.mod`). No VM was involved. The question is about Tailcat and the relay
client, not the VM.

**What was read.**

- reet's client dials only the relay region of its controller's address (`privateconn.NewClient`, `tailcat.NewClient`).
  It never runs the region pick, which uses UDP. So a client needs one thing to get out: TCP to its relay on 443.
- The relay client (`tailscale.com/derp/derphttp`, `dialNode`) asks `feature.HookProxyFromEnvironment` for a proxy
  for `https://<relay host>/`. If it gets one, it opens a `CONNECT` tunnel to the relay through it.
- That hook is set only when `tailscale.com/feature/useproxy` is imported. It is backed by `tshttpproxy`, which reads
  the environment once per process and never proxies loopback addresses.

**What was run.** A throwaway test in `internal/privateconn`, since removed. It used the package's own fixtures, with
a local relay listening on the container's non-loopback address (`192.0.2.2`) instead of `127.0.0.1`. A separate
CONNECT-only proxy logged each tunnel's target. The test binary was run three times, with the environment set from
outside the process:

| Run | Proxy feature linked | `HTTPS_PROXY` | Result | Tunnels through the proxy |
| --- | --- | --- | --- | --- |
| Baseline | yes | unset | answered `ready` | n/a |
| Through the proxy | yes | the CONNECT proxy | answered `ready` | 4, all to the relay |
| Feature left out | no | the CONNECT proxy | answered `ready` | 0: it went direct |

The first try put the proxy inside the test process and saw no tunnels. That was a fault in the test, not in the
design. The container's own `HTTPS_PROXY` had already been read, and the relay at `192.0.2.2` was unreachable through
that proxy.

**What it means for the design.**

- A fenced guest's reet needs the `useproxy` feature linked. It then sets `HTTPS_PROXY` to its own bridge for its own
  process. The relay's host is spliced unread by the host's proxy, like the controller.
- Linking `useproxy` into the one `reet` binary changes every machine. A machine agent or controller with
  `HTTPS_PROXY` in its environment would then send its relay traffic through that proxy too, where today it goes
  direct. That may help a machine behind a company proxy, but it is a change in behaviour. The narrower way is to set
  the hook at run time only in a fenced guest (`feature.HookProxyFromEnvironment.Set`, as `useproxy` does). The
  builder chooses, with a test either way.
- `TestEncryptedRelayHTTPAndWebSocket` checks that requests over the private connection never reach an
  `HTTPS_PROXY`. Its relay is on loopback, which `tshttpproxy` never proxies, so linking the feature does not change
  it. It is about requests, not the relay's own tunnel.
- The proxy logs `tshttpproxy: using proxy … for URL: "https://controlplane.tailscale.com/"` once. Nothing was sent to
  that host.

**Not shown.**

- A real relay, through the host's proxy, from inside a VM with no NIC.
- How long a fenced guest takes to connect when direct UDP never works.
- The host's proxy learning the relay's host names from the controller's address rather than from the guest.

## Questions 2 to 5: the setup

**Short answer.** A throwaway proxy and bridge carried Claude Code, `git`, `gh`, `npm`, `pip`, `go` and `apt` out of
a KVM guest that had no network device at all. Fake keys were swapped for real ones only on the hosts they were
routed to, and no real value reached the guest's disk, the proxy's log or the serial console. Some things the design
does not yet say came out of it (the end of question 5).

**Where.** 18 December 2026, on the machine of the earlier spike (Ubuntu 24.04.5, kernel 7.0.0-42-generic, Xeon
E5-1650 v2, QEMU 8.2.2, Go 1.27.2), as `root`. The guest was the same Ubuntu 24.04 minimal image, as a template made
once with a NIC (git 2.43.0, gh 2.45.0, Node 18.19.1 and npm 9.2.0, pip 24.0, Go 1.22.2, and the host's own Claude Code
2.1.352 copied in), then started many times from an overlay with none.

**The prototype** (not committed; in a scratch folder on that machine, about 670 lines of Go, 150 of Python and 130 of shell):

- `host`: listens on a unix socket that QEMU's `reet.1` chardev connects to (the spike used the chardev option `reconnect=1`; the built feature turns this round, with QEMU the server on the socket and the egress process dialling it) and serves HTTP/2 without
  TLS on it (`http2.Server.ServeConn`). `CONNECT` and plain requests follow section 4 of the design: the controller
  path, the allow-list, a host-side lookup that refuses loopback, private, link-local and the host's own addresses, and
  IP literals refused. A host with a key routed to it gets a TLS server with a leaf certificate from a throwaway
  ECDSA authority, and the request is swapped in headers, query values and base64 tokens, then sent on over TLS to the
  real host. Any other host is spliced unread. Responses have the real value put back to the fake in their headers.
- `guest`: a proxy on `127.0.0.1:3128` that opens one HTTP/2 stream per connection over `/dev/virtio-ports/reet.1`.
- QEMU ran with `-nodefaults` and no `-netdev`, `-nic` or `-net` (the argument list of every run was kept and
  searched). The guest had a second virtio-serial port beside `reet.0`, no resolver (`/etc/resolv.conf` empty; the built feature empties no file, since with no NIC the stub resolver has no upstream) and the
  environment of design section 3 (`HTTPS_PROXY` and the rest, `NODE_USE_ENV_PROXY=1`, the CA variables at the system
  bundle, the authority added to the system store).
- The proxy read the real `ANTHROPIC_API_KEY`, the real `GH_TOKEN` (from `gh auth token`) and the workspace header from
  the launching shell, minted fakes with the design's shapes, and wrote only the fakes and the authority's certificate
  to the guest's first-boot disc. One run (question 2, last row) also put the workspace id there; it was left out of
  that run's search.
- After every run the harness searched the proxy log, the serial log, the first-boot disc, the seed and the guest's
  whole disk overlay for the three real values. **No run found one.**

Every table below is from runs of that prototype. Times are guest uptime in seconds unless marked ms.

## Question 2: Claude Code with a fake API key

**Short answer.** Claude Code 2.1.352 answered, in the fenced guest, with a fake key. The proxy swapped it on
`api.anthropic.com` only. The key alone was refused by the service, as in the micro VM spike: the workspace header must
be in the request, from the guest or from the proxy.

Command in the guest, as an ordinary user with the session environment:
`claude -p "Reply with exactly the word pong." --model haiku`.

| Run | The header | Result | Swaps in the proxy log |
| --- | --- | --- | --- |
| Key only | not sent by anyone | `API Error: 400 This API key is not scoped to a workspace, so this request must include the anthropic-workspace-id header` | 18 (the key was swapped; the service refused it) |
| Proxy adds it | the proxy adds `anthropic-workspace-id` when the guest sent none | `pong`, in 2.9 s | 20, all on `api.anthropic.com`; the header added to 22 requests |
| Guest sends it | `ANTHROPIC_CUSTOM_HEADERS` in the guest, the proxy passes it through | `pong`, in 2.3 s | 9 |

More from the "proxy adds it" run:

- A streaming call in the same guest (`--output-format stream-json --include-partial-messages`) delivered 7 stream events through the
  proxy and the channel.
- The guest's key was `sk-ant-api03-` and 95 characters, 109 bytes with the line end. Claude Code did not check its
  shape. The host's real key starts `sk-ant-usr-` and is 106 characters, so the design's fixed `sk-ant-api03-` shape for
  `ANTHROPIC_API_KEY` is not the real key's shape here.
- A fake Anthropic key sent to `api.github.com` (a host with a key routed, so read) got `403` and the line
  `reet: the key ANTHROPIC_API_KEY is not routed to api.github.com.` from the proxy, and nothing reached GitHub.
- Claude Code also asked for `downloads.claude.ai` and `http-intake.logs.us5.datadoghq.com`. Both were refused (twice
  each) and it carried on: no delay in the answer.
- With the API host refused (`ANTHROPIC_BASE_URL` at an unlisted name) `claude -p` printed nothing for 120 s, when the
  run's own timeout ended it. It retries; it does not fail at once.

**Not shown.**

- A subscription login (the host's was a key), or any agent but Claude Code.
- Claude Code without `NODE_EXTRA_CA_CERTS` and `SSL_CERT_FILE` set, trusting only the system store.
- A real session that reet starts in the guest (reet itself was not in the guest).
- A long session. The longest call was a few seconds.
- A fake key in a request body, or a real value echoed in a response body (both stated limits of the design).

## Question 3: `git` and `gh` with a fake `GH_TOKEN`

**Short answer.** A private repository cloned, a branch was pushed, a pull request was opened and closed, and `gh api`
answered, all with a fake `gho_` token the guest held. The credential helper is the stock `gh auth git-credential`, so
git's login arrived as Basic, base64 of `x-access-token:<fake>`, and was swapped in place. In the run that pushed, the
proxy log shows 2 swaps as Basic on `github.com` and 9 as a plain `Authorization` value on `api.github.com`. In the run
that cloned the private repository it shows 5 as Basic on `github.com`, and on `api.github.com` 2 as Basic and 5 plain.
The two runs are marked in the table.

| Step in the guest | Result |
| --- | --- |
| Run 1: `gh auth status` | `Logged in to github.com account <login> (GH_TOKEN)`, scopes shown |
| Run 1: `gh api user --jq .login` | the account's login |
| Run 1: `git clone` of a private 29 MiB repository | done in 2.6 s |
| Run 2: `git clone --depth 1` of this repository's branch | done in 6.4 s |
| Run 2: `git push` of a new branch | done in 2.4 s; `gh api` then showed the branch |
| Run 2: `gh pr create --draft` | opened pull request 1226 |
| Run 2: `gh pr close --delete-branch` | closed it; the branch delete failed in `gh`'s own `git` step (`pathspec 'main'`, a shallow clone), not in the proxy |
| Run 1: a fake `GH_TOKEN` sent to `api.anthropic.com` | `403`, `reet: the key GH_TOKEN is not routed to api.anthropic.com.`, nothing sent |
| Run 1: Basic login built by hand (`curl -u`) | `200`, swapped as base64 |
| Run 1: fake token as `?access_token=` | swapped; GitHub answered `401` |
| Run 1: Basic login in URL-safe base64 without padding | swapped; GitHub answered `401` |

The last two `401`s are GitHub's. With the real token, run on the host, `?access_token=` and the URL-safe form also give
`401`, and the standard Basic form gives `200`. The proxy swapped all three.

The pushed branch was deleted from the host afterwards with `gh api -X DELETE`. Pull request 1226 is closed and, as
GitHub does not delete them, remains in the list. A first attempt used a private repository that turned out to be
archived: its clone worked, and its push was refused by GitHub (`This repository was archived so it is read-only`).
That is why run 2 pushed to this repository.

**Not shown.**

- A `git push` or a branch delete through the guest's `git` that GitHub accepts to a repository with branch rules.
- `gh` with a fine-grained token (`github_pat_`) or an app token (`ghs_`). The fake had the real token's `gho_`.
- Git over SSH. The design allows none, and the guest has no route to try.
- A clone bigger than 29 MiB, or the channel's throughput apart from that clone.

## Question 4: package installs through the proxy, spliced

**Short answer.** `npm`, `pip` and `go` installed through the channel with no key routed. Every connection was
spliced unread: the proxy log has no `MITM` line for these runs and no leaf certificate was made.

| Command in the guest | Result | Proxy log |
| --- | --- | --- |
| `npm install left-pad@1.3.0 express@4` | added 69 packages in 3 s (5.9 s for the command) | 140 tunnels to `registry.npmjs.org` |
| `pip install requests six` in a venv | six packages installed (6.3 s) | 1 to `pypi.org`, 1 to `files.pythonhosted.org` |
| `go get github.com/pkg/errors@v0.9.1 github.com/google/uuid@v1.6.0`, then `go list -m all` | both modules fetched and checked (0.6 s) | 6 to `proxy.golang.org`, 2 to `sum.golang.org` |
| `getent hosts pypi.org` | fails (status 2) | none: the guest resolves nothing |

All three tools read `HTTPS_PROXY` and tunnelled by name. The Go modules came from `proxy.golang.org` and never from
`github.com`.

What a tool shows when a host is refused (the proxy answered `403` with a one-line body):

| Tool | Host refused | What the tool said |
| --- | --- | --- |
| `curl` | `example.org` | `CONNECT tunnel failed, response 403`. No body. |
| `git clone` | `git.example.org` | `unable to access ...: CONNECT tunnel failed, response 403`. No body. |
| `npm install --registry` | `registry.example.org` | `403 on a server you do not have access to.` after 2 s |
| `go get` with `GOPROXY` | `goproxy.example.org` | `Get "...": Forbidden` |
| `pip download --index-url` | `pypi.example.org` | six attempts in the proxy log, then `No matching distribution found` (8.5 s with the `curl` before it) |
| `curl http://example.org/`, plain | `example.org` | the body: `reet: example.org is not allowed for this VM. It is waiting for you in reet.` The status printed was `200`, a fault in the prototype's bridge (fixed afterwards, not run again) |

**Not shown.**

- `go mod download` or `npm install` of a package that fetches from another host (a `git` dependency, a binary
  download in a postinstall step). Each would be a refusal and a line in Waiting for you.
- Cargo (`crates.io`), which the base list names.
- Sustained throughput of a large install.

## Question 5: no NIC, and nothing out without the bridge

**Short answer.** A guest with no NIC booted, ran its first-boot step, installed a package and reached the host's
controller path through the bridge, in the time of a guest that has a NIC or less. With the bridge stopped, nothing
the guest tried left it. Enrolment was not run.

| Check | Result |
| --- | --- |
| QEMU arguments (every run) | `-nodefaults`; no `-netdev`, `-nic` or `-net` |
| Guest network devices | `lo` only. `ip route` and `ip -6 route` both empty. Four virtio devices: three disks and the serial controller. Ports `reet.0` and `reet.1` |
| Bridge stopped: TCP to `1.1.1.1:443`, to an IPv6 address, to `192.0.2.1`, to `10.0.2.2`, UDP to `8.8.8.8:53` | all `Network is unreachable` at once |
| Bridge stopped: `curl https://github.com/` with the session's proxy variables | `Failed to connect to 127.0.0.1 port 3128`; no name resolved (`getent` status 2) |
| Bridge up: `curl https://github.com/` | `200` |
| `apt-get install tree` over plain `http://archive.ubuntu.com`, through the bridge | installed in 3 s |
| `CONNECT localhost:22`, `localhost` on the allow-list | refused: `localhost resolves to 127.0.0.1, an address of the host or its network` |
| `CONNECT` to an address the proxy was told is the controller (a listener on the host's loopback, standing in for it) | spliced; the guest read its reply |
| The same address on another port, an IP literal, an unlisted name | refused `403` |

Time from the guest kernel's start, three runs each with the same overlay, QEMU 8.2.2 and `-smp 4 -m 4096`:

| | First-boot step starts | Bridge up | First request through it done |
| --- | --- | --- | --- |
| No NIC | 6.00, 5.59, 7.28 | 7.68, 6.68, 9.54 | 7.96, 6.90, 9.89 |
| A NIC (passt) | 7.82, 8.16, 8.68 | 9.86, 10.01, 10.59 | 10.27, 10.35, 11.02 |

The six guests finished and powered off 9 to 12 seconds after QEMU started. These are not the template's real first boot:
reet was not in the guest and nothing was enrolled.

**Found while running it.** These are not in the design.

- **A restarted bridge cannot reuse the channel.** The host's HTTP/2 server keeps its state when the guest process
  ends, so a new bridge's first bytes are a protocol error there and the host closes the socket. In the spike, with
  QEMU's chardev `reconnect=1` and a bridge that retries until a `PING` is answered, the channel came back after the
  second try, 2 seconds after the bridge started; without a retrying bridge the restarted bridge's first request got
  `502`. The design's line "if the channel breaks, the guest bridge reconnects" needs both halves: a host that serves
  each new connection afresh, and a bridge that waits for a `PING`. The built feature gets the first half the other way
  round, with QEMU as the server on the socket and the egress process dialling it every 200 ms, not `reconnect=1`. A
  socketpair end, which section 1 allowed, was not tried.
- **A refused `CONNECT`'s message is not shown by the tools** (question 4). The line in section 7 reaches the person only
  through the proxy's own record, not the agent's output. Plain `http://` and hosts with a key get the body through.
- **HTTP/2 gives the host no absolute URL.** The server sees `:authority` and a path, so a plain request has to be
  rebuilt as `http://<authority><path>` before the policy sees it. Until that was done `apt` got `400`.
- **`sudo` warns `unable to resolve host` in a guest with no resolver** unless the hostname is in `/etc/hosts`. The
  template's fenced first-boot step should add it. The cost in time was not measured.
- **`NO_PROXY=localhost,127.0.0.1,::1`** means a tool in the guest never tunnels to the host's loopback, so the
  controller path is reached by a name or an address that is not loopback.

**Not shown.**

- Enrolment, or reet in the guest at all. There was no controller or enrolment code to use, and this machine's own
  controller is not one to enrol test guests into. The controller path was shown with a stand-in on the host's loopback.
- A fenced guest's whole first boot with reet installed in the template.
- A kept VM started again, a machine agent restart, and the proxy dying while QEMU runs (design: Lifetimes).
- Running QEMU as an ordinary user. It ran as `root` here.
- Memory or CPU use of the proxy, or many VMs at once.
- A guest started without `-nodefaults`, to see which devices QEMU would add.

## On the built feature

None of these has been run. The machine the feature was built on has no KVM. Each is **not run yet: needs a KVM
machine**, to be run as an ordinary user in the `kvm` group, and the result written here. The commands are the ones a
person would run. `scripts/vm-fence-checks.sh NAME [OLD]` runs them, asks for the steps only a person can see,
and writes the results to `docs/research/micro-vm-fence-results.md`.

1. **Not run yet: needs a KVM machine.** A fenced VM starts, enrols, and a terminal opens in it.

   ```sh
   reet agent vm prepare --agent claude
   reet agent vm fence on
   reet agent vm start NAME
   reet agent vm status
   ```

   Expected: the guest enrols, its relay connects through the proxy, and Sessions opens a terminal in it. `status`
   lists NAME as running and the relays from the controller.
2. **Not run yet: needs a KVM machine.** Claude Code and GitHub work with stand-in keys. In the VM:

   ```sh
   claude -p "say hello"
   git clone https://github.com/OWNER/REPO && cd REPO && git push
   gh pr create --fill
   ```

   Expected: each succeeds.
3. **Not run yet: needs a KVM machine.** A restart of the host agent leaves the session working.

   ```sh
   systemctl --user restart reet-agent.service
   ```

   Expected: the session in the VM carries on, and `reet agent vm status` shows it running.
4. **Not run yet: needs a KVM machine.** The egress process and QEMU end together.

   ```sh
   kill "$(pgrep -f 'agent vm egress.*NAME')"
   reet agent vm status
   ```

   Expected: NAME shows as not running and its QEMU is gone: `status` stops it, and so does the agent's report
   within a minute. Then start NAME again and power the guest off from inside it (`sudo poweroff`). Expected: its
   egress process is gone within a second, with nothing run on the host.
5. **Not run yet: needs a KVM machine.** A kept VM made from a template prepared by a reet from before fencing is
   refused, then starts once unfenced. OLD is such a VM, kept, on a machine not yet fenced.

   ```sh
   reet agent vm fence on
   reet agent vm start OLD
   reet agent vm start OLD --unfenced-once
   ```

   Expected: `fence on` says the template predates fencing and makes a new one. The first start is refused with the
   reason and the `--unfenced-once` hint, and the second starts it.
6. **Not run yet: needs a KVM machine.** The real values are in none of the places a guest could leak them.

   ```sh
   # VMDIR is the VMs directory: ~/.reet/vms in the home of the user the agent runs as
   for v in "$REAL_GH_TOKEN" "$REAL_ANTHROPIC_API_KEY"; do
     sudo grep -rF -- "$v" "$VMDIR/NAME"
     journalctl --user -u reet-agent.service | grep -F -- "$v"
   done
   ```

   The VM's directory holds its disk, console log and `egress.log`. Expected: no match anywhere.
7. **Not run yet: needs a KVM machine.** The guest's bridge comes back after a restart. In the guest:

   ```sh
   sudo systemctl restart reet-bridge.service
   ```

   Then in a session, `claude -p "say hello"` and `git push`. Expected: both work again within a few seconds.
8. **Not run yet: needs a KVM machine.** The second port is there at the first boot step. On a fenced start, in the
   guest:

   ```sh
   cat /sys/class/virtio-ports/*/name
   ```

   Expected: `reet.1` is listed by the time take-signins runs, and the guest enrols fenced.
9. **Not run yet: needs a KVM machine.** A fenced boot hands over its sign-ins promptly.

   ```sh
   time reet agent vm start NAME
   ```

   Expected: the sign-ins are handed over in about as long as an unfenced start takes. If it is close to 120 seconds,
   `reet-signins.service` waiting for `network-online.target`, which a guest with no network device never reaches, is
   the cause: drop that ordering when the VM is fenced.
10. **Not run yet: needs a KVM machine.** sudo and apt reach the archive through the proxy. In a fenced VM:

    ```sh
    sudo apt-get update
    sudo apt-get install -y jq
    jq --version
    ```

    Expected: each succeeds, and the VM's `egress.log` has `archive.ubuntu.com` (or the template's mirror under
    `*.archive.ubuntu.com`) and `security.ubuntu.com` with the verdict `splice`, not `refuse`. If the template's mirror
    is another host, it is refused and named there, and `reet agent vm allow add HOST` lets it through.
