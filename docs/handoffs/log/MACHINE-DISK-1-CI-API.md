# MACHINE-DISK-1-CI-API: give the pipeline-stage test a running session

The image workflow's API shard failed in
`TestMCPSetPipelineStageInHandTakesItForTheNextStartOnly`. Its outcome
claimed to follow an invented session ID. The outcome supervisor can
correctly mark that pipeline unfollowed and update its timestamp before
the MCP command checks the timestamp the caller read.

The fixture now records a running terminal session on the same machine,
and uses its ID on both the pipeline and its current stage. The test
still checks that the next launch changes and the running session does
not. No stale-read guard, supervisor code, or CI setting changed.
