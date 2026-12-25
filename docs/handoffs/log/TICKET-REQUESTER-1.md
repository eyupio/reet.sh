## TICKET-REQUESTER-1: Whoever opened a support ticket replies as its requester (25 December 2026)

**Why.** `ticketKind` chose a reply's kind from the person's role alone. A team's owner or manager who had opened the
ticket replied as the team, and an instance administrator who had opened one replied as support. Either way the ticket
went to **Waiting**, "waiting on" the person who had just written, and the notice went to the opener, who is left out
of their own. Nobody was told, and the admin queue opens on **Open**, so the reply was out of sight.
[support.md](../../support.md) says a requester's reply always puts the ticket back to Open and tells those who answer.

**What.** `ticketKind` asks first whether the person opened the ticket, and answers `user` if they did. Everything after
it (the status, the label on the message, who is told) already followed the kind. The admin queue's own reply route
does not use it: an administrator who answers from **Admin → Support** is support, on their own ticket too.

**Checked.** `TestWhoeverOpenedATicketRepliesAsItsRequester`, for a manager and for an administrator, failing before
the change on the status, the message's kind and the missing notice. A manager answering a member's ticket is still the
team (`TestTeamTicketIsVisibleToManagersNotOtherMembers`).

**Not checked.** On dev. Replies already stored as the team's or support's keep that label, and their tickets stay
Waiting until somebody writes again or sets the status.
