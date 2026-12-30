## FIGURES-GATE-6: every figure of a delivery is traced to its events (28 December 2026)

Third slice of [stage 6](../stage-6.md) and its ship gate on fixtures. No product code changes.

`TestEveryFigureOfADeliveryIsTracedToItsEvents` (`internal/api/delivery_figures_gate_test.go`) runs one delivery through the
real server and controller, with a stand-in machine and the person's decisions sent through the page's own routes: a
launch that fails and is tried again, a delivery sent back, another accepted, and one agent of two that reports no cost.

- The log must hold exactly those fifteen events. Time, waits and finish are then worked out from their times in the test
  and compared with both places that show them, the pipeline's own figures and the Usage page's.
- The cost says two of four sessions reported one. With the start pruned from the log, the time to finish is absent.
- It fails when a missing time or cost is given as known, when a send-back is not counted and when a retry leaves the wait
  open. Each was tried on an altered copy.

The [supervised backlog](../backlog-trial.md) is written up for the person to run. Nothing in it has been started.

`TestAStartedIssueThatChangedIsSaid` failed on main on 28 December, about one run in twenty under load. It put an outcome
in the store and the server's own worker tried to start it; the start failed, and a finished outcome's issue is rightly no
longer read. The test now stops that worker first. The product was right.
