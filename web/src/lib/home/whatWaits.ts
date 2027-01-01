// What waits for the person, by one rule for every page: Home's Waiting for you, the bell, the tab title. It takes what
// the pages read (sessions, the Factory's outcomes, Gaffer's goals) and gives the entries; each page only draws them.
import type { GafferGoalOverview, GafferOutcome, NewSkill } from '../api'
import { startHref, type MachineHealth, type ProjectWork, type SessionStart, type TerminalSession } from '../terminal/api'
import { startRows, startWord } from '../terminal/starts'
import { approvalOf, foldGafferGoals, needsYou, shortAge, type NeedCard, type SessionOwner } from '../home'
import { factoryItems, type FactoryItem } from '../factory/factoryList'
import { urgentDeadline, homeWaiting, type GoalNeed, type WaitingEntry } from './homeWaiting'
import { offDesks, type DeskRef } from './deskSessions'
import { deliveryChip, deliveryStop } from '../factory/stops'

export type WhatWaits = { entries: WaitingEntry[]; items: FactoryItem[]; cards: NeedCard[] }

const sessionHref = (agentId: string, id: string) => `/sessions?agent=${encodeURIComponent(agentId)}&session=${encodeURIComponent(id)}`

/** `outcomes` may include archived ones (they are left out); `goals` undefined means not read. A session on a desk
 *  (`desks`) never waits here, in any state, nor does a Gaffer goal on one: a desk recovers its sessions itself. A
 *  pipeline's session shows as its pipeline's item, on a desk or not.
 *  `newSkills` are the skills New on a machine (the Skills page's newOnMachines): one entry for them all, opening their
 *  review on the Skills page. `work` is what reet microVMs brought back, one entry each, `since` its createdAt (ms).
 *  `starts` are the account's starts of a session: one from the browser waits here while it asks something, or when it
 *  failed and its page has not shown that yet, in place of the session it names. */
export function whatWaits(
  listed: TerminalSession[],
  now: number,
  owners: ReadonlyMap<string, SessionOwner>,
  machines: readonly (Pick<MachineHealth, 'agentId' | 'host'> & { state?: string })[],
  outcomes: GafferOutcome[],
  goals: GafferGoalOverview[] | undefined,
  desks?: readonly DeskRef[],
  newSkills: readonly NewSkill[] = [],
  work: readonly ProjectWork[] = [],
  starts: readonly SessionStart[] = [],
): WhatWaits {
  const { starts: begun, sessions } = startRows(starts.filter(start => start.by === 'browser'), listed)
  const floor = outcomes.filter(record => !record.archivedAt)
  const byConversation = new Map((goals ?? []).map(row => [row.goal.conversationId, row]))
  const held = new Map(sessions.flatMap(s => s.pendingPermission?.permissionId ? [[s.id, s.pendingPermission] as const] : []))
  // A machine whose state is known and is not connected: a pipeline that failed there waits for it. One with no state (a VM
  // named from the sessions) is not taken to be away.
  const away = new Map(machines.flatMap(m => m.state !== undefined && m.state !== 'connected' ? [[m.agentId, m.host] as const] : []))
  const items = factoryItems(floor, byConversation, new Set(held.keys()), away)
  const off = offDesks(sessions, desks)
  const offIds = new Set(off.map(s => s.id))
  // A goal on a session that already has a card is that card's second reason.
  const cards = [...foldGafferGoals(needsYou(off, now, owners, machines), goals).cards, ...startCards(begun, now)]
  // A pipeline's own goals (each stage's conversation, and the ones it retired) are its item, never a goal entry; an
  // archived pipeline's goals are not entries either.
  const piped = new Set(outcomes.flatMap(record => record.sessions.flatMap(piece => [piece.conversationId, ...(piece.stages ?? []).map(stage => stage.conversationId), ...(piece.retired ?? [])])).filter((id): id is string => !!id))
  const host = (agentId: string) => machines.find(m => m.agentId === agentId)?.host ?? ''
  const needs: GoalNeed[] = (goals ?? []).flatMap(row => {
    const id = row.session?.id || row.goal.sessionId
    // A goal on a desk session is left out: that session is in `sessions` but not in `off`.
    if (!row.attention || !id || piped.has(row.goal.conversationId) || (!offIds.has(id) && sessions.some(s => s.id === id))) return []
    const agentId = row.session?.agentId ?? sessions.find(s => s.id === id)?.agentId ?? ''
    // An unconfirmed, blocked or removed instruction is said as what it is, from its saved receipt, unless the controller
    // already gave a reason of its own.
    const stop = !row.reason && row.delivery ? deliveryStop(row.delivery, now) : null
    return [{
      id: row.goal.conversationId, sessionId: id, title: row.session?.title || sessions.find(s => s.id === id)?.title || 'A session',
      where: [owners.get(id)?.name, host(agentId)].filter(Boolean).join(' · '), href: sessionHref(agentId, id),
      reason: row.reason || stop?.cause || '', since: row.goal.updatedAt, ...(stop ? { evidence: stop.evidence, chip: deliveryChip(row.delivery!.state) } : {}),
    }]
  })
  const entries = homeWaiting(items, cards, needs).map((entry): WaitingEntry => {
    if (entry.source !== 'factory' || entry.item.kind !== 'approval') return entry
    const pending = held.get(entry.item.sessionId)
    return pending ? { ...entry, approval: approvalOf(pending) } : entry
  })
  const skills = newSkillsEntry(newSkills)
  if (skills) entries.push(skills)
  entries.push(...work.map((item): WaitingEntry => ({ source: 'work', id: `work:${item.id}`, since: item.createdAt, work: item })))
  entries.sort((a, b) => (urgentDeadline(a, now) ?? Number.MAX_SAFE_INTEGER) - (urgentDeadline(b, now) ?? Number.MAX_SAFE_INTEGER)
    || a.since - b.since || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
  return { entries, items, cards }
}

/** A start that failed unseen or asks something, as the card of a session that does. */
function startCards(starts: SessionStart[], now: number): NeedCard[] {
  return starts.filter(start => start.state === 'failed' && !start.seen || start.state === 'paused').map(start => {
    const failed = start.state === 'failed'
    const at = (failed ? start.endedAt : start.steps.find(step => step.state === 'paused')?.began) ?? start.createdAt
    return {
      kind: failed ? 'failed' : 'waiting', reasons: [failed ? 'failed' : 'question'], label: startWord(start), tone: failed ? 'bad' : 'warn',
      sessionId: `start:${start.requestId}`, start: true, agentId: start.machine.agentId, title: start.title, where: [start.repo, start.machine.host].filter(Boolean).join(' · '),
      href: startHref(start), at, age: shortAge(Math.max(0, now - at)), markSeen: false, worktreeTarget: null,
    }
  })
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
