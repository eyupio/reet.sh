## PROJECT-VARS-3: microVMs get their project's variables (1 January 2027)

Why. Part 3 of `docs/superpowers/plans/2026-12-31-project-variables.md`: agents and terminals in a microVM. Until now a
microVM was refused for a project with variables.

What changed. The controller names the project, and the variables it lists, whenever it makes or wakes a microVM
(`project-vars-vm-v1`), and sends nothing when it is not sure which project it is. The host reads the values from its own
store under the VMs' lock, just before the boot.
An unfenced microVM is handed the real values in its memory only. A port without a name or value (`reet.2`) tells the
guest that they are coming, so a session waits for them or is refused, and its chats hide them.
A fenced one is handed stand-ins. The proxy on the host puts the real value in, for that variable's sites only, and asks
the variables file again at each request, so a removal also stops the next request on an open connection. A value that
comes back in a response header, also escaped or in base64, is put back to its stand-in; this now covers the machine's
sign-ins too.
`heldBy` lists the microVMs that may still hold a replaced or removed value. Only the host's word that it booted one takes
it off. A session is refused in a microVM that may hold another project's values.
Also: the opened skill's browser test had dates from 2026 and failed from the new year on, on `main` too.

Checked. Each task and the whole had their own review; what was found is summed up in the pull request. The reviews ran the
real boot on QEMU without KVM, with a small guest of their own, for both kinds of microVM. No KVM host, no template made by
`reet agent vm prepare`, and no real outside site was used: that is task 14.

Left. The page (task 12), the guides and the feature's own changelog fragment (13) and the run on a real host (14). What a microVM does
not protect is in `SECURITY.md` and in the design.

To carry on in a new session, start from [project-variables-continuation.md](../project-variables-continuation.md).
