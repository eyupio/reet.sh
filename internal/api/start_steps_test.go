package api

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStartSteps(t *testing.T) {
	began := time.Unix(1_800_000_000, 0)
	at := func(sec int) time.Time { return began.Add(time.Duration(sec) * time.Second) }
	// "vm 0, connect 9" as marks.
	marksOf := func(s string) (marks []stageMark) {
		for _, m := range strings.Split(s, ", ") {
			stage, sec, _ := strings.Cut(m, " ")
			n, err := strconv.Atoi(sec)
			if err != nil {
				t.Fatalf("mark %q: %v", m, err)
			}
			marks = append(marks, stageMark{stage, at(n)})
		}
		return marks
	}
	// "code running 14- (clone)", as the plan's table has it.
	show := func(steps []startStep) string {
		var out []string
		offset := func(ms int64) int64 { return (ms - began.UnixMilli()) / 1000 }
		for _, s := range steps {
			line := s.Name + " " + s.State
			if s.Began != 0 {
				line += fmt.Sprintf(" %d-", offset(s.Began))
			}
			if s.Ended != 0 {
				line += fmt.Sprint(offset(s.Ended))
			}
			if s.Stage != "" {
				line += " (" + s.Stage + ")"
			}
			out = append(out, line)
		}
		return strings.Join(out, ", ")
	}

	agentVM := startShape{Code: true, Clone: true, Skills: true}
	onMachine := startShape{Code: true}
	emptyShell := startShape{Shell: true}
	codeShell := startShape{Code: true, Clone: true, Shell: true}
	const whole = "vm 0, connect 9, clone 14, cloned 41, skills 41, resolving 45, starting 46"
	for _, c := range []struct {
		name  string
		shape startShape
		marks string
		state string
		ended int // 0: not ended
		want  string
	}{
		{"VM agent with skills", agentVM, whole, "started", 52, "machine done 0-14, code done 14-41, skills done 41-45, agent done 45-52"},
		{"still at clone", agentVM, "vm 0, connect 9, clone 14", "starting", 0, "machine done 0-14, code running 14- (clone), skills waiting, agent waiting"},
		{"failed at clone", agentVM, "vm 0, connect 9, clone 14", "failed", 30, "machine done 0-14, code failed 14-30 (clone), skills waiting, agent waiting"},
		{"paused at skills", agentVM, "vm 0, connect 9, clone 14, cloned 41", "paused", 0, "machine done 0-14, code done 14-41, skills paused 41-, agent waiting"},
		{"without skills", agentVM, "vm 0, clone 14, cloned 41, skills 41, noskills 95, starting 96", "starting", 0, "machine done 0-14, code done 14-41, skills skipped 41-95, agent running 95- (starting)"},
		{"on the machine", onMachine, "there 0, worktree 1, starting 3", "started", 5, "machine done, code done 0-3, agent done 3-5"},
		{"on the machine, no stages", onMachine, "there 0", "started", 5, "machine done, code done, agent done"},
		{"a later stage for an earlier step", onMachine, "there 0, starting 3, worktree 4", "starting", 0, "machine done, code done 0-3, agent running 3- (starting)"},
		{"empty VM, shell", emptyShell, "vm 0, cloned 14, starting 14", "started", 16, "machine done 0-14, shell done 14-16"},
		{"stopped while making the VM", agentVM, "vm 0", "stopped", 20, "machine stopped 0-20 (vm), code waiting, skills waiting, agent waiting"},
		{"a skills stage for a shell", codeShell, "vm 0, connect 9, clone 14, skills 41", "starting", 0, "machine done 0-14, code running 14- (clone), shell waiting"},
		{"a shell with code", codeShell, "vm 0, connect 9, clone 14, skills 41, cloned 86, starting 87", "started", 88, "machine done 0-14, code done 14-86, shell done 86-88"},
		{"failed after its skills", agentVM, "vm 0, connect 9, clone 14, skills 41, ready 45", "failed", 46, "machine done 0-14, code done 14-41, skills done 41-45, agent failed 45-46"},
		{"paused after its skills", agentVM, "vm 0, connect 9, clone 14, skills 41, ready 45", "paused", 0, "machine done 0-14, code done 14-41, skills done 41-45, agent paused 45-"},
		{"paused for its skills", agentVM, "vm 0, connect 9, clone 14, skills 41", "paused", 0, "machine done 0-14, code done 14-41, skills paused 41- (skills), agent waiting"},
		{"refused on the machine", onMachine, "there 0, ready 0", "failed", 3, "machine done, code done, agent failed 0-3"},
		{"stopping", agentVM, "vm 0", "stopping", 0, "machine running 0- (vm), code waiting, skills waiting, agent waiting"},
	} {
		var ended time.Time
		if c.ended != 0 {
			ended = at(c.ended)
		}
		if got := show(startSteps(c.shape, began, marksOf(c.marks), c.state, ended)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	if got := show(startSteps(onMachine, began, nil, "starting", time.Time{})); got != "machine running 0-, code waiting, agent waiting" {
		t.Errorf("just begun: %s", got)
	}
}

func TestACloneKeepsItsStagesWithTheirTimes(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := &repoClones{}
	c.setClock(func() time.Time { return now })
	id, _, _, err := c.start(cloneJob{uid: 1, vm: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.active.Done()
	c.stage(id, stageVM)
	before, _ := c.lookup(1, id)
	now = now.Add(9 * time.Second)
	c.stage(id, stageConnect)
	after, _ := c.lookup(1, id)
	want := []stageMark{{stageVM, now.Add(-9 * time.Second)}, {stageConnect, now}}
	if !slices.Equal(after.marks, want) || !slices.Equal(before.marks, want[:1]) || after.stage != stageConnect {
		t.Fatalf("before %v, after %v at %q", before.marks, after.marks, after.stage)
	}
}
