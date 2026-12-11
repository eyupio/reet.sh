//go:build !linux

package terminalhost

import (
	"context"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func ReviewDiskCleanupWithRetention(context.Context, string, string, time.Time, time.Duration, func() bool, func(terminalproto.CleanupCandidate)) terminalproto.DiskCleanupResult {
	return terminalproto.DiskCleanupResult{State: "unsupported"}
}
