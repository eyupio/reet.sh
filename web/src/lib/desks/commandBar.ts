// What the desk's command bar suggests: folders of the shell's current folder to cd into, and the commands the person
// ran or saved. Pure, so it is tested without a browser. Nothing here runs anything.
import { hasHiddenChars } from '../terminal/api'
import type { GafferTurn } from '../api'

export type Suggestion = { text: string; label: string; kind: 'folder' | 'recent' | 'saved' | 'gaffer' }
export type Folder = { name: string; hidden?: boolean }

/** The hand-off row: whatever is typed can be given to Gaffer instead of run by the shell. Null for an empty line or
 *  one with a hidden character. */
export const askGaffer = (input: string): Suggestion | null => input.trim() && !hasHiddenChars(input) ? { text: input.trim(), label: 'Ask Gaffer to do this', kind: 'gaffer' } : null

/** The path being typed as the last word of a command: the part up to its last slash, and the name begun after it.
 *  Null for an empty line, the command word itself, a dangling backslash, or a $, glob or backtick the shell would
 *  expand in the last word, and for shell escaping inside double quotes. Quotes and backslashes are removed from dir
 *  and prefix, so single-quoted content is literal; a backslash that the shell keeps inside double quotes is kept. */
export function pathToken(input: string): { head: string; dir: string; prefix: string } | null {
  let wordStart = -1, seenWord = false, quote = '', escaped = false, special = false, bad = false
  for (let i = 0; i < input.length; i++) {
    const ch = input[i]
    if (escaped) { escaped = false; continue }
    if (quote === "'") { if (ch === "'") quote = ''; continue }
    // Inside double quotes $ and a backtick still expand, and a backslash is only special before $ ` " \ or a newline.
    if (quote === '"') {
      if (ch === '"') quote = ''
      else if (ch === '\\') { if (i + 1 >= input.length || '$`"\\\n'.includes(input[i + 1])) bad = true }
      else if (ch === '$' || ch === '`') bad = true
      continue
    }
    if (ch === '\\') { wordStart = wordStart < 0 ? i : wordStart; seenWord = true; escaped = true; continue }
    if (ch === "'" || ch === '"') { wordStart = wordStart < 0 ? i : wordStart; seenWord = true; quote = ch; continue }
    if (/\s/.test(ch)) { if (wordStart >= 0) wordStart = -1; special = false; bad = false; continue }
    wordStart = wordStart < 0 ? i : wordStart; seenWord = true
    if ('$*?`'.includes(ch)) special = true
  }
  if (escaped || bad || !seenWord) return null
  if (wordStart < 0) wordStart = input.length
  const head = input.slice(0, wordStart)
  if (!head.trim() || special) return null
  let word = '', q = '', lit = false
  for (const ch of input.slice(wordStart)) {
    if (lit) { word += ch; lit = false }
    else if (q === "'") { if (ch === "'") q = ''; else word += ch }
    else if (q === '"') { if (ch === '"') q = ''; else word += ch }
    else if (ch === '\\') lit = true
    else if (ch === "'" || ch === '"') q = ch
    else word += ch
  }
  // A leading ~ that was quoted or escaped is a literal folder name, not home: keep it from resolving or expanding as ~.
  if (word.startsWith('~') && input[wordStart] !== '~') word = `./${word}`
  const cut = word.lastIndexOf('/') + 1
  return { head, dir: word.slice(0, cut), prefix: word.slice(cut) }
}

/** The folder a typed path part names, from the shell's folder: absolute, ~ for home, or relative with . and .. */
export function resolveDir(base: string, home: string, dir: string): string {
  const from = dir.startsWith('/') ? '' : dir === '~' || dir.startsWith('~/') ? home : base
  const parts = from.split('/').filter(Boolean)
  for (const part of dir.replace(/^~/, '').split('/')) {
    if (part === '..') parts.pop()
    else if (part && part !== '.') parts.push(part)
  }
  return (from.startsWith('~') ? '' : '/') + parts.join('/')
}

/** A file name as one shell word. */
export const shellWord = (name: string) => /^[\w@%+=:,.-]+$/.test(name) ? name : `'${name.replaceAll("'", "'\\''")}'`

/** A typed path as one shell word: each part quoted as needed, with a leading ~ or ~user and . and .. left bare so the
 *  shell still expands them. A folder name is quoted with shellWord instead, so a folder literally called ~ stays literal. */
export const shellPath = (path: string) => path.split('/')
  .map((part, i) => part === '' || part === '.' || part === '..' || (i === 0 && part.startsWith('~')) ? part : shellWord(part))
  .join('/')

/** Up to `max` suggestions for what is in the bar. Empty: the next actions (cd into a folder here, then recent and saved
 *  commands). Typing: commands and folders that match, putting folders first for cd and explicit paths. A command
 *  with a hidden character (a line break, a control character) is never suggested: the bar runs what it shows.
 *  shortcut: folders only, and command names from what was run or saved, so a file name and a command never run before
 *  complete nothing. Read the machine's files and its PATH when the bar is meant to replace the shell's own Tab. */
export function suggest(input: string, from: { folders: Folder[]; parent?: boolean; recent: string[]; saved: string[] }, max = 12): Suggestion[] {
  const out: Suggestion[] = [], seen = new Set<string>()
  const add = (text: string, label: string, kind: Suggestion['kind']) => {
    if (seen.has(text) || text === input || hasHiddenChars(text)) return
    seen.add(text); out.push({ text, label, kind })
  }
  const typed = input.trimStart(), token = pathToken(input)
  const commands = () => {
    for (const [list, kind] of [[from.recent, 'recent'], [from.saved, 'saved']] as const)
      for (const line of list) { const command = line.trim(); if (command && command.startsWith(typed)) add(command, command, kind) }
  }
  const pathsFirst = !token || /^\s*cd\s+/.test(token.head) || !!token.dir
  if (!pathsFirst) commands()
  if (!typed) {
    // Half the row at most, so the commands keep a place beside a folder of many folders.
    for (const f of from.folders.filter(f => !f.hidden).slice(0, max / 2)) add(`cd ${shellWord(f.name)}/`, `cd ${f.name}/`, 'folder')
    if (from.parent) add('cd ..', 'cd ..', 'folder')
  } else if (token) {
    const prefix = token.prefix.toLowerCase()
    const matching = from.folders.filter(f => f.name.toLowerCase().startsWith(prefix) && (!f.hidden || prefix.startsWith('.')))
    // Keep real matches near the top without guessing the machine's case-sensitivity.
    matching.sort((a, b) => Number(b.name.startsWith(token.prefix)) - Number(a.name.startsWith(token.prefix)))
    for (const f of matching) {
      if (out.length >= max) break
      add(`${token.head}${shellPath(token.dir)}${shellWord(f.name)}/`, `${f.name}/`, 'folder')
    }
  }
  if (pathsFirst) commands()
  return out.slice(0, max)
}

const SHELL_FENCE = /^(?:|sh|bash|shell|zsh|fish|console|terminal)$/i
const CONTROL = /^(?:if|then|else|elif|fi|for|while|until|case|esac|do|done|function|select|\{|\(|\))(?:\s|$|[;|&)])/
// A block whose lines depend on each other cannot be split into safe one-line pastes: keep no command from it.
function safeShellBlock(lines: string[]): boolean {
  for (const raw of lines) {
    const line = raw.trim()
    if (!line || line.startsWith('#')) continue
    if (CONTROL.test(line) || /(?:\\|\|\||\||&&|\{\s*$|\b(?:then|do|else))$/.test(line) || line.includes('<<')) return false
    let quote = '', escaped = false
    for (const ch of line) {
      if (escaped) { escaped = false; continue }
      if (ch === '\\' && quote !== "'") { escaped = true; continue }
      if (quote === "'") { if (ch === "'") quote = '' }
      else if (quote === '"') { if (ch === '"') quote = '' }
      else if (ch === "'" || ch === '"') quote = ch
    }
    if (quote || escaped) return false
  }
  return true
}

/** The commands in one Gaffer answer and its terminal tool calls: safe fenced shell blocks, inline code that reads
 *  like a command, and exact pending terminal proposals, deduplicated in order. Each is one line the bar may paste;
 *  executed tool calls and multi-line shell control flow are never offered. */
export function gafferCommands(turn: Pick<GafferTurn, 'answer' | 'tools'>): string[] {
  const out: string[] = [], seen = new Set<string>()
  const add = (raw: string) => {
    const trimmed = raw.trim()
    const command = trimmed.replace(/^\$\s+/, '')
    if (!command || trimmed.startsWith('#') || /[\r\n\u0000-\u0008\u000b-\u001f\u007f]/.test(command) || seen.has(command)) return
    seen.add(command)
    out.push(command)
  }
  for (const tool of turn.tools ?? [])
    if (tool.state === 'pending' && tool.terminalAction?.kind === 'command' && tool.terminalAction.command) add(tool.terminalAction.command)
  const answer = turn.answer ?? ''
  for (const block of answer.matchAll(/```([^\n`]*)\n([\s\S]*?)```/g)) {
    if (!SHELL_FENCE.test(block[1].trim())) continue
    const lines = block[2].split('\n')
    if (!safeShellBlock(lines)) continue
    for (const line of lines) add(line)
  }
  for (const span of answer.matchAll(/`([^`\n]+)`/g)) {
    const text = span[1].trim()
    if (/^[a-z:.][\w.-]*$/.test(text) || (/\s/.test(text) && /^[a-z:.]/i.test(text))) add(text)
  }
  return out.slice(0, 12)
}
