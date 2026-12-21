package scan

import (
	"context"
	"os/exec"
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
	b, err := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com").Output()
	token := strings.TrimSpace(string(b))
	if err != nil || token == "" || strings.ContainsAny(token, " \n\t") {
		return ""
	}
	return token
}
