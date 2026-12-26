package api

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// A reet microVM ends by itself once what it was made for is done (sweepDoneVM). Under that is this scheduled task, a
// safety net for the ones that were left: shut down with their disk before that rule, or for a pipeline nobody tried
// again. Beside it is the list a person cleans up from: every VM there is, what uses it and why it is still there.

type maintVM struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Host   string `json:"host"`
	HostID string `json:"hostId"`
	// State is "running", "off" (shut down, disk kept) or "away" (called running, and not answering).
	State   string `json:"state"`
	Project string `json:"project"`
	// UsedBy says what uses it now, "" when nothing does, and Because why it is still there then.
	UsedBy    string `json:"usedBy"`
	Because   string `json:"because"`
	LastUsed  int64  `json:"lastUsed"`
	DiskBytes int64  `json:"diskBytes"`
	// Automatic says the scheduled clean-up destroys it once nothing has used it for long enough.
	Automatic bool `json:"automatic"`

	vm, host store.SyncAgent
	project  store.FolderProject
}

// accountVMs lists the account's VMs, the longest unused first.
func (s *server) accountVMs(uid int64) ([]maintVM, error) {
	agents, err := s.st.SyncAgentsWithVMsFor(uid)
	if err != nil {
		return nil, err
	}
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		return nil, err
	}
	out := []maintVM{}
	for _, vm := range agents {
		host := slices.IndexFunc(agents, func(a store.SyncAgent) bool { return a.ID == vm.ParentID })
		if vm.ParentID == "" || vm.GoneAt != 0 || host < 0 {
			continue
		}
		name, _, _ := strings.Cut(vm.Host, ".")
		v := maintVM{ID: vm.ID, Name: name, Host: agents[host].Host, HostID: vm.ParentID, State: "running", LastUsed: vm.KeptAt, DiskBytes: vm.KeptBytes,
			vm: vm, host: agents[host], project: store.FolderProject{Host: vm.ID}}
		switch {
		case vm.KeptAt != 0:
			v.State = "off"
		case !s.terminals.Ready(uid, vm.ID):
			v.State = "away"
		}
		for _, p := range projects {
			if p.Host == vm.ID && (v.project.ID == "" || p.Temporary) {
				v.project = p
			}
		}
		v.Project = v.project.Name
		newest, err := s.st.NewestTerminalSessionOn(uid, vm.ID)
		if err != nil {
			return nil, err
		}
		v.LastUsed = max(v.LastUsed, newest, v.project.CreatedAt)
		if v.UsedBy, err = s.vmUsedBy(uid, v.project); err != nil {
			return nil, err
		}
		landed := ""
		if v.project.CopiedFrom != "" && vm.KeptAt != 0 {
			if landed, err = s.workLanded(uid, vm.ParentID, name); err != nil {
				return nil, err
			}
		}
		v.Automatic = v.project.Temporary && (v.project.CopiedFrom == "" || landed != "")
		if v.UsedBy == "" {
			v.Because = s.vmStaysBecause(uid, v)
		}
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b maintVM) int { return cmp.Compare(a.LastUsed, b.LastUsed) })
	return out, nil
}

// vmCameIntoUse says what uses the VM id now, for whoever would end it only while nothing does; "" when nothing does.
// Its answer holds only under endingVM.
func (s *server) vmCameIntoUse(uid int64, id string) (string, error) {
	vms, err := s.accountVMs(uid)
	if err != nil {
		return "", err
	}
	for _, v := range vms {
		if v.ID == id && v.UsedBy != "" {
			return "It came into use, so it was left. " + v.UsedBy, nil
		}
	}
	return "", nil
}

// vmUsedBy says what uses the VM p is on, "" when nothing does.
func (s *server) vmUsedBy(uid int64, p store.FolderProject) (string, error) {
	live, err := s.st.LiveTerminalSessionIDsOn(uid, []string{p.Host})
	switch {
	case err != nil:
		return "", err
	case len(live) == 1:
		return "1 session is running in it.", nil
	case len(live) > 1:
		return strconv.Itoa(len(live)) + " sessions are running in it.", nil
	case p.ID != "" && s.temporaryInUse(uid, p):
		return "A Factory pipeline works in it.", nil
	case s.vmInUse(uid, p):
		return "A start or another project uses it.", nil
	}
	return "", nil
}

// vmStaysBecause says why the VM v, which nothing uses, is still there.
func (s *server) vmStaysBecause(uid int64, v maintVM) string {
	switch {
	case v.vm.KeptBecause != "":
		return v.vm.KeptBecause
	case v.project.KeptBecause != "":
		return v.project.KeptBecause
	case v.project.ID == "":
		return "It belongs to no start or pipeline, so only you remove it."
	case !v.project.Temporary:
		return "You kept its project, so only you remove it."
	case !s.terminals.Ready(uid, v.HostID):
		return v.Host + " is not connected, so reet cannot remove it yet."
	case v.project.CopiedFrom != "":
		return "Nothing uses it now. reet brings its work back to your project's folder, then removes it."
	}
	return "Nothing uses it now. reet removes it shortly."
}

func (s *server) maintenanceVMs(w http.ResponseWriter, r *http.Request) {
	items, err := s.accountVMs(s.uid(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// runVMSweep destroys every account's VMs that nothing has used for the task's days and that reet made for one start
// or pipeline. What a person kept, made by hand or copied a folder into and has not got back is theirs to end. The
// first run ever only counts: the ones kept before there was such a task were promised their disk, and a person has
// until the next run to look.
func (s *server) runVMSweep(now time.Time, first bool) {
	users, err := s.st.ListUsers()
	if err != nil {
		return
	}
	wait := time.Duration(s.maintSettings(maintVMs).MinAgeDays) * 24 * time.Hour
	sum := sweepSummary{At: now.UnixMilli()}
	for _, u := range users {
		vms, err := s.accountVMs(u.ID)
		if err != nil {
			sum.Failed++
			continue
		}
		for _, v := range vms {
			switch {
			case !v.Automatic || v.UsedBy != "" || now.Sub(time.UnixMilli(v.LastUsed)) < wait:
				continue
			case first:
				sum.Due++
				continue
			case !s.terminals.Ready(u.ID, v.HostID):
				sum.Unreachable++
				continue
			}
			s.endIdleVM(u.ID, v.project, func() {
				// The list is a while old. A VM that runs, as one started again since, still gets the wait of any other, and
				// one that a pipeline can still be tried again in is the look's to shut down with its disk first.
				vm, host, ok := s.vmHostOf(u.ID, v.ID)
				newest, err := s.st.NewestTerminalSessionOn(u.ID, v.ID)
				retry, unread := s.mayTryAgain(u.ID, v.project)
				if !ok || err != nil || vm.KeptAt == 0 && (retry || unread != nil || vmIdleFor(v.ID, newest, now) < temporaryCheckEvery) {
					return
				}
				if s.destroyDoneVM(u.ID, v.project, vm, host, func(because string) { _ = s.st.SetFolderProjectKeptFor(u.ID, v.project.ID, because) }) {
					sum.Removed++
				} else {
					sum.Failed++
				}
			})
		}
	}
	s.saveSweep(maintVMs, sum)
}
