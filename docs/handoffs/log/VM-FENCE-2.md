## VM-FENCE-2: a fenced VM's bridge started with no HOME and never ran (19 December 2026)

Why. A review that ran the feature on a KVM machine found that every fenced VM booted with no network: it never
enrolled, and `reet agent vm start` said so ("was handed an enrolment and did not enrol"), but `reet agent vm status`
still said Ready. The guest's journal showed `reet-bridge.service` exiting at once with "neither $XDG_CONFIG_HOME nor
$HOME are defined", five times, until systemd gave up. Nothing then listened on 127.0.0.1:3128, which the enrolment
and every other fenced request goes through. `reet-signins.service` had `Environment=HOME=/root`, and a comment says
why; the bridge's unit did not.

What changed. `Environment=HOME=/root` in the bridge's unit in `internal/vmhost/prepare.go`, and the same line in the
unit the test pins (`TestPrepareUserDataEnablesTheBridge`, which fails without it).

Checked. On the review machine a VM made from the old template failed four starts in a row. With the line added to
that VM's own disk it enrolled in 7 seconds, its proxy log showed an unlisted host refused and the controller spliced
unread, and killing the proxy stopped QEMU and a guest power-off stopped the proxy (checks 1a, 1b, 4a and 4b of
`scripts/vm-fence-checks.sh`). Then the template was made again with this change and a new VM started from it.

Not checked. Checks 2, 3, 6, 7, 8, 9 and 10 of the script need a shell in the guest or the live agent restarted.
`status` cannot tell a template with this fault from a good one without booting it. A start that does not enrol is
reported, and a later fix would be a canary boot after `prepare`. A name-constrained proxy CA was considered and left:
routes change after a CA is made, and a constraint would have to be remade each time.
