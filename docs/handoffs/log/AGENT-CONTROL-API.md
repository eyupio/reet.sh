## AGENT-CONTROL-API

The HTTP catalogue and calls under /mcp/v1/tools share the hosted bearer check, filtered tool list, input schemas
and dispatcher. Session starts, worker grants and Factory switches retain their existing checks.
The factory-controller and factory-contract skills describe the wire format and discovery sequence.

reet_list_crew_options accepts a machine id or project id. Management connections see preferences and a summary
of the machine's last plan readings using Factory's planLeft. No provider sign-in details are returned.
The readings are advisory and can change between discovery and launch.

Check with the control API, crew options and built-in skill tests in internal/api, the balance tests in
internal/gaffer, npm test in mcp and the factory-controller browser suite in web.
