package terminalproto

import (
	"encoding/hex"
	"strings"
)

const DiskCleanupFeature = "disk-cleanup-v1"
const MaxCleanupCandidates = 24

// An absent token requests read-only inspection. An apply accepts only the
// machine's short-lived permit for the exact candidate list. No paths, commands
// or globs can cross this write boundary.
type DiskCleanup struct {
	Token string `json:"token,omitempty"`
}

func (DiskCleanup) kind() string  { return "disk_cleanup" }
func (r DiskCleanup) valid() bool { return r.Token == "" || ValidCleanupToken(r.Token) }

func ValidCleanupToken(s string) bool {
	if len(s) != 80 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

type CleanupCandidate struct {
	Name       string `json:"name"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
}

func IsCleanupPartial(name string) bool {
	body, ok := strings.CutPrefix(name, ".opencode-")
	if !ok {
		return false
	}
	hash, ok := strings.CutSuffix(body, ".part")
	if !ok || len(hash) != 16 || strings.ToLower(hash) != hash {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

type GoCacheReading struct {
	Kind  string `json:"kind"`
	Path  string `json:"path,omitempty"`
	State string `json:"state"`
	Bytes *int64 `json:"bytes,omitempty"`
}

func (r GoCacheReading) valid() bool {
	if r.Kind != "build" && r.Kind != "modules" || r.Path != "" && !validFilesystemPath(r.Path) {
		return false
	}
	switch r.State {
	case "measured", "partial":
		return r.Bytes != nil && *r.Bytes >= 0 && *r.Bytes <= MaxCounter
	case "unavailable", "missing", "disabled":
		return r.Bytes == nil
	}
	return false
}

type DiskCleanupResult struct {
	GoCaches      []GoCacheReading   `json:"goCaches,omitempty"`
	State         string             `json:"state"`
	Token         string             `json:"token,omitempty"`
	Candidates    []CleanupCandidate `json:"candidates,omitempty"`
	RetainedBytes int64              `json:"retainedBytes,omitempty"`
	More          bool               `json:"more,omitempty"`
	Removed       int                `json:"removed,omitempty"`
	RemovedBytes  int64              `json:"removedBytes,omitempty"`
	FreeBefore    *int64             `json:"freeBefore,omitempty"`
	FreeAfter     *int64             `json:"freeAfter,omitempty"`
}

func (DiskCleanupResult) kind() string { return "disk_cleanup_result" }
func (r DiskCleanupResult) valid() bool {
	if len(r.Candidates) > MaxCleanupCandidates || r.RetainedBytes < 0 || r.RetainedBytes > MaxCounter ||
		r.Removed < 0 || r.Removed > MaxCleanupCandidates || r.RemovedBytes < 0 || r.RemovedBytes > MaxCounter ||
		(r.FreeBefore != nil && (*r.FreeBefore < 0 || *r.FreeBefore > MaxCounter)) ||
		(r.FreeAfter != nil && (*r.FreeAfter < 0 || *r.FreeAfter > MaxCounter)) {
		return false
	}
	if len(r.GoCaches) > 2 || r.State != "preview" && len(r.GoCaches) > 0 {
		return false
	}
	seenCaches := map[string]bool{}
	for _, cache := range r.GoCaches {
		if !cache.valid() || seenCaches[cache.Kind] {
			return false
		}
		seenCaches[cache.Kind] = true
	}
	switch r.State {
	case "preview":
		if r.Removed != 0 || r.RemovedBytes != 0 || r.FreeAfter != nil || (len(r.Candidates) > 0) != ValidCleanupToken(r.Token) ||
			len(r.Candidates) == 0 && r.Token != "" {
			return false
		}
		seen := map[string]bool{}
		for _, c := range r.Candidates {
			if !IsCleanupPartial(c.Name) || !ValidCounter(c.Bytes) || !ValidCounter(c.ModifiedAt) || seen[c.Name] {
				return false
			}
			seen[c.Name] = true
		}
	case "applied", "partial":
		if r.Token != "" || len(r.Candidates) > 0 || r.RetainedBytes != 0 || r.More || r.Removed == 0 || r.RemovedBytes == 0 {
			return false
		}
	case "expired", "changed", "busy", "denied", "unavailable", "unsupported":
		return r.Token == "" && len(r.Candidates) == 0 && r.RetainedBytes == 0 && r.Removed == 0 && r.RemovedBytes == 0 && r.FreeBefore == nil && r.FreeAfter == nil && !r.More
	default:
		return false
	}
	return true
}
