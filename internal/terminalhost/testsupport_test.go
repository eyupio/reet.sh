package terminalhost

import "github.com/eyupio/reet.sh/internal/terminalproto"

// LaunchArgv is launchArgv with no reet-managed binary.
func LaunchArgv(in terminalproto.Create, lookPath func(string) (string, error)) ([]string, error) {
	return launchArgv(in, lookPath, "")
}
