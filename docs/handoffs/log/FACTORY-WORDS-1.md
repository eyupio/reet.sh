## FACTORY-WORDS-1: say what is so on the Factory page (27 December 2026)

Ten of the findings of [checkpoint C](../checkpoint-c.md) were words that were wrong, or that stayed after they stopped
being true. None of them changes what reet does.

| Finding | Now |
| --- | --- |
| 6 | "Open the chat" on an approval too long to show is a link to the session |
| 12 | A pull request at another commit: "push it if it is the newer one, or review what is on GitHub" |
| 13 | "This Claude Code chat was ended", since a stage, a machine or another person may have ended it |
| 16 | "Merge approved for …" goes once the merge is refused or done |
| 17 | A delivery that came back says why in its waiting box |
| 21 | Each send-back in a refused merge's note is on a line of its own |
| 26 | A request closed by **Stop** "was closed before you answered it", not "until it expired" |
| 28 | A merge GitHub already had reads "Done: it was already merged on GitHub". The stage records `closed_by: github` |
| 31 | "Not sure it started" names the machine that is not connected, and no longer quotes advice to retry |
| 32 | A pipeline waiting for its machine no longer ends "Try again to start it" |

Merge stages closed before this keep `controller`, so they still read "your agent moved it on". An MCP connection reads
the new value in `closed_by`, which is free text there.

Tests. `factory-pieces` gains the link, the notice for a refused and a finished merge, and the reason with its lines.
`TestAnUnansweredLaunchNamesTheMachineThatIsAway` is new; `TestAMergeGitHubAlreadyHasIsNotStartedAgain` expects
`github`. The other wording is in the tests that already read it.

Also here, from the review of #1398: ending a chat that could not be reopened after a restart also removes its restart
record, so the next start does not bring it back. `TestFailedChatRestoreKeepsConversationID` ends it. `factory-pieces`
answers the reads after a merge approval late, and the notice stays until a read shows more.

Not covered by a test: the send-backs' lines in the verify stage's own note, which are made by the same function.

Left open: 9, 14, 18, 24, 25, 27, 29 and 30. They change what the page does.
