/** The bytes that turn the text the shell already has into `after`: backspace the changed suffix, then type the new one. */
export function replacementFor(before: string, after: string): string {
  if (before === after) return ''
  const from = Array.from(before), to = Array.from(after)
  let same = 0
  while (same < from.length && same < to.length && from[same] === to[same]) same++
  return '\x7f'.repeat(from.length - same) + to.slice(same).join('')
}

export interface TerminalReplacement {
  beforeinput(event: Pick<InputEvent, 'isComposing'>): void
  input(event: Pick<InputEvent, 'inputType' | 'isComposing'>): void
  keydown(event: Pick<KeyboardEvent, 'keyCode'>): void
  compositionstart(): void
  compositionend(): void
}

/** Bridges the edits to xterm's hidden textarea that xterm does not forward, such as a phone replacing a word. */
export function terminalReplacement({ textarea, send }: { textarea: HTMLTextAreaElement; send: (bytes: string) => void }): TerminalReplacement {
  let before = textarea.value
  let composing = false
  let xtermDeletes = false
  return {
    beforeinput(event) {
      if (composing) return
      before = textarea.value
      if (event.isComposing) composing = true
    },
    input(event) {
      const after = textarea.value
      // A 229 keydown makes xterm send one DEL of its own for the textarea shrink.
      const xtermDel = xtermDeletes ? 1 : 0
      xtermDeletes = false
      if (composing) {
        if (event.isComposing === true) return
        // xterm sends whatever follows the composition's start; send only the part that replaces the old text.
        const bytes = replacementFor(before, after.slice(0, before.length))
        composing = false
        before = after
        if (bytes) send(bytes)
        return
      }
      if (event.inputType === 'insertReplacementText') {
        const bytes = replacementFor(before, after)
        before = after
        if (bytes) send(bytes)
        return
      }
      if (event.inputType === 'deleteContentBackward') {
        const bytes = replacementFor(before, after)
        const removed = Array.from(before).length - Array.from(after).length
        before = after
        // One code point is xterm's own Backspace. A longer deletion needs each DEL, less the one xterm sends.
        if (removed > 1) {
          const correction = bytes.slice(xtermDel)
          if (correction) send(correction)
        }
        return
      }
      before = after
    },
    keydown(event) {
      xtermDeletes = event.keyCode === 229
    },
    compositionstart() {
      composing = true
      before = textarea.value
    },
    compositionend() {
      const start = before
      // xterm sends what follows `start` from its own deferred composition send, which runs before this timer.
      setTimeout(() => {
        if (!composing) return
        composing = false
        const after = textarea.value
        const bytes = replacementFor(start + after.slice(start.length), after)
        before = after
        if (bytes) send(bytes)
      }, 0)
    },
  }
}
