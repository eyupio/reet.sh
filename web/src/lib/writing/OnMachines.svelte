<script lang="ts">
  // The switch that puts a skill on the person's machines or takes it off. It only asks: what it shows is what it is given.
  let { on, words, busy, bad = false, alone = '', onchange }: {
    on: boolean
    words: string
    busy: boolean
    bad?: boolean
    /** It is on and no machine installs a skill by itself: how the way on starts, up to Core skills. Said in place of the words. */
    alone?: string
    onchange: (on: boolean) => void
  } = $props()
  const id = $props.id()
</script>

<div class="switch">
  <!-- aria-disabled, not disabled, so the focus stays on it while the change is on its way. -->
  <button type="button" role="switch" {id} aria-checked={on} aria-busy={busy} aria-disabled={busy} aria-labelledby={`${id}-label`} aria-describedby={`${id}-words`} onclick={() => { if (!busy) onchange(!on) }}><span class="track"></span></button>
  <div>
    <label id={`${id}-label`} for={id}>On my machines</label>
    <p id={`${id}-words`} class:bad role="status">
      {#if alone}
        No machine installs skills by itself yet: new machines start in Scan only. {alone} <a href="/skills#core-skills" target="_blank" rel="noopener" aria-describedby={`${id}-tab`}>Core skills</a>, then confirm the install on a machine set to Follow Core.
      {:else}{words}{/if}
    </p>
    {#if alone}<span class="vh" id={`${id}-tab`}>Opens in a new tab</span>{/if}
  </div>
</div>

<style>
  .switch { display: flex; align-items: center; gap: 12px; }
  .switch > div { min-width: 0; }
  button { flex: none; display: grid; place-items: center; width: 44px; height: 44px; padding: 0; border: 0; border-radius: 22px; background: none; cursor: pointer; }
  button[aria-busy='true'] { cursor: progress; }
  .track { display: block; width: 44px; height: 26px; border: 1px solid var(--muted); border-radius: 13px; background: var(--line); }
  .track::before { content: ''; display: block; width: 18px; height: 18px; margin: 3px; border-radius: 50%; background: var(--muted); }
  button[aria-checked='true'] .track { border-color: var(--good); background: var(--good); }
  button[aria-checked='true'] .track::before { background: var(--card); translate: 18px; }
  button[aria-busy='true'] .track { opacity: 0.6; }
  label { font-weight: 600; cursor: pointer; }
  p { margin: 0; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .bad { color: var(--bad); }
  /* Padding of an inline link takes room for a finger and moves no line. */
  @media (pointer: coarse) { a { padding-block: 14px; } }
  @media (prefers-reduced-motion: no-preference) { .track, .track::before { transition: background-color 0.15s, translate 0.15s var(--ease-out); } }
  /* Forced colours drop the backgrounds, so the knob is drawn as an outline. */
  @media (forced-colors: active) { .track::before { border: 2px solid ButtonText; } }
</style>
