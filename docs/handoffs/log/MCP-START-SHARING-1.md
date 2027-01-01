## MCP-START-SHARING-1: Let a management connection continue the chats it starts (2027-01-01)

Carry the authenticated connection ID through the original launch. On a fresh success, save both grants in one transaction before reporting the session. Reuse active account, scope, ownership, revision and capacity checks. A failed grant leaves the chat running with session.access_warning. A poll never assigns permissions. Downgrading clears automatic grants while preserving manual choices. Browser tools, Gaffer, other sessions and approval checks keep their existing rules.

Check with two connections, a downgrade and a conflicting manual grant. Verify the initial consent and the Manage form explain Read & manage.

Local Go checks passed for MCP session starts and store access, including creator isolation, downgrade, replay and atomic rollback. The account browser suite checks the Manage form at desktop and phone widths in both themes. Live verification needs a deployed controller.
