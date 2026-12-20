## DELIVERY-POLICY-4C: Each project stores and edits its delivery policy (20 December 2026)

Stage 4C, slice 4C-2a, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). 4C-1 enforced the person's chosen
defaults on every project. This slice stores the policy per project, has every gate read it, and edits it on the project.
4C-2 is split in two: the person-only override with a recorded reason is 4C-2b.

- `store.FolderProject.DeliveryPolicy` (`internal/store/store_folder_projects.go`): `RequiredChecks` (names, one per line,
  at most 20 of 100 bytes; kept as a string so a project stays comparable), `AllowOpenThreads`, `AllowChangesRequested` and
  `AllowSameReviewer`. Each zero value is the default, and the policy is one JSON column, `delivery_policy`, added with
  `DEFAULT ''`, which reads as the default: no row needs filling in.
- The person's decisions for this slice (20 December 2026): a project can name its required checks, and empty means every
  check. A named check that is not reported yet counts as running: the merge waits for it, and it does not refuse an
  acceptance. On an older machine that reports no pull request head, nothing is held against it, as before.
- `deliveryAgainst` (`internal/gaffer/outcome_delivery.go`) takes the policy, read from the outcome's own project
  (`deliveryPolicy`, the default when the project cannot be read). It serves the merge gate, the person's and MCP's
  acceptance and, new here, Gaffer's acceptance (`outcome_verify.go`): Gaffer's "green" was every check passed and ignored
  threads and change requests, so the merge gate could send back a delivery Gaffer had just accepted. Gaffer now leaves
  such a delivery to the person with the reason named. `AllowSameReviewer` lets Gaffer accept a verify that
  `verifiedIndependently` would refuse.
- The project API takes and returns `deliveryPolicy` (replaced whole), refuses one it cannot keep as
  `invalid_delivery_policy` on that field, and records the policy in the `project-update` audit row when it changes. Policy
  edits are not offered over MCP.
- The project editor (`AddProjectDialog.svelte`) has a **Delivery policy** fold: required checks, three ticks, and a
  warning line while any is ticked. Its logic is in `web/src/lib/deliveryPolicy.ts`. A conflicting save keeps the policy in
  the list of the person's changes like the other fields.

Tests: `TestTheGatesReadTheProjectsDeliveryPolicy` (a failing check not named, a named check not reported, open threads
allowed, changes requested allowed), `TestGafferAcceptsASameAgentVerifyWhereTheProjectAllowsIt` and
`TestGafferDoesNotAcceptADeliveryWithAThreadOpen` each fail without the change (the first two with the policy ignored,
the last with Gaffer's old green). `TestFolderProjectDeliveryPolicy` in the store and the API, `deliveryPolicy.test.mjs`,
and the "delivery policy" section of `add-project-edit.e2e.mjs` (1440 px light, 390 px dark on touch, 44 px ticks) are new.

**Not done:** the person-only override with a recorded reason (4C-2b). Policy edits over MCP. No microVM code changed; a
pipeline in a VM is held to the policy of the outcome's project, not the VM's copy.
