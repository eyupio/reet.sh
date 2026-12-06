## BUNDLE-ROUTE-ORIGIN-1: An uploaded private skill is recorded as an upload (5 December 2026)

Why. History shows a version's origin in reet's own words ("copied from a machine", "updated from the original"). Those
describe what reet itself did, so a skill uploaded through the bundle routes is recorded only as something a person
uploaded.

What changed.

- `privateSkillSave` (`internal/api/private_skills.go`) accepts an origin kind of none, `user`, `fork` or `import` and
  answers 400 for any other kind.

Checked.

- `TestTheBundleRouteRefusesOriginKindsReetWritesItself` posts each kind.

Not checked.

- Nothing in `web/src`, `mcp/src` or the connector calls these routes, so no screen was looked at.
