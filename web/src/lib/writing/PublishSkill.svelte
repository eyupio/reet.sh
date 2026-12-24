<script lang="ts">
  // Says what publishing a skill does before it is done, and asks for the username here, and only when there is none: it can't
  // be changed later. Write a skill opens it, and so does the Skills page.
  import { tick } from 'svelte'
  import { claimPublishingUsername, getHosting } from '../api'
  import WorkspaceDialog from '../terminal/WorkspaceDialog.svelte'
  import OnMachines from './OnMachines.svelte'
  import { answerLost, inTurn, reason } from './written'

  let { name, username, files, following, on, cancelLabel = 'Keep as a draft', onanswer, onpublish, onclaimed, oncancel }: {
    name: string
    username: string
    /** How many files go with the SKILL.md, or null when that could not be read. */
    files: number | null
    /** How many machines install skills by themselves: see followers. Null too while the page was not read. */
    following: number | null
    /** How the switch stands. How it starts: see publishesOn. */
    on: boolean
    cancelLabel?: string
    /** The person used the switch. */
    onanswer: (on: boolean) => void
    /** Resolves once this dialog is closed. Rejects when the skill was not published, with a sentence that says so. */
    onpublish: (onMachines: boolean) => Promise<void>
    /** The person has this username now. `username` follows it. */
    onclaimed: (username: string) => void
    oncancel: () => void
  } = $props()

  const id = $props.id()
  let typed = $state('')
  const wanted = $derived(typed.trim().toLowerCase())
  let busy = $state(false)
  let claimed = false
  let problem = $state('')
  let field = $state<HTMLInputElement>()
  let button = $state<HTMLButtonElement>()
  $effect(() => { field?.focus() })

  function take(name: string) {
    claimed = true
    onclaimed(name)
    button?.focus() // the field it may have been in goes
  }
  /** Whether the person has the username they typed. If not, `problem` says why. */
  async function claim(): Promise<boolean> {
    const name = wanted
    if (!name) { problem = 'Choose a username to publish with.'; return false }
    if (name.length > 64 || !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(name)) { problem = 'Use lowercase letters, numbers and single hyphens, up to 64 characters.'; return false }
    try {
      await inTurn(() => claimPublishingUsername(name))
      take(name)
      return true
    } catch (e) {
      const { status, code } = e as { status?: number; code?: string }, lost = answerLost(e)
      if (status === 400) { problem = "That username can't be used. Choose another."; return false }
      if (code === 'username-taken') { problem = 'That username is taken. Choose another.'; return false }
      if (!lost && status !== 409) { problem = `Your username is not set: ${reason(e)}`; return false }
      // The person may have a username all the same: taken by this press, or by one whose answer was lost.
      const now = await getHosting().catch(() => null)
      if (now?.username) {
        take(now.username)
        if (now.username === name) return true
        problem = `Your username is ${now.username} already, and it can't be changed. Press Publish to go on with it.`
      } else if (now) problem = `Your username is not set: ${reason(e)}`
      else problem = lost ? `reet could not be reached, so ${name} may or may not be your username now. Try again to find out.` : 'You have a username already, but reet could not be reached to show it. Try again.'
      return false
    }
  }
  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (busy) return
    busy = true
    problem = ''
    try {
      if (username || await claim()) await onpublish(on)
    } catch (e) {
      // Only what was done here is said here. The page says the rest, where the person can see what it is about.
      if (!claimed) oncancel()
      else problem = `Your username is ${username} now. ${reason(e)}`
    } finally {
      busy = false
      await tick()
      if (problem) (field ?? button)?.focus()
    }
  }
</script>

<WorkspaceDialog title={`Publish ${name}`} onclose={oncancel} closeDisabled={busy}>
  <form novalidate onsubmit={submit}>
    {#if !username}
      <div class="username">
        <label for={`${id}-name`}>Choose your publishing username</label>
        <!-- readonly, not disabled, so the focus stays in it while the answer is on its way. -->
        <input id={`${id}-name`} bind:value={typed} bind:this={field} readonly={busy} autocomplete="off" autocapitalize="off" spellcheck="false" aria-invalid={!!problem} aria-describedby={problem ? `${id}-problem ${id}-hint` : `${id}-hint`} />
        {#if problem}<p class="bad" role="alert" id={`${id}-problem`}>{problem}</p>{/if}
        <p class="hint" id={`${id}-hint`}>You choose this once. It can't be changed later, so shared install links always lead to you.</p>
      </div>
    {/if}
    <div>
      <p class="hint">Its public address will be</p>
      <code>{location.host}/{username || wanted || 'your-username'}/{name}</code>
    </div>
    <ul>
      <li>Anyone can read and install the instructions{files === null ? ' and the files with them' : files ? ` and ${files}\u00a0${files === 1 ? 'file' : 'files'}` : ''}.</li>
      <li>You can unpublish it at any time.</li>
    </ul>
    <OnMachines {on} {busy} words={on ? 'Install it on machines that follow your library' : 'Leave it off your machines'} alone={on && following === 0 ? 'Publish it, open' : ''} onchange={onanswer} />
    {#if username && problem}<p class="bad" role="alert">{problem}</p>{/if}
    <div class="foot" data-shell-foot>
      <button type="button" class="btn quiet" disabled={busy} onclick={oncancel}>{cancelLabel}</button>
      <button class="btn primary" bind:this={button} aria-disabled={busy} aria-busy={busy}>{busy ? 'Publishing…' : 'Publish'}</button>
    </div>
  </form>
</WorkspaceDialog>

<style>
  form, .username { display: grid; grid-template-columns: minmax(0, 1fr); }
  form { gap: 16px; }
  .username { gap: 6px; }
  label { font-weight: 600; }
  p { margin: 0; font-size: 0.875rem; overflow-wrap: anywhere; }
  .hint { color: var(--muted); }
  .bad { color: var(--bad); }
  code { display: block; margin-top: 6px; padding: 10px 12px; border-radius: 8px; background: var(--bg-sunk); font: 0.875rem/1.5 var(--mono); overflow-wrap: anywhere; }
  ul { display: grid; gap: 6px; margin: 0; padding: 0; list-style: none; }
  li { display: flex; gap: 12px; }
  li::before { content: '·'; color: var(--muted); }
  /* The dialog's body scrolls and has its own padding: the foot's rule runs the full width of both. */
  .foot { position: sticky; bottom: -20px; display: flex; justify-content: space-between; gap: 8px; margin: 0 -20px -20px; padding: 14px 20px; border-top: 1px solid var(--line); background: var(--card); }
</style>
