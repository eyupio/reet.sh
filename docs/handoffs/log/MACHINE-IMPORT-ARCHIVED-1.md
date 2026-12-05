## MACHINE-IMPORT-ARCHIVED-1: a reviewed machine import lands Archived and touches no machine (5 December 2026)

Why. The import dialog says a new skill is saved privately, but the skill landed Active, so reet installed it on every
other machine at once. Decided: it lands Archived, with a clear step (Restore) to make it Active.

What changed.

- `saveMachineSkillImportFor` (`internal/store/store_machine_skill_import.go`) takes a `reviewed` flag. It is true for a
  new skill from `SaveMachineSkillImportFor` (no bundle) and from `CommitRemoteImportFor` (no sync skill, destination or
  bundle). Keep, a held entry, a copy for another machine and a new version of an existing bundle behave as before.
- After `machineCopyLandedTx` (which must still see the item Active, or the name would join the removal list and reet
  would delete the only installed copy), the item is set Archived with origin `machine`. No removal row is written.
- Health (`skillHealthAndWork`) has a new state `untouched` for an Archived skill with a copy that is not on the removal
  list and is still on a machine: "Saved in reet, not installed. Still on <where>." (`skillsPage.ts`, `api.ts`).
  `onMachines` counts it as on a machine.
- The import dialog's completed message and hint, the CLI's output (`Imported as Archived. ...`, only without
  `--bundle`) and one sentence in each of `docs/machine-skill-import.md` and `docs/browser-skill-import.md` say so.

Checked.

- `TestAReviewedMachineImportLandsArchivedAndTouchesNoMachine` failed with `status=active origin="" active=1 remove=0`;
  `TestAnArchivedImportStillOnAMachineSaysWhere` failed with state `installing`. Both pass.
- `skillsPage.test.mjs` cases for `untouched` and `onMachines`; `web/tests/machine-import.e2e.mjs` expects the new text.

Not checked.

- Not tried against a real machine and controller.
