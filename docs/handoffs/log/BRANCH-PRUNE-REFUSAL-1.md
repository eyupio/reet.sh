## BRANCH-PRUNE-REFUSAL-1: a branch plan and a prune read a machine's refusal in one place (1 January 2027)

Why. `BranchPrunePlan` and `PruneBranches` in `internal/terminalbroker/branch_prune.go` each turned the reason in the
machine's answer into an error with the same switch. A reason added to one and missed in the other would be reported
differently at the two steps of one action.

What changed. Both call `branchPruneRefusal`. The reasons, the errors and their order are the same.

Checked. `go vet` and the branch tests of `internal/terminalbroker` with the race detector. They reach every outcome but
one of the shared function. The whole suite is left to CI.

Left. Nothing. The listing in `browse.go` has errors of its own and keeps its own switch.
