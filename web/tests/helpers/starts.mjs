// A server that runs a start, for suites: every route of a start, with the fields, codes and statuses of
// internal/api/start_routes.go and docs/terminal-launch.md. Nothing moves by itself: a test moves a start on with `step`.
const START = 'a'.repeat(32), ago = seconds => Date.now() - seconds * 1000
const TOOK = { machine: 21000, code: 27000, skills: 4000, agent: 9000, shell: 2000 }
const STAGE = { machine: 'vm', code: 'clone', skills: 'skills', agent: 'starting', shell: 'starting' }

/** The steps of a start that is at step `at`, which is `state`: those before it are done, those after it wait. */
export function stepsAt(at, { state = 'running', began = ago(48), names = ['machine', 'code', 'skills', 'agent'] } = {}) {
  const now = names.indexOf(at)
  let time = began
  return names.map((name, i) => {
    if (i > now) return { name, state: 'waiting' }
    const step = { name, state: i < now ? 'done' : state, began: time }
    if (step.state === 'running') return { ...step, stage: STAGE[name] }
    return step.state === 'paused' ? step : { ...step, ended: time += TOOK[name] }
  })
}

/** A whole start, as `GET {id}` gives it: by default one from the browser, in a new microVM, 27 s into its clone. */
export function startView(over = {}) {
  const createdAt = over.createdAt ?? over.steps?.[0].began ?? ago(48), steps = over.steps ?? stepsAt('code', { began: createdAt })
  const ended = ['started', 'failed', 'stopped'].includes(over.state)
  return {
    requestId: START, state: 'starting', by: 'browser', title: 'Fix the flaky importer test', tool: 'opencode', where: 'vm', from: 'github', repo: 'acme/site', structured: true,
    machine: { agentId: 'a1', host: 'studio' }, canStop: !ended, canRetry: over.state === 'failed', canCopy: false, createdAt, now: Date.now(), steps,
    ...(ended ? { endedAt: steps.findLast(step => step.ended)?.ended } : {}),
    launch: { agentId: 'a1', requestId: START, title: '', cols: 100, rows: 30, tool: 'opencode', base: '', pullLatest: null, effort: 'high', provider: '', yolo: false, resume: false, model: 'deepseek-v4.1-flash', dir: '',
      prompt: 'Fix the flaky importer test and open a pull request. It fails about one run in five on CI, always in the date rows.', worktree: '', project: '', projectId: '', structured: true, trust: false, resumeAcp: '', titleOrigin: '', deskPane: '', with: null },
    ...over,
  }
}

/**
 * Answers every route of a start on `page` from `starts`, and the session listing with them. `onpost(body)` is what a
 * new start is held with beyond the usual, or a refusal, `{ status, json }`. `session` is listed once a start names it.
 * `step(id, change)` changes a held start; `seen` has what the page sent.
 */
export async function serveStarts(page, { starts = [], onpost, session } = {}) {
  const held = new Map(starts.map(start => [start.requestId, start])), images = new Map()
  const seen = { posts: [], stops: [], answers: [], retries: [], messages: [], images: [], dismissed: [] }
  const step = (id, change) => { held.set(id, { ...held.get(id), ...change }); return held.get(id) }
  const running = start => ['starting', 'paused', 'stopping'].includes(start.state)
  const whole = start => ({ ...start, now: Date.now() })
  const brief = ({ launch, images, messages, ...start }) => whole(start)
  const ok = (json, status = 200) => ({ status, json })
  const no = (status, code, message, more) => ({ status, json: { error: message, code, message, ...more } })
  const notHeld = () => no(404, 'start_not_held', 'reet no longer holds this start. If its session began, it is under Sessions.')
  // The step that `start` is at becomes `state`.
  const turned = (start, state, over) => start.steps.map(s => s.state === 'running' || s.state === 'paused' ? { ...s, state, ...over } : s)
  // A new start begins at its machine, and forgets how the one it follows ended.
  const fresh = (from, over) => {
    const createdAt = Date.now(), steps = stepsAt('machine', { began: createdAt, names: from.steps?.map(s => s.name) })
    return startView({ ...from, state: 'starting', createdAt, steps, code: undefined, sentence: undefined, detail: undefined, uncertain: undefined, endedAt: undefined, canStop: true, canRetry: false, canCopy: false, ...over })
  }

  const actions = {
    stop(id, start) {
      seen.stops.push(id)
      if (start.state === 'started' || start.state === 'failed') return no(409, 'start_ended', 'This start has already ended.')
      if (start.state === 'starting' && !start.canStop) return no(409, 'start_too_late', 'The session is already starting, so it is too late to stop it here. End it once it is open.')
      const at = Date.now()
      if (start.state === 'starting' || start.state === 'paused') step(id, { canStop: false, pause: undefined,
        ...(start.where === 'vm' ? { state: 'stopping', steps: turned(start, 'running') } : { state: 'stopped', endedAt: at, steps: turned(start, 'stopped', { ended: at }) }) })
      return ok(brief(held.get(id)))
    },
    answer(id, start, { pause }) {
      seen.answers.push({ id, pause })
      if (start.pause?.kind !== pause) return no(409, 'pause_over', 'That question has been answered or is no longer asked.')
      const at = Date.now(), last = start.steps.at(-1)
      const steps = pause === 'yolo' ? turned(start, 'running') : [...turned(start, 'skipped', { ended: at }).slice(0, -1), { ...last, state: 'running', stage: 'starting', began: at }]
      return ok(brief(step(id, { state: 'starting', pause: undefined, steps })))
    },
    retry(id, start, body) {
      seen.retries.push({ id, ...body })
      if (held.has(body.requestId)) return ok(brief(held.get(body.requestId)))
      if (!start.canRetry || (body.from && !start.canCopy)) return no(409, 'retry_unavailable', "This start can't be tried again.")
      held.set(body.requestId, fresh(start, { requestId: body.requestId, ...(body.from ? { from: body.from, repo: undefined } : {}) }))
      held.delete(id)
      return ok(brief(held.get(body.requestId)), 202)
    },
    messages(id, start, message) {
      seen.messages.push({ id, message })
      const waiting = start.messages ?? []
      if (waiting.some(m => m.id === message.id)) return ok(brief(start))
      if (start.by !== 'browser' || !start.structured) return no(409, 'chat_only', 'Messages can wait only for a chat.')
      if (start.state !== 'starting' && start.state !== 'paused') return no(409, 'start_ended', 'This start has already ended.', { start: brief(start) })
      if (waiting.length >= 10) return no(409, 'messages_full', 'Ten messages are waiting already.')
      return ok(brief(step(id, { messages: [...waiting, message] })))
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
        held.set(body.requestId, fresh({ requestId: body.requestId, title: body.title, tool: body.tool ?? '', where, from, repo, structured: !!body.structured, launch: { ...startView().launch, ...launch } }, over))
        return ok(brief(held.get(body.requestId)), 202)
      }
      if (action === 'dismiss') {
        seen.dismissed.push(id)
        if (start && running(start)) return no(409, 'start_running', 'This start is still running. Stop it first.')
        held.delete(id)
        return { status: 204 }
      }
      return start ? actions[action](id, start, body) : notHeld()
    }
    await route.fulfill(answer())
  })
  await page.route(/\/api\/v2\/terminal\/sessions(\?|$)/, route => {
    const asked = new URL(route.request().url()).searchParams.get('session')
    const all = [...held.values()], waits = start => running(start) || start.state === 'failed' || start.messages?.some(m => m.failed)
    return route.fulfill({ json: { sessions: session && all.some(start => start.session?.id === session.id) ? [session] : [], starts: all.filter(start => waits(start) || (asked && start.session?.id === asked)).map(brief) } })
  })
  return { seen, step }
}
