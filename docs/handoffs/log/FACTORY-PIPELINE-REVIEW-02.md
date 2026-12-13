## FACTORY-PIPELINE-REVIEW-02 (2026-12-13)

Factory uses its existing outcome query to show a non-modal page. Home and add-to-outcome keep their original
containers. Local new outcomes and templates now have an explicit confirmation step. Drafts are in memory only.
A direct MCP start remains available. For review first, the external agent supplies a work order and the person
selects an eligible connection at Confirm. There is no background delivery of a proposal or notification to the agent.

The browser check and start endpoints share checkManagerReview. The revision identifies the reviewed contract and
owner-selected connection. The server checks permission separately on each new launch. A successful retry returns
the same outcome. Keep the connection out of the work order grammar. The controller ID is assigned only by the server.

Tests cover draft navigation, per-part assignment changes, local launches and a named handoff in work-order.e2e.mjs.
TestBrowserManagerReviewRoundTrip exercises both browser endpoints and replay. Continue with the bulk-edit preview
and reset in section 3 of docs/factory-pipeline-review.md.
