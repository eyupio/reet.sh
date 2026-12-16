## MICRO-VM-29: The trust model says what a reet microVM does not protect (16 December 2026)

Why. The design held back any blanket security wording for the name "reet microVM" until the trust model said what it
does and does not cover. The VM features have shipped, so the text is now written. Docs only, no plan file.

What changed. `SECURITY.md`, trust model: a **reet microVMs** paragraph before "What a relay can see". It says the
owner switches it on locally (the controller cannot), that VM only is not a wall against the controller, what a VM
gives (its own disk, no sight of the user's home), what it does not protect (the sign-ins it was handed and an open
network, the owner's local network, private skills and the controller address, the template, the hypervisor and host
kernel), how sign-ins travel, and that nothing was tested against a hostile guest.

Rulings.

- No changelog fragment: nothing a person running reet would notice.
- The wording claims containment of a misbehaving agent only; it promises nothing about a hostile guest.

Checked. Each claim against `docs/reet-microvms.md` and the spec's "What this does not protect" list.

Not checked. Nothing was run. The claims about sign-ins kept in guest memory and never on its disk come from the
earlier slices' handoffs and docs, not re-read in code here.

Left. The user-facing pages that name "reet microVM" do not link to this section yet.
