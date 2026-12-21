package scan

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/clientconfig"
)

// vmAtTerminal is whether a sign-in's value is typed at a terminal rather than piped in; tests replace it.
var vmAtTerminal = func() bool { return clientconfig.Interactive(vmSecretIn) }

// vmGHToken is the token this machine's gh is signed in to github.com with, or nothing; tests replace it. It runs as
// this user, so it is this user's sign-in.
var vmGHToken = func() string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com")
	// gh gives a token in its environment before its own sign-in, and the shell a command is run from may hold one.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "GH_TOKEN=") || strings.HasPrefix(e, "GITHUB_TOKEN=")
	})
	b, err := cmd.Output()
	token := strings.TrimSpace(string(b))
	if err != nil || token == "" || strings.ContainsAny(token, " \n\t") {
		return ""
	}
	return token
}
