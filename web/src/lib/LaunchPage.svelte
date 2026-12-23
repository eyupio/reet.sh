<script lang="ts">
  import { onMount, type Snippet } from 'svelte'

  import { gafferChatEntry } from './gafferContext'
  import GafferCompanionAvatar from './GafferCompanionAvatar.svelte'

  let { title, onback, children, progress, busy = false, escape = true }: {
    title: string
    busy?: boolean
    escape?: boolean
    onback: () => void
    children: Snippet
    progress?: Snippet
  } = $props()
  const id = $props.id()
  let page: HTMLElement
  let heading: HTMLHeadingElement
  onMount(() => {
    // Session launchers can originate inside a rail or a terminal with its own viewport.
    // Render at the main landmark while keeping the source mounted and its session alive.
    const root = page
    const main = page.closest('main')
    const nested = main && page.parentElement !== main
    const previous = window.scrollY
    const opener = document.activeElement
    if (nested) main.append(page)
    window.scrollTo(0, 0)
    heading.focus({ preventScroll: true })
    return () => {
      if (nested) root.remove()
      if (escape) {
        window.scrollTo(0, previous)
        if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true })
      }
    }
  })
</script>

<svelte:window onkeydown={event => {
  if (!escape || event.key !== 'Escape' || event.defaultPrevented || document.querySelector('dialog:modal')) return
  event.preventDefault()
  if (!busy) onback()
}}/>
<section bind:this={page} class="launch-page" aria-labelledby={id}>
  <header>
    <button type="button" class="btn quiet" disabled={busy} onclick={onback}>← Back</button>
    <h1 {id} tabindex="-1" bind:this={heading}>{title}</h1>
    {@render progress?.()}
    {#if $gafferChatEntry}
      <button type="button" class="btn quiet ask" aria-label="Ask Gaffer" aria-haspopup="dialog" title="Ask Gaffer"
        onclick={event => $gafferChatEntry?.(event.currentTarget)}><GafferCompanionAvatar size={28} /></button>
    {/if}
  </header>
  {@render children()}
</section>

<style>
  .launch-page {
    background:var(--bg);
    min-width:0;
    font-size:14px;
    line-height:1.5;
    --gutter: clamp(16px, 3.2vw, 72px);
    padding-block: env(safe-area-inset-top, 0px) 16px;
    padding-inline: max(var(--gutter), env(safe-area-inset-left, 0px)) max(var(--gutter), env(safe-area-inset-right, 0px));
    display: flex;
    flex-direction: column;
    flex: 1;
    gap: clamp(14px, 2vh, 24px);
    overflow-wrap: anywhere;
  }
  /* The page's own buttons stay in view while the form scrolls behind them, and sit at the foot of the window when the
     form is short, so they do not move as choices come and go. The pages that use this wrap theirs in .launch-foot, with
     the buttons in .launch-actions. WorkspaceDialog shows the same markup, where the bar sticks to the dialog's own scroll. */
  :global(.launch-foot) { position:sticky; bottom:0; z-index:2; margin-top:auto; display:flex; flex-wrap:wrap; align-items:center; gap:8px 24px; padding:12px 0 max(12px,env(safe-area-inset-bottom,0px)); border-top:1px solid var(--line); background:var(--launch-bg,var(--card)) }
  :global(.launch-say) { flex:1 1 320px; display:grid; gap:4px; min-width:0; font-size:0.875rem; line-height:1.5 }
  :global(.launch-actions) { display:flex; flex-wrap:wrap; align-items:center; justify-content:flex-end; gap:8px; min-width:0; margin-left:auto }
  /* A reason or an error beside the buttons gets the room to be read. */
  :global(.launch-actions:has(> :is(p,strong):not(:empty))) { flex:2 1 560px }
  :global(.launch-actions > :is(p,strong)) { flex:1 1 240px; min-width:0; margin:0; font-size:0.875rem; line-height:1.5 }
  :global(.launch-actions > :is(p,strong):empty) { position:absolute; width:0; height:0; overflow:hidden }
  .launch-page { --launch-bg:var(--bg) }
  .launch-page:has(:global(.launch-foot)) { padding-bottom:0 }
  /* The launcher is hidden here (below), so the page keeps no room for it. */
  :global(html[data-gaffer-anchor]:has(main > .launch-page)) { --gaffer-reserve:0px }
  :global(html:has(.launch-foot)) { scroll-padding-bottom:calc(168px + var(--bottom-chrome,0px)) }
  /* On a phone only the buttons are pinned, above the tab bar: what is said beside them on a desktop stays in the page. */
  @media(max-width:767px) {
    :global(.launch-foot) { display:contents }
    :global(.launch-actions) { position:sticky; bottom:var(--bottom-chrome,0px); z-index:2; flex:none; margin:auto 0 0; padding:10px 0 max(10px,env(safe-area-inset-bottom,0px) - var(--bottom-chrome,0px)); border-top:1px solid var(--line); background:var(--launch-bg,var(--card)) }
    :global(.launch-actions > .btn.primary) { flex:1 1 auto }
    :global(.launch-actions:has(> :is(p,strong):not(:empty))) { flex:none }
    :global(.launch-actions > :is(p,strong)) { flex-basis:100% }
  }
  /* A phone on its side, or a page zoomed far in: a pinned bar would take the room the form needs. */
  :global(dialog .launch-actions) { bottom:0 }
  @media(max-height:480px) {
    :global(:is(.launch-foot,.launch-actions)) { position:static }
    :global(html:has(.launch-foot)) { scroll-padding-bottom:0 }
  }
  header { display:flex; align-items:center; gap:8px 16px; flex-wrap:wrap; padding:12px 0; border-bottom:1px solid var(--line) }
  button { min-height:44px; padding-inline:4px 14px }
  /* Keep chat available without floating over a field or an action. */
  :global(main:has(> .launch-page) ~ .gaffer-launcher) { display:none }
  header :global(.steps) { margin-left:auto }
  header:has(:global(.steps)) .ask { margin-left:0 }
  @media(max-width:640px) { header :global(.steps) { order:1; width:100%; margin-left:0 } header:has(:global(.steps)) .ask { margin-left:auto } }
  .ask { margin-left:auto; padding:0; width:44px }
  h1 { margin:0; font:500 clamp(1.25rem,2vw,1.75rem)/1.2 var(--serif) }
  @media(min-width:900px) and (max-height:800px) {
    header { padding-block:6px }
    .launch-page { gap:10px; padding-bottom:8px }
    :global(.launch-foot) { padding-top:8px; padding-bottom:max(8px,env(safe-area-inset-bottom,0px)) }
  }
  @media(max-width:767px) {
    .launch-page :global(:is(select,textarea,input:not([type=checkbox],[type=radio]))) { font-size:16px }
    .launch-page :global(:is(button,select,input,textarea,summary)) { scroll-margin-block:72px 140px }
  }
  @media(max-width:640px) {
    header { gap:6px 10px; padding:6px 0 12px }
    button { padding-inline:0 }
  }
</style>
