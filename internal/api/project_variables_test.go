package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// varValue is long enough to be stood in for, as a real token is. Whatever is searched is searched for varMarker.
const (
	varMarker = "reet-marker-7f3a9c21d4"
	varValue  = "value-" + varMarker + "-value"
)

// varsMachine is a machine that keeps variables as the real one does: project, then name, then value.
type varsMachine struct {
	*browseAPI
	project store.FolderProject
	keptMu  sync.Mutex
	kept    map[string]map[string]string
}

func varsCaps() terminalproto.Capabilities {
	caps := browseCaps()
	caps.ProjectVars, caps.ProjectVarsStart = true, true
	return caps
}

func varsFixture(t *testing.T) *varsMachine {
	t.Helper()
	f := &varsMachine{browseAPI: browseAPIFixture(t, varsCaps()), kept: map[string]map[string]string{}}
	f.srv.s.folderWrites = auth.NewLimiter(1000, time.Minute)
	f.answering(f.keep)
	f.project = f.addProject(t, f.agent, "/home/tester/site")
	return f
}

func (f *varsMachine) addProject(t *testing.T, host, dir string) store.FolderProject {
	t.Helper()
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: host, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *varsMachine) keep(body terminalproto.Body) terminalproto.Body {
	v, ok := body.(terminalproto.ProjectVars)
	if !ok {
		return terminalproto.Result{Code: terminalproto.OK}
	}
	f.keptMu.Lock()
	defer f.keptMu.Unlock()
	switch {
	case v.Remove && v.Name == "":
		delete(f.kept, v.Project)
	case v.Remove:
		delete(f.kept[v.Project], v.Name)
	default:
		if f.kept[v.Project] == nil {
			f.kept[v.Project] = map[string]string{}
		}
		f.kept[v.Project][v.Name] = v.Value
	}
	return terminalproto.ProjectVarsResult{}
}

func (f *varsMachine) onMachine(project string) int {
	f.keptMu.Lock()
	defer f.keptMu.Unlock()
	return len(f.kept[project])
}

// asks is how many variable messages the machine was sent.
func (f *varsMachine) asks() (n int) {
	for _, body := range f.sentRequests() {
		if _, ok := body.(terminalproto.ProjectVars); ok {
			n++
		}
	}
	return n
}

func (f *varsMachine) do(t *testing.T, method, path, body string, headers ...string) (int, map[string]any, string) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code == 200 && strings.Contains(path, "/variables") && w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("a project's variables may be cached")
	}
	return w.Code, out, w.Body.String()
}

func (f *varsMachine) path(name string) string {
	path := "/api/v2/folder-projects/" + f.project.ID + "/variables"
	if name != "" {
		path += "/" + name
	}
	return path
}

const routedBody = `{"value":"` + varValue + `","routes":["owton.io"],"real":false}`

func (f *varsMachine) put(t *testing.T, name string) {
	t.Helper()
	if code, _, raw := f.do(t, "PUT", f.path(name), routedBody); code != 200 {
		t.Fatal("put", name, code, raw)
	}
}

func (f *varsMachine) disconnect(t *testing.T) {
	t.Helper()
	f.peers[f.agent].Close()
	<-f.peers[f.agent].Done()
}

func (f *varsMachine) rows(t *testing.T) []store.ProjectVariable {
	t.Helper()
	rows, err := f.st.ProjectVariablesFor(f.uid, f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (f *varsMachine) removing(t *testing.T, what string, names ...string) {
	t.Helper()
	var got []string
	for _, v := range f.rows(t) {
		if !v.Removing {
			t.Errorf("%s: %s is not marked for removal", what, v.Name)
		}
		got = append(got, v.Name)
	}
	if !slices.Equal(got, names) {
		t.Errorf("%s: being removed %v, want %v", what, got, names)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not in time:", what)
		}
	}
}

func TestProjectVariableRoutesTakeOnlyTheOwnersBrowser(t *testing.T) {
	f := varsFixture(t)
	f.put(t, "OWTON_TOKEN")
	soon := time.Now().Add(time.Hour).UnixMilli()
	mcp, session := "reet_mcp_"+terminalbroker.ID(), terminalproto.SessionMCPTokenPrefix+terminalbroker.ID()
	if _, err := f.st.CreateMCPConnection(f.uid, "Desk", "write", auth.HashToken(mcp), soon); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.CreateMCPConnectionOfKind(f.uid, store.MCPSessionKind, "Stage", "read", auth.HashToken(session), soon); err != nil {
		t.Fatal(err)
	}
	stranger, err := f.st.CreateUser("other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := f.st.CreateUser("viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	owner, sent := f.cookie, f.asks()
	for _, route := range [][3]string{{"GET", f.path(""), ""}, {"PUT", f.path("OWTON_TOKEN"), routedBody}, {"DELETE", f.path("OWTON_TOKEN"), ""}} {
		for _, tc := range []struct {
			what, cookie string
			want         []int
			headers      []string
		}{
			{"an API token", owner, []int{403}, []string{"Authorization", "Bearer fixture-owner"}},
			{"an API token in reet's header", owner, []int{403}, []string{"X-Reet-Token", "fixture-owner"}},
			{"an API token alone", "", []int{401, 403}, []string{"Authorization", "Bearer fixture-owner"}},
			{"an MCP token", owner, []int{401, 403}, []string{"Authorization", "Bearer " + mcp}},
			{"an MCP token alone", "", []int{401, 403}, []string{"Authorization", "Bearer " + mcp}},
			{"a session token", owner, []int{401, 403}, []string{"Authorization", "Bearer " + session}},
			{"a session token alone", "", []int{401, 403}, []string{"Authorization", "Bearer " + session}},
			{"nobody", "", []int{401}, nil},
			{"another account", terminalLogin(t, f.st, stranger.ID), []int{404}, nil},
			{"a read-only account", terminalLogin(t, f.st, viewer.ID), []int{403}, nil},
			{"another origin", owner, []int{403}, []string{"Origin", "https://elsewhere.example"}},
			{"another site", owner, []int{403}, []string{"Sec-Fetch-Site", "cross-site"}},
		} {
			f.cookie = tc.cookie
			code, _, raw := f.do(t, route[0], route[1], route[2], tc.headers...)
			if !slices.Contains(tc.want, code) || strings.Contains(raw, "OWTON_TOKEN") {
				t.Errorf("%s %s: %d %s", tc.what, route[0], code, raw)
			}
		}
	}
	f.cookie = owner
	if f.asks() != sent {
		t.Error("a refused request reached the machine")
	}
	if rows := f.rows(t); len(rows) != 1 || rows[0].Removing {
		t.Errorf("a refused request changed %+v", rows)
	}
	f.srv.s.folderWrites = auth.NewLimiter(1, time.Minute)
	if code, _, raw := f.do(t, "GET", f.path(""), ""); code != 200 {
		t.Fatal("the owner", code, raw)
	}
	if code, out, _ := f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody); code != 429 || out["code"] != "project_rate_limited" {
		t.Error("past the write limit", code, out)
	}
	f.srv.s.authMode = AuthToken
	if code, _, _ := f.do(t, "GET", f.path(""), "", "Authorization", "Bearer fixture-owner"); code == 200 {
		t.Error("listed without accounts")
	}
}

func TestSavingAProjectVariableKeepsItsNameAndNeverItsValue(t *testing.T) {
	f := varsFixture(t)
	logged := captureLog(t)
	before := time.Now().UnixMilli()
	code, out, raw := f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody)
	if code != 200 || out["state"] != "ready" || out["reason"] != "" || len(out["heldBy"].([]any)) != 0 {
		t.Fatal(code, raw)
	}
	// What the page says of a name as it is typed, and when it is full, comes from here.
	refused := out["refused"].(map[string]any)
	if refused["names"].(map[string]any)["GH_TOKEN"] == nil || refused["starts"].(map[string]any)["GIT_"] == nil || out["most"] != float64(terminalproto.MaxProjectVars) {
		t.Error("the rules", raw)
	}
	listed := out["variables"].([]any)[0].(map[string]any)
	if at := int64(listed["setAt"].(float64)); at < before || at > time.Now().UnixMilli() {
		t.Error("setAt", at)
	}
	delete(listed, "setAt")
	if got := fmt.Sprint(listed); got != "map[name:OWTON_TOKEN real:false removing:false routes:[owton.io]]" {
		t.Error("listed", got)
	}
	if code, _, raw := f.do(t, "PUT", f.path("DATABASE_URL"), `{"value":"`+varMarker+`-db","real":true}`); code != 200 || !strings.Contains(raw, `"routes":[]`) {
		t.Error("a real value", code, raw)
	}
	sent := f.sentRequests()
	if len(sent) != 3 || !sent[0].(terminalproto.ProjectVars).Remove || sent[1].(terminalproto.ProjectVars).Value != varValue || sent[1].(terminalproto.ProjectVars).Project != f.project.ID {
		t.Fatalf("sent %v", sent)
	}

	// Refused before anything is sent, or by the machine: nothing is stored.
	for name, tc := range map[string]struct{ name, body, code, says string }{
		"a refused name":    {"GH_TOKEN", routedBody, "invalid_name", "GH_TOKEN"},
		"an agent's own":    {"CLINE_API_KEY", routedBody, "invalid_name", "CLINE_API_KEY"},
		"no name":           {"TOKEN=" + varMarker, routedBody, "invalid_name", "capital letters"},
		"a refused site":    {"OTHER", `{"value":"` + varMarker + `","routes":["localhost"]}`, "invalid_routes", "full host name"},
		"no site":           {"OTHER", `{"value":"` + varMarker + `"}`, "invalid_routes", "Real value"},
		"a long site":       {"OTHER", `{"value":"` + varValue + `","routes":["owton.io/` + strings.Repeat("a", 600) + `"]}`, "invalid_routes", "512"},
		"both":              {"OTHER", `{"value":"` + varMarker + `","routes":["owton.io"],"real":true}`, "invalid_routes", "not both"},
		"two lines":         {"OTHER", `{"value":"` + varMarker + `\n","real":true}`, "invalid_value", "one line"},
		"too plain":         {"OTHER", `{"value":"a","routes":["owton.io"]}`, "invalid_value", "Real value"},
		"not JSON":          {"OTHER", varMarker, "invalid_request", ""},
		"value not text":    {"OTHER", `{"value":["` + varMarker + `"],"real":true}`, "invalid_request", ""},
		"an unknown field":  {"OTHER", `{"` + varMarker + `":1}`, "invalid_request", ""},
		"far too much text": {"OTHER", `{"value":"` + strings.Repeat(varMarker, 5000) + `","real":true}`, "too_large", ""},
	} {
		code, out, raw := f.do(t, "PUT", f.path(tc.name), tc.body)
		if code < 400 || code >= 500 || out["code"] != tc.code || !strings.Contains(raw, tc.says) || strings.Contains(raw, varMarker) {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	if f.asks() != 3 {
		t.Error("a change that breaks the rules reached the machine")
	}
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeFailed, Detail: "A project holds at most 16 variables."}
	})
	if code, out, _ := f.do(t, "PUT", f.path("OTHER"), routedBody); code != 422 || out["code"] != "variable_refused" || out["error"] != "A project holds at most 16 variables." {
		t.Error("the machine's refusal", code, out)
	}
	if rows := f.rows(t); len(rows) != 2 {
		t.Errorf("stored %+v", rows)
	}

	events := f.valueNowhere(t, logged.String())
	if !strings.Contains(events, "project-variable-set") || !strings.Contains(events, "owton.io") {
		t.Error("no event names the variable and its site", events)
	}
}

// valueNowhere looks for the value in all that the controller wrote, and returns the events. The log and the database
// must hold a save of OWTON_TOKEN.
func (f *varsMachine) valueNowhere(t *testing.T, logged string) string {
	t.Helper()
	stored := ""
	if err := filepath.WalkDir(f.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		stored += string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stored, "OWTON_TOKEN") {
		t.Fatal("the database's files were not read")
	}
	events, err := f.st.ListEvents(0, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logged, "method=PUT") {
		t.Fatal("the request log was not captured")
	}
	for what, text := range map[string]string{"the database": stored, "an event": fmt.Sprint(events), "the log": logged} {
		if strings.Contains(text, varMarker) {
			t.Error("the value is in", what)
		}
	}
	return fmt.Sprint(events)
}

func TestAProjectVariableRequestNeverPrintsItsValue(t *testing.T) {
	var in projectVariableInput
	if err := json.Unmarshal([]byte(routedBody), &in); err != nil || string(in.Value) != varValue {
		t.Fatal("not read", err)
	}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	printed := string(data)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x"} {
		printed += fmt.Sprintf(verb, in) + fmt.Sprintf(verb, &in)
	}
	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("in", "in", in)
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("in", "in", in, "value", in.Value)
	if printed += logged.String(); strings.Contains(printed, varMarker) || strings.Contains(printed, fmt.Sprintf("%x", varMarker)) {
		t.Error(printed)
	}
}

// loseAnswers makes the machine do what it is asked and not say whether it saved, until the function returned is called.
// It says so itself, which reet treats as an answer that never came: with a short deadline instead, a slow computer can
// reach it before the value is sent.
func (f *varsMachine) loseAnswers(t *testing.T) (restore func()) {
	t.Helper()
	restore = func() { f.answering(f.keep) }
	t.Cleanup(restore)
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		answer := f.keep(body)
		if v, ok := body.(terminalproto.ProjectVars); ok && !v.Remove {
			return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeTimedOut}
		}
		return answer
	})
	return restore
}

// lose saves a variable whose answer is lost: the machine has it, and the controller does not know.
func (f *varsMachine) lose(t *testing.T, name string) {
	t.Helper()
	defer f.loseAnswers(t)()
	code, out, raw := f.do(t, "PUT", f.path(name), routedBody)
	if code != 504 || out["code"] != "variable_unknown" || !strings.Contains(raw, "not known") || !strings.Contains(raw, "safe") || strings.Contains(raw, varMarker) {
		t.Fatal("a lost answer", code, raw)
	}
	if f.onMachine(f.project.ID) == 0 {
		t.Fatal("the machine did not save it")
	}
}

// inDatabase runs sql beside the store.
func (f *varsMachine) inDatabase(t *testing.T, statement string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(f.dir, "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
}

func TestALostAnswerToASaveIsSaidAndSavingAgainWorks(t *testing.T) {
	f := varsFixture(t)
	logged := captureLog(t)
	f.lose(t, "OWTON_TOKEN")
	f.removing(t, "a lost save", "OWTON_TOKEN")
	if _, out, raw := f.do(t, "GET", f.path(""), ""); len(out["variables"].([]any)) != 1 || out["variables"].([]any)[0].(map[string]any)["removing"] != true {
		t.Error("listed", raw)
	}
	if events := f.valueNowhere(t, logged.String()); !strings.Contains(events, "project-variable-set") || !strings.Contains(events, `"unconfirmed":true`) {
		t.Error("no event of a save that may have worked", events)
	}
	f.put(t, "OWTON_TOKEN")
	if events, _ := f.st.ListEvents(0, ""); strings.Count(fmt.Sprint(events), `"unconfirmed":true`) != 1 {
		t.Error("a save that worked is called unconfirmed", events)
	}
	if rows := f.rows(t); len(rows) != 1 || rows[0].Removing {
		t.Fatalf("saved again: %+v", rows)
	}
	// A lost replacement leaves what was there as it was, sites included.
	was := f.rows(t)
	restore := f.loseAnswers(t)
	if code, out, raw := f.do(t, "PUT", f.path("OWTON_TOKEN"), `{"value":"`+varValue+`","routes":["elsewhere.example"]}`); code != 504 || out["code"] != "variable_unknown" {
		t.Error("a lost replacement", code, raw)
	}
	restore()
	if rows := f.rows(t); !reflect.DeepEqual(rows, was) {
		t.Errorf("a lost replacement: %+v, want %+v", rows, was)
	}
}

// What a lost save may have left on the machine is deleted, or said to be left, by all that removes a variable.
func TestWhatALostSaveLeftIsRemoved(t *testing.T) {
	for name, remove := range map[string]struct {
		do   func(*testing.T, *varsMachine) (int, map[string]any, string)
		says string // while the machine is away
	}{
		"the variable": {func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "DELETE", f.path("OWTON_TOKEN"), "")
		}, "keeps its value"},
		"the project": {func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "DELETE", "/api/v2/folder-projects/"+f.project.ID, "")
		}, "variables stay"},
		"a move": {func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "PATCH", "/api/v2/folder-projects/"+f.project.ID, `{"host":"`+f.addMachine(t, "laptop", varsCaps())+`"}`)
		}, "studio still holds"},
		"the machine": {func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "DELETE", "/api/v2/machines?host=studio", "")
		}, "reet agent vars clear"},
	} {
		t.Run(name, func(t *testing.T) {
			f := varsFixture(t)
			f.lose(t, "OWTON_TOKEN")
			if code, out, raw := remove.do(t, f); code != 200 || f.onMachine(f.project.ID) != 0 || len(f.rows(t)) != 0 || strings.Contains(fmt.Sprint(out["message"]), remove.says) {
				t.Error("connected", code, raw, f.rows(t))
			}
		})
		t.Run(name+" while the machine is away", func(t *testing.T) {
			f := varsFixture(t)
			f.lose(t, "OWTON_TOKEN")
			f.disconnect(t)
			if code, out, raw := remove.do(t, f); code != 200 || !strings.Contains(fmt.Sprint(out["message"]), remove.says) {
				t.Error("away", code, raw)
			}
		})
	}
	t.Run("the machine connects again", func(t *testing.T) {
		f := varsFixture(t)
		f.lose(t, "OWTON_TOKEN")
		f.disconnect(t)
		f.connect(t, f.agent, varsCaps())
		eventually(t, "the machine is asked to delete it", func() bool { return len(f.rows(t)) == 0 })
		if f.onMachine(f.project.ID) != 0 {
			t.Error("the machine still has it")
		}
	})
}

func TestASaveThatCannotBeRecordedIsOwedARemoval(t *testing.T) {
	f := varsFixture(t)
	f.inDatabase(t, `CREATE TRIGGER refuse BEFORE INSERT ON project_variables WHEN NEW.removing=0 BEGIN SELECT RAISE(ABORT,'full'); END`)
	code, out, raw := f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody)
	if code != 504 || out["code"] != "variable_unknown" || !strings.Contains(raw, "safe") || strings.Contains(raw, varMarker) {
		t.Error(code, raw)
	}
	f.removing(t, "not recorded", "OWTON_TOKEN")
}

// A removal whose answer was lost does not wait for the machine to connect again.
func TestOwedRemovalsAreSentAgainToConnectedMachines(t *testing.T) {
	f := varsFixture(t)
	f.put(t, "KEPT")
	asked := f.asks()
	f.srv.s.retryVariableRemovals()
	if f.asks() != asked {
		t.Error("nothing is owed, and the machine was asked")
	}
	f.lose(t, "OWTON_TOKEN")
	f.srv.s.retryVariableRemovals()
	if rows := f.rows(t); len(rows) != 1 || rows[0].Name != "KEPT" || f.onMachine(f.project.ID) != 1 {
		t.Errorf("left %+v", rows)
	}
	f.lose(t, "OWTON_TOKEN")
	f.disconnect(t)
	asked = f.asks()
	f.srv.s.retryVariableRemovals()
	if f.asks() != asked || len(f.rows(t)) != 2 {
		t.Errorf("a machine that is away: %+v", f.rows(t))
	}
}

// A machine is told to delete what nothing here lists, whatever became of the record of it.
func TestDeletingAnAccountClearsWhatIsNotOnRecord(t *testing.T) {
	f := varsFixture(t)
	owner := f.cookie
	member, err := f.st.CreateUser("sam@example.test", "Sam", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	f.uid = member.ID
	f.project = f.addProject(t, f.addMachine(t, "desk", varsCaps()), "/home/sam/site")
	f.keep(terminalproto.ProjectVars{Project: f.project.ID, Name: "FORGOTTEN", Value: varValue})
	f.cookie = owner
	if code, _, raw := f.do(t, "DELETE", fmt.Sprintf("/api/v2/admin/users?id=%d", member.ID), ""); code != 204 || raw != "" || f.onMachine(f.project.ID) != 0 {
		t.Error(code, raw, f.onMachine(f.project.ID))
	}
}

func TestDeletingAnAccountRemovesItsProjectsVariables(t *testing.T) {
	for _, away := range []bool{false, true} {
		t.Run(fmt.Sprintf("away %v", away), func(t *testing.T) {
			f := varsFixture(t)
			owner := f.cookie
			member, err := f.st.CreateUser("sam@example.test", "Sam", "member", "hash")
			if err != nil {
				t.Fatal(err)
			}
			f.uid, f.cookie = member.ID, terminalLogin(t, f.st, member.ID)
			f.agent = f.addMachine(t, "desk", varsCaps())
			f.project = f.addProject(t, f.agent, "/home/sam/site")
			f.put(t, "OWTON_TOKEN")
			if away {
				f.disconnect(t)
			}
			f.cookie = owner
			code, out, raw := f.do(t, "DELETE", fmt.Sprintf("/api/v2/admin/users?id=%d", member.ID), "")
			if _, there, err := f.st.UserByID(member.ID); there || err != nil {
				t.Fatal("the account is still there", code, raw, err)
			}
			if away && (code != 200 || !strings.Contains(fmt.Sprint(out["message"]), "reet agent vars clear")) || !away && (code != 204 || raw != "" || f.onMachine(f.project.ID) != 0) {
				t.Error(code, raw, f.onMachine(f.project.ID))
			}
		})
	}
}

// Each machine is asked with time of its own, and each that is left is named, as nothing can say it afterwards.
func TestDeletingAnAccountNamesEachMachineThatIsLeft(t *testing.T) {
	for _, away := range []bool{false, true} {
		t.Run(fmt.Sprintf("away %v", away), func(t *testing.T) {
			f := varsFixture(t)
			owner := f.cookie
			member, err := f.st.CreateUser("sam@example.test", "Sam", "member", "hash")
			if err != nil {
				t.Fatal(err)
			}
			f.uid, f.cookie = member.ID, terminalLogin(t, f.st, member.ID)
			machine := map[string]string{} // by project
			for _, host := range []string{"desk", "laptop"} {
				f.agent = f.addMachine(t, host, varsCaps())
				f.project = f.addProject(t, f.agent, "/home/sam/site")
				f.put(t, "OWTON_TOKEN")
				machine[f.project.ID] = host
				if away {
					f.disconnect(t)
				}
			}
			projects := slices.Sorted(maps.Keys(machine))
			silent, healthy := projects[0], projects[1] // They are taken in this order.
			f.answering(func(body terminalproto.Body) terminalproto.Body {
				if v, ok := body.(terminalproto.ProjectVars); ok && v.Project == silent {
					return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeTimedOut}
				}
				return f.keep(body)
			})
			f.cookie = owner
			code, out, raw := f.do(t, "DELETE", fmt.Sprintf("/api/v2/admin/users?id=%d", member.ID), "")
			want := machine[silent] + " may still hold its projects' variables on its disk. Run `reet agent vars clear` on it to delete them."
			if away {
				want = "desk and laptop may still hold their projects' variables on their disks. Run `reet agent vars clear` on each to delete them."
			} else if f.onMachine(healthy) != 0 {
				t.Error("the machine that answers still has its value")
			}
			if code != 200 || out["message"] != want {
				t.Error(code, raw)
			}
			if events, _ := f.st.ListEvents(0, ""); !strings.Contains(fmt.Sprint(events), want) {
				t.Error("no event says what is left", events)
			}
		})
	}
}

func TestRemovingAProjectVariable(t *testing.T) {
	f := varsFixture(t)
	f.put(t, "OWTON_TOKEN")
	f.put(t, "SECOND")
	code, out, raw := f.do(t, "DELETE", f.path("OWTON_TOKEN"), "")
	if code != 200 || len(out["variables"].([]any)) != 1 || out["message"] != nil || f.onMachine(f.project.ID) != 1 {
		t.Fatal("connected", code, raw)
	}
	if code, out, _ := f.do(t, "DELETE", f.path("OWTON_TOKEN"), ""); code != 404 || out["code"] != "variable_not_found" {
		t.Error("one that is not there", code, out)
	}

	f.disconnect(t)
	code, out, raw = f.do(t, "DELETE", f.path("SECOND"), "")
	if code != 200 || out["state"] != "offline" || out["variables"].([]any)[0].(map[string]any)["removing"] != true || !strings.Contains(fmt.Sprint(out["message"]), "studio") {
		t.Fatal("offline", code, raw)
	}
	f.removing(t, "offline", "SECOND")
	f.connect(t, f.agent, varsCaps())
	eventually(t, "the removal is sent as the machine connects", func() bool { return len(f.rows(t)) == 0 })
	if f.onMachine(f.project.ID) != 0 {
		t.Error("the machine still has it")
	}

	// A removal whose answer is lost is still owed, and a later look for what is owed sends it.
	f.put(t, "THIRD")
	ordinary := terminalbroker.ProjectVarsCallTimeout
	terminalbroker.ProjectVarsCallTimeout = 100 * time.Millisecond
	t.Cleanup(func() { terminalbroker.ProjectVarsCallTimeout = ordinary })
	f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
	if code, _, raw := f.do(t, "DELETE", f.path("THIRD"), ""); code != 200 || !strings.Contains(raw, "every five minutes") {
		t.Fatal("no answer", code, raw)
	}
	f.removing(t, "no answer", "THIRD")
	if err := f.srv.s.sendVariableRemovals(t.Context(), f.uid, f.project.ID, f.agent); err == nil {
		t.Error("a removal that failed was called done")
	}
	terminalbroker.ProjectVarsCallTimeout = ordinary
	f.answering(f.keep)
	if err := f.srv.s.sendVariableRemovals(t.Context(), f.uid, f.project.ID, f.agent); err != nil || len(f.rows(t)) != 0 {
		t.Errorf("sent again: %v %+v", err, f.rows(t))
	}
	asked := f.asks()
	if err := f.srv.s.sendVariableRemovals(t.Context(), f.uid, f.project.ID, f.agent); err != nil || f.asks() != asked {
		t.Error("nothing owed, and the machine was asked", err)
	}
}

// It stops every start until it is removed, so the page must be able to.
func TestRemovingAVariableWhoseNameIsRefusedNow(t *testing.T) {
	f := varsFixture(t)
	f.put(t, "OWTON_TOKEN")
	for _, name := range []string{"GH_CONFIG_DIR", "BUN_OPTIONS", "AGY_CLI_DISABLE_AUTO_UPDATE"} {
		if code, _, raw := f.do(t, "PUT", f.path(name), routedBody); code != 422 || !strings.Contains(raw, "A project cannot set "+name) {
			t.Error("saved:", code, raw)
		}
		// As a reet from before that saved it.
		if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: f.project.ID, Host: f.agent, Name: name, Routes: []string{"owton.io"}}); err != nil {
			t.Fatal(err)
		}
		f.keep(terminalproto.ProjectVars{Project: f.project.ID, Name: name, Value: varValue})
		if n := f.onMachine(f.project.ID); n != 2 {
			t.Fatalf("the machine holds %d", n)
		}
		if code, out, raw := f.do(t, "DELETE", f.path(name), ""); code != 200 || len(out["variables"].([]any)) != 1 || out["message"] != nil || f.onMachine(f.project.ID) != 1 {
			t.Error("removed:", code, raw)
		}
	}
}

func TestVariablesOfAProjectThatGoesOrMoves(t *testing.T) {
	remove := func(t *testing.T, f *varsMachine) {
		t.Helper()
		code, out, raw := f.do(t, "DELETE", "/api/v2/folder-projects/"+f.project.ID, "")
		left := len(f.rows(t)) > 0
		if code != 200 || strings.Contains(fmt.Sprint(out["message"]), "variables") != left || (out["warn"] == true) != left {
			t.Fatal("remove the project", code, raw)
		}
	}
	move := func(t *testing.T, f *varsMachine) {
		t.Helper()
		var held []string
		for _, v := range f.rows(t) {
			held = append(held, v.Name)
		}
		other := f.addMachine(t, "laptop", varsCaps())
		code, out, raw := f.do(t, "PATCH", "/api/v2/folder-projects/"+f.project.ID, `{"host":"`+other+`"}`)
		if code != 200 || !strings.HasPrefix(fmt.Sprint(out["message"]), "Its variables did not move: enter "+strings.Join(held, ", ")+" again on laptop.") || strings.Contains(raw, varMarker) {
			t.Fatal("move the project", code, raw)
		}
		if strings.Contains(raw, "still hold") != (len(f.rows(t)) > 0) {
			t.Error("what the old machine still holds", raw)
		}
		// Nothing is left to enter again, so a second move says nothing of it.
		if _, out, raw := f.do(t, "PATCH", "/api/v2/folder-projects/"+f.project.ID, `{"host":"`+f.agent+`"}`); strings.Contains(fmt.Sprint(out["message"]), "enter") {
			t.Error("moved back", raw)
		}
	}
	for name, change := range map[string]func(*testing.T, *varsMachine){"removed": remove, "moved": move} {
		t.Run(name, func(t *testing.T) {
			f := varsFixture(t)
			f.put(t, "OWTON_TOKEN")
			change(t, f)
			if len(f.rows(t)) != 0 || f.onMachine(f.project.ID) != 0 {
				t.Errorf("connected: left %+v", f.rows(t))
			}
		})
		t.Run(name+" while the machine is away", func(t *testing.T) {
			f := varsFixture(t)
			f.put(t, "OWTON_TOKEN")
			f.put(t, "SECOND")
			f.disconnect(t)
			change(t, f)
			f.removing(t, name, "OWTON_TOKEN", "SECOND")
			f.connect(t, f.agent, varsCaps())
			eventually(t, "the removals are sent as the machine connects", func() bool { return len(f.rows(t)) == 0 })
			if f.onMachine(f.project.ID) != 0 {
				t.Error("the machine still has them")
			}
			events, _ := f.st.ListEvents(0, "")
			if got := strings.Count(fmt.Sprint(events), "project-variable-remove"); got != 2 {
				t.Errorf("%d events of a variable's removal, want 2", got)
			}
		})
	}
	t.Run("moved within the machine", func(t *testing.T) {
		f := varsFixture(t)
		f.put(t, "OWTON_TOKEN")
		if code, _, raw := f.do(t, "PATCH", "/api/v2/folder-projects/"+f.project.ID, `{"dir":"/home/tester/elsewhere"}`); code != 200 {
			t.Fatal(code, raw)
		}
		if rows := f.rows(t); len(rows) != 1 || rows[0].Removing || f.asks() != 2 {
			t.Errorf("lost its variables: %+v", rows)
		}
	})
}

// The old machine's removal of a name must not hide, or be taken for, the one saved where the project is now.
func TestAVariableSavedWhereTheProjectMovedTo(t *testing.T) {
	f := varsFixture(t)
	f.put(t, "OWTON_TOKEN")
	f.put(t, "SECOND")
	f.disconnect(t)
	other := f.addMachine(t, "laptop", varsCaps())
	if code, _, raw := f.do(t, "PATCH", "/api/v2/folder-projects/"+f.project.ID, `{"host":"`+other+`"}`); code != 200 {
		t.Fatal(code, raw)
	}
	says := "studio still holds"
	if _, out, raw := f.do(t, "GET", f.path(""), ""); !strings.Contains(fmt.Sprint(out["message"]), says) {
		t.Error("moved", raw)
	}
	f.put(t, "OWTON_TOKEN")
	_, out, raw := f.do(t, "GET", f.path(""), "")
	list := out["variables"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["removing"] != false || list[1].(map[string]any)["removing"] != true {
		t.Error("listed", raw)
	}
	if code, _, raw := f.do(t, "DELETE", f.path("OWTON_TOKEN"), ""); code != 200 {
		t.Fatal(code, raw)
	}
	f.removing(t, "still owed by the old machine", "OWTON_TOKEN", "SECOND")

	// With every name entered again, no row of the list is the old machine's.
	f.put(t, "OWTON_TOKEN")
	f.put(t, "SECOND")
	_, out, raw = f.do(t, "GET", f.path(""), "")
	if strings.Contains(raw, `"removing":true`) || !strings.Contains(fmt.Sprint(out["message"]), says) {
		t.Error("every name entered again", raw)
	}
	f.connect(t, f.agent, varsCaps())
	eventually(t, "the old machine deletes its own", func() bool { return len(f.rows(t)) == 2 })
	if _, out, raw := f.do(t, "GET", f.path(""), ""); out["message"] != nil {
		t.Error("nothing is left there", raw)
	}
}

func TestRemovingAMachineRemovesItsProjectsVariables(t *testing.T) {
	for name, remove := range map[string]func(*testing.T, *varsMachine) (int, map[string]any, string){
		"removed": func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "DELETE", "/api/v2/machines?host=studio", "")
		},
		"revoked": func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "PATCH", "/api/v2/sync/agents", `{"id":"`+f.agent+`","action":"revoke"}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := varsFixture(t)
			f.put(t, "OWTON_TOKEN")
			code, out, raw := remove(t, f)
			if code != 200 || out["message"] != nil || f.onMachine(f.project.ID) != 0 || len(f.rows(t)) != 0 {
				t.Fatal("connected", code, raw)
			}
		})
		t.Run(name+" while it is away", func(t *testing.T) {
			f := varsFixture(t)
			f.put(t, "OWTON_TOKEN")
			f.disconnect(t)
			code, out, raw := remove(t, f)
			if code != 200 || !strings.Contains(fmt.Sprint(out["message"]), "reet agent vars clear") {
				t.Fatal("away", code, raw)
			}
			if events, _ := f.st.ListEvents(0, ""); !strings.Contains(fmt.Sprint(events), "reet agent vars clear") {
				t.Error("no event says what is left", events)
			}
			// It can never be asked again, so nothing is left waiting for it.
			if rows := f.rows(t); len(rows) != 0 {
				t.Errorf("left %+v", rows)
			}
		})
		// The machine may hold what nothing here lists, as after a restore.
		t.Run(name+" with none on record", func(t *testing.T) {
			f := varsFixture(t)
			f.keep(terminalproto.ProjectVars{Project: f.project.ID, Name: "FORGOTTEN", Value: varValue})
			second := f.addProject(t, f.agent, "/home/tester/second")
			f.keep(terminalproto.ProjectVars{Project: second.ID, Name: "FORGOTTEN", Value: varValue})
			code, out, raw := remove(t, f)
			if code != 200 || out["message"] != nil || f.onMachine(f.project.ID) != 0 || f.onMachine(second.ID) != 0 {
				t.Error(code, raw, f.onMachine(f.project.ID), f.onMachine(second.ID))
			}
		})
		t.Run(name+" with none on record, and no answer", func(t *testing.T) {
			f := varsFixture(t)
			ordinary := terminalbroker.ProjectVarsCallTimeout
			terminalbroker.ProjectVarsCallTimeout = 100 * time.Millisecond
			t.Cleanup(func() { terminalbroker.ProjectVarsCallTimeout = ordinary })
			f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
			code, out, raw := remove(t, f)
			if code != 200 || !strings.Contains(fmt.Sprint(out["message"]), "reet agent vars clear") {
				t.Error(code, raw)
			}
		})
		t.Run(name+" with no variables", func(t *testing.T) {
			f := varsFixture(t)
			f.disconnect(t)
			if code, out, raw := remove(t, f); code != 200 || out["message"] != nil {
				t.Error(code, raw)
			}
		})
	}
}

// What cannot be read may be on the machine, so its removal does not pass in silence.
func TestRemovingAMachineSaysWhenItsRemovalsCannotBeRead(t *testing.T) {
	f := varsFixture(t)
	f.put(t, "OWTON_TOKEN")
	f.inDatabase(t, `INSERT INTO project_variables(user_id,project_id,host,name,routes,set_at,removing) SELECT user_id,'gone',host,name,'unreadable',1,1 FROM project_variables`)
	code, out, raw := f.do(t, "DELETE", "/api/v2/machines?host=studio", "")
	if code != 200 || !strings.Contains(fmt.Sprint(out["message"]), "reet agent vars clear") || f.onMachine(f.project.ID) != 0 {
		t.Error(code, raw, f.onMachine(f.project.ID))
	}
}

func TestProjectVariablesSayWhyTheyCannotBeChanged(t *testing.T) {
	f := varsFixture(t)
	f.put(t, "OWTON_TOKEN")
	check := func(state, code, says string) {
		t.Helper()
		sent := f.asks()
		status, out, raw := f.do(t, "GET", f.path(""), "")
		if status != 200 || out["state"] != state || !strings.Contains(fmt.Sprint(out["reason"]), says) {
			t.Errorf("%s: listed %d %s", state, status, raw)
		}
		status, out, raw = f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody)
		if status != 409 || out["code"] != code || !strings.Contains(raw, says) {
			t.Errorf("%s: saved %d %s", state, status, raw)
		}
		if f.asks() != sent {
			t.Errorf("%s: the machine was asked", state)
		}
	}
	f.peers[f.agent].Capabilities(false)
	check("off", "terminal_off", "terminal access")
	f.disconnect(t)
	check("offline", "machine_offline", "studio")
	f.connect(t, f.agent, browseCaps())
	check("old", "project_variables_unsupported", "Update reet on studio")
	f.disconnect(t)
	locked := varsCaps()
	locked.Locked, locked.Readiness = true, terminalproto.DisabledLocally
	f.connect(t, f.agent, locked)
	f.peers[f.agent].Capabilities(false)
	check("locked", "machine_locked", "locked")

	f.browseAPI = vmDestroyFixture(t, varsCaps())
	vm := f.addVM(t, f.agent, "vm-1")
	f.project = f.addProject(t, vm.ID, "/home/reet/site")
	check("vm", "variables_in_vm", "the project the microVM was made from")
}

// The machine's own refusals, given after it was asked.
func TestAMachineThatRefusesAVariable(t *testing.T) {
	f := varsFixture(t)
	for code, answer := range map[string]terminalproto.Body{
		"machine_locked": terminalproto.Result{Code: terminalproto.Locked}, "terminal_off": terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied},
		"machine_busy": terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeBusy},
	} {
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if v := body.(terminalproto.ProjectVars); v.Remove {
				return terminalproto.ProjectVarsResult{}
			}
			return answer
		})
		if status, out, raw := f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody); status != 409 || out["code"] != code {
			t.Errorf("%s: %d %s", code, status, raw)
		}
	}
	if rows := f.rows(t); len(rows) != 0 {
		t.Errorf("stored %+v", rows)
	}
}

// A machine that was removed while it was away keeps values that the controller has forgotten. They must not come back
// into use when it is enrolled again and one is saved.
func TestASaveDeletesWhatTheControllerHasForgotten(t *testing.T) {
	enrolledAgain := func(t *testing.T) *varsMachine {
		t.Helper()
		f := varsFixture(t)
		f.put(t, "OLD_TOKEN")
		f.disconnect(t)
		if code, _, raw := f.do(t, "DELETE", "/api/v2/machines?host=studio", ""); code != 200 {
			t.Fatal(code, raw)
		}
		f.agent = f.addMachine(t, "studio", varsCaps())
		if code, _, raw := f.do(t, "PATCH", "/api/v2/folder-projects/"+f.project.ID, `{"host":"`+f.agent+`"}`); code != 200 {
			t.Fatal(code, raw)
		}
		if f.onMachine(f.project.ID) != 1 {
			t.Fatal("the machine has lost the old one")
		}
		return f
	}
	t.Run("saved", func(t *testing.T) {
		f := enrolledAgain(t)
		f.put(t, "OWTON_TOKEN")
		f.put(t, "SECOND")
		if names := slices.Sorted(maps.Keys(f.kept[f.project.ID])); !slices.Equal(names, []string{"OWTON_TOKEN", "SECOND"}) {
			t.Error("on the machine", names)
		}
	})
	for name, tc := range map[string]struct {
		answer terminalproto.Body
		status int
		code   string
	}{
		"refused":      {terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeFailed, Detail: "No."}, 422, "variable_refused"},
		"not answered": {terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeTimedOut}, 504, "variable_not_sent"},
	} {
		t.Run(name, func(t *testing.T) {
			f := enrolledAgain(t)
			asked := f.asks()
			f.answering(func(terminalproto.Body) terminalproto.Body { return tc.answer })
			code, out, raw := f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody)
			if code != tc.status || out["code"] != tc.code || f.asks() != asked+1 || !strings.Contains(raw, "studio may still hold older variables of this project") {
				t.Error(code, raw, "asked", f.asks()-asked)
			}
			f.removing(t, "nothing was sent")
		})
	}
}

// What a save may leave on the machine is recorded before the value is sent, so a controller that stops while it waits
// still has it deleted.
func TestASaveIsOwedARemovalUntilItIsKnown(t *testing.T) {
	refuse := func(body terminalproto.Body) terminalproto.Body {
		if v := body.(terminalproto.ProjectVars); v.Remove {
			return terminalproto.ProjectVarsResult{}
		}
		return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeFailed, Detail: "No."}
	}
	refused := func(t *testing.T, f *varsMachine) {
		t.Helper()
		f.answering(refuse)
		if code, out, raw := f.do(t, "PUT", f.path("OWTON_TOKEN"), `{"value":"`+varValue+`","real":true}`); code != 422 || out["code"] != "variable_refused" {
			t.Fatal(code, raw)
		}
	}
	t.Run("while the machine answers", func(t *testing.T) {
		f := varsFixture(t)
		during := []store.ProjectVariable{}
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			during, _ = f.st.ProjectVariablesFor(f.uid, f.project.ID)
			return f.keep(body)
		})
		f.put(t, "OWTON_TOKEN")
		if len(during) != 1 || during[0].Name != "OWTON_TOKEN" || !during[0].Removing {
			t.Errorf("recorded %+v", during)
		}
		if rows := f.rows(t); len(rows) != 1 || rows[0].Removing || !slices.Equal(rows[0].Routes, []string{"owton.io"}) {
			t.Errorf("saved %+v", rows)
		}
	})
	t.Run("a new name is refused", func(t *testing.T) {
		f := varsFixture(t)
		refused(t, f)
		f.removing(t, "refused")
	})
	t.Run("a name already owed is refused", func(t *testing.T) {
		f := varsFixture(t)
		f.lose(t, "OWTON_TOKEN")
		refused(t, f)
		f.removing(t, "still owed", "OWTON_TOKEN")
	})
	t.Run("a replacement is refused", func(t *testing.T) {
		f := varsFixture(t)
		f.put(t, "OWTON_TOKEN")
		was := f.rows(t)
		refused(t, f)
		if rows := f.rows(t); !reflect.DeepEqual(rows, was) {
			t.Errorf("%+v, want %+v", rows, was)
		}
	})
	t.Run("it cannot be recorded", func(t *testing.T) {
		f := varsFixture(t)
		f.inDatabase(t, `CREATE TRIGGER refuse BEFORE INSERT ON project_variables WHEN NEW.removing=1 BEGIN SELECT RAISE(ABORT,'full'); END`)
		if code, _, raw := f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody); code != 500 || strings.Contains(raw, varMarker) || f.onMachine(f.project.ID) != 0 {
			t.Error(code, raw, "on the machine", f.onMachine(f.project.ID))
		}
	})
}

// While a project's machine is slow to answer one change, the project's other changes wait and other projects' do not.
func TestAProjectsVariableChangesAreMadeOneAtATime(t *testing.T) {
	for name, next := range map[string]func(*testing.T, *varsMachine) (int, map[string]any, string){
		"removed": func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "DELETE", f.path("OWTON_TOKEN"), "")
		},
		"its project removed": func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "DELETE", "/api/v2/folder-projects/"+f.project.ID, "")
		},
		"its machine removed": func(t *testing.T, f *varsMachine) (int, map[string]any, string) {
			return f.do(t, "DELETE", "/api/v2/machines?host=studio", "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := varsFixture(t)
			asked, answer := make(chan struct{}), make(chan struct{})
			var once sync.Once
			slow := f.project.ID
			f.answering(func(body terminalproto.Body) terminalproto.Body {
				if v, ok := body.(terminalproto.ProjectVars); ok && v.Project == slow {
					once.Do(func() { close(asked); <-answer })
				}
				return f.keep(body)
			})
			saved, removed := make(chan int, 1), make(chan int, 1)
			go func() { code, _, _ := f.do(t, "PUT", f.path("OWTON_TOKEN"), routedBody); saved <- code }()
			select {
			case <-asked:
			case code := <-saved:
				t.Fatal("the machine was not asked", code)
			}
			other := f.addProject(t, f.agent, "/home/tester/other")
			if code, _, raw := f.do(t, "PUT", "/api/v2/folder-projects/"+other.ID+"/variables/OTHER", routedBody); code != 200 {
				t.Error("another project was refused", code, raw)
			}
			go func() { code, _, _ := next(t, f); removed <- code }()
			select {
			case code := <-removed:
				t.Error("it did not wait for the save", code)
			case <-time.After(100 * time.Millisecond):
			}
			close(answer)
			if a, b := <-saved, <-removed; a != 200 || b != 200 {
				t.Fatal("saved", a, "then", b)
			}
			if rows := f.rows(t); len(rows) != 0 || f.onMachine(slow) != 0 {
				t.Errorf("left %+v, and %d on the machine", rows, f.onMachine(slow))
			}
		})
	}
}

func TestSharedVMVariableAccess(t *testing.T) {
	caps := varsCaps()
	caps.ProjectVarsVM, caps.SharedVMVars, caps.VMMake = true, true, true
	f := &varsMachine{browseAPI: browseAPIFixture(t, caps), kept: map[string]map[string]string{}}
	f.answering(f.keep)
	f.srv.s.gafferSealer, _ = sealed.NewSealer(strings.Repeat("test-key-", 8), "test")
	f.project.ID = sharedVMID
	second := f.addMachine(t, "second", caps)
	f.put(t, "TOKEN")
	future := f.addMachine(t, "future", caps)
	f.srv.s.updateSharedVMHost(f.uid, future)
	if f.onMachine(terminalproto.SharedVMVarsPrefix+future) != 1 {
		t.Fatal("new host did not receive the shared key")
	}
	for _, host := range []string{f.agent, second} {
		if f.onMachine(terminalproto.SharedVMVarsPrefix+host) != 1 {
			t.Fatal("missing on", host)
		}
	}
	if code, _, raw := f.do(t, "GET", f.path(""), ""); code != 200 || strings.Contains(raw, varMarker) || !strings.Contains(raw, "TOKEN") {
		t.Fatalf("listing: %d %s", code, raw)
	}
	if rows, err := f.st.SharedVMVarsFor(f.uid); err != nil || len(rows) != 1 || strings.Contains(rows[0].Sealed, varMarker) {
		t.Fatal("secret not sealed")
	}
	f.disconnect(t)
	if code, _, raw := f.do(t, "DELETE", f.path("TOKEN"), ""); code != 200 || !strings.Contains(raw, "studio") {
		t.Fatal(code, raw)
	}
	if f.onMachine(terminalproto.SharedVMVarsPrefix+f.agent) != 1 {
		t.Fatal("offline machine changed")
	}
	f.connect(t, f.agent, caps)
	f.srv.s.updateSharedVMHost(f.uid, f.agent)
	for _, host := range []string{f.agent, second, future} {
		if f.onMachine(terminalproto.SharedVMVarsPrefix+host) != 0 {
			t.Fatal("not removed", host)
		}
	}
}
