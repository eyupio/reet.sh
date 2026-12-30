import type { ListSkill, SharedList } from './api'

export type CommunityTab = 'lists' | 'skills'

/** Every word of a search must appear somewhere in the record, in any order. */
export function matchesCommunity(query: string, ...fields: (string | undefined)[]): boolean {
  const term = query.trim().toLowerCase()
  if (!term) return true
  const haystack = fields.filter(Boolean).join(' ').toLowerCase()
  return term.split(/\s+/).every((word) => haystack.includes(word))
}

export function filterCommunityLists(lists: SharedList[], query: string): SharedList[] {
  return lists.filter((list) => matchesCommunity(query, list.name, list.description, list.ownerName))
}

export function filterCommunitySkills(skills: ListSkill[], query: string): ListSkill[] {
  return skills.filter((skill) => matchesCommunity(query, skill.name, skill.source, skill.description))
}

/** "3 lists", or "1 of 3 lists" while the search narrows the set. */
export function communityCountLabel(shown: number, total: number, noun: CommunityTab): string {
  const one = noun === 'lists' ? 'list' : 'skill'
  const many = `${one}s`
  if (total === 0) return `No ${many}`
  if (shown === total) return `${total} ${total === 1 ? one : many}`
  return `${shown} of ${total} ${total === 1 ? one : many}`
}

/** What the rack hangs its ribbons by: installs ever, installs this week, or the public lists that hold a skill. */
export type RackMeasure = 'installs' | 'week' | 'lists'

export const RACK_MEASURES: Record<RackMeasure, string> = { installs: 'All time', week: 'This week', lists: 'In lists' }

/** The measures some skill has a figure for, in the order the rack offers them. Built-ins may have no public lists. */
export function rackMeasures(skills: ListSkill[]): RackMeasure[] {
  const out: RackMeasure[] = []
  if (skills.some((s) => s.installs > 0)) out.push('installs')
  if (skills.some((s) => s.installsWeek > 0)) out.push('week')
  out.push('lists')
  return out
}

export function measureOf(skill: ListSkill, measure: RackMeasure): number {
  return measure === 'installs' ? skill.installs : measure === 'week' ? skill.installsWeek : skill.listCount ?? (skill.builtin ? 0 : 1)
}

/** Highest first; a tie keeps the order the API sent. */
export function rankSkills(skills: ListSkill[], measure: RackMeasure): ListSkill[] {
  return skills.map((skill, i) => ({ skill, i }))
    .sort((a, b) => measureOf(b.skill, measure) - measureOf(a.skill, measure) || a.i - b.i)
    .map((x) => x.skill)
}

/** A ribbon's length: where its figure sits between the rack's least and most, mapped onto short..long px. */
export function ribbonLength(value: number, least: number, most: number, short: number, long: number): number {
  if (most <= least) return long
  return Math.round(short + (Math.min(Math.max(value, least), most) - least) / (most - least) * (long - short))
}

/** The figure a ribbon carries: "18.4k", "1,312" or "3 lists". */
export function measureFigure(skill: ListSkill, measure: RackMeasure): string {
  const n = measureOf(skill, measure)
  if (measure === 'lists') return `${n} ${n === 1 ? 'list' : 'lists'}`
  if (skill.builtin && !n) return '·'
  if (measure === 'week') return n.toLocaleString('en-GB')
  return n >= 1e6 ? `${(n / 1e6).toFixed(1).replace(/\.0$/, '')}M` : n >= 1e3 ? `${(n / 1e3).toFixed(1).replace(/\.0$/, '')}k` : String(n)
}

/** The same figure read aloud: "18,420 installs", "1,312 installs this week", "in 3 public lists". */
export function measureWords(skill: ListSkill, measure: RackMeasure): string {
  const n = measureOf(skill, measure)
  const num = n.toLocaleString('en-GB')
  if (measure === 'lists') return `in ${num} public ${n === 1 ? 'list' : 'lists'}`
  if (skill.builtin && !n) return 'Install count unavailable'
  return `${num} ${n === 1 ? 'install' : 'installs'}${measure === 'week' ? ' this week' : ''}`
}
