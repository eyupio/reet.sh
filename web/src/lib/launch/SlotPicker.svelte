<script lang="ts" module>
  /** One choice in a slot's list. A disabled one stays in the list (it can be focused and read) with its reason beside it. */
export type SlotOption = { value: string; label: string; description?: string; detail?: string; group?: string; disabled?: boolean; reason?: string; starred?: boolean; starLabel?: string; onstar?: () => void; isDefault?: boolean; defaultLabel?: string; ondefault?: () => void; onremove?: () => void; removeLabel?: string }
</script>

<script lang="ts">
  import Sentence from '../Sentence.svelte'
  import { gafferTooltip } from '../gafferTooltip'
  import { onMount, tick, untrack } from 'svelte'
  import { shell } from '../dialogShell'
  import { exactFirst, filterOptions } from '../models'

  // One slot of the launch sentence: a listbox in a popover beside its button with a mouse, or in a bottom sheet on touch.
  // Arrow keys, Home and End move through the options, Enter or Space chooses, Right goes to a row's own buttons and Left
  // back, Escape (or Close) closes and gives focus back to the slot's button; Tab from the popover goes to the action under
  // the list (Refresh) when there is one, and then closes it and moves on from the slot. A filter, when there is one, narrows the list as it is typed (or asks the page to, for a list read from a
  // machine), and typing on a row goes on filtering. `other` adds a typed value (the model's Other…).
  let { label, options, value, sheet, opener, filter, onfilter, other, status = '', statusAction, onpick, onclose }: {
    label: string
    options: SlotOption[]
    value: string
    /** A bottom sheet (touch) instead of a popover (mouse). */
    sheet: boolean
    opener: HTMLElement | null
    /** The filter field's label; no filter when absent. */
    filter?: string
    /** Filters by asking the page (the list is read again); without it the options are filtered here by their words. */
    onfilter?: (text: string) => void
    other?: { label: string; field: string; validate: (text: string) => string | null }
    /** A line under the list: reading, or why the list is short. */
    status?: string
    /** An action beside the status line, such as Refresh. */
    statusAction?: { label: string; onclick: () => void; disabled?: boolean }
    onpick: (value: string) => void
    onclose: () => void
  } = $props()

  const id = $props.id()
  // The button that opened this, kept as it was: the page may drop the slot it came from while this closes.
  const from = untrack(() => opener)
  const OTHER = '\u0000other'
  let text = $state(''), typed = $state(''), typing = $state(false), tried = $state(false), announcement = $state('')
  let dialog = $state<HTMLDialogElement>(), pop = $state<HTMLDivElement>(), list = $state<HTMLDivElement>(), filterInput = $state<HTMLInputElement>(), otherInput = $state<HTMLInputElement>(), actionButton = $state<HTMLButtonElement>()
  let place = $state({ top: 'auto', bottom: 'auto', left: 0, width: 0, max: 320 })
  // The height held while a filter narrows a list anchored at its foot, so the field being typed in stays where it is.
  let held = $state(0)
  // Set once the person moves through the list: from then on it is no longer scrolled to the current choice.
  let moved = false

  const words = $derived(text.trim())
  // Read before the rows change, while the list is still as tall as it was.
  $effect.pre(() => {
    if (!words) held = 0
    else untrack(() => { held ||= (pop ?? list?.parentElement)?.offsetHeight ?? 0 })
  })
  const shown = $derived(onfilter ? exactFirst(options, words) : filterOptions(options, words))
  const listed = $derived(shown.some(o => [o.label, o.value].some(name => name.toLowerCase() === words.toLowerCase())))
  // Words that could not be a name are a search while something matches them; only then does the row say what is wrong.
  const refused = $derived(other && words ? other.validate(words) ?? '' : '')
  const using = $derived(!!other && !!words && !listed && !(refused && shown.length))
  const typedOther = $derived<SlotOption>(using ? { value: OTHER, label: `Use ‘${words}’`, reason: refused || undefined, disabled: !!refused } : { value: OTHER, label: other?.label ?? '' })
  const all = $derived(other ? [...shown, typedOther] : shown)
  // What Enter in the filter chooses: the first match once something is typed, and the choice there already is until then.
  const target = $derived(words ? all.find(o => !o.disabled) : options.find(o => o.value === value))
  // Groups in the order they first appear; options without a group are drawn without a heading.
  const groups = $derived(all.reduce<{ name: string; items: SlotOption[] }[]>((out, o) => {
    const name = o.group ?? ''
    const g = out.find(x => x.name === name)
    if (g) g.items.push(o); else out.push({ name, items: [o] })
    return out
  }, []))
  const otherError = $derived(other && (tried || typed !== '') ? (typed.trim() === '' ? (tried ? `Type a ${other.field.toLowerCase()}.` : '') : other.validate(typed) ?? '') : '')

  function close(returnFocus = true) {
    // A modal sheet makes everything else inert: it closes before focus goes back.
    if (sheet && dialog?.open) dialog.close()
    if (returnFocus && from?.isConnected) from.focus()
    onclose()
  }
  function choose(o: SlotOption) {
    if (o.disabled) return
    if (o.value === OTHER && !using) {
      typing = true
      void tick().then(() => otherInput?.focus())
      return
    }
    onpick(o.value === OTHER ? words : o.value)
    close()
  }
  function backToList() {
    typing = false; tried = false; typed = ''; text = ''
    void tick().then(() => (filterInput ?? list)?.focus())
  }
  function useTyped() {
    tried = true
    if (!other || typed.trim() === '' || other.validate(typed)) { otherInput?.focus(); return }
    onpick(typed.trim())
    close()
  }
  const items = () => [...(list?.querySelectorAll<HTMLElement>('[role=option]') ?? [])]
  async function star(o: SlotOption) {
    const value = o.value
    o.onstar?.()
    announcement = o.starred ? `Unstarred ${o.label}` : `Starred ${o.label}`
    await tick()
    const row = [...(list?.querySelectorAll<HTMLElement>('.option-row') ?? [])].find(item => item.querySelector<HTMLElement>('[role=option]')?.dataset.value === value)
    const next = row?.querySelector<HTMLElement>('[role=option]') ?? list
    next?.focus()
  }
  async function makeDefault(o: SlotOption) {
    const value = o.value
    o.ondefault?.()
    announcement = o.isDefault ? `Cleared the default for ${o.label}` : `Made ${o.label} the default`
    await tick()
    const row = [...(list?.querySelectorAll<HTMLElement>('.option-row') ?? [])].find(item => item.querySelector<HTMLElement>('[role=option]')?.dataset.value === value)
    const next = row?.querySelector<HTMLElement>('[role=option]') ?? list
    next?.focus()
  }
  async function removeOption(o: SlotOption) {
    o.onremove?.()
    announcement = `Removed ${o.label}`
    await tick()
    list?.focus()
  }
  function keys(event: KeyboardEvent) {
    moved = true
    // One of a row's own buttons: Right and Left move along the row, and the rest are the button's own keys.
    const own = (event.target as HTMLElement)?.closest('button')
    if (own) {
      const to = event.key === 'ArrowRight' ? own.nextElementSibling : event.key === 'ArrowLeft' ? own.previousElementSibling : null
      if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close() }
      else if (to) { event.preventDefault(); (to as HTMLElement).focus() }
      else if (event.key === 'Tab' && !sheet) tabOut(event)
      return
    }
    const all = items(), at = all.indexOf(document.activeElement as HTMLElement)
    const move = (i: number) => { event.preventDefault(); all[(i + all.length) % all.length]?.focus() }
    if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close() }
    else if (event.key === 'ArrowDown') move(at + 1)
    else if (event.key === 'ArrowUp') at <= 0 && filterInput ? (event.preventDefault(), filterInput.focus()) : move(at - 1)
    else if (event.key === 'Home' && at >= 0) move(0)
    else if (event.key === 'End' && at >= 0) move(all.length - 1)
    else if ((event.key === 'Enter' || event.key === ' ') && at >= 0) { event.preventDefault(); all[at].click() }
    else if (event.key === 'ArrowRight' && at >= 0) {
      const button = all[at].parentElement?.querySelector<HTMLElement>('button')
      if (button) { event.preventDefault(); button.focus() }
    }
    else if ((event.key === 'Delete' || event.key === 'Backspace') && at >= 0) {
      const remove = all[at].parentElement?.querySelector<HTMLButtonElement>('button.remove')
      if (remove) { event.preventDefault(); remove.click() } else if (event.key === 'Backspace') filterInput?.focus()
    }
    // Any other character goes on filtering: the field takes focus before the key is typed.
    else if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) filterInput?.focus()
    else if (event.key === 'Tab' && !sheet) tabOut(event)
  }
  // Tab from the popover (drawn at the end of the page) gives focus back to the slot first, so the browser's own Tab move
  // goes on from there: to the next slot, or the one before with Shift. The action under the list comes before that.
  function tabOut(event: KeyboardEvent) {
    if (!event.shiftKey && actionButton && !actionButton.disabled) { event.preventDefault(); actionButton.focus() }
    else close(true)
  }
  function actionKeys(event: KeyboardEvent) {
    if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close() }
    else if (event.key === 'Tab' && !sheet) {
      if (!event.shiftKey) { close(true); return }
      event.preventDefault()
      ;(filterInput ?? list)?.focus()
    }
  }
  // The action turns itself off while it works, which would drop the focus out of the popover.
  function act() {
    statusAction?.onclick()
    if (!sheet) (filterInput ?? list)?.focus()
  }
  function filterKeys(event: KeyboardEvent) {
    if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close() }
    else if (event.key === 'Tab' && !sheet) tabOut(event)
    else if (event.key === 'ArrowDown') { event.preventDefault(); moved = true; (list?.querySelector<HTMLElement>('.target [role=option]') ?? items()[0])?.focus() }
    else if (event.key === 'Enter') {
      event.preventDefault()
      if (words && target) choose(target)
      else if (!words && target) close()
    }
  }
  let timer: ReturnType<typeof setTimeout> | undefined
  function filtered() {
    void tick().then(() => { if (words && list) list.scrollTop = 0 })
    if (!onfilter) return
    clearTimeout(timer)
    const ask = onfilter
    timer = setTimeout(() => ask(text.trim()), 250)
  }

  // The popover opens below its button, or above it when there is more room there, and stays inside the window. Where
  // neither side has room for a few rows (a short window) it covers the button rather than show one row at a time.
  function measure() {
    if (sheet || !from) return
    const r = from.getBoundingClientRect(), vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight
    const width = Math.min(Math.max(420, r.width), vw - 16)
    const below = vh - r.bottom - 14, above = r.top - 14, down = below >= 360 || below >= above
    const tall = list ? list.scrollHeight + (pop?.offsetHeight ?? 0) - list.clientHeight : 0
    const max = Math.min(440, vh - 16, Math.max(160, down ? below : above, Math.min(320, tall)))
    const edge = `${Math.max(8, Math.min((down ? r.bottom : vh - r.top) + 6, vh - max - 8))}px`
    place = { top: down ? edge : 'auto', bottom: down ? 'auto' : edge, left: Math.max(8, Math.min(r.left, vw - width - 8)), width, max }
  }
  function scrolled(event: Event) { if (!pop?.contains(event.target as Node)) measure() }
  function showCurrent() {
    const row = list?.querySelector('[aria-selected=true]')
    if (!list || !row || moved || words) return
    const box = list.getBoundingClientRect(), at = row.getBoundingClientRect()
    list.scrollTop += at.top - box.top - (box.height - at.height) / 2
  }
  $effect(() => { void options; measure() })
  // The rows can arrive after the list has opened, and the current choice with them.
  $effect(() => { void options; void place; void tick().then(showCurrent) })
  function outside(event: PointerEvent) {
    if (sheet) return
    const target = event.target as Node
    if (pop?.contains(target) || from?.contains(target)) return
    close(false)
  }

  onMount(() => {
    if (sheet) dialog?.showModal()
    void tick().then(() => {
      const selected = items().find(el => el.getAttribute('aria-selected') === 'true') ?? items().find(el => el.getAttribute('aria-disabled') !== 'true')
      ;(filterInput ?? selected ?? list)?.focus()
    })
    addEventListener('resize', measure)
    addEventListener('scroll', scrolled, true)
    return () => { clearTimeout(timer); removeEventListener('resize', measure); removeEventListener('scroll', scrolled, true); if (sheet) dialog?.close() }
  })
</script>

<svelte:document onpointerdown={outside} />

{#snippet row(o: SlotOption)}
  <div class="option-row" class:target={o === target} class:typed={!!words && o === target} class:apart={o.value === OTHER && shown.length > 0}>
    <div use:gafferTooltip={o.label === 'Chat'} class="option" role="option" tabindex="-1" id={o === target ? `${id}-target` : undefined} data-value={o.value} aria-selected={o.value === value && o.value !== OTHER}
      aria-disabled={o.disabled ? 'true' : undefined} onclick={() => choose(o)} onkeydown={() => {}}>
      <span class="name">{o.label}</span>
      {#if o.description}<span class="description">{o.description}</span>{/if}
      {#if o.detail}<span class="detail">{o.detail}</span>{/if}
      {#if o.reason}<span class="reason"><Sentence text={o.reason} /></span>{/if}
    </div>
    {#if o.ondefault}
      <button type="button" class="make-default" aria-pressed={o.isDefault ? 'true' : 'false'}
        aria-label={o.defaultLabel ?? (o.isDefault ? `Clear ${o.label} as the default` : `Make default: ${o.label}`)}
        title={o.defaultLabel ?? (o.isDefault ? `Clear ${o.label} as the default` : `Make default: ${o.label}`)}
        onclick={(event) => { event.stopPropagation(); void makeDefault(o) }}>
        <span aria-hidden="true">{o.isDefault ? 'Default' : 'Make default'}</span>
      </button>
    {/if}
    {#if o.onstar}
      <button type="button" class="star" aria-pressed={o.starred ? 'true' : 'false'}
        aria-label={o.starLabel ?? (o.starred ? `Unstar ${o.label}` : `Star ${o.label}`)}
        title={o.starLabel ?? (o.starred ? `Unstar ${o.label}` : `Star ${o.label}`)}
        onclick={(event) => { event.stopPropagation(); void star(o) }}>
        <span aria-hidden="true">{o.starred ? '★' : '☆'}</span>
      </button>
    {/if}
    {#if o.onremove}
      <button type="button" class="remove"
        aria-label={o.removeLabel ?? `Remove ${o.label}`}
        title={o.removeLabel ?? `Remove ${o.label}`}
        onclick={(event) => { event.stopPropagation(); void removeOption(o) }}>
        <span aria-hidden="true">×</span>
      </button>
    {/if}
  </div>
{/snippet}

{#snippet body()}
  {#if typing && other}
    <form class="other" onsubmit={(e) => { e.preventDefault(); useTyped() }}>
      <label for={`${id}-other`}>{other.field}</label>
      <span class="other-row">
        <input id={`${id}-other`} bind:this={otherInput} bind:value={typed} autocomplete="off" spellcheck="false" maxlength="100"
          aria-invalid={otherError ? 'true' : undefined} aria-describedby={otherError ? `${id}-other-error` : undefined}
          onkeydown={(e) => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close() } }} />
        <button type="submit" class="use">Use</button>
      </span>
      {#if otherError}<p class="error" id={`${id}-other-error`}>{otherError}</p>{/if}
      <button type="button" class="back" onclick={backToList}>Back to the list</button>
    </form>
  {:else}
    {#if filter}
      <div class="find">
        <input class="filter" type="search" bind:this={filterInput} bind:value={text} aria-label={filter} placeholder={filter} autocomplete="off" spellcheck="false"
          aria-controls={`${id}-list`} aria-activedescendant={target ? `${id}-target` : undefined} oninput={filtered} onkeydown={filterKeys} />
        {#if words && !onfilter}<span class="count" aria-live="polite">{shown.length} of {options.length}</span>{/if}
      </div>
    {/if}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="list" id={`${id}-list`} role="listbox" aria-label={label} tabindex="-1" bind:this={list} onkeydown={keys}
      onwheel={() => { moved = true }} onpointerdown={() => { moved = true }}>
      {#if shown.length === 0 && (words || !other)}<p class="empty">Nothing matches.</p>{/if}
      {#each groups as g, gi (g.name)}
        <!-- A group of one row with the same words needs no heading of its own: Agent default. -->
        {@const heading = !!g.name && !(g.items.length === 1 && g.items[0].label === g.name)}
        <div class="group" role={g.name ? 'group' : 'presentation'} aria-label={g.name && !heading ? g.name : undefined} aria-labelledby={heading ? `${id}-g-${gi}` : undefined}>
          {#if heading}<div class="heading" id={`${id}-g-${gi}`} role="presentation">{g.name}</div>{/if}
          {#each g.items as o (o.value)}{@render row(o)}{/each}
        </div>
      {/each}
    </div>
  {/if}
  <p class="sr-only" aria-live="polite">{announcement}</p>
  {#if !typing && (status || statusAction)}
    <p class="status" role="status" aria-live="polite">
      {#if status}{status}{/if}
      {#if statusAction}<button type="button" class="status-action" bind:this={actionButton} disabled={statusAction.disabled} onclick={act} onkeydown={actionKeys}>{statusAction.label}</button>{/if}
    </p>
  {/if}
{/snippet}

{#if sheet}
  <dialog bind:this={dialog} use:shell={{ sheet: 'bottom' }} aria-labelledby={`${id}-title`}
    oncancel={(event) => { event.preventDefault(); close() }} onclick={(event) => { if (event.target === dialog) close() }}>
    <div class="sheet" data-shell-card>
      <header data-shell-head>
        <h2 id={`${id}-title`}>{label}</h2>
        <button type="button" class="close" data-shell-close aria-label="Close" onclick={() => close()}>
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M6 6l12 12M18 6L6 18" /></svg>
        </button>
      </header>
      <div class="body" data-shell-body style:flex-basis={held && !typing ? `${held}px` : undefined}>{@render body()}</div>
    </div>
  </dialog>
{:else}
  <div class="pop" bind:this={pop} style:top={place.top} style:bottom={place.bottom} style:left={`${place.left}px`} style:width={`${place.width}px`} style:max-height={`${place.max}px`}
    style:height={held && !typing && place.top === 'auto' ? `${held}px` : undefined}>
    {@render body()}
  </div>
{/if}

<style>
  .pop {
    position: fixed; z-index: 30; display: flex; flex-direction: column; gap: 6px; padding: 6px; overflow: hidden;
    border: 1px solid var(--line-strong); border-radius: 12px; background: var(--card-raised); box-shadow: 0 12px 30px var(--scrim);
    color: var(--ink); font-size: 14px; line-height: 1.3;
  }
  .list { container-type: inline-size; display: flex; flex-direction: column; flex: 1 1 auto; min-height: 0; overflow: auto; overscroll-behavior: contain; outline: none; scrollbar-width: thin; scrollbar-color: var(--line-strong) transparent; }
  .group { display: flex; flex: none; flex-direction: column; }
  .heading { position: sticky; top: 0; z-index: 1; padding: 10px 10px 4px 32px; background: var(--card-raised); color: var(--muted); font-size: 14px; font-weight: 600; pointer-events: none; }
  .sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0; }
  .option-row { position: relative; display: flex; align-items: center; flex: none; border-radius: 8px; scroll-margin-top: 36px; }
  .option-row:focus-within, .typed { background: var(--line-soft); }
  @media (hover: hover) { .option-row:hover { background: var(--line-soft); } }
  .apart { margin-top: 6px; }
  .apart::before { content: ''; position: absolute; inset: -4px 0 auto; border-top: 1px solid var(--line); }
  .option {
    position: relative; display: flex; flex: 1; flex-direction: column; gap: 1px; min-width: 0; min-height: 36px; justify-content: center; padding: 6px 10px 6px 32px; border-radius: 8px;
    color: var(--ink); cursor: pointer;
  }
  .option:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
  .option[aria-selected='true'] .name { font-weight: 600; }
  .option[aria-selected='true'] .name::before { content: '✓' / ''; position: absolute; left: 10px; color: var(--accent-text); }
  .option[aria-disabled='true'] { cursor: default; }
  .option[aria-disabled='true'] .name { color: var(--muted); }
  .description { font-size: 14px; line-height: 1.35; color: var(--ink-soft); overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .detail { font-size: 14px; color: var(--muted); overflow-wrap: anywhere; }
  .reason { font-size: 14px; color: var(--ink-soft); overflow-wrap: anywhere; }
  .name { overflow-wrap: anywhere; }
  /* With the width for it, a name and its detail share a line, so twice as many models are in view. */
  @container (min-width: 560px) {
    .option:not(:has(.description, .reason)) { flex-direction: row; align-items: center; justify-content: space-between; gap: 16px; }
    .option .detail { text-align: right; }
  }
  .star, .make-default, .remove {
    flex: none; display: grid; place-items: center; min-width: 34px; min-height: 34px; padding: 4px 8px; border: 0; border-radius: 8px;
    background: transparent; color: var(--muted); font: inherit; font-size: 14px; white-space: nowrap; cursor: pointer;
  }
  .star { font-size: 16px; }
  .remove { font-size: 18px; line-height: 1; }
  .star[aria-pressed=true], .make-default[aria-pressed=true] { color: var(--accent-text); }
  .star:hover, .make-default:hover, .remove:hover { background: var(--line); color: var(--ink); }
  .remove:hover { color: var(--bad); }
  :is(.star, .make-default, .remove):focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
  /* With a mouse a row's own buttons wait for the row, over its end, so the names keep the width. */
  @media (pointer: fine) {
    :is(.star, .make-default)[aria-pressed=false], .remove { opacity: 0; }
    .option-row:is(:hover, :focus-within) :is(.star, .make-default, .remove) { opacity: 1; }
    .make-default[aria-pressed=false] { position: absolute; right: 34px; background: var(--line-soft); }
    .make-default[aria-pressed=false]:hover { background: var(--line); }
  }
  .find { position: relative; flex: none; }
  .count { position: absolute; right: 34px; top: 50%; transform: translateY(-50%); color: var(--muted); font-size: 14px; font-variant-numeric: tabular-nums; pointer-events: none; }
  .filter, .other input {
    width: 100%; min-width: 0; min-height: 40px; padding: 8px 12px; font: inherit; font-size: 14px; color: var(--ink);
    background: var(--bg); border: 1px solid var(--line); border-radius: 8px;
  }
  .filter::-webkit-search-cancel-button { filter: grayscale(1); opacity: .6; cursor: pointer; }
  .other { display: grid; justify-items: start; gap: 6px; padding: 6px; }
  .other label { font-size: 14px; font-weight: 600; }
  .other-row { display: flex; gap: 6px; width: 100%; }
  .use { flex: none; min-height: 40px; padding: 0 16px; border: 1px solid var(--line-strong); border-radius: 8px; background: transparent; color: var(--ink); font: inherit; font-weight: 600; cursor: pointer; }
  .use:hover { background: var(--line-soft); }
  .back, .status-action { padding: 4px 0; border: 0; background: none; color: var(--accent-text); font: inherit; font-size: 14px; cursor: pointer; }
  .back:hover, .status-action:hover:not(:disabled) { text-decoration: underline; }
  .status-action { margin-left: 4px; padding: 0 4px; }
  .status-action:disabled { opacity: .45; cursor: default; }
  .error { margin: 0; font-size: 14px; color: var(--bad); }
  [aria-invalid='true'] { border-color: var(--bad); }
  .status, .empty { flex: none; margin: 0; padding: 4px 10px; font-size: 14px; color: var(--muted); }
  .status { max-height: 6.5em; padding-top: 8px; overflow: auto; border-top: 1px solid var(--line); }
  @media (max-height: 500px) { .status { max-height: 3.4em; } }

  dialog { width: min(420px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); padding: 0; border: 0; overflow: hidden; background: transparent; color: var(--ink); }
  dialog::backdrop { background: var(--scrim); }
  .sheet { display: flex; flex-direction: column; min-height: 0; max-height: calc(100dvh - 32px); overflow: hidden; padding: 8px 8px 12px; border: 1px solid var(--line); border-radius: 16px; background: var(--card-raised); }
  header { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 4px 4px 4px 12px; }
  h2 { margin: 0; font: 600 1.15rem/1.3 var(--serif); }
  .close { display: grid; place-items: center; width: 44px; height: 44px; padding: 0; border: 0; border-radius: 10px; background: none; color: var(--muted); cursor: pointer; }
  .close:hover { background: var(--tint); color: var(--ink); }
  .close svg { width: 20px; height: 20px; }
  .body { display: flex; flex-direction: column; gap: 8px; min-height: 0; flex: 1 1 auto; overflow: auto; padding: 4px; }
  /* On touch every row is a thumb-sized target, and fields are 16 px so focusing never zooms. */
  /* At phone width typed fields are 16 px whatever the pointer, so focusing never zooms. */
  @media (max-width: 650px) { .filter, .other input { font-size: 16px; } }
  @media (pointer: coarse) {
    .option { min-height: 48px; padding-block: 8px; font-size: 15px; }
    .filter, .other input { min-height: 44px; font-size: 16px; }
    .use, .star, .make-default, .remove, .status-action, .back { min-width: 44px; min-height: 44px; }
  }
</style>
