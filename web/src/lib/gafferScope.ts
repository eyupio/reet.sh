// The chat's session scope comes from the rendered session, not a remembered mode; a deliberate
// "General Gaffer chat" choice only applies to the session it was made on.
export function gafferScope(contextId: string | null, generalFor: string | null): string {
  return !contextId || generalFor === contextId ? '' : contextId
}
