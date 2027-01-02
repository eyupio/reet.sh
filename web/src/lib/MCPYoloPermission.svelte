<script lang="ts">
  import type { MCPYoloPermission } from './api'
  let { value = $bindable(), label }: { value: MCPYoloPermission; label: string } = $props()
</script>

<div class="permission">
  <label>YOLO access
    <select aria-label={label} bind:value>
      <option value="off">Off</option>
      <option value="ask">Ask in chat</option>
      <option value="allow">Allow for sessions this client starts</option>
      <option value="full">Full control (Factory and sessions)</option>
    </select>
  </label>
  {#if value === 'off'}
    <p>This client cannot turn on YOLO.</p>
  {:else if value === 'full'}
    <p><strong>Only choose this for a trusted client.</strong> It can read, message, stop and close your agent chats, control Factory workers, choose agents, approve commands and merges, and decide deliveries without asking again. This includes chats you started yourself.</p>
    <p>New MCP outcomes and chats from this client default to YOLO across stages and retries. Commands and file changes can run unattended and sandboxing may be disabled. Account, project and machine YOLO rules still apply.</p>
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
  select { min-width:0; width:100%; min-height:44px; }
  p { margin:0; font-size:14px; line-height:1.5; color:var(--muted); }
</style>
