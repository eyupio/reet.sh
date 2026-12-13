// The terminal's inline suggestions: what the person has typed here, commands they saved or ran before, and the
// controller reference. Pure, so it is tested without a browser. Nothing here sends anything.

export const REFERENCE_COMMANDS = ['reet terminal status', 'reet terminal start', 'reet terminal stop', 'reet terminal restart']

export type CommandSuggestion = { command: string; source: 'pane' | 'saved' | 'history' | 'reference' }
export type SuggestionSources = { pane: string[]; saved: string[]; history: string[]; reference?: string[] }

/** One line with control characters never completes: the shell would run more than the line shows. */
const usable = (command: string) => command.trim().length > 0 && !/[\r\n\t\x00-\x1f\x7f]/.test(command)

/** Up to `max` commands that begin with what is typed, in a fixed source order: this pane, saved, history, reference.
 *  The typed line itself and repeats are left out. */
export function suggestCommands(typed: string, sources: SuggestionSources, max = 8): CommandSuggestion[] {
  const line = typed.trimStart(), out: CommandSuggestion[] = [], seen = new Set<string>()
  if (!line) return out
  const lists: [CommandSuggestion['source'], string[]][] = [['pane', sources.pane], ['saved', sources.saved], ['history', sources.history], ['reference', sources.reference ?? []]]
  for (const [source, list] of lists) {
    for (const raw of list) {
      const command = raw.trim()
      if (!usable(command) || command === line || seen.has(command) || !command.startsWith(line)) continue
      seen.add(command); out.push({ command, source })
      if (out.length >= max) return out
    }
  }
  return out
}

/** What the line becomes after one chunk of terminal input, and the line submitted by Enter, if any.
 *  Tab stops tracking because completion rewrites the line behind us; other escape sequences leave it alone.
 *  shortcut: line editing beyond Backspace and Ctrl+U (Ctrl+W, Ctrl+K, shell history) is not followed, so the
 *  suggestions can be a keystroke behind until the next Enter. */
export function lineAfterInput(prevLine: string, value: string): { line: string; submitted: string | null } {
  if (value.startsWith('\x1b')) return { line: prevLine, submitted: null }
  let line = prevLine, submitted: string | null = null
  for (const ch of value) {
    if (ch === '\r' || ch === '\n') { if (line.trim()) submitted = line; line = '' }
    else if (ch === '\x7f' || ch === '\b') line = Array.from(line).slice(0, -1).join('')
    else if (ch === '\x15' || ch === '\x03') line = ''
    else if (ch === '\t') line = ''
    else if (ch >= ' ') line += ch
  }
  return { line, submitted }
}

type EchoBuffer = {
  type: string
  baseY: number
  cursorX: number
  cursorY: number
  getLine: (row: number) => { translateToString: (trim?: boolean) => string } | undefined
}
type EchoTerminal = { buffer: { active: EchoBuffer } }

/** Whether the shell has echoed the typed line to the screen, with the cursor still at its end. A password prompt,
 *  a program that hides input, or a cursor moved back into the line does not match and gets no suggestions. */
export function echoMatches(term: EchoTerminal | null | undefined, line: string): boolean {
  if (!term || !line.trim()) return false
  const buffer = term.buffer.active
  if (buffer.type !== 'normal') return false
  // getLine takes an absolute buffer row, so add the scrollback above the viewport to the on-screen cursor row.
  const cursorRow = buffer.baseY + buffer.cursorY
  // The row is read up to the cursor, not trimmed: a space typed after `cd` is part of the line, and only blank cells
  // may follow the cursor.
  const row = buffer.getLine(cursorRow)?.translateToString(false) ?? ''
  if (row.slice(buffer.cursorX).trim()) return false
  let text = row.slice(0, buffer.cursorX)
  for (let above = cursorRow - 1; above >= 0 && text.length <= line.length + 2; above--) text = (buffer.getLine(above)?.translateToString(true) ?? '') + text
  return text.endsWith(line)
}
