package scan

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/claudesignin"
	"github.com/eyupio/reet.sh/internal/clientconfig"
	"github.com/eyupio/reet.sh/internal/vmegress"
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

// vmClaudeRefused is whether Claude's sign-in service refused to renew that sign-in, which only signing in again mends.
func vmClaudeRefused(config string) bool {
	l, err := vmClaudeLogin(config).Load()
	return err == nil && l.Refused != 0
}

// vmClaudeUnfenced is why an unfenced VM is not handed that sign-in.
const vmClaudeUnfenced = "The Claude sign-in made on this machine is renewed by a fenced VM's proxy, so an unfenced VM is not handed it. reet agent vm fence on fences VMs, or reet agent vm signin set ANTHROPIC_API_KEY hands a key."

// vmHandedNames are the names a VM started now is handed: those set by name, and a fenced one's Claude sign-in made
// on this machine (withClaudeLogin).
func vmHandedNames(config string, s *vmSettings) []string {
	names, handed := s.signIns()
	if s == nil || !s.Fence || !vmClaudeSignedIn(config) {
		return names
	}
	for name := range otherClaudeSignIn {
		if _, ok := handed[name]; ok {
			return names
		}
	}
	names = append(names, claudeLoginName)
	slices.Sort(names)
	return names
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
	fmt.Fprintln(out, "The Claude sign-in made on this machine is signed out, and so is Claude Code in each VM that runs with it.")
	return nil
}

// withClaudeLogin adds the Claude sign-in made on this machine, if there is one and no Claude sign-in is handed by
// name, to a fenced start: a live key the proxy reads from the sign-in's file on each request, and its stand-in and
// scopes handed to the guest. It reads only the file's name and the token's shape: the value is never in cfg.
func withClaudeLogin(config string, s *vmSettings, cfg *vmegress.Config, handed map[string]string, kept map[string]string) error {
	if _, ok := s.SignIns["ANTHROPIC_API_KEY"]; ok {
		return nil
	}
	if _, ok := s.SignIns[claudeLoginName]; ok {
		return nil
	}
	login := vmClaudeLogin(config)
	l, err := login.Load()
	if err != nil {
		return nil
	}
	fake, err := vmegress.Keep(l.Access, kept[claudeLoginName])
	if err != nil {
		return fmt.Errorf("The Claude sign-in made here cannot be swapped for a stand-in: %v. reet agent vm signin claude signs in again.", err)
	}
	k := vmegress.Key{Name: claudeLoginName, Fake: fake, Live: login.Path}
	for _, r := range vmegress.DefaultRoutes[claudeLoginName] {
		rt, err := vmegress.ParseRoute(r)
		if err != nil {
			return err
		}
		k.Routes = append(k.Routes, rt)
	}
	cfg.Rules.Keys = append(cfg.Rules.Keys, k)
	handed[claudeLoginName] = fake
	if len(l.Scopes) > 0 {
		handed["REET_CLAUDE_SCOPES"] = strings.Join(l.Scopes, " ")
	}
	return nil
}
