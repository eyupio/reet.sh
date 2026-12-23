<script lang="ts">
  import { tick } from 'svelte'
  import BoardIcon from './BoardIcon.svelte'
  import { isStandard, movePanel, PANEL_NAMES, showPanel, standardLayout, type HomeLayout, type PanelId } from './homeLayout'

  // Customise on Home: which side panels show, in what order, and how close the rows sit. Each choice applies at once, so
  // the page behind is the preview; Done only closes. Waiting for you is not offered, because it always leads.
  let { layout, onchange }: { layout: HomeLayout; onchange: (next: HomeLayout) => void } = $props()

  const id = $props.id()
  let button = $state<HTMLButtonElement>(), panel = $state<HTMLDivElement>()
  let open = $state(false), said = $state('')

  // An HTML popover, so nothing clips it and Escape or a click outside closes it. A phone shows it as a sheet (the CSS).
  function place() {
    if (!button || !panel) return
    const anchor = button.getBoundingClientRect(), edge = 8
    panel.style.setProperty('--top', `${Math.max(edge, Math.min(anchor.bottom + 6, innerHeight - edge - panel.offsetHeight))}px`)
    panel.style.setProperty('--left', `${Math.max(edge, Math.min(anchor.right - panel.offsetWidth, innerWidth - edge - panel.offsetWidth))}px`)
  }
  async function toggle() {
    if (open) { panel?.hidePopover(); return }
    said = ''
    panel?.showPopover()
    await tick()
    place()
    panel?.querySelector('input')?.focus({ preventScroll: true })
  }
  function toggled(event: ToggleEvent) {
    open = event.newState === 'open'
    if (!open && panel?.contains(document.activeElement)) button?.focus({ preventScroll: true })
  }
  $effect(() => {
    if (!open) return
    addEventListener('resize', place); addEventListener('scroll', place, true)
    return () => { removeEventListener('resize', place); removeEventListener('scroll', place, true) }
  })

  // The focus goes with the panel that moved; at an end, where that button is now off, to the one that moves it back.
  async function move(panelId: PanelId, by: -1 | 1) {
    const next = movePanel(layout, panelId, by)
    onchange(next)
    said = `${PANEL_NAMES[panelId]} moved to ${next.order.indexOf(panelId) + 1} of ${next.order.length}.`
    await tick()
    const row = panel?.querySelector(`[data-panel="${panelId}"]`)
    ;(row?.querySelector<HTMLElement>(`[data-by="${by}"]:not(:disabled)`) ?? row?.querySelector<HTMLElement>('[data-by]:not(:disabled)'))?.focus()
  }
  // Reset switches itself off, so the focus moves on to Done rather than falling to the page.
  function reset() { onchange(standardLayout()); said = 'Home is back to its standard layout.'; panel?.querySelector<HTMLElement>('.done')?.focus() }
</script>

<button type="button" class="btn customise" bind:this={button} aria-haspopup="dialog" aria-expanded={open} aria-controls={`${id}-panel`} onclick={() => void toggle()}><BoardIcon name="filter" />Customise</button>
<div class="home-customise" popover="auto" role="dialog" aria-labelledby={`${id}-title`} id={`${id}-panel`} bind:this={panel} ontoggle={toggled}>
  <header><h2 id={`${id}-title`}>Customise Home</h2><button type="button" class="close" aria-label="Close Customise Home" onclick={() => panel?.hidePopover()}><BoardIcon name="close" /></button></header>
  <fieldset>
    <legend>Side panels</legend>
    <ul>
      {#each layout.order as panelId, i (panelId)}
        <li data-panel={panelId}>
          <label><input type="checkbox" checked={!layout.hidden.includes(panelId)} onchange={event => onchange(showPanel(layout, panelId, event.currentTarget.checked))} />{PANEL_NAMES[panelId]}</label>
          <button type="button" data-by="-1" aria-label={`Move ${PANEL_NAMES[panelId]} up`} disabled={i === 0} onclick={() => void move(panelId, -1)}><span class="up"><BoardIcon name="chevron" /></span></button>
          <button type="button" data-by="1" aria-label={`Move ${PANEL_NAMES[panelId]} down`} disabled={i === layout.order.length - 1} onclick={() => void move(panelId, 1)}><BoardIcon name="chevron" /></button>
        </li>
      {/each}
    </ul>
    <p>A panel with nothing to show stays out of the way until it has. Waiting for you always comes first.</p>
  </fieldset>
  <fieldset>
    <legend>Rows</legend>
    <div class="rows">
      <label><input type="radio" name={`${id}-rows`} checked={!layout.compact} onchange={() => onchange({ ...layout, compact: false })} />Comfortable</label>
      <label><input type="radio" name={`${id}-rows`} checked={layout.compact} onchange={() => onchange({ ...layout, compact: true })} />Compact</label>
    </div>
  </fieldset>
  <footer>
    <button type="button" class="btn" disabled={isStandard(layout)} onclick={reset}>Reset to standard</button>
    <button type="button" class="btn primary done" onclick={() => panel?.hidePopover()}>Done</button>
  </footer>
  <p class="vh" role="status">{said}</p>
</div>

<style>
  .home-customise { position: fixed; inset: auto; top: var(--top, 8px); left: var(--left, 8px); margin: 0; box-sizing: border-box; width: min(340px, calc(100vw - 16px)); max-height: calc(100dvh - 16px); overflow: auto; padding: 16px; border: 1px solid var(--line-strong); border-radius: 12px; background: var(--card-raised); color: var(--ink); box-shadow: var(--shadow-dock); font: 14px/1.4 var(--sans); }
  header, footer { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  h2 { margin: 0; font: 600 16px/1.3 var(--sans); }
  .close { display: grid; place-items: center; width: 32px; height: 32px; margin: -4px -6px -4px 0; padding: 0; border: 0; border-radius: 8px; background: none; color: var(--muted); cursor: pointer; }
  .close:hover { background: var(--tint); color: var(--ink); }
  fieldset { min-width: 0; margin: 14px 0 0; padding: 0; border: 0; }
  legend { padding: 0; margin-bottom: 4px; color: var(--muted); font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; align-items: center; gap: 4px; min-height: 40px; border-top: 1px solid var(--line-soft); }
  li:first-child { border-top: 0; }
  label { display: flex; align-items: center; gap: 10px; min-height: 40px; cursor: pointer; }
  li label { flex: 1; min-width: 0; }
  li > button { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink-soft); cursor: pointer; }
  li > button:hover:not(:disabled) { border-color: var(--muted); color: var(--ink); }
  li > button:disabled { opacity: 0.4; cursor: default; }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .up { display: grid; transform: rotate(180deg); }
  fieldset p { margin: 8px 0 0; color: var(--muted); }
  .rows { display: flex; flex-wrap: wrap; gap: 0 20px; }
  footer { margin-top: 14px; padding-top: 14px; border-top: 1px solid var(--line-soft); }
  .vh { position: absolute; width: 1px; height: 1px; margin: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (pointer: coarse) { .close, li > button { width: 44px; height: 44px; } label { min-height: 44px; } li { min-height: 52px; } }
  /* On a phone it is a sheet at the foot of the screen, within reach of a thumb. */
  @media (max-width: 599px) { .home-customise { inset: auto 0 0; width: 100%; max-width: none; max-height: 85dvh; padding-bottom: calc(16px + env(safe-area-inset-bottom, 0px)); border-width: 1px 0 0; border-radius: 16px 16px 0 0; } .home-customise::backdrop { background: var(--scrim); } }
</style>
