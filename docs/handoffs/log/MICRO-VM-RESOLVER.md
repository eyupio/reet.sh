## MICRO-VM-RESOLVER: guests of a host with only a loopback resolver get name servers (15 December 2026)

### What changed, and why

[MACHINE-SKILLS-5-RESTORE](MACHINE-SKILLS-5-RESTORE.md) found that a VM host whose `/etc/resolv.conf` lists only a
loopback stub (systemd-resolved's `127.0.0.53`, the usual Ubuntu set-up) could not build a template. passt runs with
`--no-map-gw`, so a guest cannot reach its host's loopback, passt had no name server to hand it, `apt-get update`
fetched nothing and still exited 0, and the build stopped at "installing tmux git gh curl ca-certificates".

- `guestDNS` in `internal/vmhost/check.go` reads `/etc/resolv.conf`. If any name server there is off the loopback,
  nothing changes and passt chooses as before. If not, it reads `/run/systemd/resolve/resolv.conf`, the list behind
  the stub, and `boot` passes each address that is off the loopback to passt with `-D`. This covers the template
  build and every VM start.
- `Check` (so `reet agent vm status`, `on`, `prepare` and `start`) now says when neither file gives a guest a name
  server, instead of the build failing later.
- `--no-map-gw` stays. A guest still has no path to its host; it is told about servers that are elsewhere.

### Checked

- `TestAGuestGetsNameServersItCanReach`: a reachable server left to passt, a stub giving way to what is behind it
  (zone suffix kept off, loopback dropped), a stub with nothing behind it, no list, and the `Check` message.
- `go vet` and the full suites of `internal/vmhost` and `internal/scan`.
- `-D` is passt's documented option (read from `passt --help`, package 0.0~git20240220).
- On a real KVM runner (run [49514990120](https://github.com/eyupio/reet.sh/actions/runs/49514990120), build
  `pilot-9d04bb1b0669`) with the lab's earlier workaround taken out: `/etc/resolv.conf` held only `127.0.0.53`, the
  list behind it held `10.0.0.2`, passt ran as `-f -F 3 --no-map-gw -D 10.0.0.2`, the template built, and the whole
  native VM lane and the standalone lane passed again. The same lane failed at the template on this kind of host
  before the change. The temporary workflow and `lab/pilot` were brought back for that run only (commit `9d04bb1`).

### Not checked, and limits

- A host using a loopback resolver that is not systemd-resolved (dnsmasq, a local unbound) has nothing in
  `/run/systemd/resolve`; it gets the `Check` message and must add a name server by hand.
- Names only the host's stub can answer (split DNS, a VPN's resolver bound to loopback) still do not resolve in a
  guest. Forwarding to the stub would open a path from guest to host and was decided against.
- The list is read when a VM starts. A host that changes network while a VM runs keeps the old list in that VM
  until its next start.
