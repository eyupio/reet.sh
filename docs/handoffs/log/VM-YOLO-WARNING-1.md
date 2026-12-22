# VM-YOLO-WARNING-1: Claude Code does not ask about YOLO again in a microVM

## What changed

A terminal session started with YOLO in a microVM no longer stops at Claude Code's own "Bypass Permissions" warning: the
person said yes in reet (the owner's choice, 22 December 2026). `acceptClaudeYolo` in
`internal/terminalhost/claude_signin.go` writes `skipDangerousModePermissionPrompt` to Claude Code's `settings.json`,
only in a VM and only for a start with the YOLO flag (`RunWithHandedEnv`). An ordinary machine still shows the warning.
Chats never showed it.

## Checked

- `TestAYoloSessionInAVMAcceptsClaudeCodesOwnWarning`, which fails without the change.
- Claude Code 2.1.355 in an empty home, as an ordinary user: the warning shows without the setting, and not with it.
- Not run in a real VM.

## Open

- The setting stays in that VM, for its later sessions too.
