## DELIVERY-BUSY-1: waiting for a machine that is busy reading GitHub (2026-12-11)

Why. On the live instance a pipeline waited in delivery review with every criterion unverified and **Accept delivery**
off, saying the machine could not read the folder. The folder was a readable worktree whose commit was the one the
verify evidence named. Reproduced: the session list reads GitHub in the background, the machine allows one GitHub
inspect at a time, and a request that arrives while one runs is answered `busy` at once. A delivery review asks for the
same GitHub view, so a background pull read made the review read a `busy` answer as an unreadable folder, which held
the decision off until the person pressed **Look again** after the other read ended.

What changed.

- `readDeliveryHead` (`internal/gaffer/outcome_delivery.go`) asks a machine that answers `busy` again after
  `deliveryBusyWait` (200 ms), until `deliveryReadWait` runs out, instead of the first `busy` making the commit
  `unreachable`. This covers the review read, a decision's re-read before the write, and the merge check, since all
  three read the head through it.

Tests. `TestADeliveryReadAsksAgainWhileTheMachineIsBusy`: the fake machine answers `busy` twice and then reports the
commit; the review ends verified after three asks.

Not done. `timed_out` is still not retried: it means the read itself ran over its deadline, not that another read held
the slot. The session list's background GitHub reads are unchanged, so they still answer `busy` for each other.
