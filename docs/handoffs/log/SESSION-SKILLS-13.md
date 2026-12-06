## SESSION-SKILLS-13: a library skill no longer claims a row when the project's same-named skill is native too (6 December 2026)

Why. A review of the combined pull request (#1085) found that when a library skill and the session's project's own skill
of the same name were both in folders the session's agent loads, the row kept the library item. Skill Buddy then named
the row as the library skill's reference, and inserting it recorded a use of the library skill, though the agent may
load the project's copy instead. The item was already cleared when only the project's copy was native.

What changed.

- `offer` in `buildSessionSkills` (`internal/api/terminal_skills.go`): a native copy with a different library item (the
  project's own skill, or another library skill of that name) clears the row's library item whether or not the row was
  native already. Which copy a name loads is the agent's choice, so the row claims neither. It stays insertable.
- The cost: a session whose agent would load the library copy records no use of it and Skill Buddy names no reference
  for it, as for a project skill.

Checked. `TestANativeProjectSkillOfTheSameNameStopsANativeLibrarySkillClaimingTheRow` failed before the change (the row
kept item `s1`) and passes after it, and the API package's tests pass.
