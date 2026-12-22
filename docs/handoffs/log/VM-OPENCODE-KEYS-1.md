## VM-OPENCODE-KEYS-1: OpenCode in a VM gets the machine's keys and models (22 December 2026)

**Why:** on a real machine an OpenCode chat in a new fenced VM, on `ollama-cloud/deepseek-v4.1-flash:1214`, was refused
with "The agent did not use the chosen model ... (it started on opencode/big-pickle instead)".

- **The model.** The start screen lists the machine's models. The VM's OpenCode (1.19.5) knows only those it was built
  with, and reet starts it with `OPENCODE_DISABLE_MODELS_FETCH`. A start now hands the guest, for each provider whose key
  it hands, the models in the machine's `~/.cache/opencode/models.json`, as `REET_OPENCODE_MODELS_<PROVIDER>` (gzip,
  base64). A value may hold 8192 bytes, so a long list keeps its newest models. `take-signins` writes them to
  `/etc/opencode/opencode.json`, which OpenCode adds to its own; anything else in that file stays. The whole definition
  is needed: with only a name, OpenCode offers no thinking levels.
- **The key.** VMs were handed no Ollama key. `agentaccounts.OpenCodeProviders` lists eight providers; `signin set` and
  `setup` offer the machine's own key, `status` says which are missing, and each has a default route in the fence.
- **The refusal.** With no key OpenCode still opens the chat, and the first reply is "Unauthorized". In a VM,
  `unsignedOpenCode` refuses the start and names the command.

**Checked:** the real `opencode-ai@1.19.5` through `acpagent.Start`: before, the same refusal; with the handed models
written to `/etc/opencode`, it starts on that model with effort `high`; with no key, "Unauthorized". It takes all nine
provider ids' definitions together. `go vet` (Linux and darwin) and the tests of the four packages touched.

**Not checked:** a real KVM host, and a reply from a real provider through the fence.

**Not done:** a key changed on the machine is not read again at each start, as gh's is; browser sign-ins (xAI, Copilot)
are not handed; an OpenCode terminal session in a VM without a key is not refused; Anthropic and OpenAI keys kept by
OpenCode are not offered, as Claude Code and Codex use the same names. An older template ignores the models.
