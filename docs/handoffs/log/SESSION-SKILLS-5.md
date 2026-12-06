## SESSION-SKILLS-5: a skill pin whose skill left the library no longer blocks saving (5 December 2026)

Why. Saving skill preferences checked every pin in the form for an Active, loadable library skill. Once one pinned skill
was archived or deleted, every later save answered 422 until the person found and removed that pin, and a pinned skill
that had grown past the load limit blocked saving in the same way.

What changed.

- `skillPreferencesPut` (`internal/api/skill_preferences.go`) reads the stored pins once. A pin in the form that is
  already stored is kept without the load check while its item is an Active skill, and left out of what is saved
  otherwise. A pin that is not stored yet keeps the existing check and the existing 422 sentence.
- The version check is untouched: a form opened before another save still gets the 409, and drops nothing.

Checked.

- `TestADeadPinDoesNotBlockSavingAndIsDropped` failed with the 422 on the first save after archiving a pinned skill, and
  passes. It also checks a new pin for an Archived skill still gets 422 and a stale form still gets 409.
- The whole `internal/api` package passes.

Not checked.

- Not tried in the browser. The pin form shows whatever the save returns, so a dropped pin disappears from it after saving.
