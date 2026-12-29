<script lang="ts">
  import { untrack } from 'svelte'
  import { chooseSkill, recommendSkills, sourceName, receiptName, type BuddyAnswer, type BuddyContext, type BuddySkill } from './skillBuddy'
  let { context, oninsert, fits, disabled = false, sessionHref = '', compact = false }: { context: BuddyContext; oninsert?: (text: string) => boolean | Promise<boolean>; fits?: (text: string) => boolean; disabled?: boolean; sessionHref?: string; compact?: boolean } = $props()
  const uid = $props.id()
  let answer = $state<BuddyAnswer | null>(null), error = $state(''), note = $state(''), loading = $state(false), busy = $state(false)
  let expanded = $state(false), paused = $state(false), preview = $state<{ skill: BuddySkill; text: string; tooLong?: boolean; changed?: boolean } | null>(null)
  let sequence = 0
  // A removed skill stays listed so it can be chosen again.
  const shown = $derived(answer?.skills ?? [])
  const selected = (s: BuddySkill) => ['selected', 'prepared', 'sent', 'drafted'].includes(s.state ?? '')
  const contextKey = $derived(JSON.stringify([context.sessionId, context.outcomeId, context.pipeline, context.stage]))
  $effect(() => { const key = contextKey; untrack(() => { preview = null; answer = null; error = ''; note = ''; try { paused = localStorage.getItem(`reet-skill-buddy:${key}`) === 'paused' } catch { paused = false } }) })
  $effect(() => {
    const next = { ...context }, stop = paused
    if (stop) return
    const life = new AbortController(), mine = ++sequence
    const timer = setTimeout(() => { void load(next, life, mine) }, 650)
    return () => { clearTimeout(timer); life.abort() }
  })
  async function load(next = { ...context }, life = new AbortController(), mine = ++sequence) {
    loading = true
    try { const out = await recommendSkills(next, life.signal); if (!life.signal.aborted && mine === sequence) { answer = out; error = '' } }
    catch (e) { if (!life.signal.aborted && mine === sequence) error = e instanceof Error ? e.message : 'Skills could not be read.' }
    finally { if (mine === sequence) loading = false }
  }
  function pause() { paused = !paused; try { if (paused) localStorage.setItem(`reet-skill-buddy:${contextKey}`, 'paused'); else localStorage.removeItem(`reet-skill-buddy:${contextKey}`) } catch { /* optional preference */ } }
  async function inspect(skill: BuddySkill) {
    busy = true; error = ''; note = ''
    const key = contextKey
    try { const out = await chooseSkill(context, skill.id, 'inspect'); if (key === contextKey) preview = { skill: { ...out.skill, reason: skill.reason }, text: out.text, tooLong: out.tooLong, changed: out.changed } }
    catch (e) { if (key === contextKey) error = e instanceof Error ? e.message : 'This skill could not be opened.' }
    finally { busy = false }
  }
  const noRoom = 'There is not enough room in this message. Shorten it, then add the skill again.'
  // A skill sent to the running session names its request, so asking again does not send it twice.
  // One id is kept per skill and context until the answer arrives, so a click after a timeout repeats the request rather than sending twice.
  const newRequestId = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, '0')).join('')
  const sending = new Map<string, string>()
  const requestId = (key: string) => { let id = sending.get(key); if (!id) { id = newRequestId(); sending.set(key, id) } return id }
  // Only a skill chosen after the stage started can be sent: a prepared one was already in the opening prompt.
  const sendable = (skill: BuddySkill) => answer?.skills.find(k => k.id === skill.id)?.state === 'selected'
  async function choose(skill: BuddySkill, remove = false, send = false, reference = false) {
    if (busy) return
    // Refuse before the choice is saved: the server records "drafted" as soon as it is posted.
    if (!remove && !context.outcomeId && (reference ? skill.reference ? fits?.(skill.reference) : undefined : preview && fits?.(preview.text)) === false) { error = noRoom; note = ''; return }
    busy = true; error = ''; note = ''
    const key = contextKey, target = { ...context }, sendKey = `${key}|${skill.id}`
    try {
      const out = await chooseSkill(target, skill.id, remove ? 'dismissed' : send ? 'sent' : target.outcomeId ? 'selected' : 'drafted', skill.revision, send ? requestId(sendKey) : '', reference)
      sending.delete(sendKey)
      if (key !== contextKey) return
      if (!remove && !target.outcomeId && !(await oninsert?.(out.text))) {
        // Nothing reached the message, so no receipt should say it did.
        try { await chooseSkill(target, skill.id, 'dismissed') } catch { /* the list is read again below */ }
        if (key === contextKey) { error = fits ? noRoom : 'Nothing was inserted. Check the session, then add the skill again.'; await load(target) }
        return
      }
      preview = null
      note = remove ? target.outcomeId ? 'Removed from this stage.' : "Removed from this session's list. Text already in your message stays there." : send ? 'Sent to the running session, and kept for this stage if it starts again.' : target.outcomeId ? (answer?.nextStart ? 'Selected. Used when this stage starts again; a session that is already running keeps what it started with.' : 'Selected. These instructions will travel with this stage when it starts.') : 'Added to your message. Read it, then send when ready.'
      await load(target)
    } catch (e) {
      // A refusal (4xx) is an answer, so the next click is a new request. A timeout, a lost connection, a 408, a 429 or a
      // server error (which can come after the message was queued) is not, so its id is kept and the next click repeats it.
      // A send whose delivery is uncertain (send_uncertain) may have reached the worker, so its id is kept too.
      const status = (e as { status?: unknown })?.status, code = (e as { code?: unknown })?.code
      if (typeof status === 'number' && status >= 400 && status < 500 && status !== 408 && status !== 429 && code !== 'send_uncertain') sending.delete(sendKey)
      if (key !== contextKey) return
      const why = e instanceof Error ? e.message : 'That choice could not be saved.'
      error = why
      // A failed send may still have kept the skill, so the list is read again; a good read must not wipe the reason.
      if (send) { preview = null; await load(target); if (key === contextKey && !error) error = why }
    }
    finally { busy = false }
  }
</script>

<section class="buddy" class:compact class:folded={compact && !expanded && !paused} aria-labelledby={`${uid}-title`} data-skill-buddy>
  <header>
    <div class="heading"><h3 id={`${uid}-title`}>{context.outcomeId && answer?.stage ? `Skills for ${answer.stage}` : 'Skills for this task'}</h3>
      {#if paused}<p>Suggestions paused for this work</p>
      {:else if compact && shown[0]}<p>Suggested: {shown[0].name}</p>
      {:else if !compact}<p>Suggested from the task and stage</p>{/if}
    </div>
    {#if compact}<button class="text-button" aria-expanded={expanded} onclick={() => expanded = !expanded}>{expanded ? 'Hide' : 'See skills'}</button>{/if}
    {#if !compact || expanded || paused}<button class="text-button" onclick={pause} aria-pressed={paused}>{paused ? 'Resume' : 'Pause'}</button>{/if}
  </header>
  {#if !paused && (!compact || expanded)}
    {#each answer?.warnings ?? [] as warning (warning)}<p class="hint" data-skill-warning>{warning}</p>{/each}
    {#if error}<p class="problem" role="alert">{error} <button class="text-button" onclick={() => void load()}>Try again</button></p>{/if}
    {#if !answer && loading}<p class="hint" role="status">Finding a useful match…</p>
    {:else if answer && !shown.length}<p class="hint">No strong match yet. Keep working, or <a href="/community">explore community skills</a>.</p>
    {:else}
      <div class="matches" aria-busy={loading}>
        {#each (expanded ? shown : shown.slice(0, 2)) as skill (skill.id)}
          <article class:chosen={selected(skill)}>
            <div class="skill-info"><span class="origin">{sourceName(skill.source) + (selected(skill) ? ` · ${receiptName(skill.state)}` : '')}</span><h4>{skill.name}</h4><p>{skill.reason}</p>{#if skill.cannotLoad}<p>{skill.cannotLoad}</p>{/if}</div>
            {#if skill.source === 'community' || skill.source === 'curated'}<a class="btn quiet small" href={skill.url || '/community'}>Explore</a>
            {:else if answer?.editable && (selected(skill) && context.outcomeId || skill.state === 'drafted' && !context.outcomeId)}<button class="text-button" disabled={busy || disabled} onclick={() => void inspect(skill)}>Read guidance</button><button class="text-button" disabled={busy || disabled} onclick={() => void choose(skill, true)}>Remove</button>
            {:else if skill.cannotLoad && skill.reference && !selected(skill) && context.sessionId && answer?.editable}<button class="btn quiet small" disabled={busy || disabled} onclick={() => void choose(skill, false, false, true)}>Insert its name</button>
            {:else if !skill.cannotLoad || selected(skill)}<button class="btn quiet small" disabled={busy || disabled} onclick={() => void inspect(skill)}>{selected(skill) ? 'Read guidance' : 'Review skill'}</button>{/if}
          </article>
        {/each}
      </div>
      {#if shown.length > 2}<button class="text-button more" aria-expanded={expanded} onclick={() => expanded = !expanded}>{expanded ? 'Show fewer' : `See ${shown.length - 2} more`}</button>{/if}
    {/if}
    {#if preview}<div class="preview" role="region" aria-label={`Review ${preview.skill.name}`} tabindex="-1">
      <div class="preview-head"><strong>{preview.skill.name}</strong><button class="text-button" onclick={() => preview = null}>Close</button></div>
      {#if preview.skill.mode === 'installed'}<p class="hint">This skill is used through its installed copy on the stage's machine: it is too large to paste, or it has files beside its SKILL.md.</p>{:else}<pre>{preview.text}</pre>{/if}
      {#if preview.changed && !context.outcomeId}<p class="hint">This skill changed since you added it. This is its current guidance.</p>{/if}
      {#if preview.changed && context.outcomeId && answer?.editable && !disabled}<p class="hint">This skill has changed since it was chosen. This is its current guidance.</p><button class="btn" disabled={busy} onclick={() => preview && void choose(preview.skill)}>{busy ? 'Saving…' : 'Use the current version'}</button>
      {:else if (selected(preview.skill) || sendable(preview.skill)) && context.outcomeId}<p class="hint">These are the instructions selected for this stage</p>{#if answer?.live && answer?.editable && !disabled && sendable(preview.skill)}<button class="btn" disabled={busy} onclick={() => preview && void choose(preview.skill, false, true)}>{busy ? 'Sending…' : 'Send to the running session'}</button>{/if}
      {:else if preview.tooLong}<p class="aside">This skill is too long to add as text.</p>
        {#if preview.skill.reference && answer?.editable && !disabled}<p class="aside">Its name asks the agent to use the copy installed on this machine.</p><button class="btn" disabled={busy} onclick={() => preview && void choose(preview.skill, false, false, true)}>{busy ? 'Saving…' : 'Insert its name'}</button>
        {:else if !preview.skill.reference}<p class="aside">It is not installed on this machine for this agent.</p>{/if}
      {:else if answer?.editable && !disabled}{#if !context.outcomeId && (preview.skill.files ?? 0) > 1}<p class="aside">Only this text is added. The skill's other files stay on the machine.</p>{/if}<button class="btn" disabled={busy} onclick={() => preview && void choose(preview.skill)}>{busy ? 'Saving…' : context.outcomeId ? 'Use for this stage' : 'Add to message'}</button>
      {:else}<p class="hint">{context.outcomeId ? (answer?.refusal || 'This stage is done.') : 'This session is not running.'}{#if sessionHref} <a href={sessionHref}>Open its session to add guidance.</a>{/if}</p>{/if}
    </div>{/if}
    {#if note}<p class="success" role="status">{note}</p>{/if}
    <footer><span>{context.outcomeId ? 'Suggestions adapt to each stage.' : 'Only selected instructions enter your message.'}</span><a href="/skill-insights">Skill insights →</a></footer>
  {/if}
</section>

<style>
  /* UX polish informed by Unslop, Damir Sokolovsky (@heydamir), CC BY 4.0: https://github.com/heydamir/unslop */
  .buddy.compact header{padding:4px 12px}
  /* Folded, suggestions are one quiet line above the composer: no card, no second row, the way in beside the label. */
  .buddy.folded{border:0;border-radius:0;background:none}
  .buddy.folded header{padding:0 4px;gap:8px;background:none}
  .buddy.folded .heading{flex:0 1 auto;display:flex;align-items:baseline;gap:8px}
  .buddy.folded h3{font-size:14px;color:var(--muted)}
  .buddy.folded .heading p{font-size:14px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
  .buddy.folded .text-button{min-height:32px;min-width:0;padding:4px 6px;font-size:14px}
  .buddy{border:1px solid var(--line);border-radius:12px;background:var(--card);overflow:hidden;color:var(--ink);font:14px/1.5 var(--sans)}
  header{display:flex;align-items:center;gap:10px;padding:12px 16px;background:var(--card)}.heading{flex:1;min-width:0}h3,h4,p{margin:0}h3{font-size:14px;font-weight:500}.heading p,.hint,.aside,footer{color:var(--muted);font-size:14px}.text-button{min-height:44px;min-width:44px;border:0;background:transparent;color:var(--accent-text);font:inherit;padding:8px;cursor:pointer}.text-button:focus-visible,a:focus-visible{outline:2px solid var(--focus);outline-offset:2px}.matches{padding:0 16px}article{display:flex;gap:12px;align-items:center;padding:12px 0;border-top:1px solid var(--line)}article:first-child{border:0}.skill-info{flex:1;min-width:0}.origin{font-size:14px;color:var(--muted)}h4{font-size:14px;margin:2px 0}.skill-info p{color:var(--muted);font-size:14px}.small{min-height:44px;display:inline-flex;align-items:center;justify-content:center;font-size:14px;white-space:nowrap;padding:8px 12px}.chosen h4{color:var(--accent-text)}.hint,.problem,.success{padding:12px 16px}.aside{margin:8px 0}.problem{color:var(--bad)}.success{color:var(--accent-text)}footer{padding:12px 16px;border-top:1px solid var(--line);display:flex;gap:10px;justify-content:space-between;flex-wrap:wrap}footer a{min-height:44px;display:inline-flex;align-items:center;color:var(--accent-text)}.more{margin:0 8px 5px}.preview{margin:0 12px 12px;padding:12px;border:1px solid var(--line);border-radius:8px;background:var(--bg)}.preview-head{display:flex;justify-content:space-between;align-items:center}.preview .btn{margin:8px 8px 0 0}pre{white-space:pre-wrap;overflow-wrap:anywhere;max-height:240px;overflow:auto;font:14px/1.6 var(--sans)}button:disabled{opacity:.5;cursor:default}@media(max-width:420px){header{padding:12px}.matches{padding:0 12px}article{gap:6px}.small{padding:6px}.origin{font-size:14px}}
  @media (pointer: coarse) { .buddy.folded .text-button { min-height: 44px; } }
</style>
