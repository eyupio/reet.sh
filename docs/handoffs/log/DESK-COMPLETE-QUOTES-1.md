## DESK-COMPLETE-QUOTES-1: the Desk command bar completes folders with spaces and quotes (9 December 2026)

Why. The command bar refused to complete any line containing a quote, apostrophe or backslash, so a folder like
`my docs` could not be drilled into after quoting it, and `echo "hi" && cd w` offered nothing. This closes the last
listed gap for folder completion.

What changed.

- `pathToken` in `web/src/lib/desks/commandBar.ts` now scans the whole line tracking single quotes, double quotes and
  backslashes, takes the last shell word (trailing whitespace is an empty final word), and returns its unquoted,
  unescaped `dir` and `prefix` with the `head` kept verbatim. It still returns null for an empty line, the command word
  alone, a dangling backslash, or a `$`, `*`, `?` or backtick the shell would expand or glob in the last word: outside
  quotes, and `$` or a backtick inside double quotes. Single-quoted content stays literal.
- New `shellPath` quotes each path part with the existing single-quote rule and leaves a leading `~`, `.`, `..` and the
  slashes bare. Suggestions use it instead of quoting only the last name, so the inserted text is one valid shell word
  whatever quoting the person began with.
- `CommandBar.svelte`, `resolveDir`, the terminal and the PTY are untouched.

Checked.

- `web/src/lib/desks/commandBar.test.mjs`: new rows for quote/escape unwrapping, literal `$` inside single quotes, null
  for a `$` or backtick the shell expands (unquoted or double-quoted), a glob or a dangling backslash, `shellPath`, and
  completion for `cd 'my d`, `cd my\ d`, `echo "hi" && cd w` and `cd 'my docs'/w`.
- `cd web && npm run check`: all 147 test files pass and `svelte-check` reports 0 errors and 0 warnings.

Not checked.

- Not tried in a browser against a real shell; only the pure functions and their suggestions are tested.
