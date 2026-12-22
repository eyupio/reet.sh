## ACCEPT-IN-VIEW-1: Accept a delivery without scrolling, in one press (22 December 2026)

A finding from checkpoint C's trial, in the person's words: accepting "wasnt easy for the user, as clicking review made the user
then scroll to find the accept button, and then when clicked, they needed to find another accept button to click".

Asked how it should work, they chose the decision always in view and one press. **Accept delivery** and **Send back** are now in the
pipeline page's bar, in place of **Review delivery** once the review is read. `DeliveryReview.svelte` still owns the decision and
hands it to `PipelineDetail.svelte` as a snippet, so the revisions, the commit and the request ID are sent as before. A refusal
is shown in the bar too, beside the buttons it concerns.

`acceptAsks` (`web/src/lib/factory/delivery.ts`) says when Accept still asks first: a criterion that is not Passed, no
criteria, a policy to override, or a merge that would go ahead by itself. It also asks while the send back form is open, so a
stray press cannot drop typed notes. Approving the merge is unchanged, with its own button and dialog.

Tests: `delivery.test.mjs` (when it asks) and section 3a of `factory-delivery.e2e.mjs` (on screen with no scrolling, one press).

Also: the bar's "What do you want to do?" was drawn with a border, like a box to type in, because a later rule for another
part of the page used the same class name. That rule now names only its own element.
