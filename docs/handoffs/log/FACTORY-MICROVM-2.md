## FACTORY-MICROVM-2: plan for one reet microVM for each Factory pipeline (2026-12-16)

Why. #1214 gives a Factory outcome one VM shared by all its pipelines, made by the browser. The design wants one VM for
each pipeline, made when its first stage starts. That is a controller change: twelve reads of the outcome's machine,
project and folder in `internal/gaffer`, a VM made from the runner, a place count at approval, and the clean-up learning
that a pipeline's project is in use.

What changed. Only `docs/superpowers/plans/2026-12-16-factory-microvm-per-pipeline.md`. No code.

Open decisions, in the plan: when the VM is made (first stage, as planned, or all at approval), whether #1214's shared
VM stays as a second choice, and that Try again after a destroyed VM is not yet the spec's "clone the pushed branch".

Not checked: any of the plan's code. The place count and `GH_TOKEN` checks read `vmHost` from the machine's report,
which no test of this plan has seen from a real host.
