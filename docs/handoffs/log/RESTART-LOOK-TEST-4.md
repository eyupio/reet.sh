## RESTART-LOOK-TEST-4: the restart test of DELIVERY-CHECKS-4 no longer waits for the 10 second loop (29 December 2026)

The image workflow of `50aad79b` (#1455) stopped on `TestADeliveryThatArrivedBeforeARestartIsStillDecided`. The product was
right and the test was not: Gaffer needs two looks to accept there, and the controller's loop looks at its start and every
10 seconds. When the restart came within `checksEvery` (10 ms in tests) of the arrival, the look at the start was not due, so
the second look came at 20 seconds and the test gives up at 15.

The test now saves a fresh arrival, so that case happens every time, and wakes the loop instead of waiting for it. No limit was
lengthened. As it was, it failed 3 of 3 with a fresh arrival; now it passes 20 of 20 under `-race`, and it still fails when the
loop does not look at undecided deliveries. Tests only: no product or microVM code changed.
