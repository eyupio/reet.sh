import { SvelteMap } from 'svelte/reactivity'
import type { Doubt } from './projectVariables'

// What a page must go on saying about projects' variables until it is settled or dismissed, in this tab and over a reload:
// names, sites and dates, never a value. A deliberate sign-out forgets it.

const DOUBTS = 'reet.variable-doubts', KEPT = 'reet.kept-notes'
function read<T>(key: string): T[] {
  try { const was = JSON.parse(sessionStorage.getItem(key) ?? '[]'); return Array.isArray(was) ? was : [] } catch { return [] }
}
function write(key: string, all: unknown[]) {
  try { if (all.length) sessionStorage.setItem(key, JSON.stringify(all)); else sessionStorage.removeItem(key) } catch { /* said for as long as the page is open */ }
}

/** The changes whose answers were lost, by `project/name`. */
export const doubts = new SvelteMap<string, Doubt>(read<[string, Doubt]>(DOUBTS))
export function setDoubt(key: string, doubt: Doubt | null | undefined) {
  if (doubt) doubts.set(key, doubt)
  else doubts.delete(key)
  write(DOUBTS, [...doubts])
}

/** How often a change to a project ended after the section that made it had gone: another one that is open reads again. */
export const endedAway = new SvelteMap<string, number>()

type Note = { user: number; text: string }
/** Messages that ask for something to be done, each until it is dismissed. */
const kept = $state<Note[]>(read<Note>(KEPT))
// Whoever is signed in, as App says: another account in this tab is not shown them.
let owner = $state<number | null>(null)
export function setNotesOwner(id: number | null) { owner = id }
export const keptNotes = (): Note[] => kept.filter(n => n.user === owner)
export function keepNote(text: string) {
  if (owner === null || keptNotes().some(n => n.text === text)) return
  kept.push({ user: owner, text })
  write(KEPT, kept)
}
export function dismissNote(note: Note) {
  kept.splice(kept.indexOf(note), 1)
  write(KEPT, kept)
}

export function forgetProjectNotes() {
  doubts.clear(); kept.length = 0
  write(DOUBTS, []); write(KEPT, [])
}
