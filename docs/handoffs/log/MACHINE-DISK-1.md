# MACHINE-DISK-1: read-only disk pressure

Machines separates connector home, connector Reet data and known active and saved project paths, combining locations on
the same filesystem. Controller data is shown separately to administrators and owners. Reads are local directory metadata,
never contents, imports or deletes. Containers describe their own view, not host quotas; devices without inode counters
report those as unavailable. For the machine rows only readable filesystems are listed; a missing directory is never
mistaken for the filesystem of its parent. The existing Desk meter remains home-only; a separate link points to Machines
when fresh pressure exists anywhere on that machine.

Project and worktree targets are picked for that account and machine in the negotiated private handshake, up to twelve
directories with active work first. The target set refreshes on a private probe roughly every two minutes; readings update at the normal health cadence. If local terminal permission is off or the machine is locked, the
agent only samples home and its own Reet data. Old peers keep the previous health report. This is not a recursive disk
inventory and does not measure Docker data unless it shares a measured filesystem. Unix device IDs, or Windows mounted
volumes where available, are used to group observations. The controller reports the data directory's filesystem.

Low space starts at 10% free, critical at 2%, in either bytes or supported inodes. Filesystems at least 4 GiB also warn
at 2 GiB available and go critical at 512 MiB available. Exit thresholds are higher to avoid flapping. Reet stores
the highest alert level in each episode so reconnects and controller restarts don't repeat it. Notices are in-app
and follow the Machines notification preference. Pausing or resuming a machine takes effect for disk notices on the next
report without reconnecting. Missing or stale input is not a recovery. Growth uses observed changes
over a 15-minute baseline, resets on gaps or a capacity change, and does not predict time to full.

Next slice, separately: show which known Reet-owned locations contribute to pressure; preview cleanup candidates.
Do not offer a general prune or automatically delete worktrees, volumes, backups or agent history.
