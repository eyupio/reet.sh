- **A setup merge keeps the order of your settings file**: copying a setup into a JSON settings file no longer sorts its
  keys, and a machine that keeps `opencode.jsonc` is merged into that file instead of getting a second
  `opencode.json`. Comments in a merged file are still not kept, and the review now says so.
