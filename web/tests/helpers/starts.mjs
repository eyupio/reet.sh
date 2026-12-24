// A server that runs a start, for suites: every route of a start, with the fields, codes and statuses of
// internal/api/start_routes.go and docs/terminal-launch.md. Nothing moves by itself: a test moves a start on with `step`.
const START = 'a'.repeat(32), ago = seconds => Date.now() - seconds * 1000
const TOOK = { machine: 21000, code: 27000, skills: 4000, agent: 9000, shell: 2000 }
// A chat's machine names no stage of its agent.
const STAGE = { machine: 'vm', code: 'clone', skills: 'skills', shell: 'starting' }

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
    ...(ended ? { endedAt: steps.findLast(step => step.ended)?.ended } : {}),
    launch: { agentId: 'a1', requestId: START, title: '', cols: 100, rows: 30, tool: 'opencode', base: '', pullLatest: null, effort: 'high', provider: '', yolo: false, resume: false, model: 'deepseek-v4.1-flash', dir: '',
      prompt: 'Fix the flaky importer test and open a pull request. It fails about one run in five on CI, always in the date rows.', worktree: '', project: '', projectId: '', structured: true, trust: false, resumeAcp: '', titleOrigin: '', deskPane: '', with: null },
    ...over,
  }
}

/**
 * Answers every route of a start on `page` from `starts`, and the session listing with them. `onpost(body)` is what a
 * new start is held with beyond the usual, or a refusal, `{ status, json }`. `session` is listed once a start names it, and
 * `sessions` always. `machines` has the names of the machines a start may be posted to. `step(id, change)` changes a held
 * start, `drop(id)` lets go of it, as a restart does, and `lose(action)` does what the next such press asks and loses the
 * answer, or those of the next `times`, which `hold(action, until)` gives late; `seen` has what the page sent. A start that
 * becomes `started` hands its messages to the queue of `session`, `queue`, but for those that `step` says `failed`;
 * `queue.refuse` has what the queue answers the next message, if it is not taken.
 */
export async function serveStarts(page, { starts = [], onpost, session, sessions = [], machines = [{ agentId: 'a1', host: 'studio' }] } = {}) {
  const held = new Map(starts.map(start => [start.requestId, start])), images = new Map(), losing = new Map(), holding = new Map()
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
  const step = (id, change) => {
    const { canStop, canRetry, endedAt, ...was } = held.get(id), next = startView({ ...was, ...change })
    if (next.state === 'started') {
      next.messages = next.messages?.flatMap(m => m.failed || enqueue(m) ? [{ ...m, failed: true }] : [])
    }
    if (!next.messages?.length) delete next.messages
    held.set(id, next)
    return next
  }
  let there = false // The session is there from when a start names it, whatever becomes of the start.
  const begun = () => there ||= !!session && [...held.values()].some(start => start.session?.id === session.id)
  const running = start => ['starting', 'paused', 'stopping'].includes(start.state)
  const whole = start => ({ ...start, now: Date.now() })
  const brief = ({ launch, images, messages, ...start }) => whole(start)
  const ok = (json, status = 200) => ({ status, json })
  const no = (status, code, message, more) => ({ status, json: { error: message, code, message, ...more } })
  const notHeld = () => no(404, 'start_not_held', 'reet no longer holds this start. If its session began, it is under Sessions.')
  // The step that `start` is at becomes `state`.
  const turned = (start, state, over) => start.steps.map(s => s.state === 'running' || s.state === 'paused' ? { ...s, state, ...over } : s)
  // A start that begins now, at the first step that is not over already: a machine that is there takes no time, nor does
  // what a start that is tried again had in place.
  const fresh = ({ steps, code, sentence, detail, uncertain, endedAt, canStop, canRetry, canCopy, session, ...from }) => {
    const createdAt = Date.now(), first = from.vm || uncertain ? steps.length - 1 : from.where === 'vm' ? 0 : 1
    return startView({ ...from, ...(uncertain ? { session } : {}), state: 'starting', createdAt, steps: steps.map(({ name, state }, i) =>
      i < first ? { name, state: state === 'skipped' ? state : 'done' } : i > first ? { name, state: 'waiting' } : { name, state: 'running', began: createdAt }) })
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
      if (!start) return notHeld()
      if (!start.canRetry || (body.from && !start.canCopy)) return no(409, 'retry_unavailable', "This start can't be tried again.")
      held.set(body.requestId, fresh({ ...start, requestId: body.requestId, ...(body.from ? { from: body.from, repo: undefined } : {}) }))
      had.set(body.requestId, had.get(id))
      held.delete(id)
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
    const [id, action, n] = new URL(request.url()).pathname.split('/').slice(5), start = held.get(id)
    const answer = () => {
      if (action === 'images') {
        const key = `${id}/${n}`
        if (method === 'GET') return images.has(key) ? images.get(key) : { status: 404 }
        images.set(key, { contentType: request.headers()['content-type'], body: request.postDataBuffer() })
        seen.images.push({ id, n: Number(n), type: request.headers()['content-type'] })
        return { status: 204 }
      }
      if (method === 'GET') return start ? ok(whole(start)) : notHeld()
      const body = request.postDataJSON()
      if (!id) {
        seen.posts.push(body)
        if (held.has(body.requestId)) return ok(brief(held.get(body.requestId)))
        const over = onpost?.(body)
        if (over?.status) return over
        const { where, from, repo, images: sent, ...launch } = body
        const { requestId, agentId, title, tool = '', structured = false, dir, projectId } = body, code = from || repo || dir || projectId
        const names = ['machine', ...(code ? ['code'] : []), ...(code && tool && where === 'vm' ? ['skills'] : []), tool ? 'agent' : 'shell']
        held.set(requestId, fresh({ requestId, title, tool, where, from, repo, structured, machine: { agentId, host: machines.find(m => m.agentId === agentId)?.host },
          steps: names.map(name => ({ name })), launch: { ...startView().launch, ...launch } }))
        if (over) step(requestId, over)
        return ok(brief(held.get(body.requestId)), 202)
      }
      if (action === 'dismiss') {
        seen.dismissed.push(id)
        if (start && running(start)) return no(409, 'start_running', 'This start is still running. Stop it first.')
        held.delete(id)
        return { status: 204 }
      }
      return start || action === 'retry' ? actions[action](id, start, body) : notHeld()
    }
    const reply = answer(), until = holding.get(action)
    holding.delete(action)
    await until
    const lost = losing.get(action) ?? 0
    losing.set(action, lost - 1)
    await (lost > 0 ? route.abort() : route.fulfill(reply))
  })
  await page.route(/\/api\/v2\/terminal\/sessions(\?|$)/, route => {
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
  return { seen, queue, step, drop: id => { begun(); held.delete(id) }, lose: (action, times = 1) => losing.set(action, times), hold: (action, until) => holding.set(action, until) }
}
