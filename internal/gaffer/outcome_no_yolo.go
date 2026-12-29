package gaffer

import (
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
)

// noYolo is the project that keeps a pipeline of an outcome off YOLO, or nil: the one the outcome is for, or one that
// holds the place the pipeline works in, or will once it has its microVM. The zero pipeline asks for one not planned
// yet. It reads the store, so it is never asked inside a write.
func (s *Service) noYolo(o store.GafferOutcome, item store.GafferOutcomeSession) (*store.FolderProject, error) {
	p, err := s.store.NoYoloProjectFor(o.OwnerID, o.AgentID, o.ProjectID, o.Dir)
	if p != nil || err != nil {
		return p, err
	}
	if needsVM(o, item) {
		return s.store.NoYoloVMSourceFor(o.OwnerID, o.AgentID, o.ProjectID, "")
	}
	agentID, projectID, dir := o.MachineFor(item)
	if item.WorkDir != "" {
		dir = item.WorkDir
	}
	return s.store.NoYoloProjectFor(o.OwnerID, agentID, projectID, dir)
}

// yoloRefusal is why a pipeline may not run on YOLO, or "" when it may: its project does not allow it, or Allow YOLO is
// off in Settings. then follows that, and undone is what did not happen when either could not be read, which is never
// taken for off.
func (s *Service) yoloRefusal(o store.GafferOutcome, item store.GafferOutcomeSession, then, undone string) string {
	p, err := s.noYolo(o, item)
	if err != nil {
		return "reet could not read whether this project allows YOLO, so " + undone + ". Try again."
	}
	if p != nil {
		return p.Name + " does not allow YOLO" + then
	}
	v, err := s.store.GetSetting("terminal_allow_yolo")
	if err != nil {
		return "reet could not read whether Settings allows YOLO, so " + undone + ". Try again."
	}
	if v != "1" {
		return "YOLO is turned off in Settings" + then
	}
	return ""
}

// askMeHow is how a person has the stage a pipeline has in hand ask them.
func askMeHow(item store.GafferOutcomeSession) string {
	if item.Stage < len(item.Stages) {
		return "Set this stage to Ask me"
	}
	return "Put this run on Ask me"
}

// againOnYolo refuses a stage that would start again on YOLO where its project or Settings does not allow it, or is nil.
// It is asked before the session the stage has now is ended.
func (s *Service) againOnYolo(o store.GafferOutcome, item store.GafferOutcomeSession) error {
	if !pieceYolo(o, item) {
		return nil
	}
	first := strings.Replace(askMeHow(item), "this stage", "the stage", 1) + " first."
	if why := s.yoloRefusal(o, item, ", and this stage would start again on it. Nothing was changed. "+first, "nothing was changed"); why != "" {
		return invalid("yolo", why)
	}
	return nil
}

// startsOnYolo stops a pipeline about to ask for a session, or for the microVM it would work in, on YOLO where its
// project or Settings does not allow it. It is asked once the pipeline has its place, and there is room for its microVM,
// so one still waiting for either goes on waiting. refused is whether it did, and proceed is then runOutcomeSession's answer.
func (s *Service) startsOnYolo(o store.GafferOutcome, item store.GafferOutcomeSession) (refused, proceed bool) {
	if !pieceYolo(o, item) {
		return false, true
	}
	why := s.yoloRefusal(o, item, ". "+askMeHow(item)+", then try again.", "nothing was started")
	if why == "" {
		return false, true
	}
	staged := item.Stage < len(item.Stages)
	state, note := "failed", "Not started: "+why
	if staged && item.Stage > 0 {
		state, note = "unfollowed", "The "+item.Stages[item.Stage].Label()+" stage was not started: "+why
	}
	wrote := false
	change := setOutcomeSession(item, state, note, &wrote, func(row *store.GafferOutcomeSession) {
		// As for any merge that is known to have started nothing: Try again waits at Ready to merge.
		if staged && item.Stages[item.Stage].Kind == "merge" {
			row.MergeApproved = false
		}
	})
	after, err := s.outcomeStep(o.OwnerID, o.ID, func(now *store.GafferOutcome) bool {
		wrote = false
		// The merge gates take a while. Taken off YOLO meanwhile, it is read afresh and goes on.
		if slices.ContainsFunc(now.Sessions, func(row store.GafferOutcomeSession) bool { return row.Key == item.Key && !pieceYolo(*now, row) }) {
			return false
		}
		return change(now)
	})
	if err == nil && wrote {
		s.auditPipeline(after, item.Key)
	}
	return true, err == nil
}
