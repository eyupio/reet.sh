<script lang="ts">
  // Text the browser would not let reet copy, shown to select and copy by hand. Closing it gives the focus back to the
  // control that opened it.
  import WorkspaceDialog from './terminal/WorkspaceDialog.svelte'
  let { title, text, opener, onclose }: { title: string; text: string; opener?: HTMLElement | null; onclose: () => void } = $props()
  let box = $state<HTMLTextAreaElement>()
  function close() {
    const back = opener // onclose may clear the prop
    onclose()
    setTimeout(() => back?.focus({ preventScroll: true }))
  }
  function selectAll() { box?.focus(); box?.select() }
</script>

<WorkspaceDialog {title} onclose={close}>
  <p class="why">This browser did not let reet copy it. Select the text and copy it yourself.</p>
  <textarea bind:this={box} class:line={!text.includes('\n')} rows="3" aria-label={title} readonly value={text} onfocus={event => event.currentTarget.select()}></textarea>
  <div class="actions"><button class="btn" type="button" onclick={selectAll}>Select all</button><button class="btn quiet" type="button" onclick={close}>Close</button></div>
</WorkspaceDialog>

<style>
  .why{margin:0;color:var(--ink-soft)}
  /* The text takes the height the screen has, rather than leaving half a phone empty under a short box. */
  textarea{font:14px/1.5 var(--mono);width:100%;box-sizing:border-box;height:calc(100dvh - 300px);min-height:160px;padding:10px 12px;border:1px solid var(--line);border-radius:8px;background:var(--bg);color:var(--ink);resize:vertical}
  textarea.line{height:auto;min-height:0}
  textarea:focus-visible,button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
  .actions{display:flex;flex-wrap:wrap;gap:8px}.btn{min-height:44px}
</style>
