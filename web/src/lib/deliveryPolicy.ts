// A project's delivery policy as the project editor shows it: what a Factory delivery there is held to before it is
// accepted or merged. Every field left out is the default the person chose: every check on the pull request's head must
// pass, an open review thread and a change request hold the delivery back, and Gaffer accepts only a verify that ran on
// another agent or model than the work. No imports, so the dialog and its test share it as it is.

export type DeliveryPolicy = { requiredChecks?: string; allowOpenThreads?: boolean; allowChangesRequested?: boolean; allowSameReviewer?: boolean; allowOverride?: boolean }
export type PolicyFields = Required<DeliveryPolicy>

export const MAX_REQUIRED_CHECKS = 20
const MAX_CHECK_BYTES = 100

/** The editor's fields for a policy as read, an absent one (an older controller) being the default. */
export const policyFields = (p?: DeliveryPolicy): PolicyFields => ({
  requiredChecks: p?.requiredChecks ?? '', allowOpenThreads: !!p?.allowOpenThreads, allowChangesRequested: !!p?.allowChangesRequested, allowSameReviewer: !!p?.allowSameReviewer, allowOverride: !!p?.allowOverride,
})

/** The check names, one per line, trimmed, without blank lines or repeats, as the server keeps them. */
export const checkNames = (text: string): string[] => [...new Set(text.split('\n').map(name => name.trim()).filter(Boolean))]

/** The policy as it is sent: tidied names, and only what differs from the default. */
export function cleanPolicy(p: PolicyFields): DeliveryPolicy {
  const out: DeliveryPolicy = {}
  const names = checkNames(p.requiredChecks)
  if (names.length) out.requiredChecks = names.join('\n')
  if (p.allowOpenThreads) out.allowOpenThreads = true
  if (p.allowChangesRequested) out.allowChangesRequested = true
  if (p.allowSameReviewer) out.allowSameReviewer = true
  if (p.allowOverride) out.allowOverride = true
  return out
}

export const samePolicy = (a: PolicyFields, b: PolicyFields): boolean => JSON.stringify(cleanPolicy(a)) === JSON.stringify(cleanPolicy(b))

/** Why the check names cannot be saved, or ''. */
export function policyProblem(p: PolicyFields): string {
  const names = checkNames(p.requiredChecks)
  if (names.length > MAX_REQUIRED_CHECKS) return `Name at most ${MAX_REQUIRED_CHECKS} required checks.`
  const bad = new RegExp('[\\p{Cc}\\p{Cf}\\u2028\\u2029]', 'u')
  if (names.some(name => new TextEncoder().encode(name).length > MAX_CHECK_BYTES || bad.test(name))) return 'Give each required check a name of up to 100 bytes, without control characters.'
  return ''
}

/** One line for the policy, as the list of changes kept after a conflict shows it. */
export function policyWords(p: PolicyFields): string {
  const names = checkNames(p.requiredChecks)
  const out = [names.length ? `checks required: ${names.join(', ')}` : 'every check required']
  if (p.allowOpenThreads) out.push('open threads allowed')
  if (p.allowChangesRequested) out.push('changes requested allowed')
  if (p.allowSameReviewer) out.push('Gaffer may accept a verify on the same agent')
  if (p.allowOverride) out.push('you may override it with a reason')
  return out.join(' · ')
}
