## DELIVERY-FIGURES-6A: the MCP decision test's stand-in machine fits again (28 December 2026)

#1424 gave `OutcomeWorkState` the pull request's number, and merged seconds before #1421, whose test has a stand-in machine
without it. Each passed alone. Together, `TestFactoryMCPDeliveryDecisionIsOfTheReviewAsItWasRead` failed on `main`: the
stand-in no longer fitted `DeliveryInspector`, so the machine read as one that cannot be reached.

The stand-in takes the number now, and a line beside it makes the next such change fail when the tests are built. Tests only.
