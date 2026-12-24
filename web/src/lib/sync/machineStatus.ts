import type { Machine, SkillPolicy, SyncSkills } from '../api'
import { sameHost } from '../contentReview'

/** Inventory is not sync evidence. Only the reconcile report can say a machine is in sync. */
/** `lockedSays` is the skills line for a machine its owner locked: pending and blocked installs are waiting for the unlock, never installing, and never allow-apply being off. */
export function machineSkillStatus(machine: Pick<Machine, 'host'>, skills: SyncSkills | null, lockedSays = '', agentId?: string | null, policy?: SkillPolicy) {
  const report = skills?.machines.find(m => agentId === undefined ? sameHost(m.host, machine.host) : m.agentId === agentId)
  // The saved mode can be newer than the fleet's last sync report.
  switch (policy ?? report?.skillPolicy ?? report?.state) {
    case 'scan-only': return { tone: 'setup', label: 'Scan only', detail: 'Reet reports what it sees without syncing skills.' }
    case 'backup-only': return { tone: 'setup', label: 'Backup only', detail: 'Reviewed private copies only. No automatic changes.' }
    case 'follow-core': return { tone: 'setup', label: 'Follow Core', detail: 'Waiting for a Core set. No automatic changes.' }
  }
  if (!report) return { tone: 'attention', label: 'Skill sync not confirmed', detail: 'Open Sync to check the connection and skill reports.' }
  const detail = `${skills!.active} Active ${skills!.active === 1 ? 'skill follows' : 'skills follow'} your library.`
  // Saved a moment ago: this report is still from the mode before. The next read has the server's word on it.
  const justSaved = policy === 'legacy' && ['scan-only', 'backup-only', 'follow-core'].includes(report.state)
  if (lockedSays && (justSaved || ['installing', 'removing', 'updating', 'blocked'].includes(report.state))) return { tone: 'setup', label: lockedSays, detail }
  if (justSaved) return { tone: 'setup', label: 'Follow library', detail: 'Starts at the next check-in.' }
  switch (report.state) {
    case 'ok': return { tone: 'synced', label: 'Skills in sync', detail }
    case 'installing': case 'removing': case 'updating':
      return { tone: 'working', label: report.state === 'removing' ? 'Taking skills off…' : report.state === 'updating' ? 'Updating skills…' : 'Installing skills…', detail }
    case 'paused': return { tone: 'attention', label: 'Sync paused', detail: 'This machine is left alone until you resume sync.' }
    case 'offline': return { tone: 'attention', label: 'Machine offline', detail: report.waiting.length ? "Pending skills catch up when it's back." : 'Its last report does not confirm its current files.' }
    case 'blocked':
      if (report.blocked === 'other-enrolment') return { tone: 'attention', label: 'Another connector keeps these skills', detail: 'Another reet connector on this machine keeps this home folder. Open Sync to see what to do.' }
      return { tone: 'attention', label: "Can't write skills here", detail: 'Allow local skill writes on this machine. Open Sync for the command.' }
    case 'needs-update': return { tone: 'attention', label: 'Update reet on this machine', detail: 'This connector needs the current skills protocol.' }
    case 'needs-newer-controller': return { tone: 'attention', label: 'Update this controller', detail: 'This machine uses a newer skills protocol.' }
    case 'failed': return { tone: 'attention', label: 'Skill sync failed', detail: report.failed.map(f => `${f.name}: ${f.detail}`).join('; ') || 'Open Sync to read the failure and retry.' }
    default: return { tone: 'attention', label: 'Skill sync not confirmed', detail: 'Open Sync to check the latest report.' }
  }
}
