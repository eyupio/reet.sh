## INSPECTOR-VM-1: a pipeline's microVM whose project is gone is a failure, not a ready VM (18 December 2026)

Why. `pipelineVMs.Make` (`internal/api/gaffer_pipeline_vms.go`) threw away the second result of `resumable` when its
clone ended. If the VM or its temporary project could no longer be found, it returned an empty VM with no error, and the
caller marked that "ready" and went on to start a session on a machine with no name. No plan file: one change.

What changed. `Make` now returns "The microVM was made, but its project is gone." when `resumable` finds nothing, so the
pipeline is marked failed with that sentence. Test: `TestAPipelineVMWhoseProjectWentIsNotReady`, seen to fail first
(it got an empty VM and no error).

Not done. The poll loop in `Make` also waits until its context ends if the clone job is forgotten (`cloneKept`); not
reachable at the current poll interval, so left alone.
