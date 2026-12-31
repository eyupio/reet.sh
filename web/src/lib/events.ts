import type { Event } from './api'
import { launchActivity, toolName } from './agentLaunch'
import { effortWord } from './catalogue'
import { baseSentence } from './baseNotice'

type Detail = {
  host?: string
  /** The Git commit a delivery decision was recorded on. */
  commit?: string
  /** The effort chosen for a Factory stage that its agent does not offer. */
  effort?: string
  /** A decision Gaffer took for the person on a Factory outcome: what it chose, or that it could not. */
  choice?: string
  failed?: boolean
  /** Whether an outcome's decisions were given to Gaffer (true) or taken back. */
  gaffer?: boolean
  /** Whether the person approved (true) or declined their agent's request. */
  approved?: boolean
  /** A project removal that also deleted the clone reet made, and the folder the machine said it deleted. */
  cloneDeleted?: boolean
  clonePath?: string
  /** A delete of that clone the machine was asked for, whose outcome reet never learned. */
  unconfirmed?: boolean
  /** The project was a clone reet made (a removal that left the clone alone records it). */
  cloned?: boolean
  name?: string
  action?: string
  version?: string
  reason?: string
  username?: string
  published?: boolean
  from?: string
  to?: string
  imported?: number
  created?: number | boolean
  ignored?: number
  pruned?: number
  restored?: number
  already?: boolean
  count?: number
  files?: number
  liked?: boolean
  role?: string
  email?: string
  disabled?: boolean
  enabled?: boolean
  connection?: string
  /** The MCP start applied the crew its work order named. */
  chose_crew?: boolean
  ok?: boolean
  template?: string
  deleted?: boolean
  removed?: boolean
  list?: string
  ticket?: number
  kind?: string
  /** A number, or what a machine's removal may have left on it. */
  message?: number | string
  status?: string
  assignee?: number
  by?: string
  subject?: string
  group?: string
  tool?: string
  model?: string
  dir?: string
  members?: number
  previousName?: string
  /** A project's delivery policy, on a project update that changed it. */
  deliveryPolicy?: Record<string, unknown>
  /** An acceptance over the project's delivery policy: the reason and what it overrode. */
  override?: { reason?: string }
  position?: number
  attempt?: number
  branch?: string
  project?: string
  folder?: string
  folderProjects?: unknown[]
  path?: string
  /** The operator token a call was made with, by its name. */
  token?: string
  method?: string
  pages?: number
  mode?: string
  allow?: number
  ask?: number
  machine?: string
  variable?: string
  state?: string
  stage?: string
  defaultTool?: string
  defaultModel?: string
  defaultEffort?: string
  base?: string
  relation?: string
  start?: string
}

function detail(e: Event): Detail {
  if (!e.detail) return {}
  try {
    return JSON.parse(e.detail) as Detail
  } catch {
    return {}
  }
}

const repositories = (n: number): string => `${n} ${n === 1 ? 'repository' : 'repositories'}`

function subject(e: Event, d: Detail): string {
  return d.name || e.skillName || e.skillId || 'a skill'
}

export function eventLabel(e: Event): string {
  const d = detail(e)
  const name = subject(e, d)
  switch (e.action) {
    case 'merge-machines': return `Consolidated machine ${d.from || ''} as ${d.to || ''}`
    case 'forget-machine': return `Removed machine ${d.host || ''}${d.message ? `. ${d.message}` : ''}`
    case 'terminal-launch': return launchActivity(d)
    case 'yolo-launch': return `Started ${toolName(d.tool || '')} on YOLO${d.host || d.machine ? ` on ${d.host || d.machine}` : ''}`
    case 'yolo-allow': {
      // One row counts the approvals of a turn; rows written before that carry no count.
      const n = typeof d.count === 'number' && d.count > 1 ? d.count : 1
      return `YOLO allowed ${n === 1 ? 'a request' : `${n} requests`} in a ${toolName(d.tool || '')} session`
    }
    case 'gaffer-tool-call': return `Gaffer used ${d.tool || 'a reet tool'}${d.mode === 'ask' ? ' after you approved it' : ''}${d.ok === false ? '; it failed' : ''}`
    case 'gaffer-tool-proposed': return `Gaffer asked to use ${d.tool || 'a reet tool'}`
    case 'gaffer-tool-declined': return `You declined Gaffer's use of ${d.tool || 'a reet tool'}`
    case 'gaffer-tools-changed': return `Changed the tools Gaffer can use (${d.allow ?? 0} allowed, ${d.ask ?? 0} ask first)`
    case 'gaffer-stage-handed-over':
      if (d.by === 'person') return `You moved a pipeline on from its ${d.stage || 'current'} stage`
      if (d.by === 'chat') return `Gaffer moved a pipeline on from its ${d.stage || 'current'} stage because you said so in its chat`
      if (d.by === 'auto') return `Gaffer decided to move a pipeline on from its ${d.stage || 'current'} stage`
      return `Gaffer handed over a pipeline's ${d.stage || 'current'} stage`
    case 'gaffer-decision': return d.failed ? `Gaffer could not decide for a pipeline's ${d.stage || 'current'} stage and left it to you${d.reason ? `: ${d.reason}` : ''}` : `Gaffer decided for a pipeline's ${d.stage || 'current'} stage: ${({ again: 'review it again', tell: 'tell the agent what to do', move: 'move on', budget: 'give it a new budget', restart: 'run it again in a new session', answer: 'answer the agent’s question' } as Record<string, string>)[String(d.choice)] ?? 'a choice'}${d.reason ? `. ${d.reason}` : ''}`
    case 'gaffer-outcome-decisions': return d.gaffer ? 'You gave Gaffer an outcome’s decisions' : 'You took an outcome’s decisions back from Gaffer'
    case 'gaffer-stage-rebalanced': return `A pipeline's ${d.stage || 'current'} stage was run again on a backup agent after its agent stopped${d.reason ? `: ${d.reason}` : ''}`
    case 'gaffer-stage-effort-not-offered': return `A pipeline's ${d.stage || 'next'} stage is started without ${d.effort ? `the effort ${effortWord(d.effort)}` : 'its chosen effort'}${d.reason ? `: ${d.reason}` : ''}`
    case 'gaffer-stage-balanced': return `A pipeline's ${d.stage || 'next'} stage started on its backup agent${d.reason ? `: ${d.reason}` : ''}`
    case 'gaffer-stage-started': return d.stage ? `A pipeline's ${d.stage} stage started` : 'An outcome session started and Gaffer is following it'
    case 'gaffer-pipeline-waiting-merge': return 'A pipeline is ready and waits for your merge decision'
    case 'gaffer-pipeline-waiting-delivery': return 'A pipeline is ready and waits for your delivery review'
    case 'gaffer-delivery-accepted': return `A pipeline's delivery was accepted${d.override ? ' over the project\'s delivery policy' : ''}${d.commit ? ` on ${d.commit.slice(0, 7)}` : ''}; the merge approval is a separate decision`
    case 'gaffer-delivery-sent-back': return `A pipeline's delivery was sent back${d.stage ? ` to its ${d.stage} stage` : ''}`
    case 'gaffer-delivery-evidence': return `Added ${({ note: 'a reviewer note', check: 'a GitHub check', artefact: 'an artefact' } as Record<string, string>)[String(d.kind)] ?? 'evidence'} to a delivery criterion`
    case 'gaffer-delivery-criteria': return 'Changed the acceptance criteria a pipeline is reviewed against'
    case 'gaffer-pipeline-done': return 'A pipeline finished every stage'
    case 'gaffer-session-ended': return 'The controller ended a session its pipeline had finished with'
    case 'gaffer-pipeline-stopped': return `A pipeline stopped${d.stage ? ` at its ${d.stage} stage` : ''}${d.reason ? `: ${d.reason}` : ''}`
    case 'gaffer-pipeline-moved-on': return 'Moved a pipeline to its next stage'
    case 'gaffer-goal-needs-you': return `A goal needs you${d.stage ? ` (${d.stage} stage)` : ''}${d.reason ? `: ${d.reason}` : ''}`
    // The note names the agent first: "Night agent is up: …".
    case 'gaffer-goal-controller': { const [who, why] = String(d.reason ?? '').split(/ is up: (.*)/s); return `Waiting on ${why !== undefined && who ? who : 'your agent'}${d.stage ? ` (${d.stage} stage)` : ''}${why ? `: ${why}` : ''}` }
    case 'gaffer-outcome-controller-lost': return `Your agent can no longer control an outcome${d.reason ? `: ${d.reason}` : ''}`
    case 'gaffer-approval-requested': return `Your agent asked you to approve YOLO${d.reason ? `: ${d.reason}` : ''}`
    case 'gaffer-approval-answered': return d.approved ? 'You approved YOLO for an outcome your agent controls' : 'You declined your agent’s YOLO request'
    case 'gaffer-outcome-controller-taken': return 'You took an outcome back from your agent'
    case 'gaffer-goal-held': return `Gaffer is waiting${d.stage ? ` at the ${d.stage} stage` : ''} while the agent waits for your answer`
    case 'gaffer-goal-released': return `Gaffer is following again${d.stage ? ` (${d.stage} stage)` : ''} now the agent has its answer`
    case 'gaffer-goal-limit': return `A goal ran out of budget${d.stage ? ` (${d.stage} stage)` : ''}${d.reason ? `: ${d.reason}` : ''}`
    case 'yolo-allowed': return 'Allowed YOLO sessions for the account'
    case 'yolo-disallowed': return 'Turned off YOLO sessions for the account'
    case 'project-create': return d.name ? `Created project ${d.name}${typeof d.members === 'number' ? ` with ${repositories(d.members)}` : ''}` : 'Created a project'
    case 'project-update': return d.previousName && d.name ? `Renamed project ${d.previousName} to ${d.name}` : d.deliveryPolicy && d.name ? `Changed the delivery policy of ${d.name}` : d.name ? `Updated project ${d.name}` : 'Updated a project'
    case 'project-delete': return d.name ? `Deleted project ${d.name}` : 'Deleted a project'
    case 'project-run': return typeof d.members === 'number' ? `Started a Project run on ${repositories(d.members)}` : 'Started a Project run'
    case 'project-run-retry': return typeof d.position === 'number' ? `Tried repository ${d.position + 1} of a Project run again${typeof d.attempt === 'number' ? ` (attempt ${d.attempt})` : ''}` : 'Tried a repository of a Project run again'
    case 'projects-migrated': {
      if (!d.project) return 'Moved a saved Project into the rail'
      const n = Array.isArray(d.folderProjects) ? d.folderProjects.length : 0
      return n > 0 ? `Moved saved Project ${d.project} into the rail as ${n} ${n === 1 ? 'project' : 'projects'}` : `Looked at saved Project ${d.project}: none of its folders could become a project`
    }
    case 'project-add': return d.name ? `Added project ${d.name}${d.folder ? ` (${d.folder} on ${d.host || 'a machine'})` : ''}${d.deliveryPolicy ? ' with its own delivery policy' : ''}` : 'Added a project'
    case 'project-remove':
      if (d.name && d.cloneDeleted === true) return `Removed project ${d.name} and deleted its clone, ${d.clonePath || 'the folder reet made'} on ${d.host || 'its machine'}`
      // A clone reet made, removed without the tick: this removal left it alone, but an earlier delete that reet could
      // not confirm may have taken it, so nothing is said about the folder's state.
      if (d.name && d.cloned === true) return `Removed project ${d.name}; this removal did not delete its clone on ${d.host || 'its machine'}`
      return d.name ? `Removed project ${d.name}; its folder on ${d.host || 'its machine'} is untouched` : 'Removed a project'
    case 'project-clone-delete':
      if (d.unconfirmed === true) return `Asked ${d.host || 'its machine'} to delete the clone at ${d.clonePath || 'the folder reet made'}; reet could not confirm it was deleted`
      return `Deleted the clone of project ${d.name || 'a project'}, ${d.clonePath || 'the folder reet made'} on ${d.host || 'its machine'}`
    case 'project-variable-set': {
      const what = `the variable ${d.variable || ''} for project ${d.name || 'a project'}`, on = d.host || 'its machine'
      return d.unconfirmed === true ? `Asked ${on} to set ${what}; reet could not confirm it was saved` : `Set ${what} on ${on}`
    }
    case 'project-variable-remove': return `Removed the variable ${d.variable || ''} of project ${d.name || 'a project'}`
    case 'folder-browse': return d.path ? `Browsed folders from ${d.path}${typeof d.pages === 'number' ? ` (${d.pages} ${d.pages === 1 ? 'page' : 'pages'})` : ''}` : 'Browsed folders on a machine'
    case 'worktree-remove': return `Removed a worktree on ${d.host || 'a machine'}${d.branch ? `; the branch ${d.branch} is kept` : ''}`
    case 'worktree-kept': return `Kept a session's worktree on ${d.host || 'a machine'}; it has work that needs your decision`
    // The same sentence the browser asks the question with, so what was said
    // before a session started and what is recorded after it read alike. A
    // relation this build does not know is not put into words.
    case 'worktree-base': return baseSentence({ base: d.base, relation: d.relation, start: d.start }, d.host || '') ?? 'Noted where a session started'
    case 'session-remove': return `Removed a finished session from history on ${d.host || 'a machine'}`
    case 'software-apply':
      if (d.state !== 'applied') return `Tried to ${d.action || 'change'} OpenCode on ${d.host || 'a machine'}${d.reason ? ` (${String(d.reason).replaceAll('_', ' ')})` : ''}`
      if (d.action === 'remove') return `Removed reet's managed OpenCode from ${d.host || 'a machine'}`
      if (d.action === 'rollback') return `Rolled OpenCode back to${d.version ? ` ${d.version}` : ''} on ${d.host || 'a machine'}`
      return `${d.action === 'install' ? 'Installed' : 'Updated'} OpenCode${d.version ? ` ${d.version}` : ''} on ${d.host || 'a machine'}`
    case 'sync-agent-control': {
      const on = d.host || 'a machine'
      switch (d.action) {
        case 'pause': return `Paused sync on ${on}`
        case 'resume': return `Resumed sync on ${on}`
        case 'revoke': return `Revoked the enrolment of ${on}${d.message ? `. ${d.message}` : ''}`
        case 'auto-update-on': return `Turned automatic updates on for ${on}`
        case 'auto-update-off': return `Turned automatic updates off for ${on}`
      }
      return `Changed the settings of ${on}`
    }
    case 'sync-agent-update': return `Queued a reet update for ${d.name || 'a machine'}`
    case 'sync-agent-auto-update': return `Queued a reet update for ${d.name || 'a machine'} automatically`
    case 'add':
      // A skill already in the library, added again (the bookmarklet's Add says `already`, the Skills page's `created`).
      return d.already || d.created === false ? `${name} was already in your library` : `Added ${name}`
    case 'like':
      return `Liked ${name}`
    case 'unlike':
      return `Unliked ${name}`
    case 'stage':
      return `Moved ${name} to ${d.to || 'another stage'}`
    case 'notes':
      return `Updated notes on ${name}`
    case 'tag':
      return `Changed tags on ${name}`
    case 'remove':
      return `Removed ${name}`
    case 'ignore':
      return `Ignored ${name} for future scans`
    case 'unignore':
      return `Allowed ${name} in future scans`
    case 'link':
      return `Linked ${name} to skills.sh`
    case 'refresh':
      return `Refreshed ${name}`
    case 'install-copy':
      return `Copied an install command for ${name}`
    case 'scan': {
      const found = d.imported ?? 0
      const gone = d.pruned ?? 0
      return gone > 0 ? `Scanned ${found} skills, removed ${gone}` : `Scanned ${found} skills`
    }
    case 'import':
      return `Imported ${d.imported ?? 0} skills`
    case 'restore':
      return `Restored ${d.restored ?? 0} skills`
    case 'export':
      return 'Exported the library'
    case 'tag-rename':
      return 'Renamed a tag'
    case 'tag-merge':
      return 'Merged two tags'
    case 'patch':
      return `Updated ${name}`
    case 'bulk-stage':
      return `Moved ${d.count ?? 0} skills to ${d.to || 'another stage'}`
    case 'bulk-like':
      return `${d.liked ? 'Liked' : 'Unliked'} ${d.count ?? 0} skills`
    case 'bulk-tag':
      return `Tagged ${d.count ?? 0} skills`
    case 'bulk-remove':
      return `Removed ${d.count ?? 0} skills`
    case 'bulk-ignore':
      return `Ignored ${d.count ?? 0} skills for future scans`
    case 'bulk-patch':
      return `Updated ${d.count ?? 0} skills`
    case 'settings':
      return 'Changed instance settings'
    case 'notification-prefs':
      return 'Changed their notification choices'
    case 'notification-defaults':
      return 'Changed the notification defaults'
    case 'ticket-open':
      return `Opened support ticket #${d.ticket ?? ''}${d.subject ? `: ${d.subject}` : ''}`.trim()
    case 'ticket-reply':
      return `Replied to support ticket #${d.ticket ?? ''}`
    case 'ticket-note':
      return `Added an internal note to support ticket #${d.ticket ?? ''}`
    case 'ticket-close':
      return `Closed support ticket #${d.ticket ?? ''}`
    case 'ticket-status':
      return `Changed support ticket #${d.ticket ?? ''} to ${d.status || 'another status'}`
    case 'ticket-assign':
      return `Reassigned support ticket #${d.ticket ?? ''}`
    case 'mail-settings':
      return `Changed the mail server${d.host ? ` (${d.host})` : ''}`
    case 'mail-check':
      return `${d.ok ? 'Checked' : 'Failed to check'} the mail server${d.host ? ` (${d.host})` : ''}`
    case 'mail-test':
      return `Sent a test email to ${d.to || 'an administrator'}${d.ok === false ? ' (failed)' : ''}`
    case 'mail-resend':
      return `Queued ${d.template || 'an email'} to ${d.to || 'a recipient'} again`
    case 'password-reset-request':
      return `Password reset requested for ${d.email || 'an account'}`
    case 'password-reset':
      return `${d.name || 'Someone'} reset their password`
    case 'group-notify':
      return `Changed team notifications${d.enabled === false ? ' (paused)' : ''}`
    case 'group-create':
      return 'Created a team or organisation'
    case 'group-update':
      return d.deleted ? 'Deleted a team or organisation' : 'Renamed a team or organisation'
    case 'group-membership':
      return d.removed ? 'Removed a group member' : 'Changed group membership'
    case 'list-create':
      return `Created the list ${d.list || ''}`.trim()
    case 'list-update':
      return `Updated the list ${d.list || ''}`.trim()
    case 'token-create':
      return 'Created an API token'
    case 'token-revoke':
      return 'Revoked an API token'
    case 'mcp-access':
      return typeof d.enabled === 'boolean' ? (d.enabled ? 'Enabled MCP access' : 'Paused MCP access') : 'Updated browser WebMCP permissions'
    case 'mcp-create':
      return `Created the MCP connection ${d.name || ''}`.trim()
    case 'mcp-authorize':
      return `Authorized ${d.name || 'an MCP client'}`
    case 'mcp-update':
      return `Updated the MCP connection ${d.name || ''}`.trim()
    case 'mcp-rotate':
      return `Replaced the bearer token for ${d.name || 'an MCP connection'}`
    case 'mcp-revoke':
      return `Revoked ${d.name || 'an MCP connection'}`
    case 'mcp-revoke-all':
      return 'Revoked all MCP connections'
    case 'mcp-factory-control': {
      const did: Record<string, string> = { reet_start_outcome: 'started an outcome', reet_add_pipelines: 'added pipelines', reet_move_pipeline_on: 'moved a pipeline on', reet_send_pipeline_back: 'sent a pipeline back', reet_retry_pipeline: 'tried a pipeline again', reet_check_pipeline_launch: 'checked whether a pipeline started', reet_stop_pipeline_worker: 'stopped a pipeline’s worker', reet_approve_pipeline_merge: 'approved a pipeline’s merge', reet_set_pipeline_merge: 'made a pipeline wait for merge approval', reet_set_pipeline_stage: 'changed who does a pipeline’s stage', reet_choose_stage_skill: 'changed the skills of a pipeline’s stage', reet_stop_outcome: 'stopped an outcome', reet_archive_outcome: 'archived or restored an outcome', reet_report_outcome: 'asked Gaffer for a report', reet_request_approval: 'asked you to approve YOLO', reet_tell_pipeline_agent: 'told a pipeline’s agent what to do next', reet_answer_pipeline_agent: 'answered a pipeline’s agent', reet_decide_delivery: 'decided a delivery' }
      return `${d.connection || 'An MCP client'} ${did[d.tool ?? ''] ?? 'changed the Factory'}${d.chose_crew ? ' and chose its crew' : ''}`
    }
    case 'mcp-call':
      return `Made a change through ${d.connection || 'an MCP client'}`
    case 'operator-token-create':
      return `Made the operator token ${d.name || ''}`.trim()
    case 'operator-token-revoke':
      return 'Revoked an operator token'
    case 'operator-call': {
      const did: Record<string, string> = {
        'POST /api/v2/admin/backups/run': 'took an instance copy',
        'GET /api/v2/admin/backups/items/{id}/download': 'downloaded an instance copy',
        'PATCH /api/v2/admin/backups': 'changed how instance copies are kept',
        'PATCH /api/v2/admin/users': 'changed a person’s access',
        'POST /api/v2/admin/users/revoke': 'took away a person’s tokens',
        'PATCH /api/v2/admin/sso': 'changed how sign-in works',
      }
      const route = `${d.method ?? ''} ${(d.path ?? '').replace(/\/items\/[^/]+\/download$/, '/items/{id}/download')}`
      const status = Number(d.status)
      const name = d.token ? `The operator token ${d.token}` : 'An operator token'
      if (status === 401 || status === 403) return `${name} was refused (${d.method ?? ''} ${d.path ?? ''})`
      return `${name} ${did[route] ?? `called ${d.method ?? ''} ${d.path ?? ''}`}${status >= 400 ? `, but it failed (${status})` : ''}`
    }
    case 'user-role':
      return `Changed ${d.name || 'a user'}'s role to ${d.role}`
    case 'user-disable':
      return `${d.name || 'A user'} ${d.disabled ? 'disabled' : 'enabled'}`
    case 'user-reset':
      return `Reset the password for ${d.name || 'a user'}`
    case 'user-revoke':
      return `Revoked ${d.name || 'a user'}'s API and MCP tokens`
    case 'user-transfer':
      return `${d.name || 'A user'} is the new owner`
    case 'user-delete':
      return `Deleted ${d.name || 'a user'}${d.message ? `. ${d.message}` : ''}`
    case 'invite':
      return `Invited ${d.email || 'someone'}`
    case 'join':
      return `${d.name || 'Someone'} joined`
    case 'setup':
      return 'Created the owner account'
    case 'sign-in':
      return `${d.name || 'Someone'} signed in`
    case 'sign-out':
      return `${d.name || 'Someone'} signed out`
    case 'publishing-username':
      return `Claimed publishing username ${d.username || ''}`.trim()
    case 'hosted-save':
      return `${d.published ? 'Published' : 'Saved a draft of'} ${name}`
    case 'hosted-delete':
      return `Deleted skill ${name}`
    case 'profile': {
      const changed: string[] = [], cleared: string[] = []
      const word = (xs: string[]): string => xs.length > 1 ? `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}` : xs[0] ?? ''
      if (Object.hasOwn(d, 'defaultTool')) (d.defaultTool ? changed : cleared).push(d.defaultTool ? `agent to ${toolName(d.defaultTool)}` : 'the default agent')
      if (Object.hasOwn(d, 'defaultModel')) (d.defaultModel ? changed : cleared).push(d.defaultModel ? `model to ${d.defaultModel}` : 'the default model')
      if (Object.hasOwn(d, 'defaultEffort')) (d.defaultEffort ? changed : cleared).push(d.defaultEffort ? `thinking to ${effortWord(d.defaultEffort)}` : 'the default thinking')
      if (changed.length && cleared.length) return `Changed the default ${word(changed)}, and cleared ${word(cleared)}`
      if (changed.length) return `Changed the default ${word(changed)}`
      if (cleared.length) return `Cleared ${word(cleared)}`
      return 'Updated your profile'
    }
    case 'password-change':
      return 'Changed your password'
    case 'session-end':
      return 'Signed out a session'
    case 'session-end-others':
      return `Signed out ${d.count ?? 0} other sessions`
    case 'backup-settings':
      return 'Changed backup settings'
    case 'backup-run':
      return 'Took a backup'
    case 'backup-delete':
      return 'Deleted a backup from this machine'
    case 'backup-restore':
      return `Restored ${d.restored ?? 0} skills from a backup`
    case 'backup-remote-add':
      return `Added backup destination ${d.name || ''}`.trim()
    case 'backup-remote-change':
      return `Changed backup destination ${d.name || ''}`.trim()
    case 'backup-remote-remove':
      return `Removed backup destination ${d.name || ''}`.trim()
    case 'skill-content-adopt':
      return `Recorded ownership of ${d.files === 1 ? '1 file' : `${d.files ?? 0} files`} of ${name}`
    case 'skill-content-release':
      return `Released ownership of ${name}`
    case 'machine-models-read': {
      const tool = toolName(d.tool)
      switch (d.state) {
        case 'listed': return `Read ${tool}'s models${typeof d.count === 'number' ? ` (${d.count})` : ''}`
        case 'unsupported': return `${tool} can't list its models on that machine`
        case 'failed': return `Couldn't read ${tool}'s models on that machine`
        case 'off': return `Model reads are off for ${tool} on that machine`
        case 'update': return `Update reet to read ${tool}'s models on that machine`
        case 'offline': return `${tool}'s models were not read; the machine was offline`
      }
      return `Asked ${tool} for its models`
    }
    case 'model-favourite-added':
      return d.model ? `Starred ${d.model} for ${toolName(d.tool)}` : 'Starred a model'
    case 'model-favourite-removed':
      return d.model ? `Unstarred ${d.model} for ${toolName(d.tool)}` : 'Unstarred a model'
    case 'model-favourite-default':
      return d.model ? `Made ${d.model} the default for ${toolName(d.tool)}` : `Cleared the default model for ${toolName(d.tool)}`
    case 'model-favourite-default-effort':
      return d.effort ? `Made ${effortWord(d.effort)} the default effort for ${toolName(d.tool)}` : `Cleared the default effort for ${toolName(d.tool)}`
  }
  return `${e.action.replace(/-/g, ' ')} ${name}`.trim()
}

export function eventTitle(e: Event): string {
  return `${new Date(e.at).toLocaleString()} · ${e.source}`
}

/** The areas activity is grouped into, in the order the filters are offered. */
export type EventCategory = 'agents' | 'projects' | 'skills' | 'lists' | 'account' | 'admin'

export const EVENT_CATEGORIES: { id: EventCategory; label: string }[] = [
  { id: 'agents', label: 'Agents' },
  { id: 'projects', label: 'Projects' },
  { id: 'skills', label: 'Skills' },
  { id: 'lists', label: 'Lists' },
  { id: 'account', label: 'Account' },
  { id: 'admin', label: 'Admin' },
]

const CATEGORY_ACTIONS: Record<string, EventCategory> = {
  'terminal-launch': 'agents',
  'yolo-launch': 'agents',
  'yolo-allow': 'agents',
  'yolo-allowed': 'admin',
  'yolo-disallowed': 'admin',
  'machine-models-read': 'agents',
  'model-favourite-added': 'agents',
  'model-favourite-removed': 'agents',
  'model-favourite-default': 'agents',
  'model-favourite-default-effort': 'agents',
  'worktree-remove': 'agents',
  'worktree-kept': 'agents',
  'worktree-base': 'agents',
  'session-remove': 'agents',
  'software-apply': 'agents',
  'merge-machines': 'agents',
  'forget-machine': 'agents',
  'sync-agent-control': 'agents',
  'projects-migrated': 'projects',
  'folder-browse': 'projects',
  add: 'skills',
  like: 'skills',
  unlike: 'skills',
  stage: 'skills',
  notes: 'skills',
  tag: 'skills',
  remove: 'skills',
  ignore: 'skills',
  unignore: 'skills',
  link: 'skills',
  refresh: 'skills',
  'install-copy': 'skills',
  scan: 'skills',
  import: 'skills',
  restore: 'skills',
  export: 'skills',
  patch: 'skills',
  'tag-rename': 'skills',
  'tag-merge': 'skills',
  'sign-in': 'account',
  'sign-out': 'account',
  profile: 'account',
  'password-change': 'account',
  'password-reset-request': 'account',
  'password-reset': 'account',
  'session-end': 'account',
  'session-end-others': 'account',
  'token-create': 'account',
  'token-revoke': 'account',
  'operator-token-create': 'admin',
  'operator-token-revoke': 'admin',
  'operator-call': 'admin',
  setup: 'account',
  join: 'account',
  invite: 'account',
  'publishing-username': 'account',
  settings: 'admin',
  'notification-prefs': 'admin',
  'notification-defaults': 'admin',
}

/** Which area one audit event belongs to; an unknown action is treated as account activity. */
export function eventCategory(e: Event): EventCategory {
  const known = CATEGORY_ACTIONS[e.action]
  if (known) return known
  if (e.action.startsWith('project-')) return 'projects'
  if (e.action.startsWith('sync-agent-')) return 'agents'
  if (e.action.startsWith('gaffer-tool') || e.action.startsWith('gaffer-stage-') || e.action.startsWith('gaffer-pipeline-') || e.action.startsWith('gaffer-delivery-') || e.action.startsWith('gaffer-goal-')) return 'agents'
  if (e.action.startsWith('bulk-') || e.action.startsWith('hosted-') || e.action.startsWith('skill-content-')) return 'skills'
  if (e.action.startsWith('list-')) return 'lists'
  if (e.action.startsWith('backup-') || e.action.startsWith('mail-') || e.action.startsWith('group-') || e.action.startsWith('ticket-')) return 'admin'
  if (e.action.startsWith('user-') || e.action.startsWith('mcp-')) return 'account'
  return 'account'
}

/**
 * A failure that the Activity list can point somewhere: a mail check or test that failed is fixed in Admin → Email.
 * Returns null for everything else, so only events with a real remedy grow a link.
 */
export function eventRemedy(e: Event): { label: string; href: string } | null {
  if (e.action !== 'mail-check' && e.action !== 'mail-test') return null
  const d = detail(e)
  if (d.ok !== false) return null
  return { label: 'Check the mail server settings', href: '/admin/email' }
}
