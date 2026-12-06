// What YOLO means in words, per agent. Most agents get "yes" to every permission request. Codex asks the person in "Read only: asks
// before every change" and "Ask before leaving the folder"; in "Let Codex decide" its own reviewer decides and a card it still raises
// is left to the person (the connector does not answer it), so the same promise would be false there. No imports: the test transpiles this file alone.

/** The chat sentence in the YOLO confirmation. */
export function yoloChatSentence(machine: string, tool: string): string {
  if (tool === 'codex') {
    return `The agent will not wait for you where it asks. In “Read only: asks before every change” and “Ask before leaving the folder”, reet says yes, this once, to each request it makes on ${machine}, including running commands and changing files. In “Let Codex decide”, Codex’s own reviewer decides and a request it still raises is left to you.`
  }
  return `The agent will not wait for you. reet says yes, this once, to every permission request it makes on ${machine}, including running commands and changing files.`
}

/** The terminal sentence in the YOLO confirmation: the agent's own skip-the-prompts option. Codex's also removes its sandbox. */
export function yoloTerminalSentence(machine: string, name: string, tool: string): string {
  const base = `The agent will not ask before running commands and changing files on ${machine}. reet passes ${name}'s own skip-the-prompts option and records the launch.`
  return tool === 'codex' ? `${base} For Codex that includes turning its sandbox off, so commands can reach any file and the network on ${machine}.` : base
}

/** The warning in the switch-to-terminal confirmation for a Codex chat that is on YOLO: the terminal's YOLO also removes the sandbox. */
export function yoloSandboxOffNotice(machine: string): string {
  return `This chat is on YOLO. In the Codex terminal, YOLO also turns Codex’s sandbox off, so commands can reach any file and the network on ${machine}, and Codex will not ask first, including where it would have in “Let Codex decide”.`
}

/** The tooltip of the YOLO button in a live chat's session controls. */
export function yoloSwitchTitle(tool: string): string {
  return tool === 'codex' ? 'Answer approvals when Codex asks (not in “Let Codex decide”)' : 'Answer every approval for this session'
}

/** The mode line with YOLO on, or null when the ordinary wording is right. `name` is the agent's display name. */
export function yoloModeMeaning(mode: string, name: string): string | null {
  if (name !== 'Codex') return null
  if (mode === 'read-only') return `${name} is read only and asks before it changes a file. YOLO is on for this chat, so you are not asked.`
  if (mode === 'workspace-write') return `${name} changes files in this folder on its own. YOLO is on for this chat, so when it asks to write outside the folder or use the network you are not asked.`
  if (mode === 'agent') return `${name} decides for itself what needs your approval. YOLO is on, but it does not answer there: a request ${name} still raises is left to you.`
  return null
}
