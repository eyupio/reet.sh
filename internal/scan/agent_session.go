package scan

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

const agentSessionUsage = "reet agent session start --project NAME|--folder PATH|--repo OWNER/NAME --agent A [--prompt P] [--on-machine] [--from github|folder] | list | end ID"

// sessionPollEvery and sessionPollFor pace reet agent session start, which asks again with its request id until the
// start has started or failed: a reet microVM can take minutes to start.
var (
	sessionPollEvery = 2 * time.Second
	sessionPollFor   = 10 * time.Minute
)

// sessionAnswer is the controller's answer about a start, as POST /api/v2/sync/sessions gives it.
type sessionAnswer struct {
	State, Stage, Where, From, Sentence, Href string
	VMWhy                                     string `json:"vm_why"`
	Session                                   struct{ Title string }
}

// runAgentSession is reet agent session start: this machine asks its controller for a session on itself, in a reet
// microVM unless --on-machine, and says each step until it has started.
func runAgentSession(args []string, out io.Writer, version string) error {
	if len(args) > 0 && (args[0] == "list" || args[0] == "end") {
		return runAgentSessionListEnd(args, out, version)
	}
	if len(args) == 0 || args[0] != "start" {
		return errors.New("usage: " + agentSessionUsage)
	}
	fs := flag.NewFlagSet("agent session start", flag.ContinueOnError)
	fs.SetOutput(out)
	config := fs.String("config", agentConfigPath(), "private machine enrolment file")
	project := fs.String("project", "", "one of this machine's projects in reet, by name")
	folder := fs.String("folder", "", "a folder on this machine")
	repo := fs.String("repo", "", "a repository on GitHub, as OWNER/NAME")
	agent := fs.String("agent", "", "the agent to start, such as claude")
	prompt := fs.String("prompt", "", "what the agent is asked first")
	onMachine := fs.Bool("on-machine", false, "start on this machine itself, not in a reet microVM")
	from := fs.String("from", "", "where a reet microVM's code comes from: github or folder")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	*project = strings.TrimSpace(*project)
	named := 0
	for _, v := range []string{*project, *folder, *repo} {
		if v != "" {
			named++
		}
	}
	switch {
	case fs.NArg() != 0:
		return errors.New("usage: " + agentSessionUsage)
	case named != 1:
		return errors.New("Name exactly one of --project, --folder and --repo.")
	case *agent == "":
		return errors.New("Name the agent to start with --agent.")
	case *from != "" && *from != "github" && *from != "folder":
		return errors.New("--from is github or folder.")
	}
	c, err := loadAgentConfig(*config)
	if err != nil {
		return err
	}
	if *folder != "" {
		// The controller knows a project's folder by its absolute path only.
		if *folder == "~" || strings.HasPrefix(*folder, "~/") {
			*folder = filepath.Join(c.Home, (*folder)[1:])
		}
		if *folder, err = filepath.Abs(*folder); err != nil {
			return err
		}
	}
	var raw [16]byte
	if _, err = rand.Read(raw[:]); err != nil {
		return err
	}
	body := map[string]any{"requestId": hex.EncodeToString(raw[:]), "project": *project, "folder": *folder, "repo": *repo,
		"agent": *agent, "prompt": *prompt, "onMachine": *onMachine, "from": *from}
	said := map[string]bool{}
	deadline := time.Now().Add(sessionPollFor)
	for first := true; ; first = false {
		var st sessionAnswer
		body["again"] = !first
		err := agentRequest(c, "/api/v2/sync/sessions", body, &st, version)
		var refused controllerError
		switch {
		case errors.As(err, &refused) && refused.Status >= 500 && !first:
			// The controller may be restarting: ask again until the deadline.
		case errors.As(err, &refused) && refused.Message != "":
			return errors.New(refused.Message)
		case errors.As(err, &refused):
			return fmt.Errorf("the controller answered %d.", refused.Status)
		case err != nil && first:
			return errors.New("the controller could not be reached.")
		case err == nil:
			// A later post that is lost is asked again: the same request id answers the same start.
			for _, line := range sessionStageLines(st, c.Host) {
				if !said[line] {
					said[line] = true
					fmt.Fprintln(out, line)
				}
			}
			switch st.State {
			case "failed":
				if st.Sentence == "" {
					return errors.New("The session could not be started.")
				}
				return errors.New(st.Sentence)
			case "started":
				if st.VMWhy != "" {
					fmt.Fprintln(out, st.VMWhy)
				}
				where := " on "
				if st.Where == "vm" {
					where = " in a reet microVM on "
				}
				fmt.Fprintf(out, "Started %s%s%s: %s\n", st.Session.Title, where, c.Host, st.Href)
				return nil
			}
		}
		if !time.Now().Before(deadline) {
			return errors.New("The session has not started yet. It may still start: look for it under Sessions in reet.")
		}
		time.Sleep(sessionPollEvery)
	}
}

// sessionStageLines is what a start still starting says of its step. A copy is made as the VM is, so it is said
// with the VM's start; a clone is its own step.
func sessionStageLines(st sessionAnswer, host string) []string {
	starting := "Starting a reet microVM on " + host + "…"
	switch {
	case st.State != "starting":
		return nil
	case st.Stage == "skills":
		return []string{"Fetching skills…"}
	case st.Stage == "clone" && st.From != "folder":
		return []string{"Cloning…"}
	case st.Where != "vm":
		return nil
	case (st.Stage == "" || st.Stage == "vm") && st.From == "folder":
		return []string{starting, "Copying…"}
	case st.Stage == "" || st.Stage == "vm" || st.Stage == "connect":
		return []string{starting}
	}
	return nil
}

// runAgentSessionListEnd is reet agent session list, the sessions that have not ended on this machine and in its reet
// microVMs, and reet agent session end ID, which ends one of them by its id or the start of it.
func runAgentSessionListEnd(args []string, out io.Writer, version string) error {
	fs := flag.NewFlagSet("agent session "+args[0], flag.ContinueOnError)
	fs.SetOutput(out)
	config := fs.String("config", agentConfigPath(), "private machine enrolment file")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if (args[0] == "list") != (fs.NArg() == 0) || fs.NArg() > 1 {
		return errors.New("usage: " + agentSessionUsage)
	}
	c, err := loadAgentConfig(*config)
	if err != nil {
		return err
	}
	said := func(err error) error {
		var refused controllerError
		switch {
		case errors.As(err, &refused) && refused.Message != "":
			return errors.New(refused.Message)
		case errors.As(err, &refused):
			return fmt.Errorf("the controller answered %d.", refused.Status)
		}
		return errors.New("the controller could not be reached.")
	}
	if args[0] == "end" {
		var ended struct{ ID, Title, Host string }
		if err := agentRequest(c, "/api/v2/sync/sessions/end", map[string]any{"id": fs.Arg(0)}, &ended, version); err != nil {
			return said(err)
		}
		fmt.Fprintf(out, "Asked %s to end %s (%s). A worktree with changes is kept until you remove it in reet.\n", ended.Host, ended.Title, shortSessionID(ended.ID))
		return nil
	}
	var listed struct {
		Sessions []struct {
			ID, Title, Agent, State, Host string
			VM                            bool
		}
	}
	if err := agentRequest(c, "/api/v2/sync/sessions/list", map[string]any{}, &listed, version); err != nil {
		return said(err)
	}
	if len(listed.Sessions) == 0 {
		fmt.Fprintf(out, "No sessions are running on %s or its reet microVMs.\n", c.Host)
		return nil
	}
	states := map[string]string{"creating": "starting", "running": "running", "end_requested": "ending"}
	for _, one := range listed.Sessions {
		where := one.Host
		if one.VM {
			where += " (reet microVM)"
		}
		state := states[one.State]
		if state == "" {
			state = one.State
		}
		fmt.Fprintf(out, "%s  %s  %s  %s  %s\n", shortSessionID(one.ID), one.Agent, where, state, one.Title)
	}
	fmt.Fprintln(out, "reet agent session end ID ends one.")
	return nil
}

// shortSessionID is as much of a session's id as the list shows; end takes it, or any longer start of the id.
func shortSessionID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
