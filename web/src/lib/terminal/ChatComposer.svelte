<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { HTMLTextareaAttributes } from 'svelte/elements'

  // The message box of a chat, and of a start that will be one: the same box, so that the one can stand where the other did.
  let { value = $bindable(), input = $bindable(), label, busy = false, dropping = false, onpaste, above, actions, below, ...field }: {
    value: string
    input?: HTMLTextAreaElement
    label: string
    /** A turn is running, so that a message is queued. */
    busy?: boolean
    /** An image is held over it. */
    dropping?: boolean
    onpaste?: (event: ClipboardEvent) => void
    above?: Snippet
    /** The buttons at the end of the field. */
    actions: Snippet
    below?: Snippet
  } & Omit<HTMLTextareaAttributes, 'value' | 'class' | 'rows' | 'onpaste'> = $props()
</script>

<div class="composer" class:dropping data-floating-clearance {onpaste}>
  {@render above?.()}
  <label class="vh" for={field.id}>{label}</label>
  <div class="field" class:busy>
    <span class="field-prompt" aria-hidden="true">›</span>
    <textarea {...field} class="composer-input" bind:this={input} bind:value rows="1"></textarea>
    <div class="field-actions">{@render actions()}</div>
  </div>
  {@render below?.()}
</div>

<style>
  /* A raised card holding one clearly bounded input well, then a toolbar. The well is the only place that looks typeable. */
  .composer { position: relative; display: flex; flex-direction: column; gap: 8px; min-width: 0; margin: 0 14px 12px; padding: 10px; border: 1px solid var(--line); border-radius: 12px; background: var(--card-raised, var(--card)); transition: border-color .15s, box-shadow .15s; }
  .composer.dropping { border-color: var(--accent); box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 28%, transparent); }
  .composer > :global(:not(.server-queue)) { flex-shrink: 0; }
  .field { display: flex; align-items: flex-end; gap: 8px; padding: 8px 8px 8px 12px; border: 1.5px solid var(--line-strong); border-radius: 12px; background: var(--bg-sunk); transition: border-color .15s, box-shadow .15s, background .15s; }
  .field:hover { border-color: color-mix(in srgb, var(--ink) 30%, var(--line-strong)); }
  .field:focus-within { border-color: var(--accent); background: var(--bg); box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 22%, transparent); }
  .field.busy { border-style: dashed; }
  .field-prompt { align-self: flex-start; padding-top: 7px; font: 600 18px/1.3 var(--mono); color: var(--accent-text); user-select: none; }
  .composer-input { flex: 1; min-width: 0; min-height: 44px; max-height: 12rem; padding: 7px 0 4px; border: 0; background: none; color: var(--ink); font-size: 14.5px; line-height: 1.5; resize: none; field-sizing: content; }
  .composer-input::placeholder { color: var(--muted); white-space: nowrap; }
  .composer-input:focus-visible { outline: none; }
  .field-actions { display: flex; align-items: center; gap: 6px; flex: none; }
  .field-actions :global(.btn) { min-height: 36px; padding: 0 14px; font-size: 14px; display: inline-flex; align-items: center; gap: 6px; }
  @container chat-pane (max-width: 540px) { .composer { margin: 0 8px 8px; padding: 8px; } }
  @media (max-width: 650px) { .field-actions :global(.btn) { min-height: 40px; } }
  @media (pointer: coarse) {
    /* A touch browser zooms the page in to a field under 16px when it takes focus and leaves it scaled; this sets its own size, which wins over the app.css touch rule. */
    .composer-input { font-size: 16px; }
    .field-actions :global(.btn) { min-height: 44px; }
  }
</style>
