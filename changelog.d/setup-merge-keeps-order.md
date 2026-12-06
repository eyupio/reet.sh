- **A setup merge keeps the order of your settings file**: copying a setup into a JSON settings file keeps the keys
  of the file's objects in the order they had (objects inside a list are still written with their keys sorted), and a
  machine that keeps `opencode.jsonc` is merged into that file instead of getting a second `opencode.json`. Comments in
  a merged file are still not kept, and the review now says so.
