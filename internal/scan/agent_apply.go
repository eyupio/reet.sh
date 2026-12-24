package scan

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

const agentApplyUsage = "reet agent allow-apply on|off|status [--config PATH]"

// parseAgentApply takes the on|off|status word from the front of the
// allow-apply arguments so the rest can be parsed as ordinary flags.
func parseAgentApply(args []string, out io.Writer) (string, []string, error) {
	for _, arg := range args {
		help := arg == "-h" || arg == "--help" || arg == "-help"
		if help {
			fmt.Fprintln(out, agentApplyUsage+"\nAllow or refuse reet changing this enrolled machine's skills (off by default).\nWhen it is on and this machine is set to Follow library, on its Skills tab in Machines, Active skills are installed, and Archived and Deleted ones are removed, with a backup. Scans work either way. A running agent picks up the change on its next poll.")
			return "", nil, flag.ErrHelp
		}
	}
	valid := len(args) > 0 && (args[0] == "on" || args[0] == "off" || args[0] == "status")
	if !valid {
		return "", nil, errors.New("usage: " + agentApplyUsage)
	}
	return args[0], args, nil
}

// runAgentAllowApply flips the machine's local opt-in. It is deliberately only
// reachable through a command on the machine itself, never from the controller:
// that is what stops the controller gaining write access on its own.
func runAgentAllowApply(c agentConfig, config, mode string, out io.Writer) error {
	switch mode {
	case "on", "off":
		c.AllowApply = mode == "on"
		if err := editAgentConfig(config, func(s *agentConfig) error { s.AllowApply = c.AllowApply; return nil }); err != nil {
			return err
		}
		if c.AllowApply {
			fmt.Fprintf(out, "Remote apply enabled locally for %s. When this machine is set to Follow library, on its Skills tab in Machines, Active skills are installed, and Archived and Deleted ones are removed, with a backup beside the skills folder.\n", c.Host)
		} else {
			fmt.Fprintf(out, "Remote apply disabled for %s. Scans still work; this machine's skills are left as they are until you turn it on again.\n", c.Host)
		}
		return nil
	default:
		fmt.Fprintf(out, "Remote apply enabled locally: %s\n", onOff(c.AllowApply))
		return nil
	}
}
