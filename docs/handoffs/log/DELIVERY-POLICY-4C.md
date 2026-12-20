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

Review fixes (Copilot on #1270):

- A project whose policy cannot be read (removed, or a read error) holds the delivery for the person: acceptance is
  refused and the merge held, naming why (`projectPolicy.unread`). The default was not always stricter, since it did not
  wait for a named check that never reported. The person chose this on 20 December 2026.
- With no pull request on GitHub yet (`deliveryHead.githubAsked`), the checks the project names count as not reported, so
  the merge waits for them.
- An edit that leaves `deliveryPolicy` out keeps the stored policy as it is in the same transaction
  (`store.PatchFolderProjectFor`), so an edit without If-Match never puts back a policy someone changed meanwhile, and
  the audit compares the policy with the row the edit replaced. `project-add` records a policy other than the default,
  and Activity says "with its own delivery policy".
- Gaffer's acceptance says "the checks the project requires passed" where the project names them.
- Required check names are refused at the 21st distinct one, so a long list is never compared whole.
- Answered, not changed: the inspection reports at most 40 checks, so a required check past those reads as not reported
  and the merge waits (a project with over 40 checks should name few enough, or this needs the machine to report the
  named ones first); the merge stage's own instruction stays stricter than a relaxed policy (the person's choice); and a
  pipeline without criteria is still not held by the policy (the person's choice: a follow-up in stage-4.md).

**Not done:** the person-only override with a recorded reason (4C-2b). Policy edits over MCP. No microVM code changed; a
pipeline in a VM is held to the policy of the outcome's project, not the VM's copy.
