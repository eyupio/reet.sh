package scan

import (
	"errors"
	"os"
	"strings"
)

// HomeStatus is what reet's terminal home says about this machine: whether all is well, what is so, and the menu
// entry that comes next. It reads local state only, never the network, and leaves the slow check of whether this
// machine can host VMs to reet agent vm status.
func HomeStatus(config string) (good bool, text, next string) {
	c, err := loadAgentConfig(config)
	if errors.Is(err, os.ErrNotExist) {
		return false, "This machine is not connected to a controller", "Connect machine"
	}
	if err != nil {
		return false, "This machine's enrolment cannot be used", "Agent status says why"
	}
	if c.Locked {
		return false, c.Host + " is locked", "Machine lock, to unlock it"
	}
	s, err := ReadAgentStatus(config)
	switch {
	case err != nil:
		return false, "Connected as " + c.Host + ", and its agent's state cannot be read", "Agent status says why"
	case !s.Running:
		return false, c.Host + "'s agent is stopped", "Start the agent"
	case len(s.Problems()) > 0:
		return false, c.Host + "'s agent is running and has a problem", "Agent status says what"
	case s.LocalControl && !s.Connected:
		return false, c.Host + "'s agent is connecting", ""
	}
	said := []string{c.Host, "agent running"}
	if c.VMs != nil && c.VMs.On {
		h, err := vmHostFor(c)
		if err != nil {
			return false, "VMs are on, and cannot be used", "Virtual machines, VM status"
		}
		if _, err := os.Stat(h.Template()); err != nil {
			return false, "VMs are on, and there is no template to make one from", "Virtual machines, Prepare the template"
		}
		said = append(said, "VMs on")
	}
	return true, strings.Join(said, " · "), ""
}

// Enrolled is whether this machine has an enrolment of its own to report with.
func Enrolled(config string) bool {
	c, err := loadAgentConfig(config)
	return err == nil && c.ID != "" && c.Secret != ""
}
