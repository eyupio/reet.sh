<script lang="ts">
  // Home with nothing in flight: one line and one obvious next step. With no machine connected that step is the
  // Machines page; otherwise it is an agent session. The other ways to start stay one quiet click away, and each
  // dialog asks for everything else.
  import type { NewSessionKind } from '../terminal/NewSessionChoice.svelte'
  let { onboarding = false, factory, machines, canAdd, machinesHref, addHref, onchoose, onplan, onguide, quiet = false, onDesks = 0 }: {
    onboarding?: boolean
    factory: boolean
    /** How many machines the account has, and how many of them are connected; undefined until the first read. */
    machines?: { total: number; connected: number }
    canAdd: boolean
    /** The Machines page, and its Add a machine step. */
    machinesHref: string
    addHref: string
    onchoose: (kind: NewSessionKind, opener: HTMLElement) => void
    onplan: () => void
    /** Not now was said to the first-session guide and it can come back: a quiet link that brings it back. */
    onguide?: () => void
    /** Something else on Home is the one filled step for now: this one is drawn plain. */
    quiet?: boolean
    /** Shells running on desks, which Home does not list: with any, nothing running is not said. */
    onDesks?: number
  } = $props()
  const id = $props.id()
  const none = $derived(machines !== undefined && machines.connected === 0)
  const nothingEnrolled = $derived(machines !== undefined && machines.total === 0)
</script>

<section class="workbench" aria-labelledby={`${id}-heading`}>
  <h2 id={`${id}-heading`}>{nothingEnrolled && canAdd && !onDesks ? 'Connect your first machine' : 'Start work'}</h2>
  {#if onDesks}<p class="guidance">Nothing running outside your Desks.</p>{/if}
  {#if onboarding}
    <ol class="steps">
      <li>Connect the machine where you work.</li>
      <li>Choose an agent installed on it.</li>
      <li>Give it your first task.</li>
    </ol>
    <a class="btn primary" href={addHref}>Add a machine</a>
    <p class="guidance">Your machine stays under your control.</p>
  {:else if none}
    <p class="guidance">{nothingEnrolled ? 'A session runs on one of your machines. Connect one, choose an installed agent and give it a task.' : 'None of your machines is connected right now.'}</p>
    {#if nothingEnrolled && canAdd}<a class="btn primary" href={addHref}>Add a machine</a>
    {:else}<a class="btn primary" href={machinesHref}>Open Machines</a>{/if}
  {:else}
    <div class="choices">
      <div>
        <button class="btn" class:primary={!quiet} type="button" aria-describedby={`${id}-agent`} onclick={event => onchoose('agent', event.currentTarget)}>Work with an agent</button>
        <p id={`${id}-agent`} class="guidance">Start a session and work together.</p>
      </div>
      {#if factory}
        <div>
          <button class="btn" class:primary={!quiet} type="button" aria-describedby={`${id}-factory`} onclick={event => onchoose('factory', event.currentTarget)}>Deliver a change</button>
          <p id={`${id}-factory`} class="guidance">Review a plan, then let Factory run it.</p>
        </div>
      {/if}
    </div>
  {/if}
  <div class="more">
    {#if !none}
      <button type="button" class="later" onclick={event => onchoose('terminal', event.currentTarget)}>Open terminal</button>
    {/if}
    <button type="button" class="later" onclick={onplan}>Save for later</button>
    {#if onguide}<button type="button" class="later" onclick={onguide}>Show the first-session guide</button>{/if}
  </div>
</section>

<style>
  .steps { margin: 6px 0 12px; padding-left: 24px; color: var(--ink); text-align: left; line-height: 1.6; }
  .steps li + li { margin-top: 6px; }
  .steps li::marker { color: var(--accent-text); font-weight: 600; }
  .workbench{display:grid;gap:8px;justify-items:center;text-align:center;min-width:0;padding:16px 20px;border:1px dashed var(--line-strong);border-radius:14px;color:var(--ink)}
  h2{margin:0;font:600 1rem/1.4 var(--sans);overflow-wrap:anywhere}
  .choices{display:flex;flex-wrap:wrap;justify-content:center;gap:12px 24px;max-width:100%;min-width:0}
  .choices > div{display:grid;justify-items:center;gap:4px;min-width:0}
  .btn{min-height:44px;max-width:100%}
  .guidance{margin:0;color:var(--muted);font-size:.875rem;max-width:52ch}
  .more{display:flex;flex-wrap:wrap;justify-content:center;gap:0 4px;min-width:0;max-width:100%}
  .later{border:0;background:none;padding:0 8px;min-height:44px;font:inherit;font-size:.875rem;font-weight:600;color:var(--accent-text);cursor:pointer}
  @media (max-width:500px){.workbench{gap:8px;padding:14px}}
  .later:hover{text-decoration:underline}.later:focus-visible{outline:2px solid var(--focus);outline-offset:2px;border-radius:6px}
</style>
