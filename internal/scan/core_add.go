package scan

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"golang.org/x/text/unicode/norm"
)

const coreAddClaimPath = "/api/v2/sync/skills/core-add/claim"
const coreAddResultPath = "/api/v2/sync/skills/core-add/result"

func supportsCoreAdd() bool { return runtime.GOOS == "linux" || runtime.GOOS == "darwin" }

type coreAddResult struct {
	Server string
	Agent  string
	ID     string
	State  string
}

func processCoreAdd(ctx context.Context, c agentConfig, config, version, id string) error {
	receipt := config + ".core-add-result"
	send := func(r coreAddResult) error {
		return agentRequestContext(ctx, c, coreAddResultPath, map[string]string{"id": r.ID, "state": r.State}, nil, version)
	}
	if b, err := os.ReadFile(receipt); err == nil {
		var result coreAddResult
		if json.Unmarshal(b, &result) != nil {
			return errors.New("could not read the last Core addition receipt")
		}
		if result.Server == c.Server && result.Agent == c.ID {
			if err := send(result); err != nil && !permanentAgentError(err) {
				return err
			}
		}
		if err := os.Remove(receipt); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if id == "" {
		return nil
	}
	var grant *store.CoreAddGrant
	if err := agentRequestContext(ctx, c, coreAddClaimPath, map[string]string{"id": id}, &grant, version); err != nil {
		return err
	}
	if grant == nil || grant.ID != id {
		return nil
	}
	result := coreAddResult{Server: c.Server, Agent: c.ID, ID: id}
	result.State = placeCoreAdd(c, config, grant, func() bool {
		var r struct{ Valid bool }
		return agentRequestContext(ctx, c, "/api/v2/sync/skills/core-add/validate", map[string]string{"id": id}, &r, version) == nil && r.Valid
	})
	if err := writePrivate(receipt, result); err != nil {
		return err
	}
	if err := send(result); err != nil {
		return err
	}
	return os.Remove(receipt)
}

var errCoreAddBlocked = errors.New("Core addition is no longer allowed")

func placeCoreAdd(c agentConfig, config string, grant *store.CoreAddGrant, approved func() bool) string {
	name := grant.Copy.Name
	if grant.Restore != nil {
		name = grant.Restore.Name
	} else if _, err := grant.Copy.Check(); err != nil {
		return "failed"
	}
	if !store.ValidLibrarySkillName(name) {
		return "failed"
	}
	root := filepath.Join(c.Home, ".agents", "skills")
	localOK := func() bool {
		local, err := loadAgentConfig(config)
		if err != nil || local.ID != c.ID || local.Server != c.Server || local.Home != c.Home ||
			local.Secret != c.Secret || !local.AllowApply || lockedNow(config)() ||
			time.Now().UnixMilli() >= grant.ExpiresAt {
			return false
		}
		layout := managedRoots(c.Home, local.Projects)[0]
		return !layout.skip && layout.why == "" && layout.real == root
	}
	if !localOK() || !approved() {
		return "blocked"
	}
	home, err := os.OpenRoot(c.Home)
	if err != nil {
		return "blocked"
	}
	defer home.Close()
	openParent := mkdirCoreParent
	if grant.FromDigest != "" || grant.Restore != nil {
		openParent = openCoreParent
	}
	agents, err := openParent(home, ".agents")
	if err != nil {
		return "blocked"
	}
	defer agents.Close()
	shared, err := openParent(agents, "skills")
	if err != nil {
		return "blocked"
	}
	defer shared.Close()
	owned := func() bool {
		exact, err := filepath.EvalSymlinks(root)
		if err != nil || exact != root || !localOK() {
			return false
		}
		pinned, err := shared.Stat(".")
		current, statErr := os.Lstat(root)
		if err != nil || statErr != nil || !os.SameFile(pinned, current) {
			return false
		}
		ours, err := homeOwner(c.Home, config, c.Projects, time.Now())
		return err == nil && ours
	}
	if !owned() {
		return "blocked"
	}
	if grant.Restore != nil {
		return placeCoreRestore(root, shared, grant.Restore, func() bool { return approved() && owned() }, owned)
	}
	if grant.FromDigest != "" {
		return placeCoreUpdate(root, shared, grant, func() bool { return approved() && owned() }, owned)
	}
	vacant := func() error {
		rows, err := fs.ReadDir(shared.FS(), ".")
		if err != nil {
			return err
		}
		key := strings.ToLower(norm.NFC.String(grant.Copy.Name))
		for _, row := range rows {
			if strings.ToLower(norm.NFC.String(row.Name())) == key {
				return errRecoveryOccupied
			}
		}
		return nil
	}
	if err := vacant(); err != nil {
		if errors.Is(err, errRecoveryOccupied) {
			return "occupied"
		}
		return "failed"
	}
	err = recoverSkill(grant.Copy, filepath.Join(root, grant.Copy.Name), "", io.Discard, func() error {
		if !approved() || !owned() {
			return errCoreAddBlocked
		}
		return vacant()
	})
	switch {
	case err == nil:
		return "added"
	case errors.Is(err, errRecoveryOccupied):
		return "occupied"
	case errors.Is(err, errCoreAddBlocked):
		return "blocked"
	default:
		return "failed"
	}
}

// Bind a real directory to an already checked parent before creating children.
func mkdirCoreParent(root *os.Root, name string) (*os.Root, error) {
	_, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		if err := root.Mkdir(name, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	return openCoreParent(root, name)
}

func openCoreParent(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.IsDir() {
		return nil, errCoreAddBlocked
	}
	dir, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	got, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, got) {
		dir.Close()
		return nil, errCoreAddBlocked
	}
	return dir, nil
}
