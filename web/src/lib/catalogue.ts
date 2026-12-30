import type { TerminalMachine } from './terminal/api'

export type CatalogueAgent = { id: string; name: string; models: string[]; effort: boolean; /** False when the agent's chat (Gaffer) has no effort setting, though its terminal does; mirrors terminalproto.ChatTakesEffort. */ chatEffort?: boolean; /** Levels beyond low, medium and high the terminal CLI takes, offered only by a machine with effort-levels-v1. */ moreEfforts?: string[]; enabled: boolean; resume?: boolean; yolo?: boolean; disabledReason?: string }
// The one table of tool names and model hints (agentLaunch.ts reads it; it must not import agentLaunch back). Display suggestions only: the connector owns executable names and arguments.
// The chat agents, in the order every picker shows them. internal/terminalproto ReviewedChatTools is the same list; a Go test holds them together.
export const CHAT_AGENTS = ['claude', 'codex', 'opencode', 'cline', 'antigravity']
export const CATALOGUE: CatalogueAgent[] = [
  { id: 'claude', name: 'Claude Code', models: ['sonnet', 'opus', 'haiku', 'fable'], effort: true, moreEfforts: ['xhigh', 'max'], enabled: true, resume: true, yolo: true },
  { id: 'codex', name: 'Codex', models: ['gpt-5-codex'], effort: true, moreEfforts: ['xhigh', 'max'], enabled: true, resume: true, yolo: true },
  { id: 'opencode', name: 'OpenCode', models: [], effort: false, enabled: true, resume: true, yolo: true },
  { id: 'pi', name: 'Pi', models: [], effort: false, enabled: false, disabledReason: "reet doesn't start this agent yet." },
  { id: 'cursor', name: 'Cursor Agent', models: [], effort: false, enabled: false, disabledReason: "reet doesn't start this agent yet." },
  { id: 'cline', name: 'Cline', models: [], effort: true, chatEffort: false, moreEfforts: ['xhigh'], enabled: true, yolo: true },
  { id: 'antigravity', name: 'Google Antigravity (AGY)', models: [], effort: true, moreEfforts: ['xhigh', 'max'], enabled: true, yolo: true },
  { id: 'copilot', name: 'GitHub Copilot', models: [], effort: true, moreEfforts: ['xhigh', 'max'], enabled: true, yolo: true },
]
const ORIGINAL = new Set(['claude', 'codex', 'opencode'])
// Agents reet no longer offers. A past session, run or activity entry that names one still reads by its old name; no
// picker, default or start path ever lists it.
export const RETIRED_AGENTS: Record<string, string> = { gemini: 'Gemini CLI' }
/** The display name for an agent id: the catalogue's, a retired agent's old name, or the id as given. */
export function agentDisplayName(id: string): string {
  return CATALOGUE.find(agent => agent.id === id)?.name ?? RETIRED_AGENTS[id] ?? id
}
/** An effort in words, the same on every page: the agents' own "xhigh" reads "extra high". */
export const effortWord = (level: string): string => level === 'xhigh' ? 'extra high' : level
/** The same as a label, with a capital. */
export function effortLabel(level: string): string {
  const word = effortWord(level)
  return word && word[0].toUpperCase() + word.slice(1)
}
export function agentChoices(machine: TerminalMachine): { agent: CatalogueAgent; available: boolean; reason?: string }[] {
  return CATALOGUE.map(agent => {
    if (!agent.enabled) return { agent, available: false, reason: agent.disabledReason ?? "reet doesn't start this agent yet." }
    if (!machine.capabilities?.launch || (!machine.capabilities.agentsV2 && !ORIGINAL.has(agent.id))) return { agent, available: false, reason: 'Update reet on that machine' }
    if (!machine.capabilities.tools?.includes(agent.id)) return { agent, available: false, reason: `Not installed on ${machine.host}` }
    return { agent, available: true }
  }).sort((a, b) => Number(b.available) - Number(a.available) || Number(b.agent.enabled) - Number(a.agent.enabled))
}
