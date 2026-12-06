import { writable } from 'svelte/store'
import type { ChatUsage } from './chatUsage'

/** What each chat's agent last reported, as read in this visit. The chat pane keeps its own chat's figure fresh; the
 *  session Overview and the hover card show what is here and read once when it is not. Only the last 64 are kept. */
export const chatUsages = writable<Record<string, ChatUsage>>({})
export function rememberChatUsage(id: string, usage: ChatUsage) {
  chatUsages.update(all => Object.fromEntries(Object.entries({ ...all, [id]: usage }).slice(-64)))
}
