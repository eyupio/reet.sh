// What YOLO means in words, per agent. Most agents get "yes" to every permission request. Codex asks the person in its read-only and
// workspace-write modes; in "Let Codex decide" its own reviewer decides and a card it still raises is left to the person (the connector
// does not answer it), so the same promise would be false there. No imports: the test transpiles this file alone.

/**
 * True when a Codex descriptor lists modes but not workspace-write: reet on that machine predates the 2.x modes, so its adapter may be 1.x,
 * where read-only lets Codex edit the workspace without asking and asks only before it leaves the sandbox. The browser cannot tell which
 * adapter runs there, so for such a machine it promises only that: nothing it would say about 2.x's read-only holds on 1.x.
 * An empty or missing list is not this: the machine has told the browser nothing (offline, capabilities not loaded), so the caller shows
 * neither the 1.x nor the 2.x sentence, which would each be wrong on the other adapter.
 */
export function codexModesPredate2x(modes: readonly string[] | undefined): boolean {
  return !!modes?.length && !modes.includes('workspace-write')
}

/** The chat sentence in the YOLO confirmation. */
export function yoloChatSentence(machine: string, tool: string): string {
  if (tool === 'codex') {
    return `The agent will not wait for you where it asks. Wherever Codex asks you, reet says yes, this once, to each request it makes on ${machine}, including running commands and changing files. In “Let Codex decide”, Codex’s own reviewer decides and a request it still raises is left to you.`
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

/** The mode line with YOLO on, or null when the ordinary wording is right. `name` is the agent's display name; `legacy` is codexModesPredate2x. */
export function yoloModeMeaning(mode: string, name: string, legacy = false): string | null {
  if (name !== 'Codex') return null
  if (mode === 'read-only' && legacy) return `${name} runs commands inside its sandbox. YOLO is on for this chat, so when it asks to leave the sandbox you are not asked.`
  if (mode === 'read-only') return `${name} is read only and asks before it changes a file. YOLO is on for this chat, so you are not asked.`
  if (mode === 'workspace-write') return `${name} changes files in this folder on its own. YOLO is on for this chat, so when it asks to write outside the folder or use the network you are not asked.`
  if (mode === 'agent') return `${name} decides for itself what needs your approval. YOLO is on, but it does not answer there: a request ${name} still raises is left to you.`
  return null
}

/**
 * The start form's one line about approvals, true for the choice made. `name` is the agent's display name, `modes` the modes its chat
 * descriptor lists on that machine.
 */
export function approvalsLine(tool: string, name: string, chat: boolean, yolo: boolean, modes?: readonly string[]): string {
  if (!tool) return ''
  if (yolo) {
    if (tool !== 'codex') return `${name} edits files and runs commands without asking you.`
    return chat ? 'reet says yes wherever Codex asks you. In “Let Codex decide”, a request Codex still raises is left to you.'
      : 'Codex edits files and runs commands without asking you, and its sandbox is off.'
  }
  if (!chat) return `${name}'s own prompts apply.`
  if (tool === 'cline') return 'Cline asks before it reads a file, edits one or runs a command.'
  if (tool === 'antigravity') return `${name} follows its configured permission rules. Approval requests appear in the chat.`
  if (tool !== 'codex') return `${name} asks before it edits a file or runs a command.`
  if (!modes?.length) return 'Codex asks you according to its approvals mode, and in the mode where it decides for itself it may not ask at all.'
  return codexModesPredate2x(modes)
    ? 'Codex starts in the mode where it runs commands inside its sandbox and asks before one leaves it. You can switch it to let Codex decide for itself, in which case you may not be asked.'
    : 'Codex starts read only and asks before it changes a file. You can switch it to change files in the folder without asking, or to let Codex decide for itself, in which case you may not be asked.'
}
