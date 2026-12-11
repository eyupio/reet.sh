package terminalhost

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/shirou/gopsutil/v4/disk"
	"golang.org/x/sys/unix"
)

const cleanupLifetime = 5 * time.Minute
const cleanupScanLimit = 256

var cleanupKey = func() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil
	}
	return key
}()

type reviewedPartial struct {
	view terminalproto.CleanupCandidate
	info os.FileInfo
}

// Open every component without following a symlink. Root keeps later stat and
// remove operations tied to the directory, even if a local rename races them.
func openCleanupStaging(home string) (*os.Root, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	for _, part := range []string{".reet", "software", agentsoftware.OpenCodeTool, "tmp"} {
		info, err := root.Lstat(part)
		if err == nil && !privateDirectory(info) {
			err = errors.New("unexpected staging directory")
		}
		if err != nil {
			root.Close()
			return nil, err
		}
		next, err := root.OpenRoot(part)
		root.Close()
		if err != nil {
			return nil, err
		}
		actual, err := next.Stat(".")
		if err != nil || !os.SameFile(info, actual) {
			next.Close()
			return nil, errors.New("staging directory changed")
		}
		root = next
	}
	return root, nil
}
func privateDirectory(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.IsDir() && info.Mode().Perm()&0022 == 0 && st.Uid == uint32(os.Geteuid())
}
func eligiblePartial(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm()&0022 == 0 && st.Uid == uint32(os.Geteuid()) &&
		st.Nlink == 1 && info.Size() > 0 && info.Size() <= agentsoftware.MaxArtifactBytes
}
func readPartials(ctx context.Context, root *os.Root, now time.Time, retention time.Duration) ([]reviewedPartial, int64, bool, error) {
	d, err := root.Open(".")
	if err != nil {
		return nil, 0, false, err
	}
	defer d.Close()
	entries, err := d.ReadDir(cleanupScanLimit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, false, err
	}
	// Don't approve a plan from a partial directory listing. Reet's staging
	// directory is normally nearly empty, not an inventory API.
	if len(entries) > cleanupScanLimit {
		return nil, 0, false, errors.New("staging directory too large to inspect")
	}
	var candidates []reviewedPartial
	var retained int64
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, 0, false, err
		}
		name := e.Name()
		if !terminalproto.IsCleanupPartial(name) {
			continue
		}
		info, err := root.Lstat(name)
		if err != nil || !eligiblePartial(info) {
			continue
		}
		if now.Sub(info.ModTime()) <= retention {
			retained += info.Size()
			continue
		}
		candidates = append(candidates, reviewedPartial{terminalproto.CleanupCandidate{Name: name, Bytes: info.Size(), ModifiedAt: info.ModTime().UnixMilli()}, info})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].view.Name < candidates[j].view.Name })
	more := len(candidates) > terminalproto.MaxCleanupCandidates
	if more {
		candidates = candidates[:terminalproto.MaxCleanupCandidates]
	}
	return candidates, retained, more, nil
}
func cleanupPermit(root *os.Root, list []reviewedPartial, expires int64, retention time.Duration) string {
	mac := hmac.New(sha256.New, cleanupKey)
	info, err := root.Stat(".")
	if err != nil {
		return ""
	}
	dir := info.Sys().(*syscall.Stat_t)
	fmt.Fprintf(mac, "%d:%d:%d:%d\n", expires, dir.Dev, dir.Ino, retention)
	for _, f := range list {
		st := f.info.Sys().(*syscall.Stat_t)
		fmt.Fprintf(mac, "%s:%d:%d:%d:%d:%v\n", f.view.Name, st.Dev, st.Ino, f.view.Bytes, f.info.ModTime().UnixNano(), st.Ctim)
	}
	var expiry [8]byte
	binary.BigEndian.PutUint64(expiry[:], uint64(expires))
	return hex.EncodeToString(expiry[:]) + hex.EncodeToString(mac.Sum(nil))
}

// The software downloader and reviewer open the same directory inode. This
// also covers two connectors using the same local Reet home.
func lockStagingDirectory(open func() (*os.File, error)) (func(), error) {
	dir, err := open()
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		dir.Close()
		return nil, err
	}
	return func() { _ = dir.Close() }, nil
}

func availableOn(ctx context.Context, root *os.Root) *int64 {
	// Query the open directory, not a possibly replaced configured path.
	d, err := root.Open(".")
	if err != nil {
		return nil
	}
	defer d.Close()
	usage, err := disk.UsageWithContext(ctx, fmt.Sprintf("/proc/self/fd/%d", d.Fd()))
	if err != nil || usage == nil || usage.Free > uint64(terminalproto.MaxCounter) {
		return nil
	}
	n := int64(usage.Free)
	return &n
}

// ReviewDiskCleanup must be called with exclusive ownership of the software
// staging gate. Only expired Reet download fragments are eligible. No running
// installation, installed version, project, worktree or backup is a target.
func ReviewDiskCleanup(ctx context.Context, home, token string, now time.Time, permitted func() bool) terminalproto.DiskCleanupResult {
	return ReviewDiskCleanupWithRetention(ctx, home, token, now, agentsoftware.PartialMaxAge, permitted, nil)
}

// ReviewDiskCleanupWithRetention applies the same candidate checks to an
// explicitly opted-in local policy. A larger minimum age may only narrow it.
func ReviewDiskCleanupWithRetention(ctx context.Context, home, token string, now time.Time, retention time.Duration, permitted func() bool, removed func(terminalproto.CleanupCandidate)) terminalproto.DiskCleanupResult {
	result := func(state string) terminalproto.DiskCleanupResult {
		return terminalproto.DiskCleanupResult{State: state}
	}
	if runtime.GOARCH != "amd64" || len(cleanupKey) == 0 {
		return result("unsupported")
	}
	if retention < agentsoftware.PartialMaxAge || retention > 365*24*time.Hour || ctx.Err() != nil || !permitted() {
		return result("denied")
	}
	root, err := openCleanupStaging(filepath.Clean(home))
	if errors.Is(err, fs.ErrNotExist) {
		if token != "" {
			return result("changed")
		}
		return result("preview")
	}
	if err != nil {
		return result("unavailable")
	}
	defer root.Close()
	release, err := lockStagingDirectory(func() (*os.File, error) { return root.Open(".") })
	if err != nil {
		return result("busy")
	}
	defer release()
	candidates, retained, more, err := readPartials(ctx, root, now, retention)
	if err != nil {
		return result("unavailable")
	}
	if token == "" {
		out := terminalproto.DiskCleanupResult{State: "preview", RetainedBytes: retained, More: more, FreeBefore: availableOn(ctx, root)}
		for _, candidate := range candidates {
			out.Candidates = append(out.Candidates, candidate.view)
		}
		if len(candidates) > 0 {
			out.Token = cleanupPermit(root, candidates, now.Add(cleanupLifetime).Unix(), retention)
			if out.Token == "" {
				return result("unavailable")
			}
		}
		return out
	}
	if !terminalproto.ValidCleanupToken(token) {
		return result("changed")
	}
	stamp, _ := hex.DecodeString(token[:16])
	expires := int64(binary.BigEndian.Uint64(stamp))
	if expires <= now.Unix() || expires > now.Add(cleanupLifetime).Unix() {
		return result("expired")
	}
	if len(candidates) == 0 || !hmac.Equal([]byte(token), []byte(cleanupPermit(root, candidates, expires, retention))) {
		return result("changed")
	}
	if !permitted() {
		return result("denied")
	}
	out := terminalproto.DiskCleanupResult{State: "applied", FreeBefore: availableOn(ctx, root)}
	for _, candidate := range candidates {
		info, err := root.Lstat(candidate.view.Name)
		unchanged := err == nil && eligiblePartial(info) && os.SameFile(info, candidate.info) &&
			info.Size() == candidate.info.Size() && info.ModTime().Equal(candidate.info.ModTime()) &&
			info.Sys().(*syscall.Stat_t).Ctim == candidate.info.Sys().(*syscall.Stat_t).Ctim
		if ctx.Err() != nil || !permitted() || !unchanged || root.Remove(candidate.view.Name) != nil {
			if out.Removed == 0 {
				return result("changed")
			}
			out.State = "partial"
			break
		}
		out.Removed++
		out.RemovedBytes += info.Size()
		if removed != nil {
			removed(candidate.view)
		}
	}
	out.FreeAfter = availableOn(ctx, root)
	return out
}
