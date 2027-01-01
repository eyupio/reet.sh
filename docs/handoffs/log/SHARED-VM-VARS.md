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
