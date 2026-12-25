// How terminals look in this browser: one set of choices that every pane on the page follows, so a change in one shows
// in all of them at once. Only the colour theme can differ from one machine to the next.
import { writable } from 'svelte/store'
import { FONT_MAX, FONT_MIN } from './sizing'
import { paletteFor, terminalPalettes, type CursorShape } from './themes'

export type Spacing = 'tight' | 'normal' | 'roomy'
export const LINE_HEIGHT: Record<Spacing, number> = { tight: 1, normal: 1.1, roomy: 1.3 }
export type Look = {
  /** A theme's id, or 'system' to follow the app. */
  palette: string
  /** null: the screen's own default, smaller on a phone. */
  font: number | null
  cursor: CursorShape
  spacing: Spacing
  copyOnSelect: boolean
  suggest: boolean
  /** The machines with a theme of their own, by agent id. */
  machines: Record<string, string>
}

const KEYS = { palette: 'reet-terminal-palette', font: 'reet-terminal-font', cursor: 'reet-terminal-cursor', spacing: 'reet-terminal-spacing', copyOnSelect: 'reet-terminal-copy-on-select', suggest: 'reet-terminal-suggest', machines: 'reet-terminal-machine-palettes' } satisfies Record<keyof Look, string>
const known = (id: unknown): id is string => id === 'system' || terminalPalettes.some(p => p.id === id)

/** Each setting is read on its own: one that is missing, damaged or no longer offered gives its default. */
export function readLook(get: (key: string) => string | null): Look {
  const of = (name: keyof Look) => { try { return get(KEYS[name]) } catch { return null } }
  const palette = of('palette'), font = Number(of('font')), cursor = of('cursor'), spacing = of('spacing')
  let machines: Record<string, string> = {}
  try { machines = Object.fromEntries(Object.entries(JSON.parse(of('machines') ?? '{}') ?? {}).filter((e): e is [string, string] => known(e[1]))) } catch { /* damaged: every machine has the theme for all */ }
  return {
    palette: known(palette) ? palette : 'system',
    font: font >= FONT_MIN && font <= FONT_MAX ? font : null,
    cursor: cursor === 'block' || cursor === 'underline' ? cursor : 'bar',
    spacing: spacing === 'tight' || spacing === 'roomy' ? spacing : 'normal',
    copyOnSelect: of('copyOnSelect') === '1',
    suggest: of('suggest') !== '0',
    machines,
  }
}

export const look = writable<Look>(readLook(key => localStorage.getItem(key)))

/** Tells every pane, and saves what changed in this browser. */
export function setLook(change: Partial<Look>): void {
  look.update(l => ({ ...l, ...change }))
  for (const [name, value] of Object.entries(change) as [keyof Look, Look[keyof Look]][]) {
    try { localStorage.setItem(KEYS[name], typeof value === 'boolean' ? value ? '1' : '0' : typeof value === 'object' ? JSON.stringify(value) : String(value)) } catch { /* the choice holds until the page goes */ }
  }
}

/** The theme for a machine: its own, or the one for all of them. */
export const paletteOn = (l: Look, agentId: string): string => Object.hasOwn(l.machines, agentId) ? l.machines[agentId] : l.palette

/** The colours of a machine's terminal under the page's names, as an inline style, for what stands in its frame. */
export function terminalPaint(l: Look, agentId: string): string {
  const theme = paletteOn(l, agentId), light = paletteFor(theme, false), dark = paletteFor(theme, true)
  const own = (name: 'background' | 'foreground' | 'brightBlack' | 'green' | 'red' | 'yellow' | 'cursor') => `light-dark(${light[name]}, ${dark[name]})`
  return `--card:${own('background')};--ink:${own('foreground')};--ink-soft:${own('foreground')};--muted:${own('brightBlack')};--good:${own('green')};--bad:${own('red')};--warn:${own('yellow')};`
    + `--status-starting:${own('cursor')};--accent-text:${own('cursor')};--focus:${own('cursor')};`
    + '--line-soft:color-mix(in srgb, var(--ink) 16%, var(--card));--line-strong:color-mix(in srgb, var(--ink) 40%, var(--card));'
}

/** Taller lines pull apart the borders programs draw, so those characters come first from a taller cut of the same font
 *  (app.css, reet box …), in which they meet again. */
export const fontFor = (spacing: Spacing): string => `${spacing === 'tight' ? '' : `"reet box ${spacing}", `}"DejaVu Sans Mono", "SFMono-Regular", Consolas, monospace`
