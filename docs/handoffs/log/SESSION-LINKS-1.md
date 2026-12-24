## SESSION-LINKS-1: A link to a session opens it, whichever machine it names (24 December 2026)

**Why:** on dev, **Open session** on a running Factory pipeline in a microVM led to "This session has ended". The page
looked for the session only among those of the machine in the address (`ownSessions`), and the Factory's links name the
outcome's machine (`record.agentId`), which hosts the microVM; the session is on the microVM's own id. The links from
Usage (`sessionHref` in `web/src/lib/usage.ts`) name no machine, so they said the same of every session.

**What:** `TerminalWorkspace.svelte` takes the machine from the session once the listing is read, as `chooseSession`
does, and `remember()` then puts the right one in the address. The four Factory and Home links are unchanged: links
already copied had to work too, and one rule in the page covers them all.

**Checked:** two cases added to `web/tests/vm-session.e2e.mjs`, a Factory link and a Usage link, both failing on the UI
built before the change. The unit tests, `svelte-check` and the other browser suites that open this page.

**Not checked:** the live outcome on dev.
