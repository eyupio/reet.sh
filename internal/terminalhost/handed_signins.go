package terminalhost

import (
	"encoding/json"
	"os"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

// Where a VM's guest keeps what its host handed it, and the device its
// channel to that host is. Tests replace them.
var (
	handedSignInsFile = vmhost.SignInsFile
	vmGuestPort       = vmhost.GuestPort
)

// inVM reports whether this machine is a VM a reet host started: only such
// a guest has the channel's device.
func inVM() bool {
	_, err := os.Lstat(vmGuestPort)
	return err == nil
}

// handedSignIn is the value a VM's host handed it under name, or "" when
// there is none, which is every ordinary machine. The file is read on each
// call and kept nowhere: it is in memory (/run), and may be written a moment
// after the agent starts. Only this user's own private file is believed, and
// a value its host would not have stored is not passed on. Nothing here
// reports why: an error must never be able to repeat a value.
func handedSignIn(name string) string {
	info, err := os.Lstat(handedSignInsFile)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o177 != 0 || info.Size() > 512<<10 || ownedByCurrentUser(info) != nil {
		return ""
	}
	b, err := os.ReadFile(handedSignInsFile)
	if err != nil {
		return ""
	}
	var values map[string]string
	if json.Unmarshal(b, &values) != nil || vmhost.ValidSignIn(name, values[name]) != nil {
		return ""
	}
	return values[name]
}

// handedGitHubEnv is the one handed sign-in gh and git are given: GH_TOKEN,
// which gh reads itself and answers git with as its credential helper. What
// the agent's own environment holds under that name is never passed on.
func handedGitHubEnv() []string {
	if token := handedSignIn("GH_TOKEN"); token != "" {
		return []string{"GH_TOKEN=" + token}
	}
	return nil
}

// ghEnvironment is what gh runs with: the three variables git keeps, and a
// VM's handed GitHub sign-in.
func ghEnvironment() []string {
	return append(gitEnvironment(os.Environ()), handedGitHubEnv()...)
}
