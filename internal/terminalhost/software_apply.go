//go:build linux || darwin

package terminalhost

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/privateconn"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	// softwareArtifact is the one archive this connector will install. Tests
	// replace it with a local archive; production never accepts another URL.
	softwareArtifact = agentsoftware.OpenCodeLinuxX64
	// softwareApplyTimeout bounds one download plus install, including a slow
	// fall back to the controller's mirror. The controller gives the request a
	// little longer so a timeout can be reported.
	softwareApplyTimeout  = 20 * time.Minute
	softwareRegistryLimit = 5 * time.Minute
	softwareMirrorLimit   = 15 * time.Minute
)

// SoftwareSource is the controller's artifact mirror as this connector may use
// it. Path is derived from the connector's own pinned table, never accepted as
// a URL from the controller; the private client carries the enrollment.
type SoftwareSource struct {
	Client *http.Client
	// BaseURL is the connector's private origin; empty means the built-in one.
	BaseURL string
	// Path is derived from the connector's pinned digest.
	Path string
	// Header carries the machine's enrollment; the mirror route rejects a
	// request without it.
	Header http.Header
}

// ApplySoftware downloads the reviewed artifact, verifies it, installs it under
// reet's own folder and reports the fresh evidence. Rollback and remove act
// only on a reet-managed copy. It refuses when the observed installation
// changed since the person approved the plan.
func ApplySoftware(ctx context.Context, home string, req terminalproto.SoftwareApply, lookPath func(string) (string, error), sources ...SoftwareSource) terminalproto.SoftwareApplyResult {
	result := terminalproto.SoftwareApplyResult{Tool: req.Tool, Action: req.Action}
	supported := req.Tool == agentsoftware.OpenCodeTool &&
		runtime.GOOS == agentsoftware.SupportedPlatform && runtime.GOARCH == agentsoftware.SupportedArch
	if !supported {
		result.State, result.Reason = terminalproto.SoftwareApplyRefused, terminalproto.SoftwareApplyUnsupported
		return result
	}
	switch req.Action {
	case terminalproto.SoftwareActionInstall, terminalproto.SoftwareActionUpdate,
		terminalproto.SoftwareActionRollback, terminalproto.SoftwareActionRemove:
	default:
		result.State, result.Reason = terminalproto.SoftwareApplyRefused, terminalproto.SoftwareApplyUnsupported
		return result
	}
	fresh := InspectSoftware(home, req.Tool, lookPath)
	if fresh.State != req.ExpectedState || fresh.Managed != req.ExpectedManaged {
		result.State, result.Reason = terminalproto.SoftwareApplyRefused, terminalproto.SoftwareApplyChanged
		return result
	}
	switch req.Action {
	case terminalproto.SoftwareActionUpdate, terminalproto.SoftwareActionRemove:
		if fresh.Version != req.ExpectedVersion {
			result.State, result.Reason = terminalproto.SoftwareApplyRefused, terminalproto.SoftwareApplyChanged
			return result
		}
	case terminalproto.SoftwareActionRollback:
		if fresh.Version != req.ExpectedVersion || fresh.Previous != req.ExpectedPrevious {
			result.State, result.Reason = terminalproto.SoftwareApplyRefused, terminalproto.SoftwareApplyChanged
			return result
		}
	}

	switch req.Action {
	case terminalproto.SoftwareActionRollback:
		receipt, err := agentsoftware.RollbackManaged(home, req.Tool)
		if errors.Is(err, agentsoftware.ErrNoRollback) {
			result.State, result.Reason = terminalproto.SoftwareApplyRefused, terminalproto.SoftwareApplyNoRollback
			return result
		}
		if err != nil || receipt.Version != req.ExpectedPrevious {
			result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyRollback
			return result
		}
		entry := InspectSoftware(home, req.Tool, lookPath)
		validPrevious := entry.State == terminalproto.SoftwareInstalled && entry.Managed &&
			entry.Version == req.ExpectedPrevious
		if !validPrevious {
			result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyRollback
			return result
		}
		result.State, result.Version, result.Previous, result.Entry = terminalproto.SoftwareApplyApplied, entry.Version, req.ExpectedVersion, &entry
		return result
	case terminalproto.SoftwareActionRemove:
		if err := agentsoftware.RemoveManaged(home, req.Tool); err != nil {
			result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyRemoveFailed
			return result
		}
		entry := InspectSoftware(home, req.Tool, lookPath)
		if entry.State == terminalproto.SoftwareInstalled && entry.Managed {
			result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyRemoveFailed
			return result
		}
		result.State, result.Entry = terminalproto.SoftwareApplyApplied, &entry
		return result
	}

	dir := filepath.Join(home, ".reet", "software", req.Tool, "tmp")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyInstall
		return result
	}
	// A half-finished download stays in dir for the next attempt (the staging code deletes it once it is finished or bad); every
	// other temporary file goes.
	releaseStage, err := lockStagingDirectory(func() (*os.File, error) { return os.Open(dir) })
	if err != nil {
		result.State, result.Reason = terminalproto.SoftwareApplyRefused, terminalproto.SoftwareApplyBusy
		return result
	}
	defer releaseStage()
	agentsoftware.PrunePartials(dir)
	defer clearStaging(dir)
	runCtx, cancel := context.WithTimeout(ctx, softwareApplyTimeout)
	defer cancel()
	staged, source, err := stageSoftware(runCtx, dir, sources, req.PreferMirror)
	if err != nil {
		result.Source = source
		result.State, result.Reason = terminalproto.SoftwareApplyFailed, softwareFailure(err)
		return result
	}
	result.Source = source
	defer os.Remove(staged.Path)
	if runCtx.Err() != nil {
		result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyTimedOut
		return result
	}
	receipt, err := agentsoftware.InstallStaged(home, req.Tool, agentsoftware.OpenCodeReviewedVersion, staged)
	if err != nil {
		result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyInstall
		return result
	}
	_, current, found, err := agentsoftware.Current(home, req.Tool)
	valid := err == nil && found && current.Version == agentsoftware.OpenCodeReviewedVersion
	if !valid {
		// A failed verification must not leave the failed version current when
		// an earlier managed version can be restored.
		_, _ = agentsoftware.RollbackManaged(home, req.Tool)
		result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyInstall
		return result
	}
	entry := InspectSoftware(home, req.Tool, lookPath)
	validReceipt := entry.State == terminalproto.SoftwareInstalled && entry.Managed &&
		entry.Version == receipt.Version
	if !validReceipt {
		result.State, result.Reason = terminalproto.SoftwareApplyFailed, terminalproto.SoftwareApplyInstall
		return result
	}
	result.State, result.Version, result.Previous, result.Entry = terminalproto.SoftwareApplyApplied, receipt.Version, receipt.Previous, &entry
	return result
}

// clearStaging removes everything in dir except a half-finished download, which the next attempt continues.
func clearStaging(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".opencode-") && strings.HasSuffix(entry.Name(), ".part") {
			continue
		}
		os.RemoveAll(filepath.Join(dir, entry.Name()))
	}
}

// stageSoftware tries the registry first and the controller's mirror only when
// the registry download fails. Both verify the same pinned artifact; the source
// is reported so the controller can say what was tried.
// stageSoftware fetches the pinned archive from the registry, then from the
// controller's mirror, or the other way round when preferMirror is set. Both
// verify the same checksums and share one partial file, so a half one source
// left is continued by the other.
func stageSoftware(ctx context.Context, dir string, sources []SoftwareSource, preferMirror bool) (agentsoftware.Staged, string, error) {
	if preferMirror {
		staged, tried := stageFromMirror(ctx, dir, sources)
		if staged != nil {
			return *staged, "mirror", nil
		}
		registryStaged, err := stageFromRegistry(ctx, dir)
		if err == nil {
			return registryStaged, "registry", nil
		}
		if tried {
			return agentsoftware.Staged{}, "mirror+registry", err
		}
		return agentsoftware.Staged{}, "registry", err
	}
	registryStaged, err := stageFromRegistry(ctx, dir)
	if err == nil {
		return registryStaged, "registry", nil
	}
	staged, tried := stageFromMirror(ctx, dir, sources)
	if staged != nil {
		return *staged, "mirror", nil
	}
	if tried {
		return agentsoftware.Staged{}, "registry+mirror", err
	}
	return agentsoftware.Staged{}, "registry", err
}

func stageFromRegistry(ctx context.Context, dir string) (agentsoftware.Staged, error) {
	registryCtx, cancel := context.WithTimeout(ctx, softwareRegistryLimit)
	defer cancel()
	return agentsoftware.StageTarball(registryCtx, nil, dir, softwareArtifact)
}

// stageFromMirror tries each usable mirror source; tried says whether any was.
func stageFromMirror(ctx context.Context, dir string, sources []SoftwareSource) (*agentsoftware.Staged, bool) {
	tried := false
	for _, source := range sources {
		if source.Client == nil || source.Path == "" {
			continue
		}
		tried = true
		mirrorCtx, cancel := context.WithTimeout(ctx, softwareMirrorLimit)
		base := source.BaseURL
		if base == "" {
			base = privateconn.Origin
		}
		staged, err := agentsoftware.StageTarballFrom(mirrorCtx, source.Client, dir, softwareArtifact, strings.TrimRight(base, "/")+source.Path, source.Header)
		cancel()
		if err == nil {
			return &staged, true
		}
	}
	return nil, tried
}

func softwareFailure(err error) terminalproto.SoftwareApplyReason {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return terminalproto.SoftwareApplyTimedOut
	case errors.Is(err, agentsoftware.ErrArtifactDownload):
		return terminalproto.SoftwareApplyDownload
	case errors.Is(err, agentsoftware.ErrArtifactChecksum):
		return terminalproto.SoftwareApplyChecksum
	default:
		return terminalproto.SoftwareApplyInstall
	}
}
