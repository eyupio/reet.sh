//go:build linux || darwin

package acpagent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// inMemory reports whether a folder is held in memory and never on a disk.
var inMemory = memoryBacked

// WithKeyLogin prepares a Codex chat that was handed a key and has no stored
// login, as on a VM. spec must already allow the key (CODEX_API_KEY or
// OPENAI_API_KEY) through, which only a handed key is: Codex's own list
// allows none. Read from the sources of codex-acp 2.13.0 and Codex 0.172.0,
// and not run: Codex never takes a key from its environment by itself, the
// adapter signs it in only when DEFAULT_AUTH_REQUEST tells it to, and Codex
// then keeps the key in its login folder. A handed key is never written to a
// disk, so the chat gets a login folder under the runtime folder, and only
// when that is in memory. Otherwise nothing changes and the person is told to
// sign in, as before. spec is a copy: the kind's own list is not grown.
func WithKeyLogin(spec Spec, env []string) (Spec, []string) {
	if spec.Key != CodexCandidate.Key {
		return spec, env
	}
	runtime, key := "", false
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch name {
		case "XDG_RUNTIME_DIR":
			runtime = value
		case "CODEX_API_KEY", "OPENAI_API_KEY":
			key = key || (strings.TrimSpace(value) != "" && slices.Contains(spec.EnvAllowlist, name))
		}
	}
	if !key || !filepath.IsAbs(runtime) || !inMemory(runtime) {
		return spec, env
	}
	folder := filepath.Join(runtime, "reet-codex")
	if err := os.Mkdir(folder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return spec, env
	}
	spec.EnvAllowlist = append(slices.Clone(spec.EnvAllowlist), "DEFAULT_AUTH_REQUEST")
	return spec, append(slices.Clone(env), spec.LoginHomeEnv+"="+folder, `DEFAULT_AUTH_REQUEST={"methodId":"api-key"}`)
}
