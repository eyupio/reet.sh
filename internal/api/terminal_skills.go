package api

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/agentupdate"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// maxSkillInvocationName is the longest skill name, in runes, that is
// turned into text typed into a terminal.
const maxSkillInvocationName = 80

// SessionSkill is one entry of the per-session skill picker. Source is
// "machine" for a skill reet knows on the session's machine (an Active skill,
// or one in a project folder) and "new" for one New on this machine, which
// waits for the person to Keep or Archive it.
type SessionSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source"`
	Agent       string `json:"agent"`
	Native      bool   `json:"native"`
	OnMachine   bool   `json:"onMachine"`
	Invocation  string `json:"invocation"`
	// LibraryItem is the library item behind a library skill, "" for a skill
	// the library does not hold.
	LibraryItem string `json:"libraryItem,omitempty"`
}

// SessionSkills is the catalogue offered for one session.
type SessionSkills struct {
	Skills      []SessionSkill `json:"skills"`
	MachineSeen int64          `json:"machineSeen"`
	Host        string         `json:"host"`
	// AgentID is the session's machine, whose copy Keep takes.
	AgentID string `json:"agentId,omitempty"`
	// Note says why the session's agent loads fewer skills than the machine
	// holds; empty when nothing is held back.
	Note string `json:"note,omitempty"`
	// Missing names the Active library skills this agent has no copy of on
	// this machine, sorted by lower-cased name.
	Missing []string `json:"missing,omitempty"`
	// SyncState is what the machine's skill sync is doing (the Sync page's
	// state), so a missing skill can say why it has not arrived.
	SyncState string `json:"syncState,omitempty"`
	// Changed names the skills installed or removed on the machine since the
	// session started; Reload says what the agent needs to see them.
	Changed []string `json:"changed,omitempty"`
	Reload  string   `json:"reload,omitempty"`
	// Variables is what the start that the sheet is about gets of its project's variables, as that start decides it. Only
	// machineSkills fills it in, for the owner's browser.
	Variables *store.StartVariables `json:"variables,omitempty"`
}

// reloadNote is what a running session of tool needs done to see skills that
// changed on its machine, "" when the agent reads its folders afresh.
func reloadNote(tool string) string {
	switch tool {
	case "opencode":
		return "Restart this session to pick up changes."
	case "copilot", "antigravity":
		return "Run /skills reload in this session to pick up changes."
	case "pi":
		return "Run /reload in this session to pick up changes."
	}
	return ""
}

// skillInvocation returns the single line of text that asks an agent to
// use a skill, or "" when the name cannot be typed safely.
func skillInvocation(name, description string) string {
	if name == "" || utf8.RuneCountInString(name) > maxSkillInvocationName {
		return ""
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return ""
		}
	}
	desc := skillBlurb(description)
	if desc == "" {
		return "Use the " + name + " skill."
	}
	return "Use the " + name + " skill: " + desc
}

// maxSkillBlurb is the longest description, in runes, added to an invocation.
const maxSkillBlurb = 280

// skillBlurb makes a skill's own description safe to type on one line: runs of
// whitespace become one space, unprintable runes are dropped, and a long one is
// cut at a word with an ellipsis. It ends in punctuation.
func skillBlurb(description string) string {
	var b strings.Builder
	space := false
	for _, r := range description {
		switch {
		case unicode.IsSpace(r):
			space = true
		case unicode.IsPrint(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		}
	}
	out := b.String()
	if r := []rune(out); len(r) > maxSkillBlurb {
		out = string(r[:maxSkillBlurb])
		if i := strings.LastIndexByte(out, ' '); i > maxSkillBlurb/2 {
			out = out[:i]
		}
		return strings.TrimRight(out, " ,;:.") + "…"
	}
	if out != "" && !strings.ContainsAny(out[len(out)-1:], ".!?…") {
		out += "."
	}
	return out
}

// inProject reports whether dir is the project folder or inside it. Both are
// absolute paths as the machine reported them; /work/repo does not contain /work/repo2.
func inProject(dir, project string) bool {
	if dir == "" || project == "" {
		return false
	}
	dir, project = filepath.Clean(dir), filepath.Clean(project)
	if dir == project {
		return true
	}
	if !strings.HasSuffix(project, string(filepath.Separator)) {
		project += string(filepath.Separator)
	}
	return strings.HasPrefix(dir, project)
}

// newSkillFolderAgents names the agent each home skills folder belongs to, as
// a machine's skills report names the folder.
var newSkillFolderAgents = map[string]string{
	"~/.agents/skills":          "agents",
	"~/.claude/skills":          "claude",
	"~/.cursor/skills":          "cursor",
	"~/.config/opencode/skills": "opencode",
}

// antigravityReadsAgents is the first Antigravity version that reads reet's
// shared skills folder.
const antigravityReadsAgents = "1.5.16"

// sessionReads names the skill folders the session's agent loads, as the
// machine's skills report labels them: the agent's own first, then the shared
// folder and any other it reads. note says why a folder is left out or in doubt.
// structured is an OpenCode chat, which loads only its own folder.
func sessionReads(tool string, structured bool, agyVersion string) (reads []string, note string) {
	switch tool {
	case "claude":
		return []string{"claude"}, ""
	case "opencode":
		if structured {
			return []string{"opencode"}, "In a chat OpenCode loads only its own skills folder. Skills listed for other agents work in this session's terminal."
		}
		return []string{"opencode", "agents", "claude"}, ""
	case "antigravity":
		switch {
		case agyVersion == "":
			return []string{tool, "agents"}, "reet cannot tell which Antigravity version this machine runs. Skills need " + antigravityReadsAgents + " or newer."
		case agentupdate.VersionLess(agyVersion, antigravityReadsAgents):
			return []string{tool}, "Antigravity " + agyVersion + " does not read reet's skills folder. Update it to " + antigravityReadsAgents + " or newer."
		}
	}
	return []string{tool, "agents"}, ""
}

// buildSessionSkills builds the catalogue for a session whose agent loads the
// folders named in reads (see sessionReads), running in dir
// on host: native machine skills, other-agent machine skills (each with the
// session's project's own observed skills), then the skills New on this
// machine. An environment scoped to a project counts only when dir
// is that project or below it; a skill that no counting environment holds is
// not listed at all. MachineSeen still follows every environment on the
// machine, so the freshness line does not depend on where the session runs.
// A new skill is listed when agentID, the session's machine, reported it; it
// is in that machine's home folder, so the agent can use it there already.
func buildSessionSkills(reads []string, host, dir, agentID string, skills []store.Skill, news []store.NewSkill, projects ...store.ObservedProjectSkill) SessionSkills {
	out := SessionSkills{Skills: []SessionSkill{}, Host: host, AgentID: agentID}
	isNative := func(agent string) bool { return slices.Contains(reads, agent) }

	// One entry per name, from the library or the session's project. A name
	// seen more than once keeps the copy native to the session's tool, so it
	// stays insertable however the copies are ordered.
	byName := map[string]*SessionSkill{}
	var listed []*SessionSkill
	library := map[string]bool{}
	offer := func(entry SessionSkill, description string) {
		key := strings.ToLower(entry.Name)
		if entry.Native {
			entry.Invocation = skillInvocation(entry.Name, description)
		}
		if had := byName[key]; had != nil {
			if entry.Native {
				if !had.Native {
					had.Agent, had.Native, had.Invocation = entry.Agent, true, skillInvocation(had.Name, cmp.Or(had.Description, description))
				}
				// A native copy that is not the library item's (the project's
				// own skill) may be what the name loads, so the row claims no
				// library item: which copy wins is the agent's choice.
				if had.LibraryItem != entry.LibraryItem {
					had.LibraryItem = ""
				}
			}
			return
		}
		e := entry
		byName[key] = &e
		listed = append(listed, &e)
	}
	for _, sk := range skills {
		var here []store.Environment
		for _, e := range sk.Environments {
			if !strings.EqualFold(e.Host, host) {
				continue
			}
			if e.LastSeen > out.MachineSeen {
				out.MachineSeen = e.LastSeen
			}
			if e.Project == "" || inProject(dir, e.Project) {
				here = append(here, e)
			}
		}
		if len(here) == 0 {
			continue
		}
		library[strings.ToLower(sk.Name)] = true
		agent := here[0].Agent
		hasNative := false
		for _, e := range here {
			if isNative(e.Agent) {
				agent, hasNative = e.Agent, true
				break
			}
		}
		offer(SessionSkill{ID: sk.ID, Name: sk.Name, Description: sk.Description, Source: "machine", Agent: agent, Native: hasNative, OnMachine: true, LibraryItem: sk.LibraryItemID}, sk.Description)
	}
	// The session's project's own skills, as the machine observes them: they
	// belong to the repository, so the library has no item of them and they
	// need no Keep. A project copy native to the session's tool makes a
	// library entry of that name insertable too.
	for _, p := range projects {
		if !inProject(dir, p.Project) {
			continue
		}
		sum := sha256.Sum256([]byte(p.Project + "\x00" + p.Name))
		offer(SessionSkill{ID: "project:" + hex.EncodeToString(sum[:8]), Name: p.Name, Source: "machine", Agent: p.Agent, Native: isNative(p.Agent), OnMachine: true}, "")
	}
	var native, other, found []SessionSkill
	for _, e := range listed {
		if e.Native {
			native = append(native, *e)
		} else {
			other = append(other, *e)
		}
	}
	// A skill New on this machine keeps its row and its Keep even when the
	// repository has a skill of that name: the project's copy is listed above.
	for _, n := range news {
		if library[strings.ToLower(n.Name)] || agentID == "" {
			continue
		}
		agent, hasNative, here := "", false, false
		for _, c := range n.Copies {
			if c.AgentID != agentID {
				continue
			}
			here = true
			a := newSkillFolderAgents[c.Folder]
			if agent == "" {
				agent = a
			}
			if a != "" && isNative(a) {
				agent, hasNative = a, true
				break
			}
		}
		if !here {
			continue
		}
		entry := SessionSkill{ID: "new:" + n.Name, Name: n.Name, Source: "new", Agent: agent, Native: hasNative, OnMachine: true}
		if hasNative {
			entry.Invocation = skillInvocation(n.Name, "")
		}
		found = append(found, entry)
	}
	for _, group := range [][]SessionSkill{native, other, found} {
		sort.SliceStable(group, func(i, j int) bool {
			a, b := strings.ToLower(group[i].Name), strings.ToLower(group[j].Name)
			if a != b {
				return a < b
			}
			return group[i].ID < group[j].ID
		})
		out.Skills = append(out.Skills, group...)
	}
	return out
}

// terminalSessionSkills lists the skills a running session can use: those
// reet knows on its machine, then those New on it. Archived skills are off
// every machine and are not offered. It only reads.
func (s *server) terminalSessionSkills(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	session, agentID, host, err := s.sessionMachine(uid, r.PathValue("id"))
	if err != nil {
		terminalError(w, err)
		return
	}
	out, err := s.sessionSkillsFor(uid, session.Tool, session.Structured, agentID, host, session.Dir)
	if err != nil {
		terminalError(w, err)
		return
	}
	if out.AgentID != "" {
		if out.Changed, err = s.st.SkillsChangedOnMachineSince(uid, agentID, session.CreatedAt); err != nil {
			terminalError(w, err)
			return
		}
		if len(out.Changed) > 0 {
			out.Reload = reloadNote(session.Tool)
		}
	}
	writeJSON(w, 200, out)
}

// machineSkills lists the skills an agent would load on a machine before any
// session exists, for the start dialog: the same list a session there gets,
// for the agent in ?tool= (and ?chat=1 for a chat) running in ?dir=. It only reads. With ?start=1 it adds what such a
// start gets of its project's variables: in ?dir= for ?project= if that is named, or with ?vm= in that kept VM or a "new"
// one for ?project= or ?repo=.
func (s *server) machineSkills(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("agentId")
	tool := r.URL.Query().Get("tool")
	if !terminalproto.ValidID(agentID) {
		terminalError(w, terminalproto.ErrInvalid)
		return
	}
	if !terminalproto.ValidTool(tool) {
		writeErr(w, http.StatusBadRequest, "Choose an agent.")
		return
	}
	uid := s.uid(r)
	host, err := s.resolvedMachineHost(uid, agentID)
	if err != nil {
		terminalError(w, err)
		return
	}
	if host == "" {
		terminalError(w, terminalbroker.ErrDenied)
		return
	}
	out, err := s.sessionSkillsFor(uid, tool, r.URL.Query().Get("chat") == "1", agentID, host, r.URL.Query().Get("dir"))
	if err != nil {
		terminalError(w, err)
		return
	}
	if q := r.URL.Query(); q.Get("start") == "1" && s.terminals != nil {
		out.Variables = s.startVariables(uid, agentID, tool, q)
	}
	writeJSON(w, 200, out)
}

func (s *server) startVariables(uid int64, agentID, tool string, q url.Values) *store.StartVariables {
	project := q.Get("project")
	switch vm := q.Get("vm"); vm {
	case "":
		// The start itself finds the project that a typed folder is, this way.
		create := terminalproto.Create{Tool: tool, Dir: q.Get("dir"), ProjectID: project}
		s.isolateWorktree(uid, agentID, "", &create)
		return s.terminals.StartVars(uid, agentID, create.ProjectID, create.Dir)
	case "new":
		return s.terminals.VMStartVars(uid, agentID, project, q.Get("repo"))
	default:
		return s.terminals.StartVars(uid, vm, project, "")
	}
}

// sessionSkillsFor builds the catalogue for an agent running in dir on the
// machine agentID, whose alias-resolved name is host ("" when the machine is
// not among the account's agents: no machine skills). structured is a chat.
// Missing names the Active library skills the agent has no native copy of
// there, and those reet holds no copy of at all.
func (s *server) sessionSkillsFor(uid int64, tool string, structured bool, agentID, host, dir string) (SessionSkills, error) {
	if host == "" {
		reads, note := sessionReads(tool, structured, "")
		out := buildSessionSkills(reads, "", dir, "", nil, nil)
		out.Note = note
		return out, nil
	}
	// The machine inventory is the one source of truth for what is installed.
	// ListFor would also hide a private draft's installed copy (shelf visibility),
	// so the picker would keep reporting it as not on the machine.
	skills, err := s.st.InstalledSkillsFor(uid, host)
	if err != nil {
		return SessionSkills{}, err
	}
	now := time.Now()
	page, err := s.st.SkillsPageFor(uid, store.SkillActive, now)
	if err != nil {
		return SessionSkills{}, err
	}
	// Except for a VM, which sends no inventory: its skills report says.
	vm, seen, copies, err := s.st.VMSkillsFor(uid, host)
	if err != nil {
		return SessionSkills{}, err
	}
	if vm {
		skills = reportedSkills(page.Skills, copies, host, seen)
	}
	news, err := s.st.NewOnMachinesFor(uid)
	if err != nil {
		return SessionSkills{}, err
	}
	projects, err := s.st.ObservedProjectSkillsFor(uid, agentID)
	if err != nil {
		return SessionSkills{}, err
	}
	agyVersion := ""
	if tool == "antigravity" {
		models, ok, err := s.st.MachineModelsFor(uid, agentID, "antigravity")
		if err != nil {
			return SessionSkills{}, err
		}
		if ok {
			agyVersion = models.AgentVersion
		}
	}
	reads, note := sessionReads(tool, structured, agyVersion)
	out := buildSessionSkills(reads, host, dir, agentID, activeOnly(skills), news, projects...)
	out.Note = note
	desired, err := s.st.DesiredSkillsFor(uid, now)
	if err != nil {
		return SessionSkills{}, err
	}
	have := map[string]bool{}
	for _, sk := range out.Skills {
		if sk.Native {
			have[strings.ToLower(sk.Name)] = true
		}
	}
	listed := map[string]string{}
	for _, d := range desired.Active {
		if k := strings.ToLower(d.Name); !have[k] {
			listed[k] = d.Name
		}
	}
	// A skill reet holds no copy of is due on no machine, so no desired list has it.
	for _, row := range page.Skills {
		if k := strings.ToLower(row.Name); !row.HasCopy && !have[k] {
			listed[k] = row.Name
		}
	}
	for _, k := range slices.Sorted(maps.Keys(listed)) {
		out.Missing = append(out.Missing, listed[k])
	}
	machines, err := s.st.SyncMachinesFor(uid, now)
	if err != nil {
		return SessionSkills{}, err
	}
	for _, m := range machines {
		if m.AgentID == agentID {
			out.SyncState = m.State
		}
	}
	return out, nil
}

// reportedSkills are the library skills in rows with the copies of each that a
// VM on host, last heard from at seen, reported, as an inventory would list them.
func reportedSkills(rows []store.SkillPageRow, copies []store.SkillReportEntry, host string, seen int64) []store.Skill {
	var out []store.Skill
	for _, row := range rows {
		sk := store.Skill{ID: cmp.Or(row.ShelfID, row.ID), Name: row.Name, Description: row.Description, LibraryItemID: row.ID}
		for _, c := range copies {
			if strings.EqualFold(c.Name, row.Name) {
				sk.Environments = append(sk.Environments, store.Environment{Agent: newSkillFolderAgents[c.Folder], Host: host, LastSeen: seen})
			}
		}
		out = append(out, sk)
	}
	return out
}

// activeOnly drops the skills whose library item is Archived: they are coming
// off every machine and are not offered.
func activeOnly(skills []store.Skill) []store.Skill {
	out := skills[:0:0]
	for _, sk := range skills {
		if sk.Status != store.SkillArchived {
			out = append(out, sk)
		}
	}
	return out
}

// sessionMachine resolves a session the account owns and the machine it runs
// on. host is "" when the session's machine is not among the account's agents;
// otherwise it is the alias-resolved machine name. An unknown or foreign
// session is terminalbroker.ErrDenied, the sibling routes' answer.
func (s *server) sessionMachine(uid int64, id string) (session store.TerminalSession, agentID, host string, err error) {
	session, err = s.st.TerminalSessionFor(uid, id)
	if err != nil {
		return session, "", "", terminalbroker.ErrDenied
	}
	if host, err = s.resolvedMachineHost(uid, session.AgentID); err != nil {
		return session, "", "", err
	}
	return session, session.AgentID, host, nil
}

// resolvedMachineHost is the alias-resolved name of the account's machine agentID, or
// "" when it is not among the account's agents.
func (s *server) resolvedMachineHost(uid int64, agentID string) (string, error) {
	agents, err := s.st.SyncAgentsWithVMsFor(uid)
	if err != nil {
		return "", err
	}
	for _, a := range agents {
		if a.ID == agentID {
			if a.Host == "" {
				return "", nil
			}
			return s.st.ResolveMachineHostFor(uid, a.Host)
		}
	}
	return "", nil
}

// terminalSkillUsed records that a person inserted a skill from the session's
// Skills list, so the session shows it was used and the project's next session
// leads with it. skillId is a row of the session's own list; a row that is not
// there answers 404, and a row with no library item (a project or New skill)
// answers 204 with nothing recorded.
func (s *server) terminalSkillUsed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SkillID string `json:"skillId"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	id := r.PathValue("id")
	session, agentID, host, err := s.sessionMachine(uid, id)
	if err != nil {
		terminalError(w, err)
		return
	}
	list, err := s.sessionSkillsFor(uid, session.Tool, session.Structured, agentID, host, session.Dir)
	if err != nil {
		terminalError(w, err)
		return
	}
	var row *SessionSkill
	for i := range list.Skills {
		if in.SkillID != "" && list.Skills[i].ID == in.SkillID {
			row = &list.Skills[i]
			break
		}
	}
	if row == nil {
		writeErr(w, 404, "That skill is not in this session's list.")
		return
	}
	if row.LibraryItem != "" {
		item, err := s.st.LibraryItemFor(uid, row.LibraryItem)
		if err != nil {
			writeErr(w, 404, "That skill is not in your library.")
			return
		}
		sk := skillbuddy.Skill{ID: "library:" + item.ID, Name: item.Name, Source: "personal", Revision: item.RevisionID, Reason: "Inserted from Skills.", State: "drafted"}
		if err = s.st.RecordSkillBuddyFor(uid, "session:"+session.ID, session.ID, "", sk); err != nil {
			writeErr(w, 500, "The skill could not be recorded.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
