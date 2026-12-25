// A server that runs a start, for suites: every route of a start, with the fields, codes and statuses of
// internal/api/start_routes.go, session_starts.go and start_images.go, and docs/terminal-launch.md. Nothing moves by
// itself: a test moves a start on with `step`.
const START = 'a'.repeat(32), ago = seconds => Date.now() - seconds * 1000
const TOOK = { machine: 21000, code: 27000, skills: 4000, agent: 9000, shell: 2000 }
// A chat's machine names no stage of its agent.
const STAGE = { machine: 'vm', code: 'clone', skills: 'skills', shell: 'starting' }
// The fields of a post, in the server's order of a launch and then its own; any other is a bad request.
const FIELDS = new Set(`agentId requestId title cols rows tool base pullLatest effort provider yolo resume model dir prompt worktree project projectId
  structured trust resumeAcp titleOrigin deskPane with where from code repo empty images`.split(/\s+/))
const MiB = 1 << 20, WORDS = new Set(['claude', 'codex', 'cline']) // the agents whose prompt must be more than a word
/** What the server says of a start with a yes whose project has other code by now. */
export const OTHER_CODE = 'This project has other code by now. Change the setup to start again.'
const LOCKED = 'Locked on the machine. Run `reet agent unlock` there.'
const PICTURES = { 'image/png': /^\x89PNG\r\n\x1a\n/, 'image/jpeg': /^\xff\xd8\xff/, 'image/gif': /^GIF8[79]a/, 'image/webp': /^RIFF....WEBP/s }
/** `owner/name` of what is typed for a repository, or '' when it is none. */
const repoOf = typed => /^[\w-]+\/[\w.-]+$/.exec(String(typed ?? '').trim().replace(/^https:\/\/github\.com\//i, '').replace(/\/$/, '').replace(/\.git$/, ''))?.[0] ?? ''

/** The steps of a start that is at step `at`, which is `state`: those before it are done, those after it wait. */
export function stepsAt(at, { state = 'running', began = ago(48), names = ['machine', 'code', 'skills', 'agent'] } = {}) {
  const now = names.indexOf(at)
  let time = began
  return names.map((name, i) => {
    if (i > now) return { name, state: 'waiting' }
    if (i < now || state === 'done') return { name, state: 'done', began: time, ended: time += TOOK[name] }
    return { name, state, stage: STAGE[name], began: time, ...(state === 'running' || state === 'paused' ? {} : { ended: time + TOOK[name] }) }
  })
}

/**
 * A whole start, as `GET {id}` gives it: by default one from the browser, in a new microVM, 27 s into its clone. What can
 * be done with it follows from where it is, unless `over` says so.
 */
export function startView(over = {}) {
  const createdAt = over.createdAt ?? over.steps?.[0].began ?? ago(48), steps = over.steps ?? stepsAt('code', { began: createdAt })
  const { state = 'starting', by = 'browser' } = over, ended = ['started', 'failed', 'stopped'].includes(state)
  return {
    requestId: START, state, by, title: 'Fix the flaky importer test', tool: 'opencode', where: 'vm', from: 'github', repo: 'acme/site', structured: true,
    machine: { agentId: 'a1', host: 'studio' }, canCopy: false,
    // Once its last step runs, its session is asked for.
    canStop: state === 'paused' || state === 'starting' && steps.at(-1).state !== 'running', canRetry: state === 'failed' && by === 'browser', createdAt, now: Date.now(), steps,
    ...(ended ? { endedAt: steps.findLast(step => step.ended)?.ended } : {}), ...(over.images ? { askedImages: over.images.length } : {}),
    launch: { agentId: 'a1', requestId: START, title: '', cols: 100, rows: 30, tool: 'opencode', base: '', pullLatest: null, effort: 'high', provider: '', yolo: false, resume: false, model: 'deepseek-v4.1-flash', dir: '',
      prompt: 'Fix the flaky importer test and open a pull request. It fails about one run in five on CI, always in the date rows.', worktree: '', project: '', projectId: '', structured: true, trust: false, resumeAcp: '', titleOrigin: '', deskPane: '', with: null },
    ...over,
  }
}

/**
 * Answers every route of a start on `page` from `starts`, and the session listing with them. A post is checked as the
 * server checks it, against `machines` (as `/terminal/machines` lists them, a microVM with its `parentId`), the saved
 * `projects` and whether the account allows `yolo`, all three read anew for each post; the first two may be functions.
 * `onpost(body)` is then what a new start is held with beyond the usual, or a refusal, `{ status, json }`, and
 * `onimage({ id, n, tries })` a refusal of a picture. `session` is listed once a start names it, and `sessions` always, or
 * the suite's own route lists them all where that is null. `step(id, change)` changes a held start,
 * `drop(id)` lets go of it and of its pictures, as a restart does, and `lose(action)` does what the next such press asks and loses the answer,
 * or those of the next `times`, which `hold(action, until)` gives late (the action of a post is `post`); `seen` has what
 * the page sent. A start that becomes `started` hands its messages to the queue of `session`, `queue`, but for those that
 * `step` says `failed`; `queue.refuse` has what the queue answers the next message, if it is not taken.
 */
export async function serveStarts(page, { starts = [], onpost, onimage, session, sessions = [], machines: theirs = [{ agentId: 'a1', host: 'studio' }], projects: saved = [], account = { yolo: false } } = {}) {
  const held = new Map(starts.map(start => [start.requestId, start])), images = new Map(), losing = new Map(), holding = new Map()
  const used = new Set(held.keys()) // the ids that were ever held: none of them can be held again
  const sent = { times: [], now: 0, tries: new Map() } // the pictures of the last minute, those on their way, and how often each was sent
  const latest = list => typeof list === 'function' ? list() : list
  let machines, projects
  const seen = { posts: [], stops: [], answers: [], retries: [], messages: [], images: [], dismissed: [], queued: [] }
  // The ids that each start has had, which it keeps when the messages are gone, and the chat's queue, which keeps its own.
  const had = new Map(starts.map(start => [start.requestId, new Set((start.messages ?? []).map(m => m.id))]))
  const queue = { items: [], had: new Set(), refuse: undefined }
  const fair = ({ id, text }) => /^[\w-]{16,128}$/.test(id) && !!text.trim() && Buffer.byteLength(text) <= 8000
  // Why the queue does not take a message, or nothing when it has it.
  const enqueue = ({ id, text, images = [] }) => {
    if (session?.state !== 'running') return { status: 409, json: { error: 'that reet session is not running' } }
    if (!fair({ id, text })) return { status: 400, json: { error: 'invalid terminal request' } }
    if (queue.had.has(id)) return
    if (queue.items.filter(item => item.state !== 'sent' && item.state !== 'removed').length >= 10) return { status: 409, json: { error: 'the queue is full; send or remove a message first' } }
    queue.had.add(id)
    queue.items.push({ id, text, images, state: 'queued', intent: 'wait', revision: 1, note: '' })
  }
  const forget = id => { for (const key of images.keys()) if (key.startsWith(`${id}/`)) images.delete(key) }
  const step = (id, change) => {
    const { canStop, canRetry, endedAt, ...was } = held.get(id), next = startView({ ...was, ...change })
    if (next.state === 'started') {
      next.steps = next.steps.map(s => ['done', 'skipped'].includes(s.state) ? s : { ...s, state: 'done', ended: Date.now() })
      next.messages = next.messages?.flatMap(m => m.failed || enqueue(m) ? [{ ...m, failed: true }] : [])
    }
    if (!next.messages?.length) delete next.messages
    // Its pictures are its machine's by now, or nobody's.
    if (next.state === 'started' || next.state === 'stopped') {
      delete next.images
      forget(id)
    }
    held.set(id, next)
    return next
  }
  let there = false // The session is there from when a start names it, whatever becomes of the start.
  const begun = () => there ||= !!session && [...held.values()].some(start => start.session?.id === session.id)
  const running = start => ['starting', 'paused', 'stopping'].includes(start.state)
  const whole = start => ({ ...start, now: Date.now() })
  const brief = ({ launch, images, askedImages, askedDir, messages, ...start }) => whole(start)
  const ok = (json, status = 200) => ({ status, json })
  const no = (status, code, message, more) => ({ status, json: { error: message, code, message, ...more } })
  const GONE = 'reet no longer holds this start. If its session began, it is under Sessions.'
  const notHeld = () => no(404, 'start_not_held', GONE)
  const restarted = () => no(409, 'start_restarted', GONE)
  const invalid = () => ({ status: 400, json: { error: 'invalid terminal request' } })
  // What a post is refused with where the other routes have only a status.
  const unfit = () => no(400, 'invalid_launch', "reet couldn't send that start request. Check the Project's settings and try again.")
  const away = () => no(503, 'machine_unavailable', 'That machine is reconnecting. Try again in a moment.')
  const hex = id => /^[0-9a-f]{32}$/.test(id)
  // The step that `start` is at becomes `state`.
  const turned = (start, state, over) => start.steps.map(s => s.state === 'running' || s.state === 'paused' ? { ...s, state, ...over } : s)
  // A start that begins now, at the first step that is not over already: a machine that is there takes no time, nor does
  // what a start that is tried again had in place.
  const fresh = ({ steps, seen, code, sentence, detail, uncertain, endedAt, canStop, canRetry, canCopy, session, ...from }) => {
    const createdAt = Date.now(), first = from.vm || uncertain ? steps.length - 1 : from.where === 'vm' ? 0 : 1
    return startView({ ...from, ...(uncertain ? { session } : {}), state: 'starting', createdAt, steps: steps.map(({ name, state }, i) =>
      i < first ? { name, state: state === 'skipped' ? state : 'done' } : i > first ? { name, state: 'waiting' } : { name, state: 'running', began: createdAt }) })
  }

  const missing = () => no(422, 'tool_not_installed', "That agent isn't installed on that machine.", { field: 'tool' })
  const isLocked = machine => !!(machine?.locked || machine?.capabilities?.locked)
  /** Why a picture for a start on a machine is not taken there. */
  const uploadsRefused = ({ where, images, agentId }) => {
    if (!images || where !== 'machine') return
    const machine = machines.find(m => m.agentId === agentId), caps = machine?.capabilities
    if (!caps) return away()
    if (isLocked(machine)) return no(409, 'machine_locked', LOCKED)
    if (!caps.uploads) return caps.uploadsOff ? no(409, 'uploads_off', 'Image uploads are off on this machine.') : no(409, 'upload_unsupported', 'Update reet on that machine to attach images.')
  }
  /** Why a prompt has no room for its pictures, which are named under it on the machine's own paths: longer than what stands for
   *  them here. */
  const promptRefused = ({ prompt = '', images }) => {
    if (images && Buffer.byteLength(`${prompt.trimEnd()}\n\nImage: '/reet/image'`) > 8000) return no(422, 'prompt_too_long', 'The image paths push the opening prompt past 8,000 bytes. Shorten the prompt or remove an image.', { field: 'prompt' })
  }
  /** What is wrong with a launch wherever it starts. */
  const launchRefused = ({ tool = '', prompt = '', base, worktree, trust, structured, yolo, images }) => {
    if (base && !worktree || trust && !structured || Buffer.byteLength(prompt) > 8000) return unfit()
    if (!images && WORDS.has(tool) && prompt && !/[ \n]/.test(prompt)) return no(422, 'prompt_unsupported', 'Write the opening prompt as at least two words.', { field: 'prompt' })
    if (yolo && !account.yolo) return no(403, 'yolo_not_allowed', 'An owner or admin can allow YOLO for this account in Settings.')
  }
  /** Why a start is not taken that has no code to get: the checks of a create. */
  const createRefused = body => {
    const { agentId, projectId, dir = '', tool, structured, worktree, base, yolo, effort, provider, with: others } = body
    const project = projects.find(p => p.id === projectId), machine = machines.find(m => m.agentId === agentId), caps = machine?.capabilities ?? {}
    const long = promptRefused(body)
    if (long) return long
    if (machine?.gone) return no(409, 'vm_destroyed', `${machine.host} was destroyed, so nothing can start on it. What its sessions said is still here to read.`, { field: 'agentId' })
    if (projectId && !project) return no(404, 'project_not_found', "That project isn't on this account.", { field: 'projectId' })
    if (project && project.host !== agentId) return no(422, 'project_machine_mismatch', 'That project is on another machine. Start the session on its machine.', { field: 'projectId' })
    if (project && project.dir !== dir) return no(422, 'project_folder_mismatch', "That isn't the project's folder. Start the session in the project's folder.", { field: 'dir' })
    const refused = uploadsRefused(body) ?? launchRefused(body)
    if (refused) return refused
    if (isLocked(machine)) return no(409, 'machine_locked', LOCKED)
    if (!machine?.ready) return away()
    // A microVM that takes no YOLO is asked about once the start is held.
    if (yolo && !caps.yolo && !machine.parentId) return no(409, 'yolo_refused', "That machine doesn't accept YOLO sessions.")
    if ((base || effort && !structured) && !caps.agentsV2) return no(409, 'launch_option_unsupported', 'Update reet on that machine to use that option.')
    if (effort && structured && !caps.acpStartOptions || provider && !(structured ? caps.acpProvider : caps.terminalProvider)) return no(409, 'launch_option_needs_update', 'Update reet on that machine to use that option.')
    // An agent in a saved repository gets a worktree, whatever was asked.
    const isolated = worktree || tool && projects.some(p => p.host === agentId && p.dir === dir && p.isRepo && !p.copiedFrom)
    if (isolated && structured && !caps.acpWorktree) return no(409, 'acp_worktree_unsupported', 'Update reet on that machine to start chats in isolated worktrees.')
    if (isolated && !caps.worktree) return no(409, 'worktree_unsupported', 'Update reet on that machine to start agents with worktrees.')
    if (others?.length && !caps.with) return no(409, 'with_unsupported', 'Update reet on that machine to start agents with more than one project.')
    // A machine that lists no chats is from before any but OpenCode's.
    if (structured && !(caps.acp && (caps.acpAgents ? caps.acpAgents.some(chat => chat.tool === tool && chat.state === 'available') : tool === 'opencode'))) return caps.launch && !caps.tools?.includes(tool) ? missing() : no(409, 'acp_unavailable', 'Update reet on that machine to use Gaffer chats.')
    if (tool && !caps.launch) return no(409, 'launch_unsupported', 'Update reet on that machine to start agents.')
    if (tool && !caps.tools?.includes(tool)) return missing()
  }
  /** Why a start is not taken in a new microVM, or with a repository to clone: the checks of a clone, and of its launch. */
  const cloneRefused = body => {
    const { where, from = '', repo, projectId, empty, resume, resumeAcp, with: others, tool } = body, vm = where === 'vm', copy = from === 'folder'
    if (resume || resumeAcp || others?.length) return no(422, 'not_in_a_new_place', 'To continue an earlier session or link other projects, start on the machine itself.')
    const refused = uploadsRefused(body)
    if (refused) return refused
    if (empty && (!vm || projectId || repo || from)) return no(422, 'empty_needs_vm', 'Only a reet microVM can start empty, with no project or repository.')
    if (!['', 'github', 'folder'].includes(from)) return no(422, 'from_unknown', 'Choose where a reet microVM gets its code: github or folder.', { field: 'from' })
    if (copy && (!vm || !projectId)) return no(422, 'copy_needs_project', "Only a saved project's folder can be copied, and only into a reet microVM.", { field: 'like' })
    const like = projects.find(p => p.id === projectId)
    if (projectId && !like) return no(404, 'project_not_found', "That project isn't on this account.")
    if (projectId && !vm) return no(422, 'like_needs_vm', 'A saved project is only cloned afresh for a reet microVM.', { field: 'like' })
    if (like && !like.origin && !like.remote && !copy) return no(422, 'no_github', 'A reet microVM needs a repository on GitHub.', { field: 'like' })
    if (!repoOf(like ? like.origin || like.remote : repo) && !copy && !empty) return no(422, 'invalid_repo', 'Write the repository as owner/name, or paste its github.com link.', { field: 'repo' })
    const machine = machines.find(m => m.agentId === (like?.host ?? body.agentId)), caps = machine?.capabilities ?? {}, host = machine?.host
    if (!machine) return no(422, 'unknown_machine', "That machine isn't enrolled on this account.", { field: 'host' })
    if (vm && isLocked(machine)) return no(409, 'vm_locked', `${host} is locked. Unlock it on the machine first.`)
    if (!machine.ready) return no(409, 'machine_offline', `${host} is offline. Try again when it's back.`)
    if (vm && (machine.parentId || !caps.vmMake || !caps.vmEnd)) return no(409, 'vm_unsupported', `${host} cannot run a VM from here. Turn VMs on there with reet agent vm on, and update its reet if it is older than this one.`)
    if (!vm && !caps.repoClone) return no(409, 'repo_clone_unsupported', `Update reet on ${host} to add projects from GitHub. It also needs git and the GitHub CLI.`)
    if (copy && !caps.vmHost?.copy) return no(409, 'vm_copy_unsupported', caps.projectWork ? `Run reet agent vm prepare on ${host} again to copy folders into VMs.` : `Update reet on ${host} to copy folders into VMs.`)
    if (empty && tool) return no(422, 'empty_for_terminal', 'An empty microVM is for a plain terminal. Choose a repository for the agent to work in.', { field: 'empty' })
    return promptRefused(body) ?? launchRefused({ ...body, worktree: !copy && !empty && !!tool })
  }
  /** Why a yes is not taken for the code that a project has by now, or the machine it is on, when its form showed another. */
  const codeRefused = ({ agentId, yolo, trust, code, projectId, from }) => {
    const like = projects.find(p => p.id === projectId), now = what => no(409, 'other_code', `The ${what}: press Start again if that is right.`)
    if (!(yolo || trust) || !code || !like) return
    if (like.host !== agentId) return now(`project is now on ${like.machine}`)
    const gets = from === 'folder' ? like?.dir : repoOf(like?.origin || like?.remote)
    if (code.toLowerCase() !== gets.toLowerCase()) return now(`code is now ${gets}`)
  }
  /** Why a post is not taken. What only a machine knows fails the start later. The server can also say chat_off, tool_unavailable,
   *  no_chat_for_tool, project_limit and clone_limit, which are not looked at here: a suite answers those with `onpost`. */
  const postRefused = body => {
    if (body.images !== undefined && !(Number.isInteger(body.images) && body.images >= 0 && body.images <= 20) || body.images && !body.tool) return unfit()
    if (body.where !== 'vm' && body.where !== 'machine') return no(422, 'where_unknown', 'Where is "vm" or "machine".', { field: 'where' })
    return body.where === 'machine' && !body.repo && !body.from && !body.empty ? createRefused(body) : cloneRefused(body) ?? codeRefused(body)
  }
  /** Why picture `n` of the start `id` is not kept. */
  const pictureRefused = (id, n, type, data) => {
    if (!PICTURES[type]) return no(415, 'upload_type', 'Attach a PNG, JPEG, GIF or WebP image.')
    if (sent.now >= 2) return no(429, 'upload_busy', 'Two images are already uploading. Try again in a moment.')
    sent.times = sent.times.filter(at => Date.now() - at < 60000)
    if (sent.times.length >= 20) return no(429, 'upload_rate_limited', 'Too many images at once. Slow down a moment, then try again.')
    sent.times.push(Date.now())
    if (held.has(id)) return no(409, 'images_taken', 'This start has its images already.')
    if (used.has(id)) return restarted()
    if (data.length > 5 * MiB) return no(413, 'upload_too_large', 'That image is larger than the 5 MiB limit.')
    if (!data.length) return invalid()
    if (!PICTURES[type].test(data.subarray(0, 16).toString('latin1'))) return no(415, 'upload_type', 'Attach a PNG, JPEG, GIF or WebP image.')
    const others = [...images].filter(([key]) => key.startsWith(`${id}/`) && key !== `${id}/${n}`)
    if (others.reduce((all, [, { body }]) => all + body.length, data.length) > 50 * MiB) return no(413, 'images_too_large', 'Those images are larger than 50 MiB together.')
  }

  const actions = {
    stop(id, start) {
      seen.stops.push(id)
      if (start.state === 'started' || start.state === 'failed') return no(409, 'start_ended', 'This start has already ended.')
      if (start.state === 'starting' && !start.canStop) return no(409, 'start_too_late', 'The session is already starting, so it is too late to stop it here. End it once it is open.')
      const at = Date.now()
      if (start.state === 'starting' || start.state === 'paused') step(id, { pause: undefined,
        ...(start.where === 'vm' ? { state: 'stopping', steps: turned(start, 'running') } : { state: 'stopped', steps: turned(start, 'stopped', { ended: at }) }) })
      return ok(brief(held.get(id)))
    },
    answer(id, start, { pause }) {
      seen.answers.push({ id, pause })
      if (start.pause?.kind !== pause) return no(409, 'pause_over', 'That question has been answered or is no longer asked.')
      const at = Date.now(), last = start.steps.at(-1)
      return ok(brief(step(id, { state: 'starting', pause: undefined, ...(pause === 'yolo'
        ? { steps: turned(start, 'running'), launch: { ...start.launch, yolo: false } }
        : { steps: [...turned(start, 'skipped', { stage: undefined, ended: at }).slice(0, -1), { ...last, state: 'running', began: at }] }) })))
    },
    retry(id, start, body) {
      seen.retries.push({ id, ...body })
      if (held.has(body.requestId)) return ok(brief(held.get(body.requestId))) // The start it tries again may have gone.
      if (used.has(body.requestId)) return restarted()
      if (!start) return notHeld()
      if (!start.canRetry || (body.from && !start.canCopy)) return no(409, 'retry_unavailable', "This start can't be tried again.")
      // Where its code is, if that was cloned or copied; one that was moved has neither of these any more.
      const { launch, from, repo, askedDir, machine } = start, mine = from || repo ? projects.find(p => p.id === start.projectId) : undefined
      const like = start.where === 'vm' && !start.projectId ? projects.find(p => p.id === launch.projectId) : undefined
      const other = body.from || mine && !mine.origin && !mine.copiedFrom || like && (like.host !== machine.agentId || (from === 'folder' ? like.dir !== askedDir : (like.origin || like.remote) !== repo))
      if ((launch.yolo || launch.trust) && other) return no(409, 'other_code', OTHER_CODE)
      held.set(body.requestId, fresh({ ...start, requestId: body.requestId, ...(body.from ? { from: body.from, repo: undefined } : {}) }))
      used.add(body.requestId)
      had.set(body.requestId, had.get(id))
      held.delete(id)
      for (const [key, image] of images) if (key.startsWith(`${id}/`)) images.set(body.requestId + key.slice(32), image)
      forget(id)
      return ok(brief(held.get(body.requestId)), 202)
    },
    messages(id, start, message) {
      seen.messages.push({ id, message })
      if (!fair(message)) return { status: 400, json: { error: 'invalid terminal request' } }
      if (!had.has(id)) had.set(id, new Set())
      const ids = had.get(id) // Ten in all, also those that the chat has by now.
      if (ids.has(message.id)) return ok(brief(start))
      if (start.by !== 'browser' || !start.structured) return no(409, 'chat_only', 'Messages can wait only for a chat.')
      if (start.state !== 'starting' && start.state !== 'paused') return no(409, 'start_ended', 'This start has already ended.', { start: brief(start) })
      if (ids.size >= 10) return no(409, 'messages_full', 'Ten messages are waiting already.')
      ids.add(message.id)
      return ok(brief(step(id, { messages: [...(start.messages ?? []), message] })))
    },
  }

  await page.route(/\/api\/v2\/terminal\/starts(\/|$)/, async route => {
    const request = route.request(), method = request.method()
    machines = latest(theirs)
    projects = latest(saved)
    const [id, action, n] = new URL(request.url()).pathname.split('/').slice(5), start = held.get(id)
    const answer = () => {
      if (action === 'images') {
        const key = `${id}/${n}`
        if (!hex(id) || !/^(1?\d)$/.test(n) || new URL(request.url()).search) return invalid()
        if (method === 'GET') return images.has(key) ? images.get(key) : { status: 404, json: { error: 'reet no longer holds that image.' } }
        const type = request.headers()['content-type'], body = request.postDataBuffer() ?? Buffer.alloc(0), tries = (sent.tries.get(key) ?? 0) + 1
        sent.tries.set(key, tries)
        seen.images.push({ id, n: Number(n), type })
        const refused = onimage?.({ id, n: Number(n), tries }) ?? pictureRefused(id, n, type, body)
        if (refused) return refused
        images.set(key, { contentType: type, body })
        return { status: 204 }
      }
      if (method === 'GET') {
        if (start && ['started', 'failed', 'stopped'].includes(start.state)) held.set(id, { ...start, seen: true })
        return start ? ok(whole(held.get(id))) : notHeld()
      }
      const body = request.postDataJSON()
      if (!id) {
        seen.posts.push(body)
        if (Object.keys(body).some(key => !FIELDS.has(key))) return invalid()
        if (!hex(body.requestId)) return unfit()
        if (held.has(body.requestId)) return ok(brief(held.get(body.requestId)))
        if (used.has(body.requestId)) return restarted()
        const refused = postRefused(body), over = refused ?? onpost?.(body)
        if (over?.status) return over
        const { where, from, code: shown, repo, empty, images: count = 0, ...launch } = body
        const { requestId, agentId, tool = '', structured = false, dir, projectId } = body, like = where === 'vm' ? projects.find(p => p.id === projectId) : undefined
        const pictures = Array.from({ length: count }, (_, n) => images.get(`${requestId}/${n}`))
        if (pictures.includes(undefined)) return no(409, 'images_missing', 'Not every image arrived. Attach them again.')
        if ([...held.values()].filter(running).length >= 32) return no(429, 'start_limit', '32 sessions of yours are starting already. Ask again once one has started.')
        for (const key of images.keys()) if (key.startsWith(`${requestId}/`) && Number(key.slice(33)) >= count) images.delete(key)
        const copy = from === 'folder', code = repo || dir || projectId, at = like?.host ?? agentId
        const names = ['machine', ...(code ? ['code'] : []), ...(code && tool && where === 'vm' ? ['skills'] : []), tool ? 'agent' : 'shell']
        // Nobody named it: the first line of its prompt does, or else its agent.
        const title = body.title || body.prompt?.split('\n')[0].slice(0, 80) || tool || 'Terminal'
        used.add(requestId)
        held.set(requestId, fresh({ requestId, title, tool, where, structured, machine: { agentId: at, host: machines.find(m => m.agentId === at)?.host },
          from: where === 'vm' && !empty ? copy ? 'folder' : 'github' : undefined, repo: copy || empty ? undefined : repoOf(like ? like.origin || like.remote : repo) || undefined,
          ...(where === 'vm' ? { askedProjectId: projectId, askedDir: like?.dir } : { projectId }), ...(count ? { images: pictures.map(p => ({ mime: p.contentType, size: p.body.length })) } : {}),
          steps: names.map(name => ({ name })), launch: { ...startView().launch, agentId: '', prompt: '', tool: '', model: '', effort: '', structured: false, ...launch } }))
        if (over) step(requestId, over)
        return ok(brief(held.get(body.requestId)), 202)
      }
      if (action === 'dismiss') {
        seen.dismissed.push(id)
        if (start && running(start)) return no(409, 'start_running', 'This start is still running. Stop it first.')
        held.delete(id)
        forget(id)
        return { status: 204 }
      }
      return start || action === 'retry' ? actions[action](id, start, body) : notHeld()
    }
    const picture = action === 'images' && method === 'PUT', press = id ? action : 'post'
    const reply = answer(), until = holding.get(press)
    holding.delete(press)
    if (picture) sent.now++
    await until
    if (picture) sent.now--
    const lost = losing.get(press) ?? 0
    losing.set(press, lost - 1)
    await (lost > 0 ? route.abort() : route.fulfill(reply))
  })
  await page.route(/\/api\/v2\/terminal\/sessions(\?|$)/, route => {
    if (route.request().method() !== 'GET' || !sessions) return route.fallback() // a create is no start
    const asked = new URL(route.request().url()).searchParams.get('session')
    const all = [...held.values()], waits = start => running(start) || start.state === 'failed' || start.messages?.some(m => m.failed)
    return route.fulfill({ json: { sessions: [...sessions, ...(begun() ? [session] : [])], starts: all.filter(start => waits(start) || (start.state === 'started' && start.session?.id === asked)).map(brief) } })
  })
  if (session) await page.route(`**/api/v2/terminal/sessions/${session.id}/chat/queue`, route => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON(), refused = queue.refuse
      seen.queued.push(body)
      queue.refuse = undefined
      const no = refused ? { status: 409, json: { error: refused } } : enqueue(body)
      if (no) return route.fulfill(no)
    }
    return route.fulfill({ json: { queue: queue.items } })
  })
  return { seen, queue, step, drop: id => { begun(); held.delete(id); forget(id) }, lose: (action, times = 1) => losing.set(action, times), hold: (action, until) => holding.set(action, until) }
}

/**
 * The starts of plain terminals, for suites that only need the shell to be there: a post answers one that has `started`,
 * with the session that `make(body)` returns, which the suite's own route lists, and a read of it answers the same.
 * It returns the bodies posted.
 */
export async function terminalStarts(page, make) {
  const posts = [], held = new Map()
  await page.route(/\/api\/v2\/terminal\/starts(\/|$)/, route => {
    const request = route.request(), body = request.method() === 'POST' ? request.postDataJSON() : undefined
    const id = body?.requestId ?? new URL(request.url()).pathname.split('/')[5]
    if (body) posts.push(body)
    if (body && !held.has(id)) {
      const { agentId, title, where } = body, names = ['machine', ...(body.dir || body.projectId ? ['code'] : []), 'shell']
      held.set(id, startView({ requestId: id, state: 'started', title, tool: '', where, from: body.from, repo: undefined, structured: false, machine: { agentId, host: 'studio' },
        steps: stepsAt('shell', { state: 'done', names }), session: make(body), launch: { ...startView().launch, tool: '', prompt: '', ...body } }))
    }
    return held.has(id) ? route.fulfill({ status: body ? 202 : 200, json: { ...held.get(id), now: Date.now() } }) : route.fulfill({ status: 404, json: { error: 'reet no longer holds this start.', code: 'start_not_held' } })
  })
  return posts
}
