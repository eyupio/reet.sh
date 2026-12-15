<script lang="ts">
  import { onDestroy } from 'svelte'
  import type { TerminalActions } from '../terminal/TerminalPane.svelte'
  import { browseFolder, commandHistory, hasHiddenChars, savedCommands, type BrowseResult } from '../terminal/api'
  import type { GafferTurn } from '../api'
  import GafferProse from '../GafferProse.svelte'
  import { gafferTurnLabel } from '../gafferChat'
  import { askGaffer, gafferCommands, pathToken, resolveDir, suggest } from './commandBar'
  import { askGafferInline } from './gafferInline'

  // This field owns its text. The PTY can be running anything, so it is never read to guess a shell prompt.
  let { name, actions, session = '', agentId = '', dir = '', shell = false, history = false }: {
    /** The focused pane's name. */
    name: string
    /** The focused pane's terminal, when it has one. */
    actions: TerminalActions | undefined
    /** The pane's session id, for its command history. */
    session?: string
    /** The pane's machine. */
    agentId?: string
    /** The folder the shell is in now. */
    dir?: string
    /** The pane runs a shell, not an agent. */
    shell?: boolean
    /** The machine can read saved shell history. */
    history?: boolean
  } = $props()

  const id = $props.id()
  let input = $state<HTMLInputElement>(), list = $state<HTMLElement>()
  let value = $state(''), active = $state<string>(), note = $state('')
  let focused = $state(false), dismissed = $state(false), composing = $state(false)
  let asking = $state(false), answer = $state<GafferTurn | null>(null), askError = $state(''), asked = $state('')
  let askAbort: AbortController | undefined, askEpoch = 0
  export function focus() { input?.focus() }
  function abortAsk() { askEpoch++; askAbort?.abort(); askAbort = undefined; asking = false }
  function closeReply() { abortAsk(); answer = null; askError = ''; asked = ''; input?.focus() }
  onDestroy(abortAsk)

  const off = $derived(!shell ? (actions ? 'The command bar is for shell panes. Compose writes to an agent.' : 'This pane has no running shell.') : !actions?.live ? 'Waiting for the terminal to connect…' : actions.scrollback ? 'Return to live output to run a command.' : '')

  // Saved commands are the account's; history is the pane's machine's, with what this bar ran since put first (a shell
  // may not have written its latest lines yet).
  let saved = $state<string[]>([]), read = $state<string[]>([]), ran = $state<string[]>([])
  $effect(() => { savedCommands().then(items => (saved = items.map(item => item.command))).catch(() => {}) })
  $effect(() => {
    abortAsk(); answer = null; askError = ''; asked = ''
    ran = []; read = []; value = ''; edited()
    if (!session || !shell || !history) return
    const life = new AbortController()
    commandHistory(session, life.signal).then(snapshot => { if (!life.signal.aborted) read = snapshot.entries.slice(0, 200).map(entry => entry.command) }).catch(() => {})
    return () => life.abort()
  })

  // The folder whose folders are offered: the shell's own, or the one the path being typed names. A listing is kept for
  // half a minute, so changing pane or typing costs the machine nothing more. A ~ path typed before the home folder is
  // known asks for the shell's own folder instead, which teaches the home folder so the next look completes ~ itself.
  const nonce = crypto.randomUUID(), KEEP = 30_000
  const kept = new Map<string, { at: number; result: BrowseResult }>()
  let listing = $state<{ key: string; result: BrowseResult } | null>(null)
  let homes = $state<Record<string, string>>({})
  const home = $derived(homes[agentId] ?? '')
  const token = $derived(pathToken(value))
  const wanted = $derived(!focused || dismissed || composing || off || !agentId || !dir || (value.trim() && !token) ? '' : resolveDir(dir, home, token?.dir.startsWith('~') && !home ? './' : token?.dir ?? ''))
  const key = $derived(`${agentId}\n${wanted}`)
  const folder = $derived(wanted && listing?.key === key ? listing.result : null)
  $effect(() => {
    const host = agentId, path = wanted, requestKey = key, have = kept.get(requestKey)
    if (!path) { listing = null; return }
    if (have && Date.now() - have.at < KEEP) { listing = { key: requestKey, result: have.result }; return }
    listing = null
    const life = new AbortController()
    const wait = setTimeout(() => {
      // shortcut: the first page of a folder only, read the next pages when a folder of hundreds needs completing.
      browseFolder(host, { path, session: nonce, hidden: true }, life.signal).then(result => {
        if (life.signal.aborted) return
        if (kept.size >= 32) kept.delete(kept.keys().next().value!)
        kept.set(requestKey, { at: Date.now(), result })
        if (result.home) homes[host] = result.home
        listing = { key: requestKey, result }
      }).catch(() => {})
    }, 200)
    return () => { clearTimeout(wait); life.abort() }
  })

  // Gaffer answers for this pane's saved raw-terminal session; there is no chat panel to open from the bar.
  const askable = $derived(!!session)
  const items = $derived.by(() => {
    if (off) return []
    const list = suggest(value, {
      folders: token?.dir.startsWith('~') && !home ? [] : folder?.entries ?? [],
      parent: !!folder && folder.parent !== folder.path,
      recent: [...ran, ...read], saved,
    })
    // Gaffer is the fallback when the shell has no completion to offer, which is what a plain-English line looks like.
    const ask = askGaffer(value)
    return ask && list.length === 0 && askable ? [ask] : list
  })
  const open = $derived(focused && !dismissed && !composing && items.length > 0)
  // Nothing looks chosen until the arrows choose a row, so Enter never takes a row nobody chose.
  const selected = $derived(active === undefined ? -1 : Math.max(0, items.findIndex(item => item.text === active)))
  const canAsk = $derived(!off && askable && !asking && !hasHiddenChars(value))
  const gafferTitle = $derived(off ? 'Gaffer needs a live shell.' : !session ? 'This pane has no saved session for Gaffer.' : asking ? 'Gaffer is answering…' : hasHiddenChars(value) ? 'This line has hidden characters, so it is not sent to Gaffer.' : value.trim() ? 'Ask Gaffer about this shell' : 'Type what you want Gaffer to do first')
  $effect(() => { list?.children[selected]?.scrollIntoView({ block: 'nearest', inline: 'nearest' }) })

  function edited() { active = undefined; dismissed = false; note = '' }
  /** The row an arrow key moves to, from nothing chosen or from the chosen row. */
  function step(dir: 1 | -1) {
    const n = items.length
    return items[selected < 0 ? (dir > 0 ? 0 : n - 1) : (selected + dir + n) % n].text
  }
  function accept(index: number) {
    const item = items[index]
    if (!open || !item) return
    if (item.kind === 'gaffer') { askGafferHere(); return }
    value = item.text
    edited()
    // A folder can be continued immediately; a complete command waits for Run.
    dismissed = item.kind !== 'folder'
    input?.focus()
    input?.setSelectionRange(value.length, value.length)
  }
  /** Ask Gaffer about this shell without opening its chat panel. The answer and its commands appear in the bar. */
  async function askGafferHere() {
    if (off || !askable || asking || hasHiddenChars(value)) return
    const text = value.trim()
    if (!text) { note = 'Type what you want Gaffer to do first.'; input?.focus(); return }
    abortAsk()
    const mine = ++askEpoch, controller = new AbortController()
    askAbort = controller; asking = true; answer = null; askError = ''; asked = text; dismissed = true; note = ''
    try {
      await askGafferInline(session, text, controller.signal, turn => { if (mine === askEpoch) answer = turn }, () => {
        if (mine === askEpoch && value.trim() === text) { value = ''; active = undefined; dismissed = true; note = '' }
      })
    } catch (e) {
      if (mine !== askEpoch || controller.signal.aborted) return
      askError = e instanceof Error ? e.message : 'Gaffer could not answer just now.'
    } finally {
      if (mine === askEpoch) { asking = false; askAbort = undefined }
    }
  }
  /** Paste one command into the live shell without Enter, so the person checks it and presses Enter themselves. */
  function useCommand(command: string) {
    if (off || !actions || hasHiddenChars(command)) return
    if (!actions.send(command, true)) { note = 'Not pasted: the terminal is not connected. The command is kept.'; return }
    answer = null; askError = ''; asked = ''; note = ''
    actions.focus()
  }
  function run(event: SubmitEvent) {
    event.preventDefault()
    const text = value.trim()
    if (!text || off || composing) return
    // What runs must be what the field shows.
    if (hasHiddenChars(text)) { note = "This command has hidden characters, so reet won't run it. Edit it first."; return }
    if (!actions?.send(`${text}\r`)) { note = 'Not sent: the terminal is not connected. Your command is kept.'; return }
    ran = [text, ...ran.filter(command => command !== text)].slice(0, 50)
    value = ''; edited()
  }
  function keys(event: KeyboardEvent) {
    if (event.isComposing || composing || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
    if (event.key === 'Escape') {
      event.preventDefault()
      if (open) dismissed = true
      else if (asking || answer || askError) closeReply()
      else actions?.focus()
      return
    }
    if (!open) {
      if (event.key === 'ArrowDown' && dismissed) { event.preventDefault(); dismissed = false }
      return
    }
    // Tab inserts, as a shell does. Enter takes a row the arrows chose, and with no row chosen it runs the line.
    if (event.key === 'Enter') { if (selected >= 0) { event.preventDefault(); accept(selected) } return }
    if (event.key === 'Tab') { event.preventDefault(); accept(selected < 0 ? 0 : selected) }
    else if (event.key === 'ArrowDown') { event.preventDefault(); active = step(1) }
    else if (event.key === 'ArrowUp') { event.preventDefault(); active = step(-1) }
  }

  const kinds = { folder: 'Folder', recent: 'Recent', saved: 'Saved command', gaffer: 'Gaffer' }
</script>

<form class="cbar" aria-label={`Command bar for ${name}`} onsubmit={run}>
  <label class="field" class:off={!!off}>
    <span class="mark" aria-hidden="true">›</span>
    <input bind:this={input} bind:value role="combobox" aria-label={`Command to run in ${name}`} aria-autocomplete="list" aria-expanded={open} aria-controls={open ? `${id}-list` : undefined}
      aria-activedescendant={open && selected >= 0 ? `${id}-${selected}` : undefined} aria-describedby={note ? `${id}-note` : undefined}
      disabled={!!off} placeholder={off || `Run a command in ${name}`} maxlength="2000" autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" enterkeyhint="go" onkeydown={keys}
      onfocus={() => { focused = true; dismissed = false }} onblur={() => { focused = false; composing = false }}
      oninput={edited} oncompositionstart={() => (composing = true)} oncompositionend={() => { composing = false; edited() }} />
  </label>
  <button type="button" class="gaffer" disabled={!canAsk} title={gafferTitle} onclick={askGafferHere}>Gaffer</button>
  <button type="submit" class="run" disabled={!!off || !value.trim()} title="Type it into this shell and press Enter">Run</button>
  {#if !open && (asking || answer || askError)}
    {@const commands = answer ? gafferCommands(answer) : []}
    <div class="gaffer-reply" role="region" aria-label="Gaffer's reply" aria-live="polite">
      <div class="gr-head">
        <strong>Gaffer</strong>
        <span>{asking ? 'Thinking…' : answer ? gafferTurnLabel(answer) : 'Could not answer'}</span>
        <button type="button" class="gr-close" aria-label="Close Gaffer reply" title="Close Gaffer's reply" onclick={closeReply}>×</button>
      </div>
      {#if asked}<p class="gr-ask">{asked}</p>{/if}
      {#if asking && !answer?.answer}<p class="gr-status" role="status">Gaffer is thinking…</p>{/if}
      {#if askError}<p class="gr-error" role="alert">{askError}</p>{/if}
      {#if answer?.error}<p class="gr-error" role="alert">{answer.error}</p>{/if}
      {#if answer?.answer}<div class="gr-answer"><GafferProse text={answer.answer} /></div>{/if}
      {#if commands.length}
        <div class="gr-cmds" role="group" aria-label="Commands from Gaffer">
          <p class="gr-hint">Choose a command to paste it into the terminal, then press Enter to run it.</p>
          {#each commands as command (command)}
            <button type="button" class="gr-cmd" aria-label={`Paste ${command} into the terminal`} title="Paste into the terminal without running it" onclick={() => useCommand(command)}><code>{command}</code></button>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
  {#if open}
    <div class="popup">
      <div class="opts" role="listbox" id={`${id}-list`} aria-label="Command suggestions" bind:this={list}>
        {#each items as item, i (item.text)}
          <!-- svelte-ignore a11y_click_events_have_key_events (arrow keys and Tab select from the combobox) -->
          <div class="opt" role="option" tabindex="-1" id={`${id}-${i}`} aria-selected={i === selected} title={item.text} onpointerdown={event => event.preventDefault()} onclick={() => accept(i)}>
            <span class="command">{#if item.label === item.text && item.text.startsWith(value) && value}<strong>{value}</strong>{item.text.slice(value.length)}{:else}{item.label}{/if}</span>
            <span class="source">{kinds[item.kind]}</span>
          </div>
        {/each}
      </div>
      <div class="keys" aria-hidden="true"><span><kbd>↑</kbd> <kbd>↓</kbd> Choose</span><span><kbd>Tab</kbd> Insert</span><span><kbd>Esc</kbd> Dismiss</span></div>
    </div>
  {/if}
  {#if note}<p class="note" id={`${id}-note`} role="alert">{note}</p>{/if}
</form>

<style>
  .cbar { position: relative; flex: none; display: flex; align-items: center; gap: 8px; min-width: 0; padding: 4px 8px; border-top: 1px solid var(--line-soft); background: var(--bg); font-size: 14px; }
  .field { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; min-height: 32px; padding: 0 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg-sunk); cursor: text; }
  .field:focus-within { border-color: var(--accent-text); outline: 2px solid color-mix(in srgb, var(--accent-text) 28%, transparent); outline-offset: 1px; }
  .field.off { background: transparent; cursor: default; }
  .mark { flex: none; color: var(--accent-text); font: 700 14px var(--mono); }
  .off .mark { color: var(--faint); }
  .field input { flex: 1; min-width: 0; width: 100%; min-height: 30px; padding: 0; border: 0; background: transparent; color: var(--ink); font: 14px var(--mono); caret-color: var(--accent-text); text-overflow: ellipsis; }
  .field input:focus, .field input:focus-visible { outline: 0; border: 0; box-shadow: none; }
  .field input::placeholder { color: var(--muted); font-family: var(--sans); opacity: 1; }
  .popup { position: absolute; z-index: 3; inset-block-end: calc(100% + 5px); inset-inline-start: 8px; inline-size: min(480px, calc(100% - 16px)); min-width: 0; padding: 4px; border: 1px solid var(--line-strong); border-radius: 10px; background: var(--card-raised); box-shadow: 0 8px 18px var(--scrim); }
  .opts { overflow: auto; overscroll-behavior: contain; max-height: max(44px, min(228px, 32dvh, calc(100cqh - 80px))); }
  .opt { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 34px; padding: 3px 8px; border: 1px solid transparent; border-radius: 5px; cursor: pointer; }
  .opt[aria-selected='true'] { border-color: var(--line-strong); background: var(--tint); }
  .opt:hover { border-color: var(--accent-text); }
  .command { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: pre; color: var(--ink); font: 14px var(--mono); }
  strong { color: var(--accent-text); }
  .source, .keys, kbd { font: 14px var(--sans); color: var(--muted); }
  .source { flex: none; }
  .keys { display: flex; flex-wrap: wrap; gap: 4px 10px; padding: 5px 8px 2px; margin-top: 3px; border-top: 1px solid var(--line-soft); }
  kbd { padding: 0 3px; border: 1px solid var(--line-strong); border-radius: 3px; }
  .run, .gaffer { flex: none; min-height: 32px; padding: 5px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink); font: inherit; cursor: pointer; }
  .run:hover:not(:disabled), .gaffer:hover:not(:disabled) { border-color: var(--accent-text); background: var(--tint); }
  .run:disabled, .gaffer:disabled { opacity: 0.45; cursor: default; }
  .gaffer { color: var(--accent-text); }
  .gaffer-reply { position: absolute; z-index: 3; inset-block-end: calc(100% + 5px); inset-inline-start: 8px; inline-size: min(560px, calc(100% - 16px)); max-height: min(60dvh, 420px); overflow: auto; padding: 10px 12px; border: 1px solid var(--line-strong); border-radius: 10px; background: var(--card-raised); box-shadow: 0 8px 18px var(--scrim); }
  .gr-head { display: flex; align-items: center; gap: 8px; margin-bottom: 4px; }
  .gr-head strong { color: var(--ink); font: 700 14px var(--sans); }
  .gr-head span { color: var(--muted); font: 14px var(--sans); }
  .gr-close { margin-inline-start: auto; min-width: 28px; min-height: 28px; border: 1px solid transparent; border-radius: 6px; background: transparent; color: var(--muted); font: 18px var(--sans); cursor: pointer; }
  .gr-close:hover { border-color: var(--line-strong); color: var(--ink); }
  .gr-ask { margin: 0 0 6px; color: var(--muted); font: 14px var(--sans); overflow-wrap: anywhere; }
  .gr-status { margin: 4px 0; color: var(--muted); font: 14px var(--sans); }
  .gr-error { margin: 4px 0; color: var(--bad); font: 14px var(--sans); }
  .gr-answer { color: var(--ink); }
  .gr-cmds { display: flex; flex-direction: column; gap: 6px; margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--line-soft); }
  .gr-hint { margin: 0; color: var(--muted); font: 14px var(--sans); }
  .gr-cmd { display: block; width: 100%; padding: 7px 9px; border: 1px solid var(--line); border-radius: 7px; background: var(--bg-sunk); color: var(--ink); text-align: start; cursor: pointer; }
  .gr-cmd:hover { border-color: var(--accent-text); background: var(--tint); }
  .gr-cmd code { font: 14px var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; }
  .note { flex: 1 0 100%; margin: 0; padding: 0 2px 2px; color: var(--bad); }
  .cbar:has(.note) { flex-wrap: wrap; }
  @media (pointer: coarse) { .field, .opt, .run, .gaffer, .gr-cmd, .gr-close { min-height: 44px; } .field input { font-size: 16px; } .keys { display: none; } }
  @media (prefers-reduced-motion: no-preference) {
    .popup { animation: arrive 110ms cubic-bezier(.16, 1, .3, 1) both; }
    @keyframes arrive { from { transform: translateY(3px); opacity: .8; } }
  }
</style>
