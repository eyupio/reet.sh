## SHARED-VM-VARS: one list of variables for all an account’s microVMs (1 January 2027)

Manage projects has an account-wide editor. It uses the same browser and writer checks, name restrictions and site rules
as project variables. These values need to reach machines enrolled later, so the controller stores them encrypted with
the instance key. The encrypted data includes the owner, name and destination policy. Per-project values stay on their
machines. Name lists and change events never include the plaintext value.

Each VM host negotiates shared-vm-vars-v1. The controller reconciles its copy on change, connection and before requesting
a VM boot. The machine reads defaults from its own enrolment’s private variable file and removes overrides before building
proxy routes. Kept disks remember project names separately, so a local restart picks up current defaults. Local starts
while disconnected use the last delivered values. A running guest can retain old values until stopped.

Checked with test machines, a simulated guest and Chromium at phone and desktop widths. A live KVM fleet and backup
restore with a different instance key were not exercised.

Review follow-up. Migration now recognises a shared scope by the exact host ID, so a controller restart keeps
delivered copies and their running guests' credentials intact. Restore clears unreadable shared values and
queues their removal from hosts in the same transaction. The owner must re-enter each cleared value.
The store regression reproduced both problems and passed after the fix using a simulated unreadable secret.

Integration with #1489 keeps the menu positioning action on the projects panel. With the extra shared section,
scrolling to the last menu item clipped its edge in Chromium. A scroll margin keeps the item inside the menu.
Both the Manage projects menu check and the shared editor check passed at desktop and phone widths.
