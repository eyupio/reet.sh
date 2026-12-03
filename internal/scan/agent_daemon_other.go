//go:build !linux && !darwin

package scan

import (
	"context"
	"errors"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"io"
	"sync/atomic"
)

type agentRuntime struct {
	connected              atomic.Bool
	lastCycle              atomic.Int64
	started                int64
	version, servicePrefix string
	supervised             bool
}

func controlAgent(string, string, string, io.Writer) error {
	return errors.New("background agents require Linux or macOS; use reet agent run --foreground")
}
func ReadAgentStatus(string) (AgentStatus, error) {
	return AgentStatus{}, errors.New("local daemon control requires Linux or macOS; use status --remote for controller status")
}
func serveAgentControl(string, *agentRuntime, context.CancelFunc) (func(), error) {
	return func() {}, nil
}
func notifyAgentReady() error         { return nil }
func agentControlStarted(string) bool { return false }
func trimOwnAgentLog(string, string)  {}
func installAgentServices(terminalhost.ServicePlan, io.Writer) error {
	return errors.New("native service installation requires Linux or macOS")
}
func installSyncAgentService(terminalhost.ServicePlan, io.Writer) error {
	return errors.New("native service installation requires Linux or macOS")
}
func localTerminalAgentNative(string, string) (bool, error) {
	return false, errors.New("native agents require Linux or macOS")
}
func localTerminalAgentConnected(string) bool { return false }
