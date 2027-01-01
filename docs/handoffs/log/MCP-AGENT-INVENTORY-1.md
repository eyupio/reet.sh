## MCP-AGENT-INVENTORY-1: read machine choices and plan windows over MCP (1 January 2027)

The hosted tool and JSON control API use the same management check. A machine read lists capabilities, preferences and safe plan fields. An agent read pages actual machine models separately from favourites. The controller uses the existing machine caches and ordinary reads. No forced refresh or session start.

Check with TestMCPMachineInventory, TestInventoryBalanceByProvider and the MCP package tests. A client caching an older tool list needs to rediscover it. Factory eligibility stays in reet_list_crew_options.
