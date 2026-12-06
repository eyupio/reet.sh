package agentsoftware

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	// ErrNotManaged means there is no reet-managed installation of that tool.
	// A system or package-manager installation is never treated as reet's own.
	ErrNotManaged = errors.New("reet did not install this tool on that machine")
	// ErrNoRollback means no earlier reet-managed version was kept.
	ErrNoRollback = errors.New("there is no earlier reet-managed version to roll back to")
	// ErrManagedBroken means a receipt exists but its binary is missing or no
	// longer matches the recorded size.
	ErrManagedBroken = errors.New("the reet-managed installation is incomplete or changed")
)

// Receipt is the evidence for one managed version. It is written beside the
// binary and, for the current version, at the root of the managed tree.
type Receipt struct {
	Tool         string `json:"tool"`
	Version      string `json:"version"`
	Tarball      string `json:"tarball"`
	SHA512       string `json:"sha512"`
	BinarySHA256 string `json:"binarySha256"`
	BinarySize   int64  `json:"binarySize"`
	InstalledAt  int64  `json:"installedAt"`
	Previous     string `json:"previous,omitempty"`
}

// Root is the directory reet owns for one tool. Nothing outside it is removed
// by remove or rollback, and a person's configuration and history never live
// here.
func Root(home, tool string) (string, error) {
	if !filepath.IsAbs(home) || !terminalproto.ValidToolV2(tool) {
		return "", fmt.Errorf("%w: invalid home or tool", ErrNotManaged)
	}
	return filepath.Join(home, ".reet", "software", tool), nil
}

func versionDir(root, version string) (string, error) {
	if !validVersion(version) {
		return "", fmt.Errorf("%w: invalid version", ErrManagedBroken)
	}
	return filepath.Join(root, "versions", version), nil
}

func validVersion(version string) bool {
	valid := version != "" && len(version) <= 64 && version != "." && version != ".."
	if !valid {
		return false
	}
	for _, r := range version {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '.', r == '-', r == '+':
		default:
			return false
		}
	}
	return true
}

// Current returns the managed binary for tool when a valid receipt and binary
// exist. A nil error with found=false means reet has no managed installation;
// an error means a receipt exists but its binary cannot be trusted.
func Current(home, tool string) (string, Receipt, bool, error) {
	root, err := Root(home, tool)
	if err != nil {
		return "", Receipt{}, false, err
	}
	receipt, found, err := readReceipt(filepath.Join(root, "receipt.json"))
	if err != nil || !found {
		return "", Receipt{}, false, err
	}
	dir, err := versionDir(root, receipt.Version)
	if err != nil {
		return "", receipt, false, err
	}
	if _, found, err := readReceipt(filepath.Join(dir, "receipt.json")); err != nil || !found {
		return "", receipt, false, ErrManagedBroken
	}
	path := filepath.Join(dir, tool)
	info, err := os.Lstat(path)
	invalid := err != nil || !info.Mode().IsRegular() || info.Size() != receipt.BinarySize
	if invalid {
		return "", receipt, false, ErrManagedBroken
	}
	return path, receipt, true, nil
}

// ManagedBinary is the launch-time view: no receipt means the caller may use
// PATH; a broken receipt is an error, so a different binary is never run in
// place of the one reet recorded.
func ManagedBinary(home, tool string) (string, bool, error) {
	path, _, found, err := Current(home, tool)
	if err != nil {
		return "", false, err
	}
	return path, found, nil
}

// InstallStaged puts a staged, verified binary under the managed root and makes it
// current. The previous managed version is kept for rollback; a pre-existing
// installation reet did not make is not touched.
func InstallStaged(home, tool, version string, staged Staged) (Receipt, error) {
	root, err := Root(home, tool)
	if err != nil {
		return Receipt{}, err
	}
	valid := validVersion(version) && staged.Path != "" && staged.Size > 0 &&
		staged.BinarySHA256 != "" && staged.SHA512 != ""
	if !valid {
		return Receipt{}, fmt.Errorf("%w: invalid staged binary", ErrArtifactShape)
	}
	dir, err := versionDir(root, version)
	if err != nil {
		return Receipt{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Receipt{}, err
	}
	binary := filepath.Join(dir, tool)
	if err := copyVerified(staged.Path, binary, staged); err != nil {
		return Receipt{}, err
	}
	receipt := Receipt{
		Tool: tool, Version: version, Tarball: staged.Artifact.URL, SHA512: staged.SHA512,
		BinarySHA256: staged.BinarySHA256, BinarySize: staged.Size, InstalledAt: time.Now().UnixMilli(),
	}
	if err := writeReceipt(filepath.Join(dir, "receipt.json"), receipt); err != nil {
		return Receipt{}, err
	}
	previous := ""
	existing, found, err := readReceipt(filepath.Join(root, "receipt.json"))
	if err != nil {
		return Receipt{}, err
	}
	if found && existing.Version != version {
		previous = existing.Version
	}
	receipt.Previous = previous
	if err := writeReceipt(filepath.Join(root, "receipt.json"), receipt); err != nil {
		return Receipt{}, err
	}
	return receipt, nil
}

// RollbackManaged makes the previous managed version current again. It verifies the
// kept binary's full hash before recording it, and says so when there is no
// previous reet-managed version.
func RollbackManaged(home, tool string) (Receipt, error) {
	root, err := Root(home, tool)
	if err != nil {
		return Receipt{}, err
	}
	current, found, err := readReceipt(filepath.Join(root, "receipt.json"))
	if err != nil {
		return Receipt{}, err
	}
	if !found {
		return Receipt{}, ErrNotManaged
	}
	if current.Previous == "" {
		return Receipt{}, ErrNoRollback
	}
	dir, err := versionDir(root, current.Previous)
	if err != nil {
		return Receipt{}, ErrNoRollback
	}
	previous, found, err := readReceipt(filepath.Join(dir, "receipt.json"))
	valid := err == nil && found && previous.Version == current.Previous
	if !valid {
		return Receipt{}, ErrNoRollback
	}
	if err := verifyFile(filepath.Join(dir, tool), previous); err != nil {
		return Receipt{}, err
	}
	previous.Previous = current.Version
	if err := writeReceipt(filepath.Join(root, "receipt.json"), previous); err != nil {
		return Receipt{}, err
	}
	return previous, nil
}

// RemoveManaged deletes the whole reet-managed tree for one tool. Configuration,
// history and credentials live outside it; a system installation is refused.
func RemoveManaged(home, tool string) error {
	root, err := Root(home, tool)
	if err != nil {
		return err
	}
	_, found, err := readReceipt(filepath.Join(root, "receipt.json"))
	if err != nil {
		return err
	}
	if !found {
		return ErrNotManaged
	}
	return os.RemoveAll(root)
}

func readReceipt(path string) (Receipt, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Receipt{}, false, nil
	}
	if err != nil {
		return Receipt{}, false, err
	}
	var receipt Receipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return Receipt{}, false, err
	}
	valid := receipt.Tool != "" && validVersion(receipt.Version) &&
		receipt.BinarySize > 0 && receipt.BinarySHA256 != ""
	if !valid {
		return Receipt{}, false, fmt.Errorf("%w: invalid receipt", ErrManagedBroken)
	}
	return receipt, true, nil
}

func writeReceipt(path string, receipt Receipt) error {
	data, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".receipt-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	cleanup := func() {
		file.Close()
		os.Remove(temp)
	}
	if _, err := file.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := file.Chmod(0o644); err != nil {
		cleanup()
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		os.Remove(temp)
		return err
	}
	return nil
}

func copyVerified(source, destination string, staged Staged) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	dir := filepath.Dir(destination)
	out, err := os.CreateTemp(dir, ".opencode-*")
	if err != nil {
		return err
	}
	temp := out.Name()
	cleanup := func() {
		out.Close()
		os.Remove(temp)
	}
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(in, staged.Size+1))
	if err != nil {
		cleanup()
		return err
	}
	if written != staged.Size || hex.EncodeToString(hash.Sum(nil)) != staged.BinarySHA256 {
		cleanup()
		return ErrArtifactChecksum
	}
	if err := out.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := out.Chmod(0o755); err != nil {
		cleanup()
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, destination); err != nil {
		os.Remove(temp)
		return err
	}
	return nil
}

func verifyFile(path string, receipt Receipt) error {
	file, err := os.Open(path)
	if err != nil {
		return ErrManagedBroken
	}
	defer file.Close()
	info, err := file.Stat()
	invalid := err != nil || !info.Mode().IsRegular() || info.Size() != receipt.BinarySize
	if invalid {
		return ErrManagedBroken
	}
	hash := sha256.New()
	written, err := io.Copy(hash, io.LimitReader(file, receipt.BinarySize+1))
	valid := err == nil && written == receipt.BinarySize &&
		hex.EncodeToString(hash.Sum(nil)) == receipt.BinarySHA256
	if !valid {
		return ErrManagedBroken
	}
	return nil
}

// RecoverManaged reconciles the managed tree after a crash or an interrupted
// apply. It runs at connector start, never during an apply: it removes staging
// files and version directories reet did not finish, verifies the current copy,
// restores the previous version when the current one is broken, and clears a
// rollback target that is no longer valid. A broken current with no valid
// previous is reported, not hidden.
func RecoverManaged(home, tool string) error {
	root, err := Root(home, tool)
	if err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return ErrManagedBroken
	}
	_ = os.RemoveAll(filepath.Join(root, "tmp"))
	versionsDir := filepath.Join(root, "versions")
	current, found, err := readReceipt(filepath.Join(root, "receipt.json"))
	if err != nil {
		return err
	}
	if !found {
		// No completed install: version directories are leftovers from an
		// interrupted first install.
		return os.RemoveAll(versionsDir)
	}
	if err := verifyReceiptVersion(root, current); err != nil {
		restored, restoreErr := restorePrevious(root, current)
		if restoreErr != nil {
			return ErrManagedBroken
		}
		current = restored
	}
	if current.Previous != "" {
		previous, found, err := readReceipt(filepath.Join(filepath.Join(root, "versions"), current.Previous, "receipt.json"))
		valid := err == nil && found && verifyReceiptVersion(root, previous) == nil
		if !valid {
			current.Previous = ""
			if err := writeReceipt(filepath.Join(root, "receipt.json"), current); err != nil {
				return err
			}
		}
	}
	keep := map[string]bool{current.Version: true}
	if current.Previous != "" {
		keep[current.Previous] = true
	}
	entries, err := os.ReadDir(versionsDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !keep[entry.Name()] {
			_ = os.RemoveAll(filepath.Join(versionsDir, entry.Name()))
		}
	}
	removeTemps(root)
	for version := range keep {
		removeTemps(filepath.Join(versionsDir, version))
	}
	return nil
}

func verifyReceiptVersion(root string, receipt Receipt) error {
	dir, err := versionDir(root, receipt.Version)
	if err != nil {
		return err
	}
	if _, found, err := readReceipt(filepath.Join(dir, "receipt.json")); err != nil || !found {
		return ErrManagedBroken
	}
	// root is the tool's managed tree (see Root), so its last element is the tool, which names the binary.
	return verifyFile(filepath.Join(dir, filepath.Base(root)), receipt)
}

func restorePrevious(root string, current Receipt) (Receipt, error) {
	if current.Previous == "" {
		return Receipt{}, ErrNoRollback
	}
	dir, err := versionDir(root, current.Previous)
	if err != nil {
		return Receipt{}, err
	}
	previous, found, err := readReceipt(filepath.Join(dir, "receipt.json"))
	valid := err == nil && found && previous.Version == current.Previous
	if !valid {
		return Receipt{}, ErrNoRollback
	}
	if err := verifyFile(filepath.Join(dir, filepath.Base(root)), previous); err != nil {
		return Receipt{}, err
	}
	// The broken version is not kept as a rollback target.
	previous.Previous = ""
	if err := writeReceipt(filepath.Join(root, "receipt.json"), previous); err != nil {
		return Receipt{}, err
	}
	return previous, nil
}

func removeTemps(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".opencode-") || strings.HasPrefix(name, ".receipt-") {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}
