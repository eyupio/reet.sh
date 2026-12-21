package scan

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/claudesignin"
	"github.com/eyupio/reet.sh/internal/clientconfig"
)

// claudeLoginName is the name a Claude sign-in made on the machine is handed to its VMs under, as a stand-in.
const claudeLoginName = "CLAUDE_CODE_OAUTH_TOKEN"

// vmClaudeTokenURL is where the sign-in is exchanged and renewed; tests replace it.
var vmClaudeTokenURL = ""

// vmClaudeLogin is the Claude sign-in made on this machine for its VMs, kept beside its enrolment.
func vmClaudeLogin(config string) *claudesignin.Store {
	return &claudesignin.Store{Path: filepath.Join(filepath.Dir(config), "claude-signin.json"), Client: httpClient,
		TokenURL: vmClaudeTokenURL}
}

func vmClaudeSignedIn(config string) bool {
	_, err := vmClaudeLogin(config).Load()
	return err == nil
}

// vmClaudeSignIn signs in to Claude on this machine for its VMs. The machine keeps the renewal token and each fenced
// VM's proxy puts the current access token in place of a stand-in, so it needs the fence: unfenced, the token would
// enter the VM and stop working within hours.
func vmClaudeSignIn(config string, out io.Writer) error {
	c, err := loadAgentConfig(config)
	if err != nil {
		return err
	}
	if c.VMs == nil || !c.VMs.Fence {
		return errors.New("A Claude sign-in made here is renewed by each VM's proxy, which only a fenced VM has. Turn the fence on first: reet agent vm fence on.")
	}
	page, pending, err := claudesignin.Start()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Open this page, sign in to Claude, and paste the code it shows:\n\n%s\n\n", page)
	code, err := vmReadCode(out)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := vmClaudeLogin(config).Exchange(ctx, pending, code); err != nil {
		return fmt.Errorf("Not signed in: %v.", err)
	}
	if err := editAgentConfig(config, func(s *agentConfig) error {
		if s.VMs == nil {
			return nil
		}
		for name := range otherClaudeSignIn {
			if _, ok := s.VMs.SignIns[name]; ok {
				delete(s.VMs.SignIns, name)
				delete(s.VMs.Routes, name)
				delete(s.VMs.Plain, name)
				fmt.Fprintf(out, "%s is no longer handed to VMs: Claude Code in a VM is signed in one way at a time.\n", name)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	fmt.Fprintln(out, "Signed in to Claude. Each VM started from now on is signed in with it, and this machine renews it.")
	return nil
}

// vmReadCode reads the code the sign-in page shows: at a prompt in a terminal, or one line piped in.
func vmReadCode(out io.Writer) (string, error) {
	if clientconfig.Interactive(vmSecretIn) {
		code, err := clientconfig.Require("", "Code", true, vmSecretIn, out)
		return strings.TrimSpace(code), err
	}
	line, err := bufio.NewReader(io.LimitReader(vmSecretIn, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("could not read the code")
	}
	return strings.TrimSpace(line), nil
}

// vmClaudeSignOut signs out the Claude sign-in made on this machine, if there is one, when a Claude sign-in is set or
// removed by name: Claude Code in a VM is signed in one way at a time.
func vmClaudeSignOut(config string, out io.Writer) error {
	if !vmClaudeSignedIn(config) {
		return nil
	}
	if err := vmClaudeLogin(config).Remove(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fmt.Fprintln(out, "The Claude sign-in made on this machine is signed out: Claude Code in a VM is signed in one way at a time.")
	return nil
}
