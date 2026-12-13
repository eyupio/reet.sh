//go:build linux

package scan

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/api"
	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/skillbackup"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

func TestSkillsPilotConnectorProcess(t *testing.T) {
	if os.Getenv("REET_TEST_SKILLS_PILOT_CHILD") != "1" {
		t.Skip("subprocess entry point for the skills pilot")
	}
	if want := os.Getenv("REET_TEST_SKILLS_PILOT_HOST"); want != "" {
		got, err := os.Hostname()
		if err != nil || got != want {
			t.Fatalf("test connector hostname: %q / %v, want %s", got, err, want)
		}
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var args []string
		if err := json.Unmarshal(scanner.Bytes(), &args); err != nil {
			t.Fatal(err)
		}
		if err := RunAgent(args, io.Discard, "test"); err != nil {
			t.Fatal(err)
		}
		fmt.Println("cycle-ok")
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsPilotBackupToCore(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	uid, _ := st.DefaultOwner()
	const token = "isolated-skills-pilot-token"
	if _, err := st.CreateAPIToken(uid, "skills-pilot", auth.HashToken(token)); err != nil {
		t.Fatal(err)
	}
	handler := api.New(st, meta.Fetcher{}, "", api.WithAuthMode(api.AuthAccounts))
	defer handler.Close()
	srv := httptest.NewServer(handler)
	defer srv.Close()

	call := func(method, path string, body, out any, want int) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(method, srv.URL+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Reet-Token", token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d: %s / %v", method, path, resp.StatusCode, want, data, err)
		}
		if out != nil {
			if err := json.Unmarshal(data, out); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
		}
	}
	type connector struct {
		cmd    *exec.Cmd
		input  io.WriteCloser
		output *bufio.Scanner
	}
	processes := map[string]*connector{}
	stop := func(m e2eMachine) {
		t.Helper()
		c := processes[m.name]
		c.input.Close()
		if err := c.cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		delete(processes, m.name)
	}
	run := func(m e2eMachine, args ...string) {
		t.Helper()
		c := processes[m.name]
		if c == nil {
			bin, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			runArgs := []string{bin, "-test.run=^TestSkillsPilotConnectorProcess$"}
			host := ""
			if os.Getenv("REET_SKILLS_PILOT_UTS") == "1" {
				host = m.name
				runArgs = append([]string{"unshare", "-Uru", "sh", "-ec", `hostname "$1"; shift; exec "$@"`, "pilot", host}, runArgs...)
			}
			cmd := exec.Command(runArgs[0], runArgs[1:]...)
			cmd.Env = append(os.Environ(), "HOME="+m.home, "XDG_CONFIG_HOME="+filepath.Join(m.home, ".config"),
				"CLAUDE_CONFIG_DIR=", "REET_TOKEN="+token, "REET_URL="+srv.URL,
				"REET_TEST_SKILLS_PILOT_CHILD=1", "REET_TEST_SKILLS_PILOT_HOST="+host)
			cmd.Stderr = os.Stderr
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			c = &connector{cmd: cmd, input: in, output: bufio.NewScanner(out)}
			processes[m.name] = c
			t.Cleanup(func() {
				if processes[m.name] != nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			})
		}
		if err := json.NewEncoder(c.input).Encode(append(args, "--config", m.config)); err != nil {
			t.Fatal(err)
		}
		for c.output.Scan() {
			if c.output.Text() == "cycle-ok" {
				return
			}
			t.Logf("%s: %s", m.name, c.output.Text())
		}
		t.Fatalf("%s: no connector acknowledgement / %v", m.name, c.output.Err())
	}

	enrol := func(name string, allowWrites bool) (e2eMachine, agentConfig) {
		t.Helper()
		home := t.TempDir()
		m := e2eMachine{name: name, home: home, config: filepath.Join(home, "agent.json")}
		if err := os.MkdirAll(m.skills(), 0o700); err != nil {
			t.Fatal(err)
		}
		args := []string{"enroll", "--server", srv.URL, "--env", name, "--skip-terminal-setup"}
		if allowWrites {
			args = append(args, "--allow-apply")
		}
		run(m, args...)
		raw, err := os.ReadFile(m.config)
		var c agentConfig
		if err != nil || json.Unmarshal(raw, &c) != nil || c.ID == "" || c.Host != name || c.AllowApply != allowWrites {
			t.Fatal("connector did not enrol with the requested local consent", err)
		}
		return m, c
	}
	a, ca := enrol("reet-pilot-source", false)
	b, cb := enrol("reet-pilot-destination", true)
	for _, link := range []struct {
		c agentConfig
		p store.SkillPolicy
	}{
		{ca, store.SkillPolicyBackup}, {cb, store.SkillPolicyCore},
	} {
		call("PATCH", "/api/v2/sync/skills/policy", map[string]any{"agentId": link.c.ID, "expected": store.SkillPolicyScan, "policy": link.p}, nil, 200)
	}

	const name = "pilot-skill"
	const second = "pilot-second"
	const original = "---\nname: pilot-skill\ndescription: Disposable test skill\n---\nReviewed version.\n"
	const shell = "#!/bin/sh\nexit 7\n"
	source := filepath.Join(a.skills(), name)
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(source, "SKILL.md"), original, 0o600)
	write(filepath.Join(source, "check.sh"), shell, 0o700)
	write(filepath.Join(source, ".env"), "EXCLUDE=synthetic-fixture\n", 0o600)
	secondSource := filepath.Join(a.skills(), second)
	if err := os.Mkdir(secondSource, 0o700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(secondSource, "SKILL.md"), strings.ReplaceAll(original, name, second), 0o600)
	run(a, "run", "--once")
	run(b, "run", "--once")

	const imports = "/api/v2/skill-imports"
	backup := func(name string, excluded []string) store.RemoteImport {
		t.Helper()
		var copy store.RemoteImport
		call("POST", imports, store.RemoteImportCreate{RequestKey: "disposable_pilot_backup_" + name,
			AgentID: ca.ID, EnvironmentID: store.EnvironmentIDFor(uid, ca.Host, "agents", ""), Name: name}, &copy, 200)
		path := imports + "/" + copy.ID
		run(a, "run", "--once")
		call("GET", path, nil, &copy, 200)
		if copy.State != "reviewing" || copy.Preview == nil {
			t.Fatal("no reviewed backup preview", copy.State, copy.Error)
		}
		call("POST", path+"/approve", map[string]any{"previewHash": copy.PreviewHash, "excluded": excluded}, &copy, 200)
		run(a, "run", "--once")
		call("GET", path, nil, &copy, 200)
		if copy.State != "completed" || copy.Receipt == nil {
			t.Fatal("backup did not complete", copy.State, copy.Error)
		}
		return copy
	}
	copy := backup(name, []string{".env"})
	other := backup(second, []string{})
	if b.present(t, name) {
		t.Fatal("backing up installed files on a different machine")
	}
	// No following step starts the source connector again.
	stop(a)
	const corePath = "/api/v2/sync/skills/core"
	var core store.CoreSkillSet
	call("GET", corePath, nil, &core, 200)
	pins := map[string]store.CoreSkillMember{}
	for _, opt := range core.Options {
		pins[opt.Name] = store.CoreSkillMember{Item: opt.Item, Revision: opt.Head, Name: opt.Name}
	}
	pin := pins[name]
	otherPin := pins[second]
	if len(core.Options) != 2 || pin.Revision != copy.Receipt.Revision.ID || otherPin.Revision != other.Receipt.Revision.ID {
		t.Fatal("reviewed backups are not available to pin", core.Options)
	}
	var portable skillbackup.Copy
	call("GET", "/api/v2/library-history/"+pin.Item+"/"+pin.Revision+"/recovery", nil, &portable, 200)
	if _, err := portable.Check(); err != nil || len(portable.Files) != 2 {
		t.Fatal("portable backup could not be verified", err)
	}
	call("PUT", corePath, map[string]any{"expected": core.Version, "members": []store.CoreSkillMember{pin, otherPin}}, nil, 204)
	if b.present(t, name) {
		t.Fatal("saving Core installed files")
	}
	readCompare := func() store.SharedSkillComparison {
		t.Helper()
		var result store.SharedSkillComparison
		call("GET", "/api/v2/sync/skills/compare?agentId="+cb.ID, nil, &result, 200)
		return result
	}
	compare := readCompare()
	findAction := func(c store.SharedSkillComparison, want string) {
		t.Helper()
		for _, row := range c.Core.Entries {
			if row.Name == name && row.Revision == pin.Revision && row.Action == want {
				return
			}
		}
		t.Fatalf("wanted %s for exact saved revision: %+v", want, c)
	}
	findAction(compare, "candidate")
	input := func(c store.SharedSkillComparison) map[string]any {
		return map[string]any{"agentId": cb.ID, "version": c.Core.Version, "reportedAt": c.ReportedAt, "name": name, "revision": pin.Revision}
	}
	const add = "/api/v2/sync/skills/core-add"
	call("POST", add, map[string]any{"agentId": cb.ID, "version": compare.Core.Version, "reportedAt": compare.ReportedAt,
		"choices": []store.CoreAddChoice{{Name: name, Revision: pin.Revision}, {Name: second, Revision: otherPin.Revision}}}, nil, 202)
	occupied := filepath.Join(b.skills(), second)
	write(occupied, "keep this local file", 0o600)
	run(b, "run", "--once")
	run(b, "run", "--once")
	var receipt store.CoreAddBatchReceipt
	call("GET", add+"?agentId="+cb.ID, nil, &receipt, 200)
	if receipt.State != "finished" || len(receipt.Items) != 2 || receipt.Items[0].State != "added" || receipt.Items[1].State != "occupied" || receipt.Items[0].Revision != pin.Revision {
		t.Fatal("unexpected receipt", receipt)
	}
	target := filepath.Join(b.skills(), name)
	read := func(path, want string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("file did not match: %s / %v", path, err)
		}
	}
	read(filepath.Join(target, "SKILL.md"), original)
	read(filepath.Join(target, "check.sh"), shell)
	read(occupied, "keep this local file")
	fi, err := os.Stat(filepath.Join(target, "check.sh"))
	if err != nil || fi.Mode().Perm()&0o111 == 0 {
		t.Fatal("executable bit lost", err)
	}
	if _, err := os.Stat(filepath.Join(target, ".env")); !os.IsNotExist(err) {
		t.Fatal("excluded file was copied")
	}
	run(b, "run", "--once")
	findAction(readCompare(), "match")

	edit := strings.Replace(original, "Reviewed version.", "Keep my local edit.", 1)
	write(filepath.Join(target, "SKILL.md"), edit, 0o600)
	run(b, "run", "--once")
	changed := readCompare()
	findAction(changed, "review")
	call("POST", add, input(changed), nil, 409)
	run(b, "run", "--once")
	read(filepath.Join(target, "SKILL.md"), edit)
	read(filepath.Join(source, "SKILL.md"), original)
	read(filepath.Join(source, ".env"), "EXCLUDE=synthetic-fixture\n")
	stop(b)
}
