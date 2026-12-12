## FACTORY-CONTROLLER-SKILL-YAML-1: the factory-controller skill can be fetched by `npx skills use` (12 December 2026)

Why. The first real run of the controller prompt failed at its first line: `npx skills use "<origin>/eyupio/factory-controller"`
printed "Downloaded URL is not a valid SKILL.md file or supported archive". The server was serving the skill correctly.
The skills CLI reads a skill's front matter as YAML, and the description held an unquoted `place: start`, which is not
valid YAML. The CLI then dropped the skill silently, fell back to downloading the page as an archive and gave that
error. No other built-in skill had a `: ` in its description.

What changed.

- `internal/api/builtin_skills/factory-controller/SKILL.md`: the description is two sentences, with no `: `.
- `internal/api/builtin_skills_test.go`: `TestBuiltinSkillFrontMatterIsValidYAML` parses every built-in skill's front
  matter as YAML and checks its name matches its folder and its description is not empty. It fails on the old text.

Left alone. A connection without **May control Factory outcomes** is still refused when it starts an outcome as
controller. That is by design, and the refusal already says where to turn it on.

Check. `go test ./internal/api -run 'TestBuiltinSkillFrontMatter|TestFactoryControllerSkill|TestIntegrationSkill'`.
After deploy, `npx skills use "<origin>/eyupio/factory-controller" --skill factory-controller` should print the skill.
