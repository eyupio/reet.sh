## VM-FENCE-SPEC-1: a design for fenced microVMs, with no real keys inside and no way out but the host (18 December 2026)

Why. A reet microVM keeps an agent away from its host's files but not from the internet or from the real keys it is
handed, so a misled agent can copy `ANTHROPIC_API_KEY` or `GH_TOKEN` anywhere. The person asked for a design that
closes both, after studying how one open source harness runtime keeps secrets out of its sandboxes.

What changed. Only a design document:
`docs/superpowers/specs/2026-12-18-micro-vm-fence-design.md`. No code, no behaviour change, so no changelog fragment.

- A fenced VM has no network device. Its only way out is a second virtio-serial port carrying HTTP/2 to a proxy
  process per VM on the host.
- The proxy swaps fake keys for real ones only on the hosts each key is routed to. It enforces the allow-list, and it
  refuses private addresses and the host's own.
- Keys and their routes are set on the machine only. Projects (GitHub repositories) may add hosts that carry no key,
  up to a cap.
- A refused host goes to Home's Waiting for you.
- New set-ups are fenced. Existing machines are asked.
- Old kept VMs are refused, and offered a marked one-off unfenced start.

The person's choices are marked (decided); the author's are marked (my call).

Checked. A reviewer read the spec as its builder. Their four questions are answered in it: proxy lifetime across
agent restarts, what "project" means, kept VMs made before the fence, and spike timing.

Not checked. Nothing was run on a KVM machine. The spike in the spec's section 10 comes before any plan. Its first
question, whether the guest's private connection (Tailcat) can go through the channel, is the largest unknown.

Spike question 1 (same day). The guest's private connection reaches its relay through a plain HTTP CONNECT proxy, once
reet links Tailscale's proxy support (`tailscale.com/feature/useproxy`), which it does not today. It was shown with a
throwaway test, since removed, and is recorded in `docs/research/micro-vm-fence-spike.md`. Section 6 of the spec now
says how. Questions 2 to 5 need a machine with KVM and have not been run.

Spike results taken back into the spec (same day). These come from questions 2 to 5 (VM-FENCE-SPIKE-1). Each change is
marked "(my call, from the spike)".

- The channel's chardev has a path and `reconnect=1`. A bridge waits for a `PING` before it takes requests, and the
  host serves each connection afresh.
- A plain request's URL is rebuilt from `:authority`.
- The template's first boot puts the guest's hostname in `/etc/hosts`.
- Fake keys follow one shape rule taken from the real value, with no table: the real Anthropic key began `sk-ant-usr-`.
- `signin set --plain` hands values that are not secrets, such as `ANTHROPIC_CUSTOM_HEADERS` with its workspace id,
  unswapped.
- Tools do not show a refused `CONNECT`'s message, so reet's own pages carry it.
- Ignore applies to every repository on the account, since some hosts (Claude Code's download and telemetry hosts)
  are noise everywhere.

Plan and first code (same day). `docs/superpowers/plans/2026-12-18-micro-vm-fence.md` plans the machine side in 13
tasks. The first three are in a new package, `internal/vmegress`, that nothing calls yet, so no behaviour changes and
there is no changelog fragment:

- `Fake` makes a fake key in the real key's shape: same prefix, alphabet and length, at least 64 random bits, and
  never 8 bytes of the real value after the prefix.
- `Rules.Decide` says whether a host may be reached and whether its TLS is opened, with host spelling (case,
  trailing dot, port, IDN) normalised once. `BaseList` and `DefaultRoutes` hold the spec's defaults.
- `Swap` puts real keys in a request's headers, query values and base64 (git's Basic login) only on the hosts and
  paths each key is routed to, and refuses the whole request otherwise. `Unswap` puts fakes back in response headers.

Checked. Each task had its own review. Review of `Swap` found a path route could be escaped with `..` or `%2e%2e`,
and that a host that did not parse fell through to matching. Both now refuse, with tests.
The pull request's automated review found that `Decide` refused a host a key is routed to unless `Allow` also
listed it, and that a project could allow an IP address. Both now follow the spec (sections 4 and 8), with tests.

Not checked. Request bodies are not swapped yet. Tasks 4 to 13 follow on a new pull request, and the KVM checks in
Task 13 need a machine with KVM.
