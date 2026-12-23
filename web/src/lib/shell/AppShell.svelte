<script lang="ts">
  import { onMount, tick, type Snippet } from 'svelte'
  import Logo from '../Logo.svelte'
  import { browserViewport, keyboardChrome, keyboardLikelyOpen, PHONE_SCREEN, ViewportTracker } from '../terminal/sizing'
  import Bell from './Bell.svelte'
  import BottomTabs from './BottomTabs.svelte'
  import { chromeFocus } from './chrome.svelte'
  import JumpSearch from './JumpSearch.svelte'
  import { paletteHost } from './paletteHost.svelte'
  import { keyLabels } from '../terminal/shortcuts'
  import MoreNavigation from './MoreNavigation.svelte'
  import TopTabs from './TopTabs.svelte'
  import type { JumpItem, Tab } from './tabs'
  import type { WaitingEntry } from '../home/homeWaiting'

  // The signed-in top bar and, on a phone, the bottom tab bar (spec: Information architecture and navigation, R13).
  // Every width keeps the primary tabs in the bar: the page's own left panel (Home's projects, the session rail) is
  // content, not navigation. Desktop adds Jump beside the tabs; a tablet moves Jump behind its search button; a phone
  // moves the tabs to the bottom bar.
  // `compact` is the terminal workspace's slim header: no bottom bar (the terminal keeps its own height rule), and on a
  // phone a More button in the top bar reaches every page instead.
  let {
    tabs, waiting = [], onseen, onanswered, compact, bar, more, settings = [], bell = false, jump, jumpLive = [], account,
  }: {
    tabs: Tab[]
    /** What waits for the person: the bell lists it and its badge counts it. */
    waiting?: WaitingEntry[]
    onseen?: (...sessionIds: string[]) => void | Promise<void>
    /** Called after an approval on a card was answered, so the lists are read again. */
    onanswered?: () => void | Promise<void>
    compact: boolean
    /** The tabs a tablet and a phone keep in view (Home, Sessions, Factory, Desks, Machines); the rest of `tabs` move into
     *  More there, so More never repeats one of these. */
    bar: Tab[]
    /** Secondary pages, grouped in More at every screen size. */
    more: Tab[]
    /** Personal settings and Instance administration, with what each applies to. The account menu holds them on a wide
     *  screen; where that menu is only an unlabelled circle (a tablet, a phone, the slim header) More lists them too. */
    settings?: (Tab & { note?: string })[]
    /** The bell and its Needs you count, for a writer in accounts mode only. */
    bell?: boolean
    jump: () => Promise<JumpItem[]>
    /** Jump rows the page already holds (skills, shelf machines), passed through to the search as they change. */
    jumpLive?: JumpItem[]
    account?: Snippet
  } = $props()

  const overflow = $derived(tabs.filter(tab => !bar.some(b => b.href === tab.href)))
  let viewportWidth = $state(window.innerWidth)
  let phoneLayout = $state(matchMedia(PHONE_SCREEN).matches)
  const visibleOverflow = $derived(viewportWidth < 1100 || phoneLayout ? overflow : [])
  const moreCurrent = $derived([...visibleOverflow, ...more, ...(viewportWidth < 1100 || phoneLayout ? settings : [])].some(tab => tab.current))

  const moreId = $props.id()
  let moreOpen = $state(false)
  let moreOpener = $state<HTMLElement>()
  let moreAll = $state(false)
  // The slim header has no bottom bar, so its More button also reaches the main pages.
  const moreItems = $derived((moreAll ? tabs : visibleOverflow).map(tab => ({
    ...tab, group: tab.href === '/skills' ? 'Skills & tools' : 'Main pages',
  })).concat(more.map(tab => ({ ...tab, group: tab.group ?? 'Main pages' })))
    .concat(moreAll || viewportWidth < 1100 || phoneLayout ? settings.map(tab => ({ ...tab, group: 'Settings' })) : []))
  let searchOpen = $state(false)
  let searchButton = $state<HTMLButtonElement>()
  let input = $state<HTMLInputElement>()
  let searchFocused = $state(false)
  let keyboardOpen = $state(false)
  // Jump in the top bar, the launch bar's prompt on Home, or the session screen's terminal.
  const editing = $derived(searchFocused || chromeFocus.launch || chromeFocus.session)
  const barHidden = $derived(keyboardChrome(searchFocused ? 'search' : chromeFocus.launch ? 'launch' : chromeFocus.session ? 'session' : null, keyboardOpen))

  function openMore(opener: HTMLElement, all = false) { moreOpener = opener; moreAll = all }
  async function openSearch() {
    searchOpen = true
    await tick()
    input?.focus()
  }
  function closeSearch() {
    searchOpen = false
    searchButton?.focus()
  }

  // `/` focuses Jump, or opens the palette of a page that has one, from anywhere but a field or an open dialog.
  function shortcut(event: KeyboardEvent) {
    if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented) return
    const target = event.target
    if (target instanceof HTMLElement && (target.isContentEditable || target.closest('input, textarea, select, [contenteditable], dialog[open]'))) return
    if (document.querySelector('dialog[open]')) return
    event.preventDefault()
    if (paletteHost.open) paletteHost.open()
    else if (matchMedia('(max-width: 1099.98px)').matches) void openSearch()
    else input?.focus()
  }

  // The phone keyboard: the same usable-height rule as the phone terminal (sizing.ts). While Jump, the launch prompt or the
  // session screen's terminal has the keyboard up the bottom tab bar steps aside, and the top bar too for the last two
  // (keyboardChrome).
  let measureKeyboard = () => {}
  onMount(() => {
    const tracker = new ViewportTracker()
    const coarse = matchMedia('(pointer: coarse)'), phone = matchMedia(PHONE_SCREEN)
    const updatePhoneLayout = () => { phoneLayout = phone.matches }
    phone.addEventListener('change', updatePhoneLayout)
    let frame = 0
    measureKeyboard = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => {
        const usable = tracker.read(browserViewport())
        keyboardOpen = keyboardLikelyOpen(usable.shrink, { coarse: coarse.matches, narrow: phone.matches, editing, scale: window.visualViewport?.scale ?? 1 })
      })
    }
    measureKeyboard()
    const vv = window.visualViewport
    window.addEventListener('resize', measureKeyboard)
    vv?.addEventListener('resize', measureKeyboard)
    vv?.addEventListener('scroll', measureKeyboard)
    return () => {
      cancelAnimationFrame(frame)
      phone.removeEventListener('change', updatePhoneLayout)
      window.removeEventListener('resize', measureKeyboard)
      vv?.removeEventListener('resize', measureKeyboard)
      vv?.removeEventListener('scroll', measureKeyboard)
    }
  })

  // A field outside the top bar (the launch prompt, the session's terminal) taking or losing focus is measured again, as
  // Jump's focus change is.
  $effect(() => { void chromeFocus.launch; void chromeFocus.session; measureKeyboard() })

  // The page keeps room at its foot for the phone's tab bar (app.css reads this attribute under the phone rule).
  $effect(() => {
    const root = document.documentElement
    // The signed-in workspace draws its pages full width; the public pages keep their reading measure.
    root.toggleAttribute('data-app-shell', true)
    // Off while the bar steps aside for the keyboard, so the page does not keep an empty band above it.
    root.toggleAttribute('data-bottom-tabs', !compact && !barHidden)
    // The launch prompt or the session's terminal with the keyboard up takes the top bar's room too (the spec's keyboard-open
    // rule); Jump lives in it, so it stays for Jump.
    root.toggleAttribute('data-chrome-aside', barHidden && !searchFocused && (chromeFocus.launch || chromeFocus.session))
    return () => { root.removeAttribute('data-app-shell'); root.removeAttribute('data-bottom-tabs'); root.removeAttribute('data-chrome-aside') }
  })
</script>

<svelte:window onkeydown={shortcut} bind:innerWidth={viewportWidth} />

<div class="shell-bar" class:compact>
  <a class="home" href="/" aria-label="reet.sh home"><Logo /></a>
  <TopTabs {tabs} {bar} {moreId} {moreCurrent} {moreOpen} onmore={openMore} />
  <span class="grow"></span>
  {#if paletteHost.open}<button type="button" class="run" onclick={paletteHost.open}>
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
    <span>Jump or run anything</span> <kbd>{$keyLabels.palette}</kbd>
  </button>{:else}<JumpSearch load={jump} live={jumpLive} open={searchOpen} bind:input onclose={closeSearch}
    onfocuschange={(focused) => { searchFocused = focused; measureKeyboard() }} />{/if}
  <button type="button" class="icon search-button" bind:this={searchButton} aria-label="Jump to a session, project, skill or machine" aria-expanded={searchOpen}
    onclick={() => (paletteHost.open ? paletteHost.open() : searchOpen ? closeSearch() : void openSearch())}>
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
  </button>
  {#if bell}<Bell entries={waiting} {onseen} {onanswered} />{/if}
  {#if compact}
    <button type="button" class="icon compact-more" class:current={moreCurrent} popovertarget={moreId} aria-expanded={moreOpen}
      aria-label={moreCurrent ? 'More, current page inside' : 'More'} onclick={(event) => openMore(event.currentTarget, true)}>
      <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.6" /><circle cx="12" cy="12" r="1.6" /><circle cx="19" cy="12" r="1.6" /></svg>
    </button>
  {/if}
  {@render account?.()}
</div>
{#if !compact}<BottomTabs tabs={bar} {moreId} {moreCurrent} {moreOpen} hidden={barHidden} onmore={openMore} />{/if}
<MoreNavigation id={moreId} items={moreItems} opener={moreOpener} bind:open={moreOpen} />

<style>
  .shell-bar { position: relative; display: flex; align-items: center; gap: 28px; height: 60px; line-height: 1.3; padding: 0 24px; }
  .shell-bar > :global(.top-tabs) { margin-left: 0; }
  .home { display: flex; align-items: center; flex: none; color: inherit; text-decoration: none; }
  .home :global(.logo) { width: 120px; }
  /* One logo size on every bar, compact or not, so moving between pages never resizes it. A phone too narrow for the
     full wordmark beside the compact bar's extra More button gets the smaller logo on both bars. */
  @media (min-width: 1100px) {
    .shell-bar { gap: 20px; }
    .home :global(.logo) { width: 134px; }
  }
  @media (max-width: 367.98px) { .home :global(.logo) { width: 88px; } }
  /* A finger-sized target on touch screens; the bar is taller than this at every width. */
  @media (pointer: coarse) { .home { min-height: 44px; } }
  .grow { flex: 1; min-width: 0; }
  /* In Jump's place, where the page has a command palette: the same box, which opens it. */
  .run {
    display: flex; align-items: center; gap: 8px; width: clamp(200px, 25vw, 326px); height: 36px; padding: 0 12px; border: 1px solid var(--line); border-radius: 8px;
    background: var(--card); color: var(--muted); font: 400 0.88rem var(--sans); white-space: nowrap; cursor: pointer;
  }
  .run:hover { border-color: var(--line-strong); color: var(--ink); }
  .run svg { flex: none; width: 16px; height: 16px; }
  .run span { flex: 1; min-width: 0; overflow: hidden; text-align: left; text-overflow: ellipsis; }
  .run kbd { flex: none; font: 14px var(--mono); }
  @media (pointer: coarse) { .run { height: 44px; } .run kbd { display: none; } }
  .icon {
    display: none; place-items: center; flex: none; width: 44px; height: 44px; padding: 0;
    border: 1px solid var(--line); border-radius: 10px; background: none; color: var(--muted); cursor: pointer;
  }
  .icon:hover, .icon[aria-expanded='true'] { color: var(--ink); background: var(--card); }
  .icon.current { position: relative; color: var(--accent-text); border-color: var(--accent-text); }
  .icon svg { width: 20px; height: 20px; }
  @media (max-width: 1099.98px) {
    .shell-bar { height: 64px; gap: 20px; font-size: 15px; }
    .shell-bar > :global(.top-tabs) { margin-left: 0; }
    .search-button { display: grid; }
    .run { display: none; }
  }
  /* Keep all destinations and search reachable on narrow tablets. */
  @media (min-width: 651px) and (max-width: 799px) { .shell-bar { gap: 8px; padding: 0 16px; } }
  @media (max-width: 650px), (max-height: 500px) and (pointer: coarse) and (orientation: landscape) {
    .shell-bar { height: 56px; padding: 0 16px; gap: 8px; }
    .compact-more { display: grid; }
  }
  /* The compact bar (an open session or desk) is 48 px high above a phone's width, to give the terminal the rows. Its
     logo and padding stay as they are, so nothing moves sideways when a page opens there. On a phone it differs only by
     the More button it adds and the bottom bar it drops. index.html draws the same heights before the app loads. */
  @media (min-width: 651px) and (min-height: 500.02px), (min-width: 651px) and (pointer: fine), (min-width: 651px) and (orientation: portrait) { .shell-bar.compact { height: 48px; } }
</style>
