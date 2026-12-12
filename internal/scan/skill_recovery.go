package scan

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbackup"
)

var errRecoveryOccupied = errors.New("destination already exists; nothing was replaced")

// RecoverSkill previews or places one portable copy in a new folder on this
// computer. It doesn't talk to the controller or modify sync state.
func RecoverSkill(c skillbackup.Copy, destination, confirm string, out io.Writer) error {
	return recoverSkill(c, destination, confirm, out, nil)
}

func recoverSkill(c skillbackup.Copy, destination, confirm string, out io.Writer, beforePlace func() error) error {
	m, err := c.Check()
	if err != nil {
		return err
	}
	// Use an exact absolute destination. A changed folder or working directory
	// must not make the same confirmation valid at a different path.
	if !filepath.IsAbs(destination) || filepath.Clean(destination) != destination ||
		beforePlace == nil && !safeSlug.MatchString(filepath.Base(destination)) {
		return errors.New("choose a new folder with an absolute path and a plain folder name")
	}
	parent := filepath.Dir(destination)
	real, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return fmt.Errorf("the destination parent must already exist: %w", err)
	}
	if real != parent {
		return fmt.Errorf("use the real destination parent %q, not a link", real)
	}
	info, err := os.Stat(parent)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("the destination parent is not a folder")
	}
	if _, err := os.Lstat(destination); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return errRecoveryOccupied
		}
		return err
	}
	identity, err := recoveryDirectoryIdentity(info)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	receipt := c
	receipt.Files = nil // The checksum above already binds the exact files.
	preview, _ := json.Marshal(receipt)
	sum := sha256.Sum256([]byte(destination + "\x00" + identity + "\x00" + host + "\x00" + string(preview)))
	key := hex.EncodeToString(sum[:])
	if beforePlace == nil && confirm == "" {
		if host == "" {
			host = "this computer"
		}
		fmt.Fprintf(out, "Skill: %q\nSaved revision: %q\nComputer: %q\nNew folder: %q\n", c.Name, c.Revision, host, destination)
		fmt.Fprintf(out, "Saved: %s\n", time.UnixMilli(c.SavedAt).UTC().Format(time.RFC3339))
		if c.Machine != "" {
			fmt.Fprintf(out, "Source machine: %q\n", c.Machine)
		}
		if c.Excluded == nil {
			fmt.Fprintln(out, "Original exclusions: not recorded")
		} else {
			for _, name := range c.Excluded {
				fmt.Fprintf(out, "  Excluded at capture: %q\n", name)
			}
		}
		for _, f := range m.Files {
			mode := ""
			if f.Executable {
				mode = ", executable"
			}
			fmt.Fprintf(out, "  %q (%d bytes%s)\n", f.Path, f.Bytes, mode)
		}
		fmt.Fprintf(out, "Nothing written. No files will run and sync settings will not change.\nTo recover, run again with --confirm %s\n", key)
		return nil
	}
	if beforePlace == nil && confirm != key {
		return errors.New("the copy or destination changed; preview it again without --confirm")
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	pinned, err := dir.Stat()
	if err != nil || !os.SameFile(info, pinned) {
		return errors.New("destination parent changed; preview it again")
	}
	staging := ".reet-recovery-" + rand.Text()
	if err := root.Mkdir(staging, 0o700); err != nil {
		return err
	}
	placed := false
	defer func() {
		if !placed {
			_ = root.RemoveAll(staging)
		}
	}()
	stage, err := root.OpenRoot(staging)
	if err != nil {
		return err
	}
	defer stage.Close()
	for _, file := range c.Files {
		name := filepath.FromSlash(file.Path)
		if err := stage.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return err
		}
		f, err := stage.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(file.Data)
		if err == nil && file.Executable {
			err = f.Chmod(0o700)
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	for _, file := range m.Files {
		info, err := stage.Lstat(file.Path)
		if err != nil || !info.Mode().IsRegular() || (info.Mode().Perm()&0o111 != 0) != file.Executable || info.Size() != file.Bytes {
			return errors.New("could not verify the staged files; nothing was recovered")
		}
		data, err := stage.ReadFile(file.Path)
		sum := sha256.Sum256(data)
		if err != nil || hex.EncodeToString(sum[:]) != file.Digest {
			return errors.New("could not verify the staged files; nothing was recovered")
		}
	}
	if beforePlace != nil {
		if err := beforePlace(); err != nil {
			return err
		}
	}
	current, err := os.Stat(parent)
	if err != nil || !os.SameFile(pinned, current) {
		return errors.New("destination parent changed; preview it again")
	}
	// Anchor both names to the open parent and never use the older
	// check-then-rename fallback on unsupported platforms/filesystems.
	for {
		err = renameRecoveryAt(int(dir.Fd()), staging, filepath.Base(destination))
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.ENOTEMPTY) {
		return errRecoveryOccupied
	}
	if err != nil {
		return fmt.Errorf("could not place the copy without replacing files: %w", err)
	}
	placed = true
	fmt.Fprintf(out, "Recovered %q to %q (%d files; checksum %s).\n", c.Name, destination, len(m.Files), m.Digest)
	return nil
}

// OpenSkillRecovery opens a local regular file only; a directory or pipe is
// not a portable copy. Using the file after opening pins the selected bytes
// rather than resolving the name again.
func OpenSkillRecovery(name string) (skillbackup.Copy, error) {
	// Reject obvious stream inputs before opening (opening a FIFO can block).
	info, err := os.Lstat(name)
	if err != nil {
		return skillbackup.Copy{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > skillbackup.MaxCopyBytes {
		return skillbackup.Copy{}, errors.New("choose a regular skill recovery file")
	}
	f, err := openRecoveryFile(name)
	if err != nil {
		return skillbackup.Copy{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !os.SameFile(info, fi) {
		return skillbackup.Copy{}, errors.New("the recovery file changed while opening")
	}
	return skillbackup.Read(f)
}
