import type InlinePromptMenu from './InlinePromptMenu.svelte'
import { promptTrigger, replacePromptTrigger } from '../terminal/prompts'
import { readPromptLibrary, type PromptLibrary } from './library'

/** A backslash token in a prompt field: where it starts, and what has been typed after it. */
export type PromptTrigger = { start: number; query: string }

/**
 * The saved-prompts menu a backslash token opens by a prompt field: the token it is open for, the library once read (it
 * is read when the menu first opens), and the keys that drive it. A page says when the menu may not open, and puts a
 * picked prompt into its own field.
 */
export class PromptMenu {
  /** The token the menu is open for; null while it is shut. */
  trigger = $state<PromptTrigger | null>(null)
  library = $state<PromptLibrary | null>(null)
  loading = $state(false)
  error = $state('')
  /** The menu component itself, which the arrow keys and Enter go to. */
  el = $state<InlinePromptMenu>()
  // Escape shuts the menu until its token is gone.
  #dismissed = false
  #life: AbortController | undefined
  #blocked: () => boolean

  constructor(blocked: () => boolean) { this.#blocked = blocked }

  async load() {
    if (this.library || this.loading) return
    this.#life?.abort()
    const life = this.#life = new AbortController()
    this.loading = true; this.error = ''
    try { this.library = await readPromptLibrary(life.signal) }
    catch (e) { if (!life.signal.aborted) this.error = e instanceof Error && e.message ? e.message : 'Prompts could not be read. Try again.' }
    finally { if (!life.signal.aborted) this.loading = false }
  }

  open(trigger: PromptTrigger) {
    if (this.#blocked()) return
    this.trigger = trigger
    void this.load()
  }

  close(dismissed = true) {
    this.trigger = null
    if (dismissed) this.#dismissed = true
  }

  /** The field's text changed: a token opens the menu, and no token shuts it and lets it open again. */
  typed(value: string, caret = value.length) {
    const trigger = promptTrigger(value, caret)
    if (!trigger) { this.#dismissed = false; this.trigger = null; return }
    if (!this.#dismissed) this.open(trigger)
  }

  /**
   * Puts a picked prompt's text where the token is. A prompt too long for the field comes back as `error`, and the menu
   * stays open. Otherwise the menu shuts and stays shut until the next token. Null when the menu was not open.
   */
  insert(draft: string, text: string, limitBytes: number) {
    if (!this.trigger) return null
    const out = replacePromptTrigger(draft, this.trigger, text, limitBytes)
    if (!('error' in out)) { this.#dismissed = true; this.trigger = null }
    return out
  }

  /** The keys that drive an open menu. It says whether it took the key; Tab lets go of the menu and the page carries on with it. */
  keys(event: KeyboardEvent): boolean {
    if (!this.trigger) return false
    if (event.key === 'ArrowDown') { event.preventDefault(); this.el?.move(1); return true }
    if (event.key === 'ArrowUp') { event.preventDefault(); this.el?.move(-1); return true }
    if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); this.close(true); return true }
    if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) { event.preventDefault(); this.el?.choose(); return true }
    if (event.key === 'Tab') this.close(false)
    return false
  }
}
