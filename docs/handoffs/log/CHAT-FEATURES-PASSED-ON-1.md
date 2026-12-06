## CHAT-FEATURES-PASSED-ON-1: the connector now passes the four chat features on to the terminal dispatcher (5 December 2026)

Why. The controller advertises `acp-tool-details-v1`, `acp-model-catalogue-v1`, `acp-usage-v1` and `acp-background-v1`,
and the dispatcher (`internal/terminalagent/conn.go`) reads all four. The connector never negotiated them, so
`terminalFeatures` never built them into the list the dispatcher sees and each was dead: tool rows had no command, path
or diff, token usage and context left were missing, model lists were cut short and background work was not counted.

What changed.

- `AgentConfig` (`internal/agenthealth/agent.go`) has four new unexported fields, `acpToolDetails`, `acpModelCatalogue`,
  `acpUsage` and `acpBackground`.
- `negotiateFeatures` sets each from the controller's advertisement and `terminalFeatures` appends each name when set.
  No protocol change and no `Supports...` helpers.

Checked.

- `TestEveryFeatureTheDispatcherReadsIsPassedOn` reads every `terminalproto.*Feature` the dispatcher's non-test files
  use and fails if `terminalFeatures` does not carry it. It failed naming exactly the four, and passes.
- `TestTheFourChatFeaturesFollowTheControllerAdvertisement` fails without the change and passes: each of the four is
  passed on when advertised and none when the advertisement is empty.

Not checked.

- Not tried against a live controller and chat. An older controller that does not advertise the four still gets none of
  them, and each machine needs the new reet before its chats change.
