<script lang="ts">
  export type IconName = 'chevron' | 'plus' | 'refresh' | 'arrow-right' | 'x' | 'more' | 'terminal' | 'agent' | 'search' | 'sliders' | 'filter'
  let { name, size = 16 }: { name: IconName; size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  {#if name === 'more'}
    <circle cx="5" cy="12" r="1"></circle><circle cx="12" cy="12" r="1"></circle><circle cx="19" cy="12" r="1"></circle>
  {:else if name === 'chevron'}
    <path d="m6 9 6 6 6-6"></path>
  {:else if name === 'plus'}
    <path d="M12 5v14M5 12h14"></path>
  {:else if name === 'refresh'}
    <path d="M20 12a8 8 0 1 1-2.34-5.66M20 4v5h-5"></path>
  {:else if name === 'arrow-right'}
    <path d="M4 12h16m-6-6 6 6-6 6"></path>
  {:else if name === 'terminal'}
    <path d="m5 7 5 5-5 5M12.5 17H19"></path>
  {:else if name === 'agent'}
    <rect x="5" y="8.5" width="14" height="11" rx="2.5"></rect><path d="M12 4.5v4M9.5 13v2M14.5 13v2"></path>
  {:else if name === 'search'}
    <circle cx="11" cy="11" r="7"></circle><path d="m20 20-3.5-3.5"></path>
  {:else if name === 'sliders'}
    <path d="M4 7h9M19 7h1M4 17h1M11 17h9"></path><circle cx="16" cy="7" r="2.5"></circle><circle cx="8" cy="17" r="2.5"></circle>
  {:else if name === 'filter'}
    <path d="M4 7h16M7 12h10M10 17h4"></path>
  {:else}
    <path d="M6 6l12 12M18 6 6 18"></path>
  {/if}
</svg>
