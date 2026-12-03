## DELIVERY-VERIFY-1: Design for an automatic verify stage that checks a pipeline's criteria (2026-12-03)

Why. A delivery review arrives with every criterion unverified: only a person can record evidence, and accepting with
none is allowed. The owner chose to have a separate verify agent check the criteria, Gaffer accept when all pass and
checks are green, two automatic send-back rounds, and a verify skill set per pipeline, per pathway and per person.

What changed. Design only: `docs/superpowers/specs/2026-12-03-automatic-delivery-verify-design.md`. No code.

Not done. All five pieces the design lists. It reverses the rule in `internal/gaffer/outcome_delivery.go` that
accepting a delivery is never Gaffer's to take; that comment changes with piece 3.
