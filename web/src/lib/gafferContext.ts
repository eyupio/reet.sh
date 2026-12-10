import { writable } from 'svelte/store'

export type GafferSessionContext = { id: string; title: string; structured: boolean; model: string; tool: string; machine?: string }
// The active workspace publishes identity only. This is a UI scope selector,
// never permission to read the worker's conversation or send it instructions.
export const gafferSessionContext = writable<GafferSessionContext | null>(null)

// The companion owns its conversation; the worker exposes only a nearby entry point.
// `ask` puts words in the composer for the session in scope: the Desk command bar hands a typed instruction over this way.
// `done` says whether the words were taken; a draft already there is only changed once the person chooses Append or Replace.
export type GafferChatEntry = (opener: HTMLElement, intent?: 'followed', ask?: string, done?: (taken: boolean) => void) => void
export const gafferChatEntry = writable<GafferChatEntry | null>(null)
// Refresh read-only summaries after an explicit goal change. This grants no access.
export const GAFFER_GOALS_CHANGED = 'reet:gaffer-goals-changed'
