# Tiers and crew

## Tiers

A tier says how demanding a stage is: `light`, `standard` or `heavy`. reet uses it to choose an agent and a backup from
the person's saved crew. Without one, a stage has its kind's default:

| Stage | Default tier |
| --- | --- |
| `plan`, `design`, `review` | `heavy` |
| `code`, `test` | `standard` |
| `pr`, `babysit`, `merge` | `light` |

Set a tier in the pipeline's `tiers:` line, as `<stage>=<tier>` pairs separated by commas:

```
tiers: code=heavy, review=standard
```

A part may carry its own `tier:` line as the first line under its heading. It overrides the stage's tier for that part.
Ask for `heavy` only where the work is hard: it costs the person more.

A tier may carry a reason, in one pair of brackets after it: one line of plain text, at most 300 bytes. A comma inside
the brackets does not start a new pair. The person sees it beside the stage in the plan review, and on the Factory
page, as the work order's reason:

```
tiers: code=heavy (parses untrusted input, twice), review=standard
```

Under a part, `tier: heavy (streams rows)`. A part with no `tier:` line of its own takes its stage's tier and reason.

Refusals:

- `tiers names “<stage>”, which is not one of this pipeline's stages.`
- `The tier of <stage> is light, standard or heavy, not “<tier>”.`
- `A part's tier is light, standard or heavy, not “<tier>”.`
- `Close the reason after <tier> with ), as in heavy (parses untrusted input).`
- `Write a tier's reason in one pair of brackets after the tier, such as heavy (parses untrusted input), with no other brackets.`
- `Write a reason inside the brackets after <tier>, or remove the brackets.`
- `A tier's reason is at most 300 bytes. Shorten it.`
- `Write a tier's reason as plain text.`

## Crew

`crew:` in the header suggests who does the work, per tier, not per stage:

```
crew: heavy=claude/opus/high > codex > opencode, standard=codex
```

Each entry is `<tier>=<agent>[/<model>[/<effort>]]`, separated by commas, each tier at most once. A model may hold
slashes, as OpenCode's do (`provider/model`): write it whole, exactly as the crew list gives it. reet reads the parts
between slashes so:

- The first part is the agent.
- With two parts, the second is the model, whatever it is: `claude/high` is a model called `high`, not an effort.
- With three or more, the last part is the effort only when it is an effort word, and everything between is the
  model. Otherwise everything after the agent is the model. The effort words are the efforts agents offer, as the crew
  list gives them: `low`, `medium`, `high`, `xhigh`, `max` and `ultra`. Name only an effort the list gives for that
  agent.
- `default` is not an effort: leave the effort out. The stage then gets the effort the user saved beside that agent's
  starred default model when the project's machine lists it, else the agent's own. `claude/opus/default` is a model
  called `opus/default`. Likewise a mistyped effort (`codex/gpt-6.1-sol/extreme`) is part of the model. For an agent
  whose efforts the list gives, the check says so in its `note`, with the line; it is advice, and the start goes ahead.
- An empty part (`claude//high`, `codex/`, a slash at either end) is refused.

```
crew: standard=opencode/anthropic/claude-sonnet-4-5/high > opencode/anthropic/claude-haiku-4-5
```

The first choice there is OpenCode on `anthropic/claude-sonnet-4-5` at `high` effort; the backup is the same agent on
`anthropic/claude-haiku-4-5`, with no effort named.

After the first choice come up to 3 backups, each after a `>` and written the same way, in the order they are tried when the first
choice's plan runs low. A backup that repeats the first choice, or one already named, is dropped. With no backups
named, the tier keeps the backups the person saved for it.

### What you may suggest

Suggest only what the person's machine can run. The list comes with the work:

- **Paste.** The prompt the person copies from reet for you ends with a **Crew you can suggest** block: one line per
  agent, with its id in backticks (write that id in `crew:`), the models it lists (at most 12, then `and N more`) and
  the efforts it offers. `models: any the agent accepts` and `efforts: any the agent accepts` mean the machine keeps
  no list, so reet checks what you name only when the stage starts. A model list marked partial is not every name the
  agent takes (only OpenCode's can be whole): a model not in it is also checked only when the stage starts.
- **MCP.** `reet_list_crew_options` with `project_id` answers the same list as data: `agents` (each with `tool`,
  `name`, `models`, `more_models`, `models_listed`, `models_partial`, `efforts`, `efforts_listed`, and `model_efforts`
  for the models that take other efforts than the agent's), `saved_tiers` and a `note`. Add `agent` to page through
  every model of one agent. `models_listed` or `efforts_listed` false, or `models_partial` true, means what you name there that the list
  does not hold is checked only when the stage starts.

If you have no list, or it is empty, or the person did not ask for particular agents, leave `crew:` out. Then the
person's saved crew decides.

### What reet does with it

A crew line is a suggestion for this outcome only. It never changes the person's saved crew.

- **Paste.** It pre-fills the person's crew choice for this outcome, shown as **Suggested by the work order**, with
  the backups marked as the work order's. They can keep their saved crew instead. reet also says what their machine
  cannot run.
- **MCP, for a connection the person has allowed.** Under Account → MCP access the account's owner can switch on
  **May choose the crew for Factory work** for one connection. Then `reet_start_outcome` applies the crew to the
  stages of the tiers it names. First it checks every first choice and backup: an agent the project's machine can run
  (one with no sign-in found is still accepted), a model in its list when it keeps a whole one, an effort it or the chosen model offers. Anything else refuses the
  start, naming the item and what to choose from, and nothing is started. The note says the crew was applied.
- **MCP, otherwise.** It is not applied. The note says so, and that the owner can allow it for this connection. The
  tiers and the person's saved crew decide.

Refusals:

- `Write crew as <tier>=<agent>, with light, standard or heavy for the tier; “<entry>” is not that.`
- `crew names the <tier> tier twice. Keep one.`
- `crew cannot use “<value>”. Write an agent reet can run as <agent>/<model>/<effort>, with model and effort optional.`
- `crew has an empty part in “<value>”. Write <agent>, <agent>/<model> or <agent>/<model>/<effort>, with no empty part between slashes.`
- `A tier has at most 3 backups, and <tier> names <n>. Remove some.`
- `crew has nothing after > for the <tier> tier. Name a backup agent after each >, or remove the >.`
- `Remove crew: a pathway names its own agents.`
- `Remove crew: an outcome's crew was chosen when it started. Give the new stages a tier with tiers: instead.` (with `continues`)
