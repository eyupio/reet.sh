## SCAN-SIGHTING-LIBRARY-ITEM-1: a scan of a skill reet installed counts on its library row, and is no longer listed as
a duplicate (5 December 2026)

Why. A skill reet installed on a machine was reported back by the machine's next scan as a separate `local/<name>` row.
The
library item showed 0 machines and the duplicates tool listed reet's own installs (18 false groups on the live
controller).
Its hint also named a tool that does not exist.

What changed.

- `importEntry` (`internal/api/skill_import.go`): a machine sighting with no source first looks for the library skill of
  that name by its one linked shelf row (`ShelfSkillOfLibraryNameFor`, new in `internal/store/store_sync.go`) and
  records
  the sighting on it. A library skill with only a `local/<name>` row (kept from a machine) or none (written here) keeps
  the
  old path.
- `DropLocalTwinSightingsFor` (new): after that, the account's sightings of `local/<name>` on environments that now hold
  the library row are deleted, so an instance upgraded from the old code, which already holds twin sightings, is mended
  by
  its first scan. The twin's shelf row stays, as deleting one can retire a library item; with no sightings it shows
  nowhere.
- `FindDuplicatesFor` skips a group whose members all share one non-empty library item.
- The hint for a local skill added to a shared list now reads "Use a personal list, or add the skill from its link
  first."

Checked.
- `TestAScanOfASkillReetInstalledCountsOnItsLibraryRow`, `TestAScanMovesAnExistingTwinSightingToTheLibraryRow` and
  `TestFindDuplicatesSkipsAGroupThatIsOneLibraryItem` failed first for the reasons above, and pass.

Not checked.
- A real machine scan after upgrading a live instance.
