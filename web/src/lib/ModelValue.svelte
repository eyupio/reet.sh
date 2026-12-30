<script lang="ts">
  // What a model button shows: the chosen model's name, with its id quietly beside it when the name does not say it
  // (`modelNamed`). A long id is cut short, or left out where there is no room for enough of it to read, and is whole under the pointer.
  let { name, id = '' }: { name: string; id?: string } = $props()
</script>

<span class="value" class:one={!!id} title={id || undefined}><span>{name}</span>{#if id}{' '}<small>{id}</small>{/if}</span>

<style>
  .value { display: flex; align-items: baseline; gap: 0 8px; min-width: 0; line-height: 1.35; }
  .value > span { min-width: 0; max-width: 100%; overflow: hidden; overflow-wrap: anywhere; text-overflow: ellipsis; }
  /* One line: an id with no room wraps out of sight. */
  .one { flex: 1; flex-wrap: wrap; height: 1.35em; overflow: hidden; white-space: nowrap; }
  small { flex: 1 1 7rem; min-width: 0; overflow: hidden; color: var(--muted); font-size: 14px; line-height: inherit; text-overflow: ellipsis; }
</style>
