# A fence for reet microVMs: no real keys inside, no way out but the host

Date: 2026-12-18. Status: approved by the person on 18 December 2026. Checked by a reviewer reading it as its builder; the four
questions that raised are answered in it (sections 1, 2, 7 and 10).

Lines marked **(decided)** are the person's choices, made on 18 December 2026. Lines marked **(my call)** are the
author's proposals and can be changed without reopening the design.

This picks up the two "possible later levels" the micro VM design left out of scope
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, Non-goals): limiting a VM's outbound network, and
keeping credentials out of it.

## Intent

A reet microVM keeps an agent away from its host's files, but not away from the internet or from the keys it was
handed. Today the machine sends every sign-in into the guest as its real value over the `reet.0` channel; the guest
keeps them in `/run/reet/signins.json` and every session gets them as environment (`internal/vmhost/signins.go`,
`internal/terminalhost/handed_signins.go`). The guest's network is `passt` with no outbound rule
(`internal/vmhost/host_linux.go`, `boot`). So an agent that is misled by what it reads (a README, an issue, a web
page) can copy `ANTHROPIC_API_KEY` or `GH_TOKEN` to any host on the internet, and so can anything it installs.

The person wants unattended YOLO work in a VM to be safe even when the agent is turned against them: the agent may
still use a key where the owner allowed it, but it can never take the key away, and it can reach only the hosts the
owner allowed.

## Goals

- A fenced VM has no network device. Its only way out is a channel to the machine's own reet agent, which runs the
  proxy. Anything in the guest, root included, that ignores the proxy reaches nothing. **(decided)**
- The guest never holds a real key. It holds a fake one in the same shape, which the host swaps for the real one on
  the hosts the owner routed that key to, and nowhere else. **(decided)**
- Keys, the hosts each key may be used on, and the machine's base allow-list are set only by a command on the machine,
  as sign-ins are today. A project in reet may add hosts that carry no key, up to a cap the machine sets. A
  hijacked controller cannot route a key anywhere new. **(decided)**
- New VM set-ups are fenced. A machine already running VMs keeps unfenced VMs until its owner fences it there, and its
  Machines card says it is unfenced. **(decided)**
- A request to a host that is not allowed is refused at once with a clear error, and the host appears on Home's
  **Waiting for you** with **Allow for this project** and **Ignore**. Allowing adds a host with no key, within the
  machine's cap, and reaches running VMs of that project without a restart. **(decided)**
- Everything that works in a VM today works in a fenced one: the agent, `git` and `gh` against GitHub, package
  installs from the usual registries, the controller connection, terminal, chat, Changes, Files and GitHub views.

## Non-goals

- Reading request bodies, WebSocket messages, GraphQL operations or MCP tool calls to limit what a key may do on a
  host it is routed to. Routes are host and port, plus an optional method and path prefix. **(my call)**
- Rules per key finer than the machine: every VM on a machine gets the same key routes.
- Asking for a new key from inside a VM. Keys still come only from the machine's owner.
- Subscription logins (OAuth access and renewal tokens) for agents. API keys and tokens only, as today.
- Fencing sessions that do not run in a VM.
- Controllers reachable only on the host's loopback. The rule in the micro VM design stands, even though the host now
  relays the controller connection and could reach one. **(my call)**
- macOS and Windows hosts.

## Anti-goals (a failure even if it works)

- A fenced VM that can reach any host or address without passing the host's proxy: a second NIC, IPv6, DNS, a
  forgotten QEMU device, the host's loopback.
- A real key in the guest, in its memory, disk, environment, logs or crash output, or in anything reet sends to the
  controller.
- The controller able to widen where a key goes, or to add hosts beyond the machine's cap.
- A refused request that hangs. Refusals are immediate, and say what to do.
- The proxy opening TLS for a host no key is routed to. Traffic that cannot carry a real key is not read.
- A start that silently runs unfenced when the machine is fenced.

## Constraints

- The machine agent is an ordinary user's process (micro VM design, Anti-goals). The proxy is the same user's `reet`,
  and nothing needs root on the host.
- Running VMs outlive the machine agent: QEMU and `passt` are started detached, and the agent updates itself. The
  proxy must outlive it too, and must serve a VM started with `reet agent vm start` from a terminal.
- No new Go dependency. `golang.org/x/net` (HTTP/2) and the standard library cover the channel, the proxy, TLS and
  certificates.
- `AGENTS.md`: every `REET_*` setting added goes in the backup checklist, `serverEnv` and compose. This design adds
  none on the server; machine settings live in the machine's enrolment, beside sign-ins.
- Copy follows `docs/voice-and-copy.md`: British spelling, no em dashes in UI copy, product marks.
- Code, docs and commits do not name the product whose design was studied for this.

## Approaches

Three ways were weighed. The person chose A.

**A. No NIC; the proxy runs in the host's reet agent (chosen).** A fenced VM boots with no `-netdev` and no `passt`.
A second virtio-serial port carries HTTP/2 to the host agent, which runs the proxy. The guest's reet listens on
loopback and turns each connection into one HTTP/2 stream. Fails closed: the guest kernel has nowhere else to send a
packet. Most work, and the controller connection has to be carried over the channel.

**B. Keep `passt`; send only key-carrying traffic through a host proxy.** Fake keys plus the proxy, with everything
else open. Ends key theft but not outbound limits. About half the work; a possible first step of A.

**C. Keep `passt`; filter it on the host by address** (nftables around `passt` in a namespace). Limits by IP, which
breaks on CDNs, needs B's proxy for keys anyway, and adds a namespace the agent's user must be able to make. Weakest
result for the most moving parts.

A studied open source design runs its proxy inside a pool VM and fences each sandbox with a container network; its
pool VM's own outbound network is open. reet runs one VM per session with the agent in full control of it, so only a
fence the guest cannot touch holds, which is why A puts the proxy on the host.

## Design

### 1. The fenced VM

- `boot` starts no `passt` and gives QEMU no network device when the machine is fenced. QEMU is started with
  `-nodefaults` so no default NIC appears. **(my call)** A test reads the QEMU argument list and fails on any
  `-netdev`, `-nic` or `-net`.
- A second virtio-serial port, `reet.1`, is added beside `reet.0`. Its host end is a chardev socket in the VM's own
  directory (0700), like `chan.sock`, or a socketpair end as `passt` gets today. Only the machine agent holds it.
  **(my call)**
- The guest has no resolver: the template's `/etc/resolv.conf` names none when fenced. Every name is resolved by the
  host. A tool that resolves names itself fails, and DNS carries nothing out. **(my call)**
- A machine's fence setting is read at each VM start. A kept VM started again takes the machine's setting at that
  moment, so fencing a machine fences its kept VMs on their next start. **(my call)**
- **Templates and disks made before the fence.** A template records whether it can run fenced (its guest reet has the
  bridge, the certificate step and the empty resolver). `fence on` prepares a new template when the current one
  cannot. A kept VM's disk carries the mark of the template it was made from. **(my call)**
- **A kept VM that cannot run fenced** is refused on a fenced machine, with the reason, and offered **Start it
  unfenced once** so its work can be pushed. That start has the open network and real keys of today. The session and
  the machine card say **Unfenced** for as long as it runs, and when it ends the VM is offered for destroying, or kept
  and still refused on the next fenced start. **(decided)**

### 2. The channel

- **The host side is a proxy process per VM**: the same `reet` binary, started detached beside QEMU at each VM start
  and ended with it, as `passt` is today, and recorded in the VM's record with its PID. It outlives an agent restart
  or update, and serves a VM started from a terminal the same way. The agent hands it the real keys, the fake keys
  and the rules over a pipe at start, never on disk, and later changes (project hosts) over a private control socket
  in the VM's directory. If it dies, QEMU is stopped, as when `passt` dies. **(my call)**
- It serves HTTP/2 without TLS (`golang.org/x/net/http2`, `Server.ServeConn`) on the host end of `reet.1`.
  The guest is the client. Each guest connection is one stream; HTTP/2 does the multiplexing, flow control and
  cancelling. **(my call)**
- Two kinds of stream:
  - `CONNECT host:port`: a tunnel. The host decides per the policy (section 4) whether to splice it, open it, or
    refuse it.
  - A plain HTTP request in absolute form (`http://…`): forwarded under the same policy.
- The channel is the VM's identity. The host knows which VM is on each socket, so no certificate or token is needed
  between guest and host.
- If the channel breaks, the guest bridge reconnects; open tunnels end. The host never reads a stream it cannot place.

### 3. The guest bridge

- The guest's reet runs an HTTP proxy on `127.0.0.1:3128` (accepting `CONNECT` and absolute-form requests) and passes
  each to the channel. It starts with the agent, before any session. **(my call)**
- Sessions get, through `HandedEnv`: `HTTPS_PROXY`, `HTTP_PROXY` and `ALL_PROXY` (`http://127.0.0.1:3128`), their
  lower-case forms, `NO_PROXY=localhost,127.0.0.1,::1`, `NODE_USE_ENV_PROXY=1`, and `NODE_EXTRA_CA_CERTS`,
  `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `PIP_CERT`, `CURL_CA_BUNDLE` and `GIT_SSL_CAINFO`, all pointing at the
  system bundle. The template's user environment (systemd user manager) gets the same, so services see them too.
- `HandedEnv` hands each fake key in place of the real one, under the same name. Everything else about handing stays:
  values in `/run`, read on each call, never on the VM's disk.

### 4. The proxy on the host

In the VM's proxy process, in this order for each stream:

1. **Where is it going?** The name and port from `CONNECT` or the URL. IP literals are allowed only if the machine
   lists that address. **(my call)**
2. **The controller.** The controller's own host and port, taken from the machine's enrolment and never from the
   guest, are spliced without reading and without the allow-list. The guest's private connection uses the same path
   (section 6).
3. **Allowed?** The host must match the VM's allow-list: the machine's base list, plus the hosts the session's project
   added, plus every host a key is routed to. No match: refuse (section 7).
4. **Resolve and dial** on the host. A name that resolves to a loopback, link-local, private or unique-local address,
   or to any of the host's own addresses, is refused unless the machine lists that exact address. This keeps the
   micro VM design's anti-goal (no reaching the host) now that the host dials for the guest. **(my call)**
5. **Read it or not?** If a key is routed to this host, the proxy opens TLS with a certificate from its own authority
   (section 5), swaps fake keys (below), and sends the request on over TLS verified against the host's system roots.
   If no key is routed to it, the stream is spliced byte for byte and never read.

**Swapping.**
- Fake keys are found by exact match against the VM's set, never by prefix.
- Searched: every request header value except `Connection` and `Upgrade`, every query value, and every base64 token in
  a header value, decoded and re-encoded in its own alphabet and padding. That covers git's Basic login, which `gh`'s
  credential helper builds from `GH_TOKEN`.
- Bodies are not searched. **(my call)**
- A fake key in a request to a host its key is not routed to: the request is refused with 403 and never sent.
- A fake key in a query parameter's name, or in a value that does not parse cleanly: refused.
- Response headers are searched for the real values of keys swapped into that request and put back to the fake. Bodies
  are not; this is a stated limit. **(my call)**
- HTTP/1.1 and HTTP/2 are spoken on both legs where the guest and upstream offer them. WebSocket upgrades on a host
  with a key are swapped at the handshake and then spliced.

**Fake keys.**
- Minted by the host agent per VM, at each start, from `crypto/rand`, and handed to the VM and its proxy process.
  Kept in memory only. Because the proxy process lives as long as the VM, a running session's fake keys stay good
  across agent restarts. A kept VM started again gets new ones. **(my call)**
- Shape: a known prefix keeps its format. `ANTHROPIC_API_KEY` becomes `sk-ant-api03-` plus 95 base64url characters;
  `GH_TOKEN` keeps whichever of `ghp_`, `gho_`, `ghs_` or `github_pat_` the real one has, then random characters of
  the same set and length. Any other key keeps its prefix up to the first `-` or `_` and the rest is random in the
  real value's alphabet and length. At least 64 random bits, and never 8 or more bytes of the real value after the
  prefix. **(my call)**
- The real values never leave the machine's private enrolment file, the agent's memory and the proxy process's
  memory.

### 5. The proxy's certificate authority

- One per machine, made by the host agent the first time a fenced VM starts. ECDSA P-256, valid one year, kept beside
  the sign-ins in the machine's private enrolment (0600). A new one is made 30 days before expiry and both are handed
  until the old one expires. **(my call)**
- Leaf certificates are made per host on demand, valid 24 hours, cached in memory.
- The authority's certificate (never its key) goes to the guest over `reet.0` at start, with the fake keys. The
  template's root unit that writes the handed file also adds it to the system store
  (`/usr/local/share/ca-certificates`, `update-ca-certificates`). **(my call)**
- `reet agent vm status` shows the authority's fingerprint and expiry.

### 6. The guest's own connections

- **Controller.** The guest's reet reaches its controller over the channel through the controller path (section 4,
  step 2): HTTPS to the controller's public address, unread.
- **Private connection.** The guest's private connection (`internal/privateconn`, Tailcat) reaches its relay through
  the bridge with a `CONNECT` to the relay's host on 443. Spike question 1 showed this works once reet links
  Tailscale's proxy support, which it does not today (`docs/research/micro-vm-fence-spike.md`). The guest's reet sets
  `HTTPS_PROXY` to its own bridge for its own process. The host's proxy splices the relay's hosts unread, like the
  controller. It takes them from the controller's address in the machine's enrolment, never from the guest. Direct
  UDP is given up in a fenced VM; it always uses the relay. **(my call)** Whether proxy support is linked for every
  reet or switched on only in a fenced guest is left to the builder; the research note gives the trade-off.
- **reet's own updates.** A fenced guest does not update itself. Its reet is the template's, which is the host's own
  build (micro VM design), and follows the host when the template is prepared again. **(my call)**

### 7. Refusals and Waiting for you

- A refused `CONNECT` or request gets an immediate 403 with a one-line plain-text body. For example:
  `reet: pypi.example.org is not allowed for this VM. It is waiting for you in reet.`
  A refused key route says the key's name and the host, never the key.
- **A project here is the session's GitHub repository** (`owner/name`). Every VM session clones one, so hosts added
  for it follow the work to every fresh VM and every machine. **(my call)**
- The host agent reports each refused host to the controller once per VM and host, with the session, repository,
  host, port, how many times, and the first and last time. Repeats only update the count.
- The controller puts it on Home's **Waiting for you**, oldest first like the rest:
  `pypi.example.org · wanted by <session> on <machine>`, with **Allow for this project** and **Ignore**.
  - **Allow for this project** adds the host to the repository's extra hosts and pushes the new list to every
    running fenced VM of that repository on every machine. Each VM's proxy applies it at once, with no restart. A
    host beyond the machine's cap is refused by the machine, and the card says so and names the command that raises
    the cap.
  - **Ignore** hides that host for that project until a session asks again after 7 days. **(my call)**
- The request that was refused is not held or replayed. The agent retries, as it would after any network error.

### 8. Rules and who sets them

On the machine, beside the sign-in commands (`reet agent vm …`):

| Command | What it does |
| --- | --- |
| `reet agent vm fence on` / `off` / `status` | Fence this machine's VMs from their next start |
| `reet agent vm signin set NAME --to HOST[,HOST…]` | A key and the hosts it may be used on (value asked for, hidden) |
| `reet agent vm allow add HOST` / `remove HOST` / `list` | The machine's base allow-list (hosts with no key) |
| `reet agent vm allow --project-cap N` | How many hosts a project may add (default 20) **(my call)** |

- **Hosts:** a name, `*.name` (any name below it) or an IP address. A project may add only names and `*.name`, with
  at least two labels after the `*`, and never `*` alone. The machine may set `*` alone, which means unfenced for that
  rule, and `status` says so. **(my call)**
- **Key routes:** a host may carry `:port` and a path prefix (`api.github.com/repos/`). Port 443 when left out.
  **(my call)**
- **Known keys** get default routes when `--to` is left out, and `set` prints them. **(my call)**
  - `ANTHROPIC_API_KEY`: `api.anthropic.com`.
  - `GH_TOKEN`: `github.com`, `api.github.com`, `uploads.github.com`.
  - Any other name needs `--to`.
- **The base list a new fenced machine starts with** is the agent provider's API and the GitHub hosts above, plus
  `codeload.github.com`, `objects.githubusercontent.com`, `raw.githubusercontent.com`, `registry.npmjs.org`,
  `pypi.org`, `files.pythonhosted.org`, `proxy.golang.org`, `sum.golang.org` and `crates.io`. `allow list` shows it
  and `remove` takes any of it out. **(my call)**
- **Project hosts** are kept on the controller per repository, sent with each VM start, and pushed to running VMs
  when they change. A VM started from a terminal has none, only the machine's list.
  The machine accepts up to its cap and refuses the rest. They never carry a key and are never read. While the
  machine is locked (`reet agent lock`), pushed changes are refused like anything else the controller starts.
- **Sign-ins set before this change** have no `--to`. On a known key they take the defaults. On any other key, `fence
  on` stops and asks for its hosts, so a fenced machine never has a key with no route. **(my call)**

### 9. What the person sees

- **Machines card:** **VMs fenced**, **VMs unfenced** with **How to fence**, or the existing states. A machine whose
  base list contains `*` says **VMs fenced, all hosts allowed**.
- **A session in a VM** shows **Fenced** beside the VM mark, the way YOLO is shown, and its Details list the hosts its
  project added.
- **`reet agent vm setup`** gains a step after sign-ins: **Fence VMs**, yes by default on a new set-up. On a machine
  with VMs already set up it asks, and no is the default. **(decided)** Each existing sign-in without a route is asked
  for its hosts there.
- **Project settings** list the project's added hosts, with **Remove**.

### 10. Spike before the plan

Each of these is checked on a real KVM machine before the plan is written, in `docs/research/micro-vm-fence-spike.md`,
and the findings come back to the person the way the micro VM spike's did. The plan for sections 6 and 4's key handing
waits for findings 1 and 2. The spike is the first piece of work after approval. **(my call)**

1. The guest's private connection through the bridge. This settles section 6, and it is the largest unknown.
2. Claude Code signed in with a fake API key through the proxy, including the extra header the micro VM spike found
   the service needs beside the key.
3. `git clone`, `git push` and `gh pr create` with a fake `GH_TOKEN` (git's Basic login swapped through base64).
4. `npm install`, `pip install` and `go mod download` through the proxy with no key routed (spliced, unread).
5. A guest started with no NIC still boots, installs and enrols in the template's first-boot time, and nothing in the
   guest can reach any host when the bridge is stopped.

## Testing

- **The proxy:** unit tests over `net.Pipe`, with no VM.
  - Allow, refuse, splice and open, per section 4.
  - Swap in headers, query values and base64.
  - Refusal of a fake key sent to the wrong host.
  - Response headers put back to the fake.
  - The private-address refusal.
  - Fake key shapes and their random bits.
- **The channel:** guest bridge and host server joined by a pipe: many streams at once, cancelling, a broken channel.
- **`boot`:** the QEMU argument test (no network device when fenced), and `passt` not started.
- **Lifetimes:** a fenced VM keeps its controller link and a working fake key across a machine agent restart; its
  proxy process ends with QEMU, and QEMU is stopped if the proxy dies.
- **Old kept VMs:** a disk without the fenced mark is refused on a fenced machine, and the one-off unfenced start is
  marked on the session.
- **A real key in a log or error:** a test runs a refused, a swapped and a failed request with a known real value and
  searches every log and error for it.
- **The end-to-end run** is the spike's list, done again on the built feature.

## What this does not defend against

Written into `docs/reet-microvms.md` and `SECURITY.md` when it ships:

- **Use of a key where it is routed.** An agent with a fake `GH_TOKEN` routed to GitHub can still do anything that
  token can do on GitHub. Keep the token's own scopes small.
- **Data carried out through an allowed host.** A gist, an issue, a package publish. The allow-list limits where, not
  what.
- **A real value echoed in a response body** by an upstream service.
- **A compromised host or machine agent.** It holds the real keys.
- **Spliced hosts.** Traffic to hosts with no key is not read.

## Left to the builder

- **Package layout.** A `vmegress` package beside `vmhost` is suggested.
- **The guest bridge's port**, if 3128 clashes with the template.
- **Leaf certificate key type and cache size.**
- **Exact copy.** It follows `docs/voice-and-copy.md`, with the sentences above as a guide.
- **How the controller stores project hosts and Ignore,** and the migration.
- **How the refused-host report travels to the controller** (an existing machine report, or a new kind).
