# MACHINE-SKILLS-2-RECOVERY: recover one saved skill on another computer

An account writer can download the exact current archived revision from the skill's History. The read-only download
does not activate the skill, talk to the source machine, or change any machine policy. The copy contains only that
skill's saved files, content digest and limited recovery metadata. Source machine and excluded paths are included when
the controller still has evidence; absent metadata is not inferred. It is a private, unencrypted download, not an
automatic backup policy or an agent installation.

On Linux or macOS, `reet recover-skill --file COPY --to NEW-ABSOLUTE-FOLDER` shows the computer, target,
saved revision, timestamp and exact files without writing. `--confirm` binds the reviewed copy and destination.
The destination must be new and its parent must already exist. Files are staged and verified in a private folder;
the exclusive rename is anchored to the open parent and fails closed on unsupported filesystems. No overwrite, agent
execution, management marker, network request or change to shared-set membership is part of recovery.

Tests cover two isolated homes (source removed after download creation), matching bytes and executable bits, exclusions,
edited archives, wrong preview target, existing paths and account isolation. Browser verification uses fixture machines
and emulated phone and desktop. Physical hosts, macOS runtime and real handset remain separate follow-up verification.

Next: run capture and restore with two disposable connected machines plus a phone, leaving the source offline before
download. Then continue [the plan](MACHINE-SKILLS-1.md) with explicit machine policy and reviewed first sync; do not
quietly migrate existing enrolments.

The Image workflow also exposed a Factory handover test that pointed at a nonexistent session. The outcome
supervisor is expected to clear the controller wait when that happens. The fixture now records a running structured
session and its transcript before linking it to the pipeline. Handover assertions and runtime behaviour are unchanged.
