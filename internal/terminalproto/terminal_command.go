package terminalproto

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// TerminalCommandFeature lets a controller type one literal command and one
// Enter into an already running raw terminal session.
const TerminalCommandFeature = "terminal-command-v1"

// MaxTerminalCommandBytes bounds one command. It is the same 8,000-byte limit
// the browser composer uses.
const MaxTerminalCommandBytes = 8000

func SupportsTerminalCommand(features string) bool {
	for _, f := range strings.Split(features, ",") {
		if strings.TrimSpace(f) == TerminalCommandFeature {
			return true
		}
	}
	return false
}

// TerminalCommand is sent to a machine that negotiated terminal-command-v1.
// The session id is on the message envelope; Command is sent literally.
type TerminalCommand struct {
	Command string `json:"command"`
}

func (TerminalCommand) kind() string { return "terminal_command" }
func (r TerminalCommand) valid() bool {
	// tmux types the command literally, so a carriage return, newline or escape would make one approved command several.
	return strings.TrimSpace(r.Command) != "" && len(r.Command) <= MaxTerminalCommandBytes && utf8.ValidString(r.Command) &&
		!strings.ContainsFunc(r.Command, func(c rune) bool { return c != '\t' && unicode.IsControl(c) })
}

// Validate applies the protocol's own rules to a command.
func (r TerminalCommand) Validate() error {
	if !r.valid() {
		return ErrInvalid
	}
	return nil
}
