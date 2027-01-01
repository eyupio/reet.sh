<script lang="ts">
  import type { MCPYoloPermission } from './api'
  let { value = $bindable(), label }: { value: MCPYoloPermission; label: string } = $props()
</script>

<div class="permission">
  <label>YOLO for agent sessions
    <select aria-label={label} bind:value>
      <option value="off">Off</option>
      <option value="ask">Ask in chat</option>
      <option value="allow">Allow</option>
    </select>
  </label>
  {#if value === 'off'}
    <p>This client cannot turn on YOLO.</p>
  {:else}
    {#if value === 'ask'}
      <p>You trust this client to ask you in its chat before enabling YOLO and report your answer. Reet cannot verify that conversation.</p>
    {:else}
      <p>This client can enable YOLO without asking you again.</p>
    {/if}
    <p>Only for sessions this client starts. YOLO automatically approves tool calls, including commands and file changes, and can disable sandboxing. Account, project and machine rules still apply.</p>
  {/if}
  <p>Changing this permission leaves running sessions in their current mode.</p>
</div>

<style>
  .permission { display:grid; gap:6px; min-width:0; }
  label { display:grid; gap:6px; font-weight:600; }
  select { width:100%; min-height:44px; }
  p { margin:0; font-size:14px; line-height:1.5; color:var(--muted); }
</style>
