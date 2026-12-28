## ISSUES-REAL-5B: One real issue has been taken to a merged pull request (28 December 2026)

The supervised half of the intake's gate ([stage 5](../stage-5.md#5b--github-issues-from-one-repository)), after its fixture
(ISSUES-GATE-5B). On dev.reet.sh at `e9364c2`, with the disposable repository `jnnngs/reet-trial`. The session wrote the label,
issue 8 and the later edit on GitHub, and watched. The person did everything in reet, and the merge.

| Seen | |
| --- | --- |
| The labelled issue was started as an outcome that names it | ✓ |
| It left the list once started | ✓ |
| Edited 28 seconds after the start: the list and the pipeline said so, and the work went on | ✓ |
| One pull request, which said "Closes jnnngs/reet-trial#8" and changed only the two lines asked for | ✓ |
| The merge closed the issue, one second later | ✓ |

From the start to the pull request took 3 minutes 14 seconds, with OpenCode in a microVM, on YOLO, with Gaffer
deciding.

What it found:

- With its only issue started, the list said "No open issue has the label reet", which was not so. It says "No issue with the
  label reet is waiting to start" now. The browser suite `factory-issues` covers it.
- A finished pipeline says "Check the result", and the link to the pull request was only in the **GitHub** block further down,
  which goes when the machine does. Fixed in PULL-LINK-5B.

Not proven by the run:

- A review in reet: the plan was Code, then PR, so the only review was the person's, on GitHub.
- A pause, a restart or a machine going away, a closed or unlabelled issue, and more than one pipeline. Fixtures cover those.
- More than one repository, machine or agent.

No microVM code is changed.
