<script lang="ts">
  let { task = $bindable(), prompt, controller, copied, feedback, failed, local, oncopy, onmonitor }: {
    task: string
    prompt: string
    controller: boolean
    copied: boolean
    feedback: string
    failed: boolean
    local: boolean
    oncopy: () => void
    onmonitor: () => void
  } = $props()
  const id = $props.id()
  let instructions: HTMLDetailsElement
  let box: HTMLTextAreaElement
  export function selectPrompt() {
    instructions.open = true
    box.focus()
    box.select()
  }
</script>

<label for={id}>Your task</label>
<textarea {id} bind:value={task} rows={controller ? 8 : 3} maxlength="65536" placeholder="What should the agent build or change?"></textarea>
<div class="tools">
  <button class="btn primary" type="button" onclick={oncopy}>{copied ? 'Copy again' : 'Copy the prompt'}</button>
  {#if controller && copied}<button class="btn quiet" type="button" onclick={onmonitor}>Monitor in Factory</button>{/if}
  <details bind:this={instructions}>
    <summary>Inspect full prompt</summary>
    <textarea readonly aria-label="Prompt for your agent" value={prompt} placeholder="Reading what this project’s machine can run…" bind:this={box}></textarea>
  </details>
</div>
{#if local}<p>This controller’s address works only on your network. An agent running somewhere else cannot fetch the skill from it.</p>{/if}
<p role="status" class:failed>{feedback}</p>

<style>
  label { font-weight:600 }
  textarea { box-sizing:border-box; field-sizing:content; min-height:6em; width:100%; padding:14px; border:1px solid var(--line-strong); border-radius:10px; background:var(--bg); color:var(--ink); font:1rem/1.55 var(--sans); overflow-wrap:anywhere; resize:vertical }
  textarea[rows="8"] { min-height:15em }
  @media(min-width:900px) and (max-height:800px) { textarea[rows="3"] { min-height:4.5em } }
  /* On a phone the button is in view from the start: it waits above the tabs until the page reaches its place. */
  @media(max-width:767px) {
    textarea[rows="8"] { min-height:8em }
    .tools:not(:has(details[open])) { position:sticky; bottom:var(--bottom-chrome,0px); padding-block:8px; background:var(--launch-bg,var(--card)) }
  }
  textarea[readonly] { font:0.875rem/1.5 var(--mono); margin-top:8px }
  .tools { display:flex; gap:8px 16px; flex-wrap:wrap; align-items:center }
  button,summary { min-height:44px }
  summary { color:var(--accent-text); cursor:pointer; align-content:center }
  details[open] { width:100% }
  p { margin:0; color:var(--muted) }
  p[role] { color:var(--ink) }
  p.failed { color:var(--bad) }
  p:empty { display:none }
</style>
