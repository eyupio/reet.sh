## DESK-COMPLETE-QUOTES-1: the Desk command bar completes folders with spaces and quotes (9 December 2026)

Why. The command bar refused to complete any line containing a quote, apostrophe or backslash, so a folder like
`my docs` could not be drilled into after quoting it, and `echo "hi" && cd w` offered nothing. This closes the last
listed gap for folder completion.

What changed.

- `pathToken` in `web/src/lib/desks/commandBar.ts` now scans the whole line tracking single quotes, double quotes and
  backslashes, takes the last shell word (trailing whitespace is an empty final word), and returns its unquoted,
  unescaped `dir` and `prefix` with the `head` kept verbatim. It still returns null for an empty line, the command word
  alone, a dangling backslash, or anything the shell would escape, expand or glob in the last word: `$`, `*`, `?` or a
  backtick outside quotes; `$` or a backtick inside double quotes; and a double-quoted backslash before `$`, a backtick,
  `"`, `\` or a newline. Single-quoted content stays literal, and a backslash before an ordinary character inside double
  quotes is kept, as the shell keeps it.
- New `shellPath` quotes each part of a typed path with the existing single-quote rule and leaves a leading `~` or
  `~user`, `.`, `..` and the slashes bare, so the shell still expands them. A completed folder name is quoted with
  `shellWord` instead, so a folder literally called `~` or `~user` is inserted as `'~'` and stays that folder. The
  inserted text is one valid shell word whatever quoting the person began with.
- `CommandBar.svelte`, `resolveDir`, the terminal and the PTY are untouched.

Checked.

- `web/src/lib/desks/commandBar.test.mjs`: new rows for quote/escape unwrapping, literal `$` inside single quotes, null
  for a `$` or backtick the shell expands (unquoted or double-quoted), a glob, a dangling backslash, and a double-quoted
  backslash the shell or the parser must not drop; `shellPath`; completion for `cd 'my d`, `cd my\ d`, `echo "hi" && cd w`
  and `cd 'my docs'/w`; and a folder named `~` or `~user` in the empty list, a typed folder list and under a typed `~/`
  or `~user/`, where the typed tilde stays bare but the completed name is quoted.
- `cd web && npm run check`: all 147 test files pass and `svelte-check` reports 0 errors and 0 warnings.

Not checked.

- Not tried in a browser against a real shell; only the pure functions and their suggestions are tested.

Review fixes. Codex found two P2 gaps and both are fixed. The double-quote `bad` flag now resets at each shell word, so
`echo "$HOME" && cd w` completes the final word instead of the earlier expansion disabling it. A leading `~` that was
quoted or escaped is decoded as `./~` so `resolveDir` and `shellPath` treat it as a literal folder rather than home,
keeping a folder literally named `~` from being silently redirected. Both are covered in `commandBar.test.mjs`.
