## SETUP-LIBRARY-TYPES-1: the library no longer takes settings files as items (5 December 2026)

Why. A settings file could be stored as a `portable_settings` library item, a second home for setup content next to
saved setups. Nothing copied such an item to a machine, so it only sat in the library. A setup is saved from the
Setups page instead.

What changed.

- `internal/store/store_library_content.go`: the `LibrarySettings` case is gone from `validateTypedLibraryContent`, so
  a write with `itemType: "portable_settings"` is refused with `ErrPrivateSkillInvalid`. The `internal/setup` import
  went with it.
- `internal/setup/portable_settings.go`: `ValidatePortableSettings` is deleted. `validateSettingsPolicy` stays, the
  fleet check uses it. A comment in `internal/setup/fleet.go` that named the deleted function is reworded.
- The constant `LibrarySettings` and the tables' CHECK stay, so items stored earlier still list and delete. No
  migration.
- `docs/private-skill-revisions.md` says the type is no longer accepted and a setup is saved from the Setups page.
- Tests: `TestTheLibraryNoLongerTakesSettingsFiles` is new. `TestCanonicalLibraryTypedContentAndReceiptCompatibility`
  lost its two settings cases and the loop of refused settings inputs, which only tested the deleted policy.
  `TestFleetAllowlistDropsModelDefaultsAndCommandFields` lost its portable-policy assertion.

Checked.

- The new test failed first (`a settings file was stored as a library item: <nil>`) and passes now.
- `go test ./internal/store ./internal/setup -count=1`, `go build ./...`, `go vet ./...`, `gofmt -l`.
- A search of Go, web, mcp and docs finds no other caller of `ValidatePortableSettings` and no other write of
  `portable_settings`.

Not checked.

- No migration of existing `portable_settings` rows: they stay listed and can be deleted, and nothing uses their
  content.
