/** What to paste into each common MCP client, from the one endpoint the account is given. */
export type MCPClient = { id: string; label: string; where: string; config: (endpoint: string) => string }

const json = (servers: string, name: string, body: string): string => `{\n  "${servers}": {\n    "${name}": ${body}\n  }\n}`

export const mcpClients: MCPClient[] = [
  {
    id: 'claude-code',
    label: 'Claude Code',
    where: 'Run this in a terminal. Add --scope user to make it available in every project.',
    config: (endpoint) => `claude mcp add --transport http reet ${endpoint}`,
  },
  {
    id: 'claude-desktop',
    label: 'Claude Desktop',
    where: 'Open Settings, Developer, Edit Config, then add this to claude_desktop_config.json and restart Claude.',
    config: (endpoint) => json('mcpServers', 'reet', `{\n      "command": "npx",\n      "args": ["-y", "mcp-remote", "${endpoint}"]\n    }`),
  },
  {
    id: 'cursor',
    label: 'Cursor',
    where: 'Add this to ~/.cursor/mcp.json for every project, or .cursor/mcp.json in one project.',
    config: (endpoint) => json('mcpServers', 'reet', `{\n      "url": "${endpoint}"\n    }`),
  },
  {
    id: 'vscode',
    label: 'VS Code',
    where: 'Add this to .vscode/mcp.json in the project, then start the reet server from the MCP panel.',
    config: (endpoint) => json('servers', 'reet', `{\n      "type": "http",\n      "url": "${endpoint}"\n    }`),
  },
  {
    id: 'generic-json',
    label: 'Generic JSON',
    where: 'Use this shape in any client that reads an mcpServers object.',
    config: (endpoint) => json('mcpServers', 'reet', `{\n      "type": "http",\n      "url": "${endpoint}"\n    }`),
  },
]
