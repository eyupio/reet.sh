## VM-OPENCODE-FIXES-1: five faults a review found in OpenCode's keys and models in a VM (23 December 2026)

**Why:** a review of VM-OPENCODE-KEYS-1 ran the reviewed OpenCode 1.19.5 binary, offline, on what reet hands a VM.

- **Gemini on OpenCode's own key.** OpenCode sends `OPENCODE_API_KEY` in `X-Goog-Api-Key` for Google's models (15 of
  them today, such as `opencode/gemini-3.1-pro`). The default route named only the host, so the proxy refused each
  request. The route now names the header.
- **`experimental` is left out of the models handed.** In OpenCode's list it is an object (`{"modes": ...}`); in its
  settings it must be a boolean, and OpenCode does not start for any provider on settings that fail. None of the nine
  provider ids reet hands has one today; 161 models of 20 others do.
- **A key in OpenCode's settings counts.** `unsignedOpenCode` refused a chat whose key is in `opencode.json`
  (`options.apiKey`), which OpenCode uses. Any `"apiKey"` in its user or machine settings now lets the chat start: the
  files may hold comments, so which provider it is for is not read.
- **Models already in `/etc/opencode/opencode.json` stay.** They were replaced by those handed. What the file says of a
  model comes before what is handed.
- **One "is this a VM".** `terminalagent` had its own copy of `terminalhost.InVM`, which `LeaveGuestPathsForTest` did
  not reach, so its tests run in a VM would have seen one.

**Checked:** each new test failed first. The real 1.19.5, offline: which header each kind of model's key goes in; that
it starts on the settings the new code writes from today's list with an object `experimental` put in, and not on those
the old code writes. The tests of the packages touched.

**Not checked:** a real KVM host, and a reply from a real provider through the fence.

**Not done:** a kept VM's settings file already holds the models handed at an earlier start, and those now come first,
so a later correction to one of them does not reach that VM. New models still do. A provider with its own `baseURL`
and no key is still refused.
