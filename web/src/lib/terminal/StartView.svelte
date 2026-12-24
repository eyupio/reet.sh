<script lang="ts">
  import { onDestroy, tick, untrack } from 'svelte'
  import { sessionHref, startImage, type SessionStart } from './api'
  import ImageLightbox from './ImageLightbox.svelte'
  import StartSteps from './StartSteps.svelte'
  import type { StartAction } from './starts'
  import UserBubble from './UserBubble.svelte'

  // What stands where a session's chat or terminal will: the prompt as its first message, and the steps under it. One
  // instance is one start with every later try of it, whose pictures are the same.
  let { start, project, busy = false, lost = '', gone = false, onact }: {
    /** Undefined before the first answer. */
    start?: SessionStart
    project?: string
    busy?: boolean
    lost?: string
    /** The server no longer holds it; `start` is what was last seen of it, by `letGo`. */
    gone?: boolean
    onact: (action: StartAction) => void
  } = $props()

  type Picture = { url: string; name: string }
  let pictures = $state.raw<(Picture | null)[]>()
  let lightbox = $state<{ items: Picture[]; index: number } | null>(null)
  const id = $derived(start?.requestId), count = $derived(start?.images?.length ?? 0)
  // Decoded before it is drawn, so that it has its height at once.
  async function picture(of: string, n: number, signal: AbortSignal): Promise<Picture | null> {
    let url = ''
    try {
      url = URL.createObjectURL(await startImage(of, n, signal))
      const image = new Image()
      image.src = url
      await image.decode()
      return { url, name: `picture ${n + 1}` }
    } catch { URL.revokeObjectURL(url); return null }
  }
  $effect(() => {
    // Another try has the same ones, under an id of its own.
    if (!id || !count || untrack(() => pictures?.length)) return
    const of = id, reading = new AbortController()
    // The steps wait for the pictures over them, which would push them down, but not for long.
    const late = setTimeout(() => { pictures ??= [] }, 1000)
    void Promise.all(Array.from({ length: count }, (_, n) => picture(of, n, reading.signal))).then(all => {
      if (reading.signal.aborted) letGo(all)
      else pictures = all
    })
    return () => { reading.abort(); clearTimeout(late) }
  })
  const letGo = (all: (Picture | null)[] = []) => { for (const one of all) if (one) URL.revokeObjectURL(one.url) }
  onDestroy(() => letGo(pictures))

  const prompt = $derived(start?.launch?.prompt ?? '')
  const drawn = $derived(!!start?.launch && (!count || !!pictures))
  const restarted = $derived(start?.code === 'start_restarted')

  let stage: HTMLElement, notice = $state<HTMLElement>()
  // Under a prompt that is longer than the page, the steps are what is looked at first.
  $effect(() => { if (drawn) stage.scrollTop = stage.scrollHeight })
  // The steps go with their buttons, which must not take the keyboard's place on the page with them.
  $effect.pre(() => { if (gone && stage?.contains(document.activeElement)) void tick().then(() => notice?.focus({ preventScroll: true })) })
</script>

<!-- `log` has the chat's own spacing in the phone's focus mode. -->
<div class="start-stage log" class:terminal={start && !start.structured && !gone} bind:this={stage}>
  {#if drawn && start?.structured && (prompt || count)}
    <UserBubble text={prompt} images={Array.from({ length: count }, (_, n) => ({ ref: `Picture ${n + 1}`, preview: pictures?.[n] ?? null }))} onpreview={(items, index) => { lightbox = { items, index } }} />
  {/if}
  {#if drawn && start && !gone}
    <StartSteps {start} frame={start.structured ? 'card' : 'terminal'} {project} {busy} {lost} {onact} />
  {/if}
  <!-- Always in the page, so that what is put into it is said. -->
  <div class="news" role="status">{#if gone}
    <div class="gone" tabindex="-1" bind:this={notice}>
      <p>{restarted ? 'reet restarted while this was starting.' : 'reet no longer holds this start. If its session began, it is under Sessions.'}</p>
      {#if restarted && start?.by === 'browser'}<button type="button" class="btn primary" onclick={() => onact('change')}>Change the setup</button>
      {:else if start?.session}<a class="btn" href={sessionHref(start.session)}>Open session</a>
      {:else}<a class="btn" href="/sessions">Sessions</a>{/if}
    </div>
  {:else if lost && !drawn}<p class="lost">{lost}</p>{/if}</div>
</div>
{#if lightbox}<ImageLightbox items={lightbox.items} index={lightbox.index} onclose={() => (lightbox = null)} />{/if}

<style>
  /* The chat's own log, but that it begins at the top: the prompt stands still while there is little under it. */
  .start-stage { flex: 1; min-height: 0; min-width: 0; display: flex; flex-direction: column; gap: 6px; padding: 16px clamp(12px, 2.4vw, 24px) 24px; overflow: hidden auto; overscroll-behavior: contain; }
  .start-stage > :global(.start-steps), .gone { box-sizing: border-box; margin-top: 12px; }
  .start-stage > :global(.start-steps), .news { flex: none; }
  .news:has(.lost) { margin: auto; }
  .gone { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px; width: 100%; max-width: 704px; padding: 20px clamp(16px, 4%, 22px); border: 1px solid var(--line); border-radius: var(--radius); background: var(--card); }
  .gone p { flex: 1 1 260px; min-width: 0; margin: 0; }
  .gone:focus { outline: none; }
  .lost { margin: 0; max-width: 60ch; color: var(--muted); text-align: center; text-wrap: balance; }
  @media (max-width: 650px) { .start-stage { padding: 12px 12px 16px; } }
</style>
