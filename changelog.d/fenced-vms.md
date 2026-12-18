- **Fenced VMs**: a machine's owner can fence its VMs with `reet agent vm fence on` (or the new last step of
  `reet agent vm setup`). A fenced VM has no network device, holds only stand-in keys, and reaches only the hosts the
  machine allows, through a proxy on the machine that swaps in the real key where one is routed, and only where a
  sign-in goes: the `Authorization` and `X-Api-Key` headers, or a header or query parameter the route names
  (`--to 'api.example.com?header=X-Token'`). A stand-in anywhere else in a request is refused. `reet agent vm allow`
  and `reet agent vm signin set NAME --to HOST` set the rules, and `reet agent vm start NAME --unfenced-once` pushes the
  work of a VM made from a template from before fencing. `fence on` makes a new template when the current one cannot
  run fenced. A fenced VM needs its controller on `https`, reaches it even on a private address, and `reet agent vm
  status` lists the relays from the controller it uses (at most 8). In a fenced VM `sudo` keeps the proxy settings
  and apt uses the proxy, so `sudo apt-get install` works, and the base list now covers Ubuntu's archive and cargo's
  index. A kept VM is handed the same stand-in keys each time it starts, so a login it saved still works after a
  restart.
  A Claude subscription token (`CLAUDE_CODE_OAUTH_TOKEN`) is routed to `api.anthropic.com` by default, like an API key.
