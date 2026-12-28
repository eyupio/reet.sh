## FACTORY-DOES-1: what the Factory page does in six cases of the trial (27 December 2026)

Six more findings of [checkpoint C](../checkpoint-c.md). These change what reet does, not only its words.

| Finding | Now |
| --- | --- |
| 9 | A Gaffer review of a stopped turn is told that its request was closed unanswered, or declined, so it does not blame the call that failed |
| 14 | On the Factory page an edit's card shows its change, and the card offers **Allow this command** (or **file**) **for this session** |
| 18 | An open delivery review is read again, once, when the project's delivery policy changes |
| 27 | A merge stage run again asks GitHub first. A merge GitHub already has needs no second approval |
| 29 | "Archive all … finished outcomes" leaves out an outcome with a pipeline that waits for the person. Archiving is not the filled button beside **Follow again** |
| 30 | A **Not followed** pipeline says that its agent waits for an approval, and shows it with its answers |

**14** is on the Factory page only, as the person chose: Home and the bell keep **Allow once** and **Deny**. It is offered
only when all of what is asked is on the card. A change the machine cut short, or one from a server that does not send
it, is not offered.

**27** touches the merge gate. Nothing is merged by it: a merge stage that ran before now goes to its start, which reads
the pull request. Not merged, or GitHub did not answer: it waits for the same approval as before. Merged at a commit
nobody accepted: back to the delivery review, as before.

**9** sends the model one fixed sentence. It adds no text of the request, so the sharing settings are as they were.

Tests. `TestAMergeGitHubAlreadyHasIsNotStartedAgain`, `TestAMergeOfACommitNobodyAcceptedGoesBackForReview`,
`TestADeliveryThroughEveryFailureOfTheShipGateMergesOnce` and `TestAnApprovalThatExpiredIsSaidToHaveExpiredAndAResumeCarriesOn`
fail without the change. The attention test reads an edit's change. `factory-pieces`, `factory-delivery` and
`gaffer-factory` cover the page.

Left open: 24, whose cause is not known, and 25, which needs a new field in the terminal protocol.
