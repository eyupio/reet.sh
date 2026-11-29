package terminalproto

import "strings"

// PaneLogFeature lets the controller ask a machine to copy one terminal
// session's output to a file on that machine, to stop, and to say whether it
// is doing so. The file stays on the machine: no byte of it crosses the
// connection, and the machine alone chooses its name.
const PaneLogFeature = "pane-log-v1"

// PaneLogMaxBytes is where one log file stops growing.
const PaneLogMaxBytes = 64 << 20

func SupportsPaneLog(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == PaneLogFeature {
			return true
		}
	}
	return false
}

const (
	PaneLogOn     = "on"
	PaneLogOff    = "off"
	PaneLogStatus = "status"
)

// PaneLog turns the session's log on or off, or only reads its state. It
// carries no path and no command.
type PaneLog struct {
	Action string `json:"action"`
}

func (PaneLog) kind() string { return "pane_log" }
func (p PaneLog) valid() bool {
	return p.Action == PaneLogOn || p.Action == PaneLogOff || p.Action == PaneLogStatus
}

// PaneLogState is the session's log as the machine sees it. Path is the file
// on the machine (empty when there is none, or the machine is locked), Bytes
// its size, and Full is set once it stopped at PaneLogMaxBytes.
type PaneLogState struct {
	On    bool   `json:"on"`
	Path  string `json:"path,omitempty"`
	Bytes int64  `json:"bytes,omitempty"`
	Full  bool   `json:"full,omitempty"`
}

func (PaneLogState) kind() string { return "pane_log_state" }
func (s PaneLogState) valid() bool {
	return (s.Path == "" || ValidDir(s.Path)) && s.Bytes >= 0 && s.Bytes <= MaxCounter && !(s.On && s.Full)
}
