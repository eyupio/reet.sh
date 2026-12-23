// A terminal's tools, described once: what each is called, its icon, why it cannot be used just now and what it runs.
// The row of a desk and of a session, their ⋯ menus and the command palette all draw from this list, so a tool has one
// name and one rule wherever it is met. TerminalPane does the work.
import type { TerminalIconName } from './icons'
import type { TerminalActions } from './TerminalPane.svelte'

export type ToolId = 'search' | 'compose' | 'commands' | 'history' | 'earlier' | 'copy' | 'copyScreen' | 'select'
  | 'paste' | 'attach' | 'interrupt' | 'prompts' | 'skills' | 'suggested' | 'appearance'

export type PaneTool = {
  id: ToolId
  /** The button's name, for a screen reader and on hover. */
  name: string
  /** The same in a menu. */
  label: string
  /** Drawn in the row; a menu uses words. */
  icon?: TerminalIconName
  /** What it does, in a few words, with its key where it has one. */
  hint: string
  /** Why it cannot be used now, as a sentence; '' when it can. */
  off: string
  pressed?: boolean
  /** Something waits in it (an unsent message). */
  dot?: boolean
  run: (opener?: HTMLElement) => void
}

/** What a row or a menu draws: a tool of the terminal, or a page's own (a split, Zoom). */
export type Tool = Omit<PaneTool, 'id'> & { id: string }

/** Drawn as buttons in the row. */
export const ROW_TOOLS: ToolId[] = ['search', 'compose', 'commands', 'history']
/** Those that stay when the row is short of room, and on a phone. The rest go to the ⋯ menu. */
export const TIGHT_TOOLS: ToolId[] = ['search', 'commands']
/** In words in the ⋯ menu. Appearance is there too, under View. */
export const MENU_TOOLS: ToolId[] = ['earlier', 'copy', 'copyScreen', 'select', 'paste', 'attach', 'interrupt', 'prompts', 'skills', 'suggested']

const FOR_AGENTS = 'Skills are for an agent’s pane.'

/** The tools of the terminal `a`, or of a pane that has none. */
export function paneTools(a: TerminalActions | undefined): PaneTool[] {
  const none = a ? '' : 'This pane has no terminal running.'
  const reading = none || (a!.scrollback ? 'Go back to live output first.' : '')
  const sending = reading || (a!.live ? '' : 'Not connected just now.')
  return [
    { id: 'search', name: 'Search', label: 'Search', icon: 'search', hint: 'Search terminal output', off: none, pressed: !!a?.searching, run: () => a?.search() },
    { id: 'compose', name: a?.draft ? 'Compose, unsent message kept' : 'Compose', label: 'Compose', icon: 'compose', hint: 'Write or dictate a message, then send it as one paste', off: reading, dot: !!a?.draft, run: () => a?.compose() },
    { id: 'commands', name: 'Saved commands', label: 'Saved commands', icon: 'commands', hint: 'Your saved commands', off: none, run: () => a?.commands() },
    { id: 'history', name: 'Recent history', label: 'Recent history', icon: 'history', hint: 'Find saved shell commands or read terminal output', off: none, run: () => a?.history() },
    { id: 'earlier', name: 'Earlier output', label: 'Earlier output', hint: 'Read earlier terminal output', off: none, pressed: !!a?.scrollback, run: () => a?.earlierOutput() },
    { id: 'copy', name: 'Copy selection', label: 'Copy', hint: 'Copy selected output', off: none, run: () => a?.copy() },
    { id: 'copyScreen', name: 'Copy screen', label: 'Copy the screen', hint: 'Copy the visible screen', off: reading, run: () => a?.copyScreen() },
    { id: 'select', name: 'Select text', label: 'Select text', hint: 'Select terminal text', off: reading, run: () => a?.selectText() },
    { id: 'paste', name: 'Paste', label: 'Paste', hint: 'Paste clipboard', off: sending, run: () => a?.paste() },
    { id: 'attach', name: 'Attach image', label: 'Attach', hint: 'Attach a PNG, JPEG, GIF or WebP image', off: none || (a!.uploadsOff ? 'Image uploads are off on this machine.' : a!.uploadsSupported ? '' : 'Update reet on that machine to attach images.'), run: () => a?.attach() },
    { id: 'interrupt', name: 'Interrupt shell', label: 'Interrupt', hint: 'Interrupt · Ctrl+C', off: sending, run: () => a?.interrupt() },
    { id: 'prompts', name: 'Prompts', label: 'Prompts', hint: 'Insert one of your saved prompts', off: none, run: opener => a?.prompts(opener) },
    { id: 'skills', name: 'Skills', label: 'Skills', hint: 'Insert a skill into the agent', off: none || (a!.skills ? a!.skillsOff : FOR_AGENTS), run: () => a?.openSkills() },
    { id: 'suggested', name: 'Suggested skills', label: 'Suggested skills', hint: 'Suggested system and personal skills for this task', off: none || (a!.canSuggest ? '' : FOR_AGENTS), run: () => a?.suggestSkills() },
    { id: 'appearance', name: 'Appearance', label: 'Appearance', hint: 'Theme, text size and cursor', off: none, run: () => a?.appearance() },
  ]
}
