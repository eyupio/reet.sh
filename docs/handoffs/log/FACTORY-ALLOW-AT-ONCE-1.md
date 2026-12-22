## FACTORY-ALLOW-AT-ONCE-1: The Factory shows a request as soon as the agent asks (22 December 2026)

From checkpoint C's trial (Trial 4): the page sometimes said "The agent is waiting for your answer or approval" with only **Open
the session to answer**, and no **Allow once** or **Deny**.

`Factory.svelte` read the goals every 5 seconds but the sessions, which hold the request itself, every 15. In between it knew
that the agent waited and not for what. The other way round, a request was not shown at all until Gaffer next looked at the
session and marked its goal. The sessions are now read with the goals, and the page takes a goal whose session holds a request as
waiting on the agent whether or not Gaffer has noticed. If the sessions cannot be read, the last ones stay.

Not changed: Home, which shows such a request on the session's own card, with **Allow once**, until
Gaffer has noticed; and a question the agent asks (not an approval) is still answered in the session.

Tests: `factory-pieces.e2e.mjs`, two checks that fail without the change.
