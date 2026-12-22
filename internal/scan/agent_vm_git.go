package scan

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"syscall"
	"time"
)

// What a VM is handed of this machine's git: who its commits are by. The guest gives them to its user's own git, so
// no session is handed them.
const (
	vmGitName  = "REET_GIT_NAME"
	vmGitEmail = "REET_GIT_EMAIL"
)

// vmGitIdentity is the name and email this user's git commits with outside any repository, or nothing for one that is
// not set. Tests replace it.
var vmGitIdentity = func() (name, email string) {
	home, _ := os.UserHomeDir()
	get := func(key string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "git", "config", "--global", "--includes", "--get", key)
		cmd.Dir = home
		b, _ := cmd.Output()
		return strings.TrimSpace(string(b))
	}
	return get("user.name"), get("user.email")
}

// vmGuestGit runs git in a guest as its user; tests replace it.
var vmGuestGit = func(u *user.User, args ...string) ([]byte, error) {
	uid, gid, err := vmGuestIDs(u)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env, cmd.Dir = []string{"HOME=" + u.HomeDir, "PATH=/usr/local/bin:/usr/bin:/bin"}, u.HomeDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
	return cmd.Output()
}

// vmGuestIdentity gives the guest's git the host's name and email, each only where git has none: one set in the VM, by
// a --setup script or by hand, stays.
func vmGuestIdentity(u *user.User, name, email string) {
	for _, v := range [][2]string{{"user.name", name}, {"user.email", email}} {
		if v[1] == "" {
			continue
		}
		if had, err := vmGuestGit(u, "config", "--get", v[0]); err == nil && len(strings.TrimSpace(string(had))) > 0 {
			continue
		}
		vmGuestGit(u, "config", "--global", v[0], v[1])
	}
}
