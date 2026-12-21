# VM-YOLO-CARRY-1: a YOLO yes carries into the new microVM it was given for

## What changed

Starting in a new microVM with YOLO chosen asks for the YOLO yes before the VM is made, and the question names "a new
reet microVM on HOST" (or "the new reet microVM of each project" for several). That yes is then kept for the start in
the VM, so the person is not told to choose YOLO again. It is still dropped when the VM's own YOLO setting refuses
it: the dialog then says "The microVM is ready, but YOLO cannot be used there: <why>. Start to be asked." and
selects Ask me.

Code: `start` and `startInVM` in `web/src/lib/launch/LaunchBar.svelte`; the restore after a VM and the YoloDialog
machine name in `web/src/lib/StartAgentDialog.svelte`. Test: `web/tests/vm-start.e2e.mjs` (carried, and refused).

## Open

- Nothing.
