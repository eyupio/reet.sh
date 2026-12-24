<script lang="ts">
  import { getContext, type Snippet } from 'svelte'
  import SectionNav, { type SectionItem } from './SectionNav.svelte'
  import { PAGE_GROUP, type PageGroupContext } from './shell/pageNav'

  let { group, groupHref, title, lede = '', titleId, sections, sectionsLabel, rowBelow = false, badge, meta, actions }: {
    group?: string
    groupHref?: string
    title: string
    /** A snippet where it holds a link. */
    lede?: string | Snippet
    titleId?: string
    sections?: SectionItem[]
    sectionsLabel?: string
    /** Account only: its avatar sits above the row, so the title comes first. */
    rowBelow?: boolean
    /** A word or two after the title that is part of it: Draft. */
    badge?: Snippet
    meta?: Snippet
    actions?: Snippet
  } = $props()

  // The page's group from the More list, when App.svelte shares one (a signed-out page has none).
  const shared = getContext<PageGroupContext | undefined>(PAGE_GROUP)
  const context = $derived(shared?.group ?? null)
  const label = $derived(group ?? context?.group ?? '')
  // A detail page (one that links its label back to its parent with `groupHref`) shows no row of siblings.
  const row = $derived(sections
    ? { label: sectionsLabel ?? label, items: sections }
    : context && !groupHref && context.items.length >= 2 ? { label: context.group, items: context.items } : null)
</script>

{#snippet siblings()}
  {#if row}<div class="row" class:below={rowBelow}><SectionNav label={row.label} items={row.items} /></div>{/if}
{/snippet}

<div class="page-head">
  {#if !rowBelow}{@render siblings()}{/if}
  <header class="page-heading">
    {#if label && (groupHref || !row)}<!-- `eyebrow` is a hook for the browser suites. --><p class="group eyebrow">{#if groupHref}<a href={groupHref}>{label}</a>{:else}{label}{/if}</p>{/if}
    <h1 id={titleId}>{title}{#if badge}{' '}{@render badge()}{/if}</h1>
    {#if lede}<p class="lede">{#if typeof lede === 'string'}{lede}{:else}{@render lede()}{/if}</p>{/if}
    {#if meta}<div class="meta">{@render meta()}</div>{/if}
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
  </header>
  {#if rowBelow}{@render siblings()}{/if}
</div>

<style>
  .page-head { margin-bottom: 20px; }
  /* Named areas, so the actions line up with the title's baseline; a part a page does not have takes no height. */
  .page-heading { display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: 'group group' 'title actions' 'lede lede' 'meta meta'; align-items: baseline; column-gap: 24px; }
  .group { grid-area: group; margin: 0; color: var(--muted); font: 400 0.875rem/1.4 var(--mono); letter-spacing: 0.01em; overflow-wrap: anywhere; }
  /* The parent link is a 44px target: padding gives the height and width, and the negative margin hands it back so the label does not move. */
  .group a { position: relative; display: inline-flex; align-items: center; min-height: 44px; padding: 0 8px; margin: -13px -8px; border-radius: 6px; color: inherit; text-decoration: underline; text-decoration-color: color-mix(in srgb, currentColor 55%, transparent); text-underline-offset: 3px; }
  .group a:hover { color: var(--ink); text-decoration-color: currentColor; }
  .group a:focus-visible { outline: 2px solid var(--accent); outline-offset: 0; color: var(--ink); }
  h1 { grid-area: title; margin: 4px 0 6px; font: 600 1.9rem/1.15 var(--serif); letter-spacing: -0.02em; overflow-wrap: anywhere; }
  .lede { grid-area: lede; margin: 0; color: var(--muted); max-width: 66ch; overflow-wrap: anywhere; font-size: 0.875rem; line-height: 1.55; }
  .meta { grid-area: meta; display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .actions { grid-area: actions; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  /* The row is part of the header, so it brings no rule or spacing of its own. */
  .row { margin-bottom: 12px; }
  .row.below { margin: 12px 0 0; }
  .row :global(nav) { border-bottom: 0; padding-bottom: 0; margin: 0; }
  /* First in the header, the row's first word lines up with the title, not its pill. It sits close under the top bar, so a
     page's own content starts about 200 px down. */
  @media (min-width: 1001px) { .row:not(.below) { margin: -20px 0 8px -12px; } }
  @media (max-width: 1000px) {
    .page-heading { grid-template-columns: minmax(0, 1fr); grid-template-areas: 'group' 'title' 'lede' 'meta' 'actions'; }
    .actions { margin-top: 12px; }
    h1 { font-size: 1.5rem; }
  }
</style>
