<script lang="ts">
  import ToolChoice from '../ToolChoice.svelte'
  import ToolMenu from '../ToolMenu.svelte'
  import { SORT_ORDERS, type UsageColumn, type UsageSort } from '../usage'

  // The same sorting where the table is cards and has no headers to press.
  let { columns, sort = $bindable() }: { columns: UsageColumn[]; sort: UsageSort } = $props()
  const kind = $derived(columns.find(column => column.key === sort.key)?.kind ?? 'number')
  const first = (key: string) => columns.find(column => column.key === key)?.kind !== 'text'
</script>

<ToolMenu label="Sort">
  <ToolChoice label="Sort by" options={columns.map(column => [column.key, column.label] as const)} bind:value={() => sort.key, key => (sort = { key, desc: first(key) })} />
  <ToolChoice label="Order" options={[['first', SORT_ORDERS[kind].first], ['other', SORT_ORDERS[kind].other]]}
    bind:value={() => sort.desc === (kind !== 'text') ? 'first' : 'other', value => (sort = { ...sort, desc: (value === 'first') === (kind !== 'text') })} />
</ToolMenu>
