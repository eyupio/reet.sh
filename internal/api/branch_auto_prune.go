package api

import (
	"context"
	"errors"
	"log"
	"regexp"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// maxAutoPrunePasses bounds one clean-up: an answer carries only so many
// branches, so a long list takes more than one plan.
const maxAutoPrunePasses = 10

// longLived are branches people keep whether or not everything on them is in
// main. A person can still prune one; nothing does so by itself.
var longLived = regexp.MustCompile(`^(main|master|trunk|dev|devel|develop|development|next|stable|stage|staging|test|testing|qa|uat|preprod|preview|prod|production|live|gh-pages|pages|release|releases)$|^(release|releases|support)/`)

// autoPruneAfterWorktree runs the account's maintenance after a worktree is
// removed (on unless an admin turned it off): fast-forward the repository the
// worktree came from to its remote main, then plan and prune its merged local
// branches. The sync comes first so that work merged on the remote counts as
// merged locally. It runs off the request, changes the folder only by a
// fast-forward of a clean checkout of main, and deletes only the proven-safe
// set; anything that fails is logged and left for the person to see.
//
// One clean-up runs for a repository at a time. Worktrees removed while it
// does, as when many go at once, ask for one more after it between them.
func (s *server) autoPruneAfterWorktree(uid int64, agent, repo, run string) {
	if !s.branchPruneAfterWorktree() {
		return
	}
	dir, ok, err := s.st.WorktreeSourceDir(uid, agent, repo, run)
	if err != nil {
		log.Printf("maintenance: find the repository of a removed worktree: %v", err)
	}
	if err != nil || !ok {
		return
	}
	key := strconv.FormatInt(uid, 10) + "/" + agent + "/" + dir
	s.autoPruneMu.Lock()
	defer s.autoPruneMu.Unlock()
	if _, running := s.autoPrunes[key]; running {
		s.autoPrunes[key] = true
		return
	}
	if s.autoPrunes == nil {
		s.autoPrunes = map[string]bool{}
	}
	s.autoPrunes[key] = false
	go func() {
		for {
			s.syncAndPrune(uid, agent, dir)
			s.autoPruneMu.Lock()
			if !s.autoPrunes[key] {
				delete(s.autoPrunes, key)
				s.autoPruneMu.Unlock()
				return
			}
			s.autoPrunes[key] = false
			s.autoPruneMu.Unlock()
		}
	}()
}

// syncAndPrune is one clean-up of the repository at dir.
func (s *server) syncAndPrune(uid int64, agent, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if synced, err := s.terminals.SyncBranch(ctx, uid, agent, terminalproto.BranchSync{Dir: dir}); err == nil {
		s.event(uid, "ui", "branch-sync", "", map[string]any{
			"machine": agent, "host": s.machineHost(uid, agent), "dir": dir,
			"base": synced.Base, "status": string(synced.Status), "automatic": true,
		})
	}
	var deleted []string
	skipped := map[string]bool{}
	for range maxAutoPrunePasses {
		plan, err := s.terminals.BranchPrunePlan(ctx, uid, agent, terminalproto.BranchPrunePlan{Dir: dir})
		if err != nil {
			logAutoPrune(agent, err)
			break
		}
		var targets []terminalproto.BranchPruneTarget
		for _, b := range plan.Branches {
			if b.Skip == "" && !skipped[b.Name] && !longLived.MatchString(b.Name) {
				targets = append(targets, terminalproto.BranchPruneTarget{Name: b.Name, OID: b.OID})
			}
		}
		if plan.Base == "" || len(targets) == 0 {
			break
		}
		result, err := s.terminals.PruneBranches(ctx, uid, agent, terminalproto.BranchPrune{Dir: dir, Base: plan.Base, Branches: targets})
		if err != nil {
			logAutoPrune(agent, err)
			break
		}
		deleted = append(deleted, result.Deleted...)
		for _, b := range result.Skipped {
			skipped[b.Name] = true
		}
		if !plan.More || len(result.Deleted) == 0 {
			break
		}
	}
	if len(deleted) > 0 || len(skipped) > 0 {
		s.event(uid, "ui", "branches-prune", "", map[string]any{
			"machine": agent, "host": s.machineHost(uid, agent), "dir": dir,
			"deleted": deleted, "skipped": len(skipped), "automatic": true,
		})
	}
}

// logAutoPrune says why a clean-up stopped, unless the machine is away or too old to be asked.
func logAutoPrune(agent string, err error) {
	if errors.Is(err, terminalbroker.ErrOffline) || errors.Is(err, terminalbroker.ErrBranchPruneUnsupported) {
		return
	}
	log.Printf("maintenance: prune merged branches on machine %s: %v", agent, err)
}
