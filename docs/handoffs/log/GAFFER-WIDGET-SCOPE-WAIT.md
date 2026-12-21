## GAFFER-WIDGET-SCOPE-WAIT: gaffer-widget-ux waits for Gaffer to be on the session (21 December 2026)

On `main` at d9a0cc1, `gaffer-settings (1)` failed once in `gaffer-widget-ux`: after "New conversation", the "Start a new
Gaffer conversation?" dialog was not there within 5 s. The same tree had passed that shard on #1300. The person chose to
fix the test rather than re-run the job.

The test opened Gaffer as soon as its launcher showed. The chat's scope follows the session on screen
(`gafferScope` in `GafferChatWidget.svelte`), so before the session screen has named its session the chat loads the
general conversation. The fixture answers both scopes with the same saved chat, so "New conversation" was already
enabled. The session then arrived, the chat reloaded for it, and `load()` closed the confirmation opened on the general
chat. That is right for a person (the question was about another chat), so the widget is unchanged.

The test now waits for the session's title in the chat's header before it presses "New conversation". With the session
list held back until a confirmation is open (or 3 s have passed), the old test failed 2 of 2 and this one passed 2 of 2.
As it stands it passed 12 of 12 with four runs at once; the old one failed 1 of 24 that way, so the forced order is the
proof, not that count.

**Not done:** only this block of the suite was changed; the first one checks layout and presses nothing that depends on
the scope. No app, Go or microVM code changed.
