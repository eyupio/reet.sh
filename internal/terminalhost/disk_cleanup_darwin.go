package terminalhost

import (
	"context"
	"os"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func ReviewDiskCleanup(context.Context, string, string, time.Time, func() bool) terminalproto.DiskCleanupResult {
	return terminalproto.DiskCleanupResult{State: "unsupported"}
}

// Darwin has no Reet-managed package download in this release.
func lockStagingDirectory(func() (*os.File, error)) (func(), error) { return func() {}, nil }

func ObserveGoCaches(context.Context, string) []terminalproto.GoCacheReading { return nil }
