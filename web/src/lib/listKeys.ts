// Keyboard control of a list page: `/` goes to its search, the arrow keys, Home and End move between its rows. A row's name
// button carries data-row; Enter opens it because it is a button. Nothing here acts while a dialog is open.
const usable = (event: KeyboardEvent) =>
  !event.defaultPrevented && !event.ctrlKey && !event.metaKey && !event.altKey && !document.querySelector('dialog[open]')
export const typingIn = (target: EventTarget | null) =>
  target instanceof HTMLElement && (target.isContentEditable || !!target.closest('input, textarea, select'))

/** Listen on the capture phase: the top bar takes `/` for Jump on every page that does not want it. */
export function slashKey(event: KeyboardEvent, search?: HTMLElement) {
  if (event.key !== '/' || !search || !usable(event) || typingIn(event.target)) return
  event.preventDefault()
  search.focus()
}

/** Moves focus along the rows of `list` and returns the row it lands on. Down from the search field is the first row, and up from the first row is the search field. */
export function rowKey(event: KeyboardEvent, list?: HTMLElement, search?: HTMLElement): HTMLElement | undefined {
  if (!list || event.shiftKey || !usable(event)) return
  const rows = [...list.querySelectorAll<HTMLElement>('[data-row]')]
  const at = rows.indexOf(event.target as HTMLElement)
  if (at < 0 && !(event.key === 'ArrowDown' && search && event.target === search)) return
  const to = event.key === 'ArrowDown' ? at + 1 : event.key === 'ArrowUp' ? at - 1 : event.key === 'Home' ? 0 : event.key === 'End' ? rows.length - 1 : undefined
  if (to === undefined) return
  event.preventDefault()
  if (to < 0) search?.focus()
  rows[to]?.focus()
  return rows[to]
}

/** Whether Escape should close what is open: not while typing, and not when something inside has answered it already. */
export const closeKey = (event: KeyboardEvent) => event.key === 'Escape' && usable(event) && !typingIn(event.target)
