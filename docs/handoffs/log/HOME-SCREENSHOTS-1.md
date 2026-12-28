## HOME-SCREENSHOTS-1: the pictures of reet's terminal home show the home there is now (28 December 2026)

Why. The five pictures and the recording on `docs/cli-home.md` dated from the first grouped home (#356). They still offered
`reet sync`, which is gone, and had neither the two panes nor the status line from HOME-STATUS-AND-COMMANDS-1.

What changed. `docs/images/cli-home-dark.png`, `cli-home-light.png`, `cli-doctor-progress.png`, `cli-doctor-static.png`,
`cli-doctor-result.png` and `cli-session.cast` are retaken, and the page says how. No code changed.

How they were made, for the next time. There is no script for it in the repository.

- reet was built from `main` at 843c7b17, and run in a pseudo-terminal with a temporary home folder and the hostname
  `workshop` (`unshare --uts`), recording what it wrote as asciicast v2. The pictures are those recordings drawn by the web
  client's own xterm.js in headless Chromium at twice the size.
- The controller was a real `reet serve` with `REET_AUTH=token`, and the agent a real one enrolled with it. Doctor reached
  the controller through a proxy that waits 2.6 seconds.
- **Give the agent its own copy of the binary.** It updates itself to the latest published build within seconds, replacing
  the file it runs from: the first attempt recorded an older reet halfway through.

Checked. Each picture and the end of the recording were looked at. None of them holds a real hostname, a home folder or the
token. The recorded binary was the same before and after.

Not checked. The recording was not played in an asciicast player.
