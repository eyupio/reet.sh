<script lang="ts">
  import { baseName } from './upload'

  // A person's message, with its pictures: in a chat and on the page of a start.
  type Picture = { url: string; name: string }
  let { text, images = [], onpreview }: {
    text: string
    /** Its pictures in order; one without a preview is named by the last part of its `ref`. */
    images?: { ref: string; preview: Picture | null }[]
    onpreview: (gallery: Picture[], index: number) => void
  } = $props()

  const gallery = $derived(images.flatMap(entry => entry.preview ? [entry.preview] : []))
</script>

<div class="row user"><div class="bubble user" class:has-images={images.length > 0}>
  {#if images.length}
    <div class="thumbs" class:single={images.length === 1}>
      {#each images as entry (entry.ref)}
        {#if entry.preview}
          <button type="button" class="thumb" aria-label={`Preview ${entry.preview.name}`} title="Click to enlarge" onclick={() => onpreview(gallery, gallery.indexOf(entry.preview!))}><img src={entry.preview.url} alt={entry.preview.name} loading="lazy" /><span class="zoom" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7" /></svg></span></button>
        {:else}
          <span class="thumb ghost" title={entry.ref}><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2.5" /><circle cx="9" cy="10" r="1.6" /><path d="M21 16l-5-5-8 9" /></svg><span>{baseName(entry.ref) || 'Image'}</span></span>
        {/if}
      {/each}
    </div>
  {/if}
  {#if text}<div class="said">{text}</div>{/if}
</div></div>

<style>
  /* The log gives its own rows these; a component's row it cannot reach. */
  .row { flex: none; box-sizing: border-box; max-width: 100%; display: flex; min-width: 0; }
  .row.user { justify-content: flex-end; margin: 12px 0 2px; }
  .bubble { min-width: 0; max-width: min(78ch, 100%); }
  .bubble.user { padding: 8px 12px; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--card-raised, var(--card)); color: var(--ink); font-size: 14px; line-height: 1.5; overflow-wrap: anywhere; }
  .said { white-space: pre-wrap; }
  /* Images in a sent message: thumbnails that open larger. */
  .bubble.user.has-images { display: flex; flex-direction: column; gap: 8px; padding: 6px; }
  .bubble.user.has-images .said { padding: 2px 6px 4px; }
  .thumbs { display: flex; flex-wrap: wrap; gap: 6px; justify-content: flex-end; }
  .thumb { position: relative; display: block; width: 112px; height: 112px; padding: 0; border: 1px solid var(--line); border-radius: 10px; overflow: hidden; background: var(--bg-sunk); cursor: zoom-in; transition: transform .15s var(--ease-out), box-shadow .15s; }
  .thumbs.single .thumb { width: 240px; max-width: 100%; height: auto; max-height: 240px; }
  .thumb img { display: block; width: 100%; height: 100%; object-fit: cover; }
  .thumbs.single .thumb img { height: auto; max-height: 240px; object-fit: contain; }
  .thumb:hover { transform: scale(1.015); box-shadow: 0 4px 14px color-mix(in srgb, var(--ink) 18%, transparent); }
  .thumb .zoom { position: absolute; right: 6px; bottom: 6px; display: grid; place-items: center; width: 24px; height: 24px; border-radius: 6px; background: color-mix(in srgb, var(--ink) 72%, transparent); color: var(--bg); opacity: 0; transition: opacity .15s; }
  .thumb:hover .zoom, .thumb:focus-visible .zoom { opacity: 1; }
  .thumb .zoom svg { width: 13px; height: 13px; }
  .thumb.ghost { display: inline-flex; align-items: center; gap: 7px; width: auto; height: auto; max-width: 100%; padding: 7px 10px; cursor: default; color: var(--muted); font: 14px var(--mono); }
  .thumb.ghost:hover { transform: none; box-shadow: none; }
  .thumb.ghost svg { width: 16px; height: 16px; flex: none; }
  .thumb.ghost span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .thumb:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  @media (prefers-reduced-motion: reduce) { .thumb { transition: none; } .thumb:hover { transform: none; } }
  @media (max-width: 650px) { .row.user .bubble { max-width: 92%; } }
</style>
