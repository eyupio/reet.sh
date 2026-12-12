//go:build !linux && !darwin

package scan

import (
	"errors"
	"os"
)

var errRecoveryPlatform = errors.New("skill recovery is available on Linux and macOS")

func recoveryDirectoryIdentity(os.FileInfo) (string, error) {
	return "", errRecoveryPlatform
}

func openRecoveryFile(string) (*os.File, error) {
	return nil, errRecoveryPlatform
}
