package api

import "time"

// stageMark is one stage of a start and when the server noted it. The stages
// are the clone's, the machine's, and the server's own "there" (the machine
// is ready), "cloned" (the code is in place), "noskills" (carried on without
// them) and "ready" (everything the last step needs is there).
type stageMark struct {
	Stage string
	At    time.Time
}

// startShape is what a start is made of, which decides the steps it has.
type startShape struct {
	Code   bool // has a Code step
	Clone  bool // a clone or copy fills the Code step, or images come after it
	Skills bool // has a Skills step
	Shell  bool // ends at a plain shell, not an agent
}

type startStep struct {
	Name  string `json:"name"`            // machine, code, skills, agent, shell
	State string `json:"state"`           // waiting, running, paused, done, skipped, failed, stopped
	Stage string `json:"stage,omitempty"` // the newest stage of a step that is not done
	Began int64  `json:"began,omitempty"` // Unix ms
	Ended int64  `json:"ended,omitempty"`
}

// startSteps turns the stages of a start into its steps. state is where the
// start as a whole is (starting, paused, stopping, started, failed or
// stopped) and ended when it got there, zero while it has not ended. A time
// that is not known is left out.
func startSteps(shape startShape, began time.Time, marks []stageMark, state string, ended time.Time) []startStep {
	const machine, code, skills, last = 0, 1, 2, 3
	has := [4]bool{machine: true, code: shape.Code, skills: shape.Skills, last: true}
	steps := [4]startStep{{Name: "machine"}, {Name: "code"}, {Name: "skills"}, {Name: "agent"}}
	if shape.Shell {
		steps[last].Name = "shell"
	}
	for i := range steps {
		steps[i].State = "waiting"
	}
	var from, to [4]time.Time
	from[machine] = began
	at, skipped := machine, false
	for _, m := range marks {
		step, stage := machine, m.Stage // vm, connect
		switch m.Stage {
		case "there": // The server's own marks end a step and say nothing about the next.
			step, stage = code, ""
		case "cloned":
			step, stage = skills, ""
		case "noskills", "ready":
			step, stage = last, ""
		case stageClone:
			step = code
		case stageSkills:
			step = skills
		case "resolving", "worktree":
			if step = code; !shape.Code || shape.Clone {
				step = last
			}
		case "starting", "confirming":
			step = last
		}
		// A step the shape lacks: the server's own marks move on past it, and
		// any other stage belongs to no step here.
		for stage == "" && !has[step] {
			step++
		}
		if !has[step] || step < at {
			continue
		}
		if step > at && m.Stage == "noskills" {
			skipped = true
		}
		for ; at < step; at++ {
			steps[at].State, steps[at].Stage = "done", ""
			to[at], from[at+1] = m.At, m.At
		}
		if stage != "" {
			steps[at].Stage = stage
		}
	}
	if skipped {
		steps[skills].State = "skipped"
	}
	switch state {
	case "started":
		if at < last {
			from[at] = time.Time{} // Nothing said when this step gave way to the next.
		} else {
			to[last] = ended
		}
		for i := at; i <= last; i++ {
			steps[i].State, steps[i].Stage = "done", ""
		}
	case "starting", "stopping":
		steps[at].State = "running"
	default:
		steps[at].State, to[at] = state, ended
	}
	var out []startStep
	for i, step := range steps {
		if !has[i] {
			continue
		}
		if !from[i].IsZero() && from[i].UnixMilli() != to[i].UnixMilli() {
			step.Began = from[i].UnixMilli()
			if !to[i].IsZero() {
				step.Ended = to[i].UnixMilli()
			}
		}
		out = append(out, step)
	}
	return out
}
