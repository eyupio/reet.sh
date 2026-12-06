## FLEET-SETUP-CHECKS-2: the setup copy review asks for the typed word for more settings and the docs list which (5 December 2026)

Why. The review of a setup copy warns, and asks for the typed word `copy`, when a copied setting would let a machine's
agents do more without asking. The docs did not say which settings count. The review now asks for more OpenCode and
Codex settings, and the docs list them.

What changed.

- `fleetWidens` (`internal/setup/fleet.go`) also names, when the field is in the copied settings:
  - OpenCode `share`, when it moves along `disabled`, `manual`, `auto`. A machine with no value counts as `disabled`.
  - OpenCode `autoupdate`, when the copied value is not `false` and differs from the machine's.
  - OpenCode `default_agent`, `disabled_providers`, `enabled_providers` and `instructions`, and Codex `tools`, when the
    copied value differs from the machine's at all. This is the function's own rule: anything not shown to be the same
    or narrower counts as wider. A `// shortcut:` note there says the lists could be compared if the extra question
    annoys people.
- Nothing else changes. The `widens` list in a plan, the warning (`This copy lets agents do more without asking on
  <host>: <fields>.`), the label (`Type copy to allow wider permissions on <hosts>`) and `422 setup_confirm_required`
  already name whatever the list holds, so the source machine, the controller and the web need no change and there is no
  protocol change.
- `docs/fleet-setup.md`: the Permissions step and step 2 of "Use it in the web" list the fields that count, and the
  batches request points to that list.

Checked.

- Fourteen new cases in `TestFleetWideningPerAgent`; the eight that expect a warning failed before the change, and all
  pass now. The six that expect none (sharing turned off, updates turned off, the same value, and `disabled` or `false`
  written into a file that had no value) passed before and after.
- `go test ./internal/setup`, `go test ./internal/api -run TestSetupFleet`, `go build ./...`, `go vet ./internal/setup`.

Not checked.

- What the OpenCode fields (`share` and its three values, `instructions`, `default_agent`, `autoupdate`, the provider
  lists) and Codex `tools` mean comes from each agent's documentation. None was tried on an installed agent.
- Not tried between two real machines, and the web review was not opened with one of the new fields.
