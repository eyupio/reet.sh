# A fence for reet microVMs: no real keys inside, no way out but the host

Date: 2026-12-18. Status: approved by the person on 18 December 2026; revised the same day from the spike's results
(`docs/research/micro-vm-fence-spike.md`), each revision marked **(my call, from the spike)**. Checked by a reviewer reading it as its builder; the four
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
- Subscription logins that renew themselves (OAuth access and renewal token pairs). A long-lived
  `CLAUDE_CODE_OAUTH_TOKEN` is a token like any other and is routed by default; the first KVM run found a machine whose
  only Claude sign-in was one. **(decided)**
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
- A second virtio-serial port, `reet.1`, is added beside `reet.0`. Its host end is a chardev socket with a path in
  the VM's own directory (0700), like `chan.sock`. QEMU owns it as a server (`server=on,wait=off`) and binds it before
  it drops to `nobody`; the VM's proxy process runs as the agent's user, dials it, serves a fresh connection each time
  and dials again every 200 ms. The spike had QEMU dial the proxy's listener instead; that was changed when built. A
  socketpair end is not used: the channel must be able to come back when either side restarts (section 2). **(my call, from the
  spike; direction reversed when built)**
- The guest has no NIC, so its stub resolver has no upstream. DNS carries nothing out and every name is resolved by
  the host. No file is emptied. A tool that resolves names itself fails. **(my call)** The template's fenced
  first boot puts the guest's own hostname in `/etc/hosts`, or `sudo` warns that it cannot resolve it. **(my call,
  from the spike)**
- A machine's fence setting is read at each VM start. A kept VM started again takes the machine's setting at that
  moment, so fencing a machine fences its kept VMs on their next start. **(my call)**
- **Templates and disks made before the fence.** A template records whether it can run fenced (its guest reet has the
  bridge and the certificate step). `fence on` prepares a new template when the current one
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
  - A plain HTTP request (`http://…`): forwarded under the same policy. HTTP/2 carries no absolute URL, so the host
    rebuilds it from `:authority` and the path before the policy sees it. **(my call, from the spike)**
- The channel is the VM's identity. The host knows which VM is on each socket, so no certificate or token is needed
  between guest and host.
- If the channel breaks, open tunnels end and the guest bridge reconnects. The host serves each new connection
  with a fresh HTTP/2 server (the egress process dials the socket QEMU owns, and dials again every 200 ms after a
  break), and the bridge retries until a `PING` is answered before it takes requests. In the
  spike, without both, a restarted bridge's first bytes were a protocol error to the old server and its first request
  got `502`; with both, the channel came back in about 2 seconds. **(my call, from the spike)** The host never reads
  a stream it cannot place.

### 3. The guest bridge

- The guest's reet runs an HTTP proxy on `127.0.0.1:3128` (accepting `CONNECT` and absolute-form requests) and passes
  each to the channel. It starts with the agent, before any session. **(my call)**
- Sessions get, through `HandedEnv`: `HTTPS_PROXY`, `HTTP_PROXY` and `ALL_PROXY` (`http://127.0.0.1:3128`), their
  lower-case forms, `NO_PROXY=localhost,127.0.0.1,::1`, `NODE_USE_ENV_PROXY=1`, and `NODE_EXTRA_CA_CERTS`,
  `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `PIP_CERT`, `CURL_CA_BUNDLE` and `GIT_SSL_CAINFO`, all pointing at the
  system bundle. The template's user environment (systemd user manager) gets the same, so services see them too.
- sudo starts root's environment afresh, so the guest's `/etc/sudoers.d/reet-fence` (0440) keeps every one of those
  names across it, and apt, which reads none of them, is pointed at the bridge by
  `/etc/apt/apt.conf.d/90reet-fence`. Without them `sudo apt-get install` failed inside the guest as a name it could
  not look up, never reaching the proxy, so it was never refused or shown in reet. An unfenced start of the same VM
  removes both. **(decided)**
- `HandedEnv` hands each fake key in place of the real one, under the same name. Everything else about handing stays:
  values in `/run`, read on each call, never on the VM's disk.

### 4. The proxy on the host

In the VM's proxy process, in this order for each stream:

1. **Where is it going?** The name and port from `CONNECT` or the URL. IP literals are allowed only if the machine
   lists that address. **(my call)**
2. **The controller.** The controller's own host and port, taken from the machine's enrolment and never from the
   guest, are spliced without reading and without the allow-list. The guest's private connection uses the same path
   (section 6). That host and port may be on the LAN, a tailnet or this host's own LAN address, and it is dialled
   there, for that host and port only, never another port of it or another name for the address. Whoever answers for
   the controller's name could point it anywhere, so an unspecified address (`0.0.0.0`, `::`), a link-local one
   (`169.254.0.0/16`, which holds the metadata service, and `fe80::/10`) and a multicast one are refused even here.
   Loopback is dialled only when the enrolled controller host is itself a loopback address or `localhost`. Relays on
   the controller's host follow the same rule. A controller on plain
   `http://` is not spliced, and a fenced start is refused with `A fenced VM needs its controller on https.` (the
   one-off unfenced start is still offered). **(decided)**
3. **Allowed?** The host must match the VM's allow-list: the machine's base list, plus the hosts the session's project
   added, plus every host a key is routed to. No match: refuse (section 7).
4. **Resolve and dial** on the host. A name that resolves to a loopback, link-local, private or unique-local address,
   or to any of the host's own addresses, is refused unless the machine lists that exact address or it is the
   controller's own host and port (step 2). This keeps the
   micro VM design's anti-goal (no reaching the host) now that the host dials for the guest. **(my call)**
5. **Read it or not?** If a key is routed to this host, the proxy opens TLS with a certificate from its own authority
   (section 5), swaps fake keys (below), and sends the request on over TLS verified against the host's system roots.
   If no key is routed to it, the stream is spliced byte for byte and never read.

**Limits.** The guest is hostile, so what it can make the proxy hold is bounded. None limits how long a stream lives,
because the agent's own streams and git pushes are long. **(decided)**
- One VM has at most 256 tunnels and requests in flight at once (each `CONNECT`, plain request, and request inside an
  opened connection). One more is refused with 429, `reet: this VM has too many connections open at once.`, and
  logged in `egress.log` like any refusal.
- Each opened HTTP/2 connection takes at most 100 streams at once. The channel takes 16 more than the VM's 256, because
  the guest's bridge waits for a free stream: with less, the connection past the limit would wait silently instead of
  being refused and logged.
- A request's headers may be 64 KiB. An opened connection waits 10 seconds for a request's headers over HTTP/1.1 and
  closes after 5 minutes with nothing in flight. The channel itself has no idle limit: closing it would only make
  the guest's bridge open it again.
- Upstream, a TLS handshake may take 10 seconds, response headers may be 1 MiB (the guest may control the upstream)
  and must start within 10 minutes (a model's answer that is not streamed can take minutes to start).

**Swapping.**
- Fake keys are found by exact match against the VM's set, never by prefix.
- Swapped only where a sign-in goes: the `Authorization` header (a Basic login's base64 is decoded, swapped and
  re-encoded in its own alphabet and padding, which covers git's login that `gh`'s credential helper builds from
  `GH_TOKEN`) and `X-Api-Key`, plus any header or query parameter the key's route names
  (`api.example.com/v1/?header=X-Token&query=key`). No other header, no other query value and never the path.
  **(decided)** A swap anywhere a fake appears let a guest put a real `GH_TOKEN` in a release
  asset's name, label or type on `uploads.github.com`, which GitHub keeps and shows back.
- A fake anywhere else in a request's headers, query or path, plain or in a base64 token, refuses the request with 403
  (`reet: the key <NAME> may only be sent to <host> where a sign-in goes.`), and it is never sent. So does a fake in a
  query parameter's name, or in a value that does not parse cleanly.
- Bodies are not searched. **(my call)**
- A fake key in a request to a host its key is not routed to: the request is refused with 403 and never sent.
- Response headers, informational (1xx) responses' headers and trailers are searched for the real values of keys
  swapped into that request and put back to the fake: as they are, percent-escaped by the usual rules, also more than once (a
  query value in `Location`), and in base64 of either alphabet, padded or not, also escaped (a Basic login). A value that a
  site encodes in another way (hexadecimal, JSON escapes, a hash, base64 of the escaped value) is not found, nor one in a
  header's name. Bodies are not searched; this is a stated limit, and why a `TRACE` or `TRACK` request that carries a key is
  refused. **(my call)**
- HTTP/1.1 and HTTP/2 are spoken on both legs where the guest and upstream offer them. WebSocket upgrades on a host
  with a key are swapped at the handshake and then spliced.

**Fake keys.**
- Minted by the host agent per VM from `crypto/rand`, and handed to the VM and its proxy process. Because the proxy
  process lives as long as the VM, a running session's fake keys stay good across agent restarts.
- A kept VM keeps its fakes across restarts, so a login it saved (`gh auth login`, a git credential store) still
  works. Each fenced start records the fakes it handed, by key name, in the VM's own record (`vm.json`, 0600, beside
  its disk); fakes are not secret, and no real value is ever written there. The next start hands the recorded fake
  for the same name, and makes a new one only for a name it has none for. If the real key has changed, the same
  fake stands in for the new one, unless it now equals or copies 8 bytes of it. An unfenced start in between keeps
  the record's fakes. **(decided)**
- Shape: one rule for every key, with no table of known formats. The fake keeps the real value's vendor tag: within
  its prefix up to and including its last `-` or `_` in the first 16 characters, the words from the start that look
  like a tag, each with its separator (`sk-ant-usr-`, `sk-ant-api03-`, `gho_`, `github_pat_`). A tag word is 1 to 10
  letters of one case, maybe followed by up to two digits; the first word that is not (mixed case, digits among
  letters, or digits alone) ends the tag. Random characters that happen to read as a tag word just before a
  separator in the first 16 characters (`sk-ant-api03-ab-…`) are still kept; that is the limit of a rule with no
  table. The rest is
  random in the real value's alphabet, at the real value's length. At least 64 random bits, and never 8 or more bytes
  of the real value after the prefix. The spike's real Anthropic key began `sk-ant-usr-`, not the `sk-ant-api03-` a
  table would have assumed, and Claude Code did not check the shape. **(my call, from the spike)**
- **A value that is not a secret** is handed as it is, unswapped: `reet agent vm signin set NAME --plain`.
  `ANTHROPIC_CUSTOM_HEADERS`, which carries the `anthropic-workspace-id` header a workspace-scoped key needs, is plain
  by default. The spike showed the key alone is refused (`400`) until that header is sent; with it in the guest's
  environment, Claude Code answered. The proxy adds no headers of its own. **(my call, from the spike)**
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
  controller. It takes them from the controller's address in the machine's enrolment, never from the guest. At most 8
  are used. A relay that resolves to an address of the host or its network is used only on the controller's own host
  (step 2's rule); any other such relay, and any past the eighth, is left out with a line in the VM's `egress.log`
  naming it. `reet agent vm status` lists the relays of the last fenced start. **(decided)** Direct
  UDP is given up in a fenced VM; it always uses the relay. **(my call)** Whether proxy support is linked for every
  reet or switched on only in a fenced guest is left to the builder; the research note gives the trade-off.
- **reet's own updates.** A fenced guest does not update itself. Its reet is the template's, which is the host's own
  build (micro VM design), and follows the host when the template is prepared again. **(my call)**

### 7. Refusals and Waiting for you

- A refused `CONNECT` or request gets an immediate 403 with a one-line plain-text body. For example:
  `reet: pypi.example.org is not allowed for this VM. It is waiting for you in reet.`
  A refused key route says the key's name and the host, never the key.
- **Tools do not show that line for a refused `CONNECT`.** In the spike, curl, git, npm, pip and go each printed only
  their own `403` (`CONNECT tunnel failed, response 403`, `Forbidden`). Plain `http://` and hosts with a key show the
  body. So the person learns of a refusal from reet (Waiting for you, and the session's Details), not from the
  agent's output. **(my call, from the spike)**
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
  - **Ignore** hides that host for every repository on the account, until it is taken off the account's ignored
    list (Account settings). Some hosts are noise everywhere: in the spike Claude Code asked for `downloads.claude.ai`
    and a telemetry host on every run, was refused and carried on with no delay. Asking about them once per
    repository would fill Waiting for you. **(my call, from the spike)**
- The request that was refused is not held or replayed. The agent retries, as it would after any network error.
  A refused agent API host is the exception that hurts: in the spike, Claude Code with its API host refused retried
  silently until its 120-second timeout. The base list includes the agent's API host for that reason.

### 8. Rules and who sets them

On the machine, beside the sign-in commands (`reet agent vm …`):

| Command | What it does |
| --- | --- |
| `reet agent vm fence on` / `off` / `status` | Fence this machine's VMs from their next start |
| `reet agent vm signin set NAME --to HOST[,HOST…]` | A key and the hosts it may be used on (value asked for, hidden) |
| `reet agent vm signin set NAME --plain` | A value that is not a secret, handed unswapped (section 4) |
| `reet agent vm allow add HOST` / `remove HOST` / `list` | The machine's base allow-list (hosts with no key) |
| `reet agent vm allow --project-cap N` | How many hosts a project may add (default 20) **(my call)** |

- **Hosts:** a name, `*.name` (any name below it) or an IP address. A project may add only names and `*.name`, with
  at least two labels after the `*`, and never `*` alone. The machine may set `*` alone, which means unfenced for that
  rule, and `status` says so. **(my call)**
- **Key routes:** a host may carry `:port` and a path prefix (`api.github.com/repos/`). Port 443 when left out.
  **(my call)** After `?`, `header=NAME` and `query=NAME` (joined by `&`) name more places the key is swapped
  (section 4).
- **Known keys** get default routes when `--to` is left out, and `set` prints them. **(my call)**
  - `ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN`: `api.anthropic.com`.
  - `GH_TOKEN`: `github.com`, `api.github.com`, `uploads.github.com`.
  - Any other name needs `--to`.
- **The base list a new fenced machine starts with** is the agent provider's API and the GitHub hosts above, plus
  `codeload.github.com`, `objects.githubusercontent.com`, `raw.githubusercontent.com`, `registry.npmjs.org`,
  `pypi.org`, `files.pythonhosted.org`, `proxy.golang.org`, `sum.golang.org`, `crates.io`, `index.crates.io` and
  `static.crates.io` (cargo's index and downloads), and `archive.ubuntu.com`, `*.archive.ubuntu.com` and
  `security.ubuntu.com` (apt). `allow list` shows it and `remove` takes any of it out. A machine fenced before these
  were added keeps its own list. **(my call)**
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

Run on 18 December 2026 and recorded in `docs/research/micro-vm-fence-spike.md`. Question 1 was answered without a
VM, and questions 2 to 5 in a KVM guest with no NIC, using a throwaway prototype of sections 2 to 4:

- Claude Code answered with a fake key.
- `git` and `gh` cloned, pushed and opened a pull request with a fake token.
- `npm`, `pip` and `go` installed, spliced unread.
- With the bridge stopped, nothing left the guest.
- No real value was found on the guest's disk, its console or the proxy's log.

What it found is folded into sections 1, 2, 4 and 7, marked **(my call, from the spike)**. What it did not show
becomes the plan's first checks, on the built feature:

1. A guest with reet in it enrolling and reaching its controller and relay through the host's proxy.
2. QEMU and the proxy run as the ordinary user. The spike ran as `root`.
3. A kept VM started again, a machine agent restart, and the proxy dying while QEMU runs (the Lifetimes tests below).

## Testing

- **The proxy:** unit tests over `net.Pipe`, with no VM.
  - Allow, refuse, splice and open, per section 4.
  - Swap in `Authorization`, `X-Api-Key`, a route's named headers and query values, and base64; a fake anywhere else
    refused.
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
