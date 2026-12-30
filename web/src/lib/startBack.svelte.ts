import type { StartAgain } from './terminal/actOnStart.svelte'

// Start an agent as it was filled in when its words went to Factory, for Back to open again. In this page's memory only:
// what was typed is never put in the address, the history or browser storage.
type Left = { at: string; again: StartAgain; opener: HTMLElement | null }
let left: Left | undefined
let back = $state.raw<Left>()

/** The form goes, for Factory: called while the address is still its page's. */
export function leaveForm(again: StartAgain, opener: HTMLElement | null, at = location.pathname) { left = { at, again, opener } }
/** Its work went on in Factory, or the person signed out: Back brings no form. */
export function dropForm() { left = back = undefined }
/** Back from Factory: the page it was opened from may take it. */
export function formBack() { back = left?.at === location.pathname ? left : undefined; left = undefined }
/** The form to open again, once: a page asks when it has what the form reads. */
export function takeForm(): Left | undefined {
  const form = back
  if (form) back = undefined
  return form
}
