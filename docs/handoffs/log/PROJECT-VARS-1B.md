## PROJECT-VARS-1B: a test of a lost answer no longer races a clock (31 December 2026)

Why. `TestASaveIsOwedARemovalUntilItIsKnown` failed in `verify (api-1)` on `main` after #1479 ("the machine did not save
it"). To lose an answer, the test gave the whole save 100 ms. A save first has the machine delete old values and writes to
the database, and on a slow runner that used up the time before the value was sent. reet answered as it should.

What changed. The test's machine now saves the value and says it does not know whether it did, which reet treats as an
answer that never came. No product code changed.

Checked. With 150 ms added before the value is sent, the old tests fail with the same message every time and the new ones
pass. The delay was then taken out.
