import { SvelteMap } from 'svelte/reactivity'
import type { Doubt } from './projectVariables'

// What a page must go on saying about projects' variables until it is settled or dismissed, in this tab and over a reload:
// names, sites and dates, never a value. A deliberate sign-out forgets it.

const DOUBTS = 'reet.variable-doubts', KEPT = 'reet.kept-notes'
// An entry that lacks what it should hold is dropped: what reads it later would throw.
function read<T>(key: string, whole: (entry: any) => boolean): T[] {
  try { const was = JSON.parse(sessionStorage.getItem(key) ?? '[]'); return Array.isArray(was) ? was.filter(whole) : [] } catch { return [] }
}
const wholeDoubt = (d: any): boolean => typeof d?.name === 'string' && (d.kind === 'save' || d.kind === 'remove') && (d.was == null || typeof d.was === 'number')
  && typeof d.answered === 'boolean' && typeof d.at === 'number' && typeof d.real === 'boolean' && Array.isArray(d.routes) && d.routes.every((r: unknown) => typeof r === 'string')
function write(key: string, all: unknown[]) {
  try { if (all.length) sessionStorage.setItem(key, JSON.stringify(all)); else sessionStorage.removeItem(key) } catch { /* said for as long as the page is open */ }
}

/** The changes whose answers were lost, by `project/name`. */
export const doubts = new SvelteMap<string, Doubt>(read<[string, Doubt]>(DOUBTS, e => Array.isArray(e) && typeof e[0] === 'string' && wholeDoubt(e[1])))
export function setDoubt(key: string, doubt: Doubt | null | undefined) {
  if (doubt) doubts.set(key, doubt)
  else doubts.delete(key)
  write(DOUBTS, [...doubts])
}

/** How often a change to a project ended after the section that made it had gone: another one that is open reads again. */
export const endedAway = new SvelteMap<string, number>()

type Note = { id: number; user: number; project: string; text: string }
let lastId = 0
/** Messages that ask for something to be done, each until it is dismissed, the newest first. */
const kept = $state<Note[]>(read<Note>(KEPT, n => typeof n?.user === 'number' && typeof n.project === 'string' && typeof n.text === 'string').reverse().map(n => ({ ...n, id: ++lastId })).reverse())
// Whoever is signed in, as App says: another account in this tab is not shown them.
let owner = $state<number | null>(null)
export function setNotesOwner(id: number | null) { owner = id }
export const keptNotes = (): Note[] => kept.filter(n => n.user === owner)
function drop(at: number) { if (at >= 0) kept.splice(at, 1) }
/** Starts with the project's name. Two projects can share one, so the id tells whether it is the same said again. */
export function keepNote(project: { id: string; name: string }, message: string) {
  if (owner === null) return
  const text = `${project.name}: ${message}`
  drop(kept.findIndex(n => n.user === owner && n.project === project.id && n.text === text))
  kept.unshift({ id: ++lastId, user: owner, project: project.id, text })
  write(KEPT, kept)
}
export function dismissNote(note: Note) {
  drop(kept.findIndex(n => n.id === note.id))
  write(KEPT, kept)
}

/** `setDoubt` for one change, which writes nothing once whoever started it has signed out or is not who is signed in. */
export function doubtsOfOwner(): typeof setDoubt {
  const by = owner
  return (key, doubt) => { if (by !== null && owner === by) setDoubt(key, doubt) }
}

export function forgetProjectNotes() {
  owner = null // from now, and not only once the server has answered the sign-out
  doubts.clear(); kept.length = 0
  write(DOUBTS, []); write(KEPT, [])
}
