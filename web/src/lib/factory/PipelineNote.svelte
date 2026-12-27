<script lang="ts">
  // The person's own words to a pipeline: an instruction for its working agent, or the reason a stage is sent back.
  import WorkspaceDialog from '../terminal/WorkspaceDialog.svelte'

  let { title, intro, label, placeholder = '', initial = '', confirmLabel, stages = [], from = '', busy = false, error = '', oncancel, onconfirm }: {
    title: string; intro: string; label: string; placeholder?: string; /** Words to start from, which the person can change: Gaffer's suggested instruction. */ initial?: string; confirmLabel: string
    /** For sending back: the stages that can be done again, the one in hand last. */
    stages?: { kind: string; label: string }[]
    /** The one of them it starts on, the last when not given. */
    from?: string
    busy?: boolean; /** Why the last attempt was refused, shown where the person is looking. */ error?: string; oncancel: () => void; onconfirm: (text: string, stage: string) => void
  } = $props()
  const formId = $props.id()
  // svelte-ignore state_referenced_locally
  // What is being typed is kept for this tab until it is sent or cancelled: a sign-in that lapses replaces the whole page,
  // and the words should still be here after signing in again. Storage may be off; then nothing is kept.
  const draftKey = `reet.factory.note:${title}`
  const kept = () => { try { return sessionStorage.getItem(draftKey) ?? '' } catch { return '' } }
  const keep = (value: string) => { try { if (value) sessionStorage.setItem(draftKey, value); else sessionStorage.removeItem(draftKey) } catch { /* nothing is kept */ } }
  // svelte-ignore state_referenced_locally
  let text = $state(kept() || initial), stage = $state('')
  // Sending clears what is kept; a refusal clears busy and leaves the dialog up, so it is kept again.
  $effect(() => { void error; keep(busy ? '' : text) })
  $effect(() => { if (stages.length && !stages.some(item => item.kind === stage)) stage = stages.some(item => item.kind === from) ? from : stages[stages.length - 1].kind })
  const bytes = $derived(new TextEncoder().encode(text).length)
  const limit = $derived(stages.length ? 2000 : 8000)
  const blocked = $derived(!text.trim() || bytes > limit)
  function cancel() { keep(''); text = ''; oncancel() }
</script>

<WorkspaceDialog {title} onclose={cancel}>
  <form class="note" onsubmit={event => { event.preventDefault(); if (!blocked && !busy) { keep(''); onconfirm(text.trim(), stage) } }}>
    <p>{intro}</p>
    {#if stages.length}<label>Stage to do again<select aria-label="Stage to do again" bind:value={stage} disabled={busy}>
      {#each stages as item (item.kind)}<option value={item.kind}>{item.label}</option>{/each}
    </select></label>{/if}
    <label for={`${formId}-text`}>{label}</label>
    <textarea id={`${formId}-text`} bind:value={text} rows="5" {placeholder} disabled={busy}></textarea>
    {#if bytes > limit}<p class="warning" role="status">That is too long. Keep it within about {limit.toLocaleString('en-GB')} characters.</p>{/if}
    {#if error}<p class="warning" role="alert">{error}</p>{/if}
    <div class="actions"><button class="btn primary" type="submit" disabled={busy || blocked}>{confirmLabel}</button><button class="btn quiet" type="button" disabled={busy} onclick={cancel}>Cancel</button></div>
  </form>
</WorkspaceDialog>

<style>
  .note{display:grid;gap:12px;min-width:0;font-size:14px;line-height:1.5}p{margin:0;overflow-wrap:anywhere}.warning{color:var(--bad)}
  label{font-weight:600;display:grid;gap:6px;min-width:0}
  textarea,select{font:inherit;font-weight:400;color:var(--ink);background:var(--bg);border:1px solid var(--line);border-radius:8px;padding:10px 12px;min-width:0;width:100%;min-height:44px;box-sizing:border-box}textarea{resize:vertical}
  .actions{display:flex;flex-wrap:wrap;gap:8px}.btn{min-height:44px}
  button:focus-visible,select:focus-visible,textarea:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
</style>
