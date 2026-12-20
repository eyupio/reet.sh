package scan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// sessionController stands for the controller: it gives the answers in turn, the last again and again, and keeps
// every body it was posted.
func sessionController(t *testing.T, config string, answers ...string) *[]map[string]any {
	t.Helper()
	old := sessionPollEvery
	sessionPollEvery = time.Millisecond
	t.Cleanup(func() { sessionPollEvery = old })
	var posted []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v2/sync/sessions" || r.Header.Get("X-Reet-Agent") != testMachineID || r.Header.Get("X-Reet-Agent-Key") != testMachineSecret {
			t.Errorf("asked %s %s as %s", r.Method, r.URL.Path, r.Header.Get("X-Reet-Agent"))
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		posted = append(posted, body)
		answer := answers[min(len(posted), len(answers))-1]
		if code, rest, ok := strings.Cut(answer, " "); ok && len(code) == 3 && code[0] != '{' {
			status, _ := strconv.Atoi(code)
			w.WriteHeader(status)
			answer = rest
		}
		io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Server, c.Token = srv.URL, ""; return nil }); err != nil {
		t.Fatal(err)
	}
	return &posted
}

func sessionStart(t *testing.T, config string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := RunAgent(append([]string{"session", "start", "--config", config}, args...), &out, "test")
	return out.String(), err
}

const startedInAVM = `{"state":"started","where":"vm","from":"github","session":{"title":"Tidy the README"},"href":"https://reet.example/sessions?agent=a&session=s"}`

func TestTheCommandPollsUntilTheSessionHasStarted(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	posted := sessionController(t, config,
		`{"state":"starting","where":"vm","from":"github"}`,
		`{"state":"starting","stage":"vm","where":"vm","from":"github"}`,
		`{"state":"starting","stage":"clone","where":"vm","from":"github"}`,
		`{"state":"starting","stage":"skills","where":"vm","from":"github"}`,
		startedInAVM)
	out, err := sessionStart(t, config, "--project", " site ", "--agent", "claude", "--prompt", "Tidy the README")
	if err != nil {
		t.Fatal(err)
	}
	want := "Starting a reet microVM on studio…\nCloning…\nFetching skills…\nStarted Tidy the README in a reet microVM on studio: https://reet.example/sessions?agent=a&session=s\n"
	if out != want {
		t.Fatalf("said %q", out)
	}
	id, _ := (*posted)[0]["requestId"].(string)
	if len(*posted) != 5 || !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(id) {
		t.Fatalf("posted %v", *posted)
	}
	for i, body := range *posted {
		// Every post after the first only reads the start: a controller that lost it never starts it again.
		want := map[string]any{"again": i > 0, "requestId": id, "project": "site", "folder": "", "repo": "", "agent": "claude", "prompt": "Tidy the README", "onMachine": false, "from": ""}
		if !jsonEqual(body, want) {
			t.Fatalf("posted %v", body)
		}
	}
	if strings.Contains(out, testMachineSecret) {
		t.Fatal("the machine's secret was printed")
	}
}

func TestTheCommandSaysItIsCopyingAFolder(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	sessionController(t, config, `{"state":"starting","stage":"vm","where":"vm","from":"folder"}`, `{"state":"starting","stage":"clone","where":"vm","from":"folder"}`, startedInAVM)
	out, err := sessionStart(t, config, "--project", "site", "--agent", "claude", "--from", "folder")
	if err != nil || !strings.HasPrefix(out, "Starting a reet microVM on studio…\nCopying…\nStarted ") {
		t.Fatalf("said %q, %v", out, err)
	}
}

func TestTheCommandRefusesTwoOfProjectFolderAndRepo(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	posted := sessionController(t, config, startedInAVM)
	for _, args := range [][]string{
		{"--project", "site", "--folder", "/tmp", "--agent", "claude"},
		{"--project", "site", "--repo", "acme/site", "--agent", "claude"},
		{"--folder", "/tmp", "--repo", "acme/site", "--agent", "claude"},
		{"--agent", "claude"},
	} {
		if _, err := sessionStart(t, config, args...); err == nil || err.Error() != "Name exactly one of --project, --folder and --repo." {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if _, err := sessionStart(t, config, "--project", "site"); err == nil || err.Error() != "Name the agent to start with --agent." {
		t.Fatalf("no agent: %v", err)
	}
	if _, err := sessionStart(t, config, "--project", "site", "--agent", "claude", "--from", "disk"); err == nil || err.Error() != "--from is github or folder." {
		t.Fatalf("a bad --from: %v", err)
	}
	if len(*posted) != 0 {
		t.Fatalf("posted %v", *posted)
	}
}

func TestACommandOnAMachineThatCannotRunVMsStartsOnTheMachineAndSaysWhy(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	why := "VMs are off on studio. Turn them on there with reet agent vm on to start in a reet microVM."
	posted := sessionController(t, config, `{"state":"started","where":"machine","vm_why":"`+why+`","session":{"title":"Hi"},"href":"https://reet.example/s"}`)
	out, err := sessionStart(t, config, "--folder", "~/site/../web", "--agent", "claude", "--on-machine")
	if err != nil || out != why+"\nStarted Hi on studio: https://reet.example/s\n" {
		t.Fatalf("said %q, %v", out, err)
	}
	home := loaded(t, config).Home
	if body := (*posted)[0]; body["folder"] != filepath.Join(home, "web") || body["onMachine"] != true {
		t.Fatalf("posted %v", body)
	}
	// A relative folder is made absolute too.
	t.Chdir(home)
	if _, err := sessionStart(t, config, "--folder", "site", "--agent", "claude"); err != nil || (*posted)[1]["folder"] != filepath.Join(home, "site") {
		t.Fatalf("posted %v, %v", (*posted)[1], err)
	}
}

func TestTheCommandReturnsTheControllersSentence(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	sessionController(t, config, `422 {"error":"No project of yours is called nowhere. Nothing was started."}`)
	if _, err := sessionStart(t, config, "--project", "nowhere", "--agent", "claude"); err == nil || err.Error() != "No project of yours is called nowhere. Nothing was started." {
		t.Fatalf("refused with %v", err)
	}
	sessionController(t, config, `{"state":"starting","stage":"vm","where":"vm"}`, `{"state":"failed","where":"vm","sentence":"studio could not start a VM."}`)
	if out, err := sessionStart(t, config, "--project", "site", "--agent", "claude"); err == nil || err.Error() != "studio could not start a VM." || out != "Starting a reet microVM on studio…\n" {
		t.Fatalf("said %q, failed with %v", out, err)
	}
}

func TestTheCommandKeepsAskingThroughAControllerThatIsRestarting(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	posted := sessionController(t, config, `{"state":"starting","stage":"vm","where":"vm"}`, `502 {"error":"bad gateway"}`, `503 {}`, startedInAVM)
	if out, err := sessionStart(t, config, "--project", "site", "--agent", "claude"); err != nil || !strings.HasSuffix(out, "Started Tidy the README in a reet microVM on studio: https://reet.example/sessions?agent=a&session=s\n") || len(*posted) != 4 {
		t.Fatalf("said %q, %v, after %d posts", out, err, len(*posted))
	}
	// The first post's 5xx is still the controller's answer.
	sessionController(t, config, `503 {"error":"reet is busy."}`)
	if _, err := sessionStart(t, config, "--project", "site", "--agent", "claude"); err == nil || err.Error() != "reet is busy." {
		t.Fatalf("refused with %v", err)
	}
}

func TestAFailedStartWithNoSentenceStillSaysSo(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	sessionController(t, config, `{"state":"failed","where":"vm"}`)
	if _, err := sessionStart(t, config, "--project", "site", "--agent", "claude"); err == nil || err.Error() != "The session could not be started." {
		t.Fatalf("failed with %v", err)
	}
}

// reet agent --help lists the agent's commands, session among them, rather than calling help an unknown command.
func TestAgentHelpListsItsCommands(t *testing.T) {
	for _, ask := range []string{"--help", "-h", "help"} {
		var out bytes.Buffer
		if err := RunAgent([]string{ask}, &out, "test"); err != nil || !strings.Contains(out.String(), "|session|") {
			t.Fatalf("%s: %v %q", ask, err, out.String())
		}
	}
	if err := RunAgent([]string{"nope"}, &bytes.Buffer{}, "test"); err == nil || !strings.Contains(err.Error(), "unknown agent command nope. usage: reet agent") {
		t.Fatalf("an unknown command: %v", err)
	}
}

func TestTheCommandListsAndEndsSessions(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, r.URL.Path+" "+fmt.Sprint(body["id"]))
		switch r.URL.Path {
		case "/api/v2/sync/sessions/list":
			io.WriteString(w, `{"sessions":[{"id":"0123456789abcdef0123456789abcdef","title":"Tidy the README","agent":"claude","state":"running","host":"vm-1.studio","vm":true},{"id":"fedcba9876543210","title":"Fix tests","agent":"opencode","state":"end_requested","host":"studio","vm":false}]}`)
		case "/api/v2/sync/sessions/end":
			w.WriteHeader(http.StatusConflict)
			io.WriteString(w, `{"error":"More than one session starts with 0. Give more of its id."}`)
		}
	}))
	t.Cleanup(srv.Close)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Server, c.Token = srv.URL, ""; return nil }); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := RunAgent([]string{"session", "list", "--config", config}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	want := "0123456789ab  claude  vm-1.studio (reet microVM)  running  Tidy the README\nfedcba987654  opencode  studio  ending  Fix tests\nreet agent session end ID ends one.\n"
	if out.String() != want {
		t.Fatalf("said %q", out.String())
	}
	// A refusal is said as the controller wrote it.
	err := RunAgent([]string{"session", "end", "--config", config, "0"}, &out, "test")
	if err == nil || err.Error() != "More than one session starts with 0. Give more of its id." {
		t.Fatalf("the end: %v", err)
	}
	if strings.Join(asked, "|") != "/api/v2/sync/sessions/list <nil>|/api/v2/sync/sessions/end 0" {
		t.Fatalf("asked %v", asked)
	}
	if err := RunAgent([]string{"session", "end", "--config", config}, &out, "test"); err == nil || !strings.HasPrefix(err.Error(), "usage: ") {
		t.Fatalf("an end without an id: %v", err)
	}
}
