<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount } from 'svelte'
  import PageHeader from './PageHeader.svelte'
  import { getPublicList, type ListDetail } from './api'
  import CopyButton from './CopyButton.svelte'
  import { copyText } from './clipboard'
  import { installCommand, listInstall } from './install'
  import ListInstall from './ListInstall.svelte'
  import { fmt } from './shelf'

  let { slug }: { slug: string } = $props()

  let detail = $state<ListDetail | null>(null)
  let loading = $state(true)
  let error = $state('')
  let status = $state('')

  // A bookmark reaches as far as the share of members who use the skill; with no one marking use, they all sit flush.
  const reaching = $derived((detail?.skills ?? []).some(skill => skill.useCount > 0 && skill.memberCount > 0))
  const reach = (skill: { useCount: number; memberCount: number }) =>
    reaching ? `${Math.round(34 + (skill.memberCount ? skill.useCount / skill.memberCount : 0) * 62)}%` : 'auto'
  const commands = $derived((detail?.skills ?? []).map(installCommand).filter((x): x is string => Boolean(x)))
  // This page only opens for a list anyone can read, so its address installs whatever the server says it can.
  const install = $derived(detail ? listInstall(`${location.origin}/l/${slug}`, detail.installable ?? 0, detail.skillCount) : null)

  onMount(() => {
    document.title = 'Shared list · reet.sh'
    void (async () => {
      try {
        detail = await getPublicList(slug)
        document.title = `${detail.name} · reet.sh`
      } catch (e) {
        error = e instanceof Error ? e.message : String(e)
      } finally {
        loading = false
      }
    })()
    return () => {
      document.title = 'reet.sh – your whole AI setup, on every machine'
    }
  })

  async function copyAll() {
    if (!commands.length) return
    if (await copyText(commands.join('\n'))) status = `Copied ${commands.length} install ${commands.length === 1 ? 'command' : 'commands'}.`
    else error = 'Could not copy to the clipboard.'
  }
</script>

{#if loading}
  <Skeleton label="Loading the shared list…" shape="rows" count={4} />
{:else if !detail}
  <section class="missing">
<PageHeader group="Shared list" title="That link is not available." lede={error || 'The list may be private, deleted, or link sharing may be turned off.'} />
    <p><a class="back" href="/">Go to reet.sh</a></p>
  </section>
{:else}
  <article class="public">
    <PageHeader group={detail.visibility === 'public' ? 'Public community list' : 'Unlisted read-only list'} title={detail.name} lede={detail.description}>
      {#snippet meta()}{#if detail}<span class="badge">{detail.skillCount} {detail.skillCount === 1 ? 'skill' : 'skills'}</span>{/if}{/snippet}
    </PageHeader>

    <div class="actions">
      <button type="button" class="btn primary" onclick={copyAll} disabled={!commands.length}>Copy all install commands</button>
      <a class="btn" href={detail.visibility === 'public' ? `/lists/${detail.id}` : '/'}>{detail.visibility === 'public' ? 'Open in your account' : 'Open your own library'}</a>
    </div>
    {#if status}<p class="status" role="status">{status}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}

    {#if install}<ListInstall {install} />{/if}

    <p class="privacy">Only the skills and list notes are shown. Member names, emails and personal notes stay private.</p>

    <p class="book-hint">{reaching ? 'Each bookmark sticks out as far as the members use it.' : 'Every skill on the list, in the order it was kept.'}</p>
    <div class="book">
      <div class="pages" aria-hidden="true"></div>
      <ol class="entries">
        {#each detail.skills as skill, i (skill.id)}
          <li class="entry">
            <div class="mark-row">
              <div class="mark" class:lead={i === 0} style:--reach={reach(skill)}>
                <h2>
                  {#if skill.url.startsWith('https://www.skills.sh/')}
                    <a href={skill.url} target="_blank" rel="noopener noreferrer">{skill.name}<span class="vh"> (opens skills.sh)</span></a>
                  {:else if skill.sourceType === 'hosted' && skill.url}
                    <a href={skill.url}>{skill.name}</a>
                  {:else}{skill.name}{/if}
                </h2>
              </div>
              {#if skill.useCount > 0}
                <span class="adoption" title="{skill.useCount} of {skill.memberCount} list members marked this in use">{skill.useCount} of {skill.memberCount} use this</span>
              {/if}
            </div>
            <div class="detail">
              <p class="source"><code>{skill.source}</code>{#if skill.installs > 0}<span>· {fmt(skill.installs)} installs</span>{/if}</p>
              {#if skill.description}<p class="desc">{skill.description}</p>{/if}
              {#if skill.note}<p class="note"><span>List note</span>{skill.note}</p>{/if}
              {#if installCommand(skill)}
                <div class="command"><code>{installCommand(skill)}</code><CopyButton text={installCommand(skill)!} compact /></div>
              {/if}
            </div>
          </li>
        {/each}
      </ol>
    </div>
  </article>
{/if}

<style>
  .public, .missing { margin-top: 0; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 20px; }
  .actions .btn { display: inline-flex; align-items: center; justify-content: center; text-decoration: none; }
  .actions a.btn { color: var(--ink); }
  .status { margin: 12px 0 0; color: var(--good); font-size: 0.88rem; }
  .error { margin: 12px 0 0; color: var(--bad); font-size: 0.88rem; }
  .privacy { margin: 16px 0 0; padding: 12px; border: 1px solid var(--line); border-radius: 8px; background: color-mix(in srgb, var(--bg) 45%, var(--card)); color: var(--muted); font-size: 0.875rem; }
  .back { color: var(--accent-text); font-weight: 600; text-underline-offset: 3px; }

  .book-hint { margin: 24px 0 0; color: var(--muted); font-size: 0.875rem; }
  .book { display: grid; grid-template-columns: 18px minmax(0, 1fr); margin-top: 8px; }
  .pages { border-radius: 4px 0 0 4px; background: repeating-linear-gradient(90deg, var(--line-strong) 0 2px, var(--line) 2px 4px); }
  .entries { list-style: none; margin: 0; padding: 12px 0; display: grid; gap: 28px; min-width: 0; }
  .entry { display: grid; gap: 10px; min-width: 0; }
  .mark-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 8px 16px; }
  .mark { display: flex; align-items: center; width: var(--reach, auto); min-width: min(100%, max-content); max-width: 100%; height: 48px; padding: 0 40px 0 18px; background: var(--ink); color: var(--bg); clip-path: polygon(0 0, 100% 0, calc(100% - 18px) 50%, 100% 100%, 0 100%); }
  .mark.lead { background: var(--accent); color: var(--accent-ink); }
  @media (prefers-reduced-motion: no-preference) { .mark { transition: filter 0.2s; } }
  .mark:hover { filter: brightness(1.12); }
  /* Positioned, so the hidden "(opens skills.sh)" label sits inside the clipped title and cannot widen the page after a long name. */
  .mark h2 { position: relative; margin: 0; min-width: 0; overflow: hidden; font: 600 1.05rem/1.2 var(--sans); white-space: nowrap; text-overflow: ellipsis; }
  /* The whole ribbon's height is the tap target. */
  .mark h2 a { display: block; overflow: hidden; text-overflow: ellipsis; line-height: 48px; color: inherit; text-decoration: none; }
  .mark h2 a:hover { text-decoration: underline; text-underline-offset: 3px; }
  .mark h2 a:focus-visible { outline: 2px solid currentColor; outline-offset: -4px; border-radius: 4px; }
  .detail { display: grid; gap: 8px; padding-left: 18px; min-width: 0; }
  .source { display: flex; flex-wrap: wrap; gap: 8px; margin: 0; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .source code { overflow-wrap: anywhere; }
  .adoption { flex: none; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .desc { margin: 0; color: var(--ink-soft); max-width: 64ch; overflow-wrap: anywhere; font-size: 0.95rem; }
  .note { margin: 0; max-width: 64ch; overflow-wrap: anywhere; padding: 10px 14px; border-radius: 10px; background: var(--card); color: var(--ink); font: 0.95rem/1.5 var(--serif); white-space: pre-wrap; }
  .note span { display: block; margin-bottom: 2px; color: var(--muted); font: 0.875rem var(--sans); }
  .command { display: flex; align-items: flex-start; gap: 8px; max-width: 760px; padding: 10px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg-sunk); }
  .command code { flex: 1; min-width: 0; font-size: 0.875rem; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; }
  @media (max-width: 560px) {
    .mark-row { grid-template-columns: minmax(0, 1fr); }
    .adoption { padding-left: 18px; white-space: normal; }
    .command { flex-direction: column; align-items: stretch; }
    .actions .btn { flex: 1 1 100%; }
    .command :global(.copy) { align-self: flex-start; }
  }
  @media (pointer: coarse) { .btn, .back { min-height: 44px; } }
</style>
