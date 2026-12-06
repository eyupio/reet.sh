## DESK-TERMINAL-TARGETS-1: keep the terminal target visible across machines

An operator should be able to split on a second host and tell where typing will go, then get back to that desk from
a phone. The same-host split is unchanged. The cross-host split reuses the shell picker and request IDs. It excludes
the source host, pins the originating pane, shows only usable directions, and offers the last folder already saved
on the chosen host. A start failure stays beside the fields rather than closing the picker. No API or saved data
format changes.

The target band follows the focused pane and uses the same private resource reports as the machine views. Disk means
the agent's home filesystem, not the shell's current filesystem. Stale values are labelled, missing ones stay blank
and no values from another host are substituted. The phone keeps the single-pane layout, puts the host first and adds recovery state
to its chips, and shows a back button and failed-save warning. Opening or reconnecting a desk does not run a command.

No changes to Sessions, typed terminal input, host enrolment, or native autocomplete. Browser verification uses two
fixture machines; it does not exercise live resource sampling or a physical phone.

Follow-up: each terminal header and the resource band share a machine badge. The band shows age and severity, polls
only on the visible Desk, animates changes within one host, and switches hosts without interpolating unrelated values.
Reduced motion removes the meter transitions. The regular controller reports are still the source of truth.
