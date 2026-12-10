// What waits for the person, by one rule for every page: Home's Waiting for you, the bell, the tab title. It takes what
// the pages read (sessions, the Factory's outcomes, Gaffer's goals) and gives the entries; each page only draws them.
import type { GafferGoalOverview, GafferOutcome, NewSkill } from '../api'
import type { MachineHealth, TerminalSession } from '../terminal/api'
import { approvalOf, foldGafferGoals, needsYou, type NeedCard, type SessionOwner } from '../home'
import { factoryItems, type FactoryItem } from '../factory/factoryList'
import { homeWaiting, type GoalNeed, type WaitingEntry } from './homeWaiting'
import { offDesks, type DeskRef } from './deskSessions'

export type WhatWaits = { entries: WaitingEntry[]; items: FactoryItem[]; cards: NeedCard[] }

const sessionHref = (agentId: string, id: string) => `/sessions?agent=${encodeURIComponent(agentId)}&session=${encodeURIComponent(id)}`

/** `outcomes` may include archived ones (they are left out); `goals` undefined means not read. A session on a desk
 *  (`desks`) waits here only while it holds an approval or a question to answer, and then opens at its pane on that desk;
 *  a bell, a finish or a failure on a desk does not, nor does a Gaffer goal on one: a desk recovers those itself. A
 *  pipeline's session stays its item, on a desk or not.
 *  `newSkills` are the skills New on a machine (the Skills page's newOnMachines): one entry for them all, opening their
 *  review on the Skills page. */
export function whatWaits(
  sessions: TerminalSession[],
  now: number,
  owners: ReadonlyMap<string, SessionOwner>,
  machines: readonly Pick<MachineHealth, 'agentId' | 'host'>[],
  outcomes: GafferOutcome[],
  goals: GafferGoalOverview[] | undefined,
  desks?: readonly DeskRef[],
  newSkills: readonly NewSkill[] = [],
): WhatWaits {
  const floor = outcomes.filter(record => !record.archivedAt)
  const byConversation = new Map((goals ?? []).map(row => [row.goal.conversationId, row]))
  const held = new Map(sessions.flatMap(s => s.pendingPermission?.permissionId ? [[s.id, s.pendingPermission] as const] : []))
  const items = factoryItems(floor, byConversation, new Set(held.keys()))
  const pipelineSessions = new Set(items.map(item => item.sessionId).filter(Boolean))
  const off = offDesks(sessions, desks, pipelineSessions)
  const offIds = new Set(off.map(s => s.id))
  // A desk session's card is kept only while something is held open for an answer (a card a look cannot clear).
  const deskOf = new Map((desks ?? []).flatMap(d => d.template ? [] : d.sessions.map(id => [id, d] as const)))
  const onDesks = needsYou(sessions.filter(s => !offIds.has(s.id)), now, owners, machines)
    .filter(card => card.kind === 'waiting' && !card.markSeen)
    .map(card => { const d = deskOf.get(card.sessionId)!; return { ...card, href: `/desks/${encodeURIComponent(d.id)}#${encodeURIComponent(card.sessionId)}`, where: [card.where, `Desk ${d.name}`].filter(Boolean).join(' · ') } })
  // A goal on a session that already has a card is that card's second reason.
  const cards = [...foldGafferGoals(needsYou(off, now, owners, machines), goals).cards, ...onDesks]
  // A pipeline's own goals (each stage's conversation, and the ones it retired) are its item, never a goal entry; an
  // archived pipeline's goals are not entries either.
  const piped = new Set(outcomes.flatMap(record => record.sessions.flatMap(piece => [piece.conversationId, ...(piece.stages ?? []).map(stage => stage.conversationId), ...(piece.retired ?? [])])).filter((id): id is string => !!id))
  const host = (agentId: string) => machines.find(m => m.agentId === agentId)?.host ?? ''
  const needs: GoalNeed[] = (goals ?? []).flatMap(row => {
    const id = row.session?.id || row.goal.sessionId
    // A goal on a desk session is left out: that session is in `sessions` but not in `off`.
    if (!row.attention || !id || piped.has(row.goal.conversationId) || (!offIds.has(id) && sessions.some(s => s.id === id))) return []
    const agentId = row.session?.agentId ?? sessions.find(s => s.id === id)?.agentId ?? ''
    return [{
      id: row.goal.conversationId, sessionId: id, title: row.session?.title || sessions.find(s => s.id === id)?.title || 'A session',
      where: [owners.get(id)?.name, host(agentId)].filter(Boolean).join(' · '), href: sessionHref(agentId, id),
      reason: row.reason ?? '', since: row.goal.updatedAt,
    }]
  })
  const entries = homeWaiting(items, cards, needs).map((entry): WaitingEntry => {
    if (entry.source !== 'factory' || entry.item.kind !== 'approval') return entry
    const pending = held.get(entry.item.sessionId)
    return pending ? { ...entry, approval: approvalOf(pending) } : entry
  })
  const skills = newSkillsEntry(newSkills)
  if (skills) {
    entries.push(skills)
    entries.sort((a, b) => a.since - b.since || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
  }
  return { entries, items, cards }
}

/** One entry for every skill New on a machine: "2 new skills on Elitebook", or on how many machines. */
export function newSkillsEntry(newSkills: readonly NewSkill[]): WaitingEntry | null {
  if (!newSkills.length) return null
  const hosts = [...new Set(newSkills.flatMap(skill => skill.copies.map(copy => copy.host)))]
  const count = newSkills.length
  const where = hosts.length === 1 ? hosts[0] : `${hosts.length} machines`
  const seen = newSkills.flatMap(skill => skill.copies.map(copy => copy.seenAt ?? 0)).filter(at => at > 0)
  return { source: 'skills', id: 'skills:new', since: seen.length ? Math.min(...seen) : 0, count, text: `${count} new skill${count === 1 ? '' : 's'} on ${where}`, href: '/skills?review=new' }
}
