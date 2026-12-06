## FLEET-SETUP-MERGE-ORDER-1: a merged settings file keeps the order of its keys, and a copy uses the settings file the machine has (5 December 2026)

Why. A merge into a JSON settings file wrote every key in alphabetical order, so a person's file was shuffled on each
copy. A target that kept `opencode.jsonc` was given a second file, `opencode.json`, which OpenCode may ignore or read
beside the first.

What changed.

- `orderedJSON` (`internal/setup/formats.go`) writes merged content with the keys of every object in the order the
  original file has them, new keys after them in sorted order, keys only the original had dropped, arrays as given.
  It reads JSONC with its comments and trailing commas ignored; the comments are not written back.
- `restoreFile.baseText` (`internal/setup/restore.go`) holds the destination's text. `planFleet` and `mergeConflict`
  (so `reet setup restore --on-conflict merge` too) set it, and `restoreContent` uses `orderedJSON` for `json` and
  `jsonc` when it is set. TOML is unchanged.
- `planFleet` matches an item to its own file name when that exists, else to a present settings file of the same agent
  in the same folder that differs only by `.json` or `.jsonc`, else to its own name. The matched file's extension
  decides the format it is read and written in.
- The review says once, `Merge keeps the file's other settings and their order. Comments in the file are not kept.`
  (`MERGE_NOTE`), and `docs/fleet-setup.md` says the same.
- Tests: `TestFleetMergeKeepsTheOrderOfTheTargetsFile`, `TestFleetPlanUsesTheSettingsFileTheTargetHas`,
  `TestOrderedJSON*`, `TestApplyRestorePlanMergeKeepsTheDestinationsKeyOrder`, and a check in
  `web/tests/fleet-setup.e2e.mjs`.

Checked. `go test ./internal/setup ./internal/terminalagent ./internal/api -count=1`, `npm run check`, and the fleet
setup browser suite.

Not checked. Comments in a merged JSONC file are lost (the rollback copy keeps the original). Objects inside arrays are
written with sorted keys. A target holding both `opencode.json` and `opencode.jsonc` is merged into the one named like
the item. No real OpenCode was run against a merged file.
