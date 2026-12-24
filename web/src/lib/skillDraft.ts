import { parseFrontmatter, sanitizeSkillName } from './skillImport'

type Draft = { slug: string; description: string; body: string }

// The header as the server finds it.
const HEADER = /^---\r?\n([^]*?)\r?\n---\r?\n/
// A value all on its own line that reads the same to every YAML reader: quoted, or plain with no comment after it.
const SIMPLE = /^(?:"(?:[^"\\]|\\(?:["\\/bfnrt]|u[\da-fA-F]{4}))*"|'(?:[^']|'')*'|(?![-?:](?:\s|$)|[[\]{},#&*!|>%@`"'])(?:(?!:(?:\s|$)|\s#).)*)$/

// Whether the value beside another key can be YAML, so the server reads the header too. goesOn: lines under it are part
// of it, and may close its quote or bracket.
function canBeYaml(value: string, goesOn: boolean): boolean {
  if (/^["'[{]/.test(value)) {
    if (goesOn) return true
    const rest = value.replace(/"(?:[^"\\]|\\.)*"|'(?:[^']|'')*'/g, '').replace(/(?:^|\s)#.*$/, '').trim()
    const count = (bracket: RegExp) => rest.match(bracket)?.length
    // The second test: nothing but a bracket, a comma or a colon follows a closed bracket, so not `[file] [format]`.
    return /^(?:[[{].*[\]}])?$/.test(rest) && !/[\]}]\s*[^\]},:\s]/.test(rest) && !/[[{,:]\s*["']/.test(rest) && count(/[[{]/g) === count(/[\]}]/g)
  }
  return /^[|>&!#]/.test(value) || !/^[\]},%@`*]|^[-?:](?:\s|$)|:(?:\s|$)/.test(value.replace(/\s#.*$/, ''))
}

/** A SKILL.md as the editor's fields. also is what else its header sets. Null when the header can't be read simply: the
 *  person edits the plain file then. */
export function readDraft(content: string): { name: string; description: string; also: string[]; body: string } | null {
  const header = HEADER.exec(content)
  const parsed = parseFrontmatter(content)
  if (!header || !parsed) return null
  const lines = header[1].split(/\r?\n/).filter(line => line.trim() && !line.startsWith('#'))
  const keys: string[] = []
  for (const [index, line] of lines.entries()) {
    if (/^(?:\s|-(?:\s|$))/.test(line)) {
      if (!index) return null
      continue // part of the value above
    }
    const [, key, value = ''] = /^([\w.-]+)[ \t]*:(?:[ \t]+(.*))?$/.exec(line) ?? []
    if (!key || keys.includes(key)) return null
    const goesOn = /^(?:\s|-(?:\s|$))/.test(lines[index + 1] ?? '')
    if (key === 'name' || key === 'description' ? goesOn || !SIMPLE.test(value.trim()) : !canBeYaml(value.trim(), goesOn)) return null
    keys.push(key)
  }
  return {
    name: parsed.fields.name ?? '',
    description: parsed.fields.description ?? '',
    also: keys.filter(key => key !== 'name' && key !== 'description'),
    body: parsed.body.replace(/^\n/, ''),
  }
}

// Plain when YAML reads it back as the same text, else quoted: a JSON string is a YAML one.
function scalar(value: string): string {
  const plain = /^[a-z](?:.*\S)?$/i.test(value) && !/:(?:\s|$)|\s#/.test(value) && !/^(?:true|false|null|yes|no|on|off|y|n)$/i.test(value)
  return plain ? value : JSON.stringify(value)
}

/** The SKILL.md with these fields changed and every other line as it was. A header readDraft can't read is left alone. */
export function writeDraft(content: string, change: { name?: string; description?: string; body?: string }): string {
  const draft = readDraft(content)
  if (!draft) return content
  const newline = content.startsWith('---\r') ? '\r\n' : '\n'
  let out = content
  for (const key of ['description', 'name'] as const) {
    const value = change[key]?.replace(/[\p{Cc}\u2028\u2029]+/gu, ' ')
    if (value === undefined || value === draft[key]) continue
    const line = `${key}: ${scalar(value)}`
    const old = new RegExp(`^${key}[ \\t]*:[^\\r\\n]*`, 'm')
    out = old.test(HEADER.exec(out)![1]) ? out.replace(old, () => line) : out.replace(newline, () => newline + line + newline)
  }
  const body = change.body?.replace(/\r\n?/g, '\n')
  if (body === undefined || body === draft.body) return out
  return HEADER.exec(out)![0] + newline + body.replaceAll('\n', newline)
}

/** The text under another name: only the name's line changes, in a header the fields can't show too. */
export const underName = (content: string, name: string) => (readDraft(content) ? writeDraft(content, { name }) : content.replace(/^name[ \t]*:.*$/m, () => `name: ${name}`))

/** What the server would refuse the draft for, and the field to fill in. */
export function missingFromDraft(d: Draft): { field: 'name' | 'description' | 'body'; says: string } | null {
  if (!d.slug) return { field: 'name', says: 'Give it a name to save this' }
  if (sanitizeSkillName(d.slug) !== d.slug) return { field: 'name', says: 'Use lowercase letters, numbers and single hyphens in the name to save this' }
  if (!d.description.trim()) return { field: 'description', says: 'Say when an agent should use it to save this' }
  if (new TextEncoder().encode(d.description.trim()).length > 1024) return { field: 'description', says: 'Shorten “When should an agent use it?” to save this' }
  if (!d.body.trim()) return { field: 'body', says: 'Write some instructions to save this' }
  return null
}

/** The Ready to publish? list. It guides; the server decides. */
export function readyToPublish(d: Draft): { says: string; ok: boolean }[] {
  const prompts = TEMPLATES.flatMap(template => template.body.match(/\[[^\]\n]+\]/g) ?? [])
  return [
    { says: 'Name is valid', ok: missingFromDraft({ ...d, description: 'x', body: 'x' }) === null },
    { says: 'Says when to use it', ok: missingFromDraft({ slug: 'x', description: d.description, body: 'x' }) === null },
    prompts.some(prompt => d.body.includes(prompt))
      ? { says: 'Replace the prompts in [square brackets]', ok: false }
      : { says: 'Has instructions', ok: !!d.body.trim() },
  ]
}

type SaveAction = 'save' | 'publish' | 'update' | 'view'
/** What the save bar says, how loudly, and what it offers. active: it is on the machines. missing is missingFromDraft's sentence.
 *  news: the last save was stopped, as reet holds a version the page did not show: made somewhere else, or by a change of ours
 *  whose answer was lost. moved: that save had given the skill its new name by then. becomes: the name a save gives it, when that
 *  is another. revived: the last save wrote a skill again that had been deleted somewhere else. doubt: whether it is public could
 *  not be read. off: it was taken off the machines for a publish that then failed. The page adds how long ago after Saved. */
export function saveBar(s: { published: boolean; active: boolean; saved: boolean; dirty: boolean; busy: boolean; failed: string; missing: string; news: '' | 'theirs' | 'ours'; moved: boolean; off?: boolean; becomes: string; revived: boolean; doubt: boolean }): { says: string; tone: '' | 'warn' | 'bad'; actions: SaveAction[] } {
  const changed = s.dirty || !s.saved
  const [says, actions]: [string, SaveAction[]] = s.published
    ? changed ? [s.doubt ? 'Unsaved changes' : 'Unsaved changes. The public page still shows the last version.', ['update']] : [s.doubt ? 'This may or may not be public' : 'Published', ['view']]
    : changed ? ['Unsaved changes', ['save', 'publish']] : [s.revived ? 'This skill had been deleted somewhere else, so it was saved again as a draft.' : 'Saved', ['publish']]
  const places = [s.published && 'the public page', s.active && 'your machines'].filter(Boolean).join(' and ')
  const does = [s.becomes && `names it ${s.becomes}`, places && `puts your words on ${places}`].filter(Boolean).join(' and ')
  const over = !changed ? ''
    : s.news === 'ours' ? does && `Your last change did reach reet. Saving now ${does}.`
    : s.news && `This skill was changed somewhere else since you opened it. ${does ? `Saving over it ${does}` : 'Saving replaces that version'}. To read that version first, open it in another tab.`
  const [now, tone]: [string, '' | 'warn' | 'bad'] = s.busy ? ['Saving…', ''] : s.failed ? [s.failed, 'bad'] : changed && s.missing ? [s.missing, '']
    : over ? [(s.moved ? 'The new name is saved, but not your other changes. ' : '') + over, 'warn'] : [says, '']
  // Said after that it is off, the rest need not name the skill again.
  const rest = now.replace(/^This skill/, 'It').replace(/^(reet could not be reached, so) this skill/, '$1 it')
  return { says: s.off && tone ? `This skill is off your machines now. ${rest}` : now, tone, actions: over ? [actions[0]] : actions }
}

/** What New skill can start from. A prompt to replace is in [square brackets], which is how readyToPublish finds one left. */
export const TEMPLATES: { id: 'blank' | 'checklist' | 'reviewer' | 'writer'; name: string; about: string; body: string }[] = [
  { id: 'blank', name: 'Blank', about: 'Start from an empty page', body: '' },
  { id: 'checklist', name: 'Checklist', about: 'Steps to follow every time', body: `# Checklist

## Before you start

[What must be true before the first step?]

## Steps

1. [The first step, and how to tell it worked]
2. [The next step]

## When you finish

[What to check, and what to report back]
` },
  { id: 'reviewer', name: 'Reviewer', about: 'What to look for, and how to say it', body: `# Reviewer

## What to review

[Which files, changes or documents does this cover?]

## What to look for

- [The most important problem to find]
- [Something that is easy to miss]

## How to say it

[How long, in what order, and what to leave out]
` },
  { id: 'writer', name: 'Writer', about: 'Tone, structure and an example', body: `# Writer

## Tone

[Who reads it, and how should it sound?]

## Structure

[Which parts does it have, and in what order?]

## Example

[Paste a short piece that reads just right]
` },
]
