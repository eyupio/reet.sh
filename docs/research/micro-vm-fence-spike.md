# Fenced micro VM spike: what was run

18 December 2026. This is the record of the spike in section 10 of
[the fence design](../superpowers/specs/2026-12-18-micro-vm-fence-design.md). Questions are added as they are run.

| Question | State |
| --- | --- |
| 1. The guest's private connection through the bridge | Answered, without a VM (below) |
| 2. Claude Code with a fake API key through the proxy | Not run: needs a machine with KVM |
| 3. `git` and `gh` with a fake `GH_TOKEN` | Not run: needs a machine with KVM |
| 4. Package installs through the proxy, spliced | Not run: needs a machine with KVM |
| 5. A guest with no NIC boots, enrols, and reaches nothing without the bridge | Not run: needs a machine with KVM |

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
