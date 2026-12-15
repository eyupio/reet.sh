- **A guided set-up for sessions in VMs**: `reet agent vm setup`, run on a machine, asks about each step in turn: it
  checks the machine, turns VMs on, builds the template with Claude Code and asks which sign-ins each VM is handed.
  Installing reet with `--terminal`, `reet agent enroll` and `reet agent terminal setup` ask once whether to run it,
  in a terminal only, with no as the default; an install handed its code in `REET_ENROL_CODE` is told how and not
  asked. `reet agent vm on`, `prepare` and `status` now end with what is left
  to do, and a mistyped command such as `reet agent vm prep` gets its correction. On **Machines**, a machine with VMs
  off says **VMs off** with **How to turn on**. The steps are in [Sessions in reet microVMs](docs/reet-microvms.md).
