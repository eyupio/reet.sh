package scripts

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the installer against local release fixtures. curl and uname are
// replaced so tests cannot download a release or touch the real installation.
func TestInstallRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the shell installer targets Linux and macOS")
	}
	for _, dependency := range []string{"sh", "tar", "install"} {
		if _, err := exec.LookPath(dependency); err != nil {
			t.Skipf("%s unavailable", dependency)
		}
	}
	script, err := filepath.Abs("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, system, arch, version, problem string
		tamper, duplicate, omitBinary        bool
		envVersion                           string
		omitVersion                          bool
		badVersion, cannotRun                bool
		immutable                            bool
		connect, failConnect, fallback       bool
		terminal, failTerminal               bool
		envCode, failVM                      bool
	}{
		{name: "environment dev", system: "Linux", arch: "x86_64", envVersion: "dev", omitVersion: true},
		{name: "environment stable", system: "Linux", arch: "x86_64", envVersion: "latest", omitVersion: true},
		{name: "environment pinned", system: "Linux", arch: "x86_64", envVersion: "v9.8.7", omitVersion: true},
		{name: "unset defaults stable", system: "Linux", arch: "x86_64", omitVersion: true},
		{name: "explicit stable overrides env", system: "Linux", arch: "x86_64", version: "latest", envVersion: "dev"},
		{name: "explicit dev overrides env", system: "Linux", arch: "x86_64", version: "dev", envVersion: "latest"},
		{name: "explicit overrides invalid env", system: "Linux", arch: "x86_64", version: "dev", envVersion: "invalid"},
		{name: "reject invalid env", system: "Linux", arch: "x86_64", envVersion: "../../invalid", omitVersion: true, problem: "version must be a release tag"},
		{name: "binary version mismatch preserves old binary", system: "Linux", arch: "x86_64", version: "v9.8.7", badVersion: true, problem: "version does not match"},
		{name: "binary cannot run preserves old binary", system: "Linux", arch: "x86_64", version: "v9.8.7", cannotRun: true, problem: "cannot run"},
		{name: "immutable dev", system: "Linux", arch: "x86_64", version: "dev", immutable: true},
		{name: "rolling dev", system: "Linux", arch: "x86_64", version: "dev"},
		{name: "connect and sync stable", system: "Linux", arch: "x86_64", version: "latest", connect: true},
		{name: "connect and sync dev", system: "Linux", arch: "x86_64", version: "dev", connect: true},
		{name: "connect without native services", system: "Linux", arch: "x86_64", version: "latest", connect: true, fallback: true},
		{name: "connect with sessions", system: "Linux", arch: "x86_64", version: "latest", connect: true, terminal: true},
		{name: "connect with sessions, code from the environment", system: "Linux", arch: "x86_64", version: "latest", connect: true, terminal: true, envCode: true},
		{name: "connect with sessions, older reet without the VM question", system: "Linux", arch: "x86_64", version: "latest", connect: true, terminal: true, failVM: true},
		{name: "connect with sessions but no tmux", system: "Linux", arch: "x86_64", version: "latest", connect: true, terminal: true, failTerminal: true},
		{name: "connection failure stops enrollment", system: "Linux", arch: "x86_64", version: "latest", connect: true, failConnect: true},
		{name: "linux latest", system: "Linux", arch: "x86_64", version: "latest"},
		{name: "linux arm64", system: "Linux", arch: "aarch64", version: "9.8.7"},
		{name: "macOS arm64", system: "Darwin", arch: "arm64", version: "v9.8.7"},
		{name: "macOS amd64", system: "Darwin", arch: "x86_64", version: "v9.8.7"},
		{name: "checksum failure preserves old binary", system: "Linux", arch: "x86_64", version: "v9.8.7", tamper: true, problem: "checksum mismatch"},
		{name: "ambiguous checksum preserves old binary", system: "Linux", arch: "x86_64", version: "v9.8.7", duplicate: true, problem: "exactly one checksum"},
		{name: "missing binary preserves old binary", system: "Linux", arch: "x86_64", version: "v9.8.7", omitBinary: true, problem: "could not extract"},
		{name: "unsupported OS", system: "FreeBSD", arch: "x86_64", version: "v9.8.7", problem: "supported systems"},
		{name: "unsupported CPU", system: "Linux", arch: "riscv64", version: "v9.8.7", problem: "supported architectures"},
		{name: "reject version path traversal", system: "Linux", arch: "x86_64", version: "../../other", problem: "version must be a release tag"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			mockBin := filepath.Join(root, "mock-bin")
			installDir := filepath.Join(root, "bin with spaces ' and $(printf ignored)")
			for _, directory := range []string{mockBin, installDir} {
				if err := os.Mkdir(directory, 0755); err != nil {
					t.Fatal(err)
				}
			}
			write := func(name, content string, mode os.FileMode) {
				t.Helper()
				if err := os.WriteFile(name, []byte(content), mode); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(installDir, "reet"), "old installation", 0755)
			write(filepath.Join(mockBin, "uname"), fmt.Sprintf("#!/bin/sh\ncase \"$1\" in -s) echo '%s';; -m) echo '%s';; esac\n", tc.system, tc.arch), 0755)
			write(filepath.Join(mockBin, "curl"), `#!/bin/sh
set -eu
out=
url=
while [ "$#" -gt 0 ]; do
  case "$1" in
    --output) out=$2; shift 2 ;;
    --proto|--proto-redir|--retry|--connect-timeout|--max-time|--write-out) shift 2 ;;
    --fail|--silent|--show-error|--location|--head) shift ;;
    https://*) url=$1; shift ;;
    *) exit 90 ;;
  esac
done
printf '%s\n' "$url" >> "$REET_FIXTURE/requests"
case "$url" in
  */releases/latest) printf 'https://github.com/eyupio/reet.sh/releases/tag/v9.8.7' ;;
  */dev-build.txt)
    if [ "$REET_IMMUTABLE_FIXTURE" = true ]; then printf '%s\n' aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa > "$out"; printf '200'; else printf '404'; exit 22; fi ;;
  */checksums-*.txt|*/checksums.txt) cp "$REET_FIXTURE/checksums.txt" "$out" ;;
  */*.tar.gz) cp "$REET_FIXTURE/archive.tar.gz" "$out" ;;
  *) exit 91 ;;
esac
`, 0755)
			fixtureVersion := "v9.8.7"
			if tc.version == "dev" || tc.omitVersion && tc.envVersion == "dev" {
				fixtureVersion = "dev"
			}
			if tc.badVersion {
				fixtureVersion = "v0.0.0"
			}
			fixtureCommit := "fixture"
			if tc.immutable {
				fixtureCommit = strings.Repeat("a", 40)
			}
			binary := []byte(fmt.Sprintf("#!/bin/sh\nprintf 'reet %s (%s)\\n'\n", fixtureVersion, fixtureCommit))
			if tc.connect {
				binary = []byte(fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = --version ]; then printf 'reet %s (%s)\\n'; exit; fi\nprintf '<%%s>' \"$@\" >> \"$REET_FIXTURE/commands\"\nif [ \"${2:-}\" = vm ] && [ -n \"${REET_NON_INTERACTIVE:-}\" ]; then printf '<told, not asked>' >> \"$REET_FIXTURE/commands\"; fi\nprintf '\\n' >> \"$REET_FIXTURE/commands\"\nif [ \"${REET_VM_FAIL:-}\" = true ] && [ \"${2:-}\" = vm ]; then printf 'usage: reet agent vm status\\n' >&2; exit 2; fi\nif [ \"${REET_CONNECT_FAIL:-}\" = \"$1\" ] || { [ \"${REET_SERVICE_FAIL:-}\" = true ] && [ \"${2:-}\" = service ]; } || { [ \"${REET_TERMINAL_FAIL:-}\" = true ] && [ \"${2:-}\" = terminal ]; }; then exit 17; fi\n", fixtureVersion, fixtureCommit))
			}
			if tc.cannotRun {
				binary = []byte("#!/bin/sh\nexit 1\n")
			}
			var archive bytes.Buffer
			gz := gzip.NewWriter(&archive)
			tw := tar.NewWriter(gz)
			name := "reet"
			if tc.omitBinary {
				name = "other-file"
			}
			if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(binary))}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write(binary); err != nil {
				t.Fatal(err)
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			osName, arch := "linux", "amd64"
			if tc.system == "Darwin" {
				osName = "darwin"
			}
			if tc.arch == "arm64" || tc.arch == "aarch64" {
				arch = "arm64"
			}
			requested := tc.version
			if tc.omitVersion {
				requested = tc.envVersion
				if requested == "" {
					requested = "latest"
				}
			}
			releaseVersion := "v9.8.7"
			if requested == "dev" {
				releaseVersion = "dev"
			}
			asset := fmt.Sprintf("reet_%s_%s_%s.tar.gz", releaseVersion, osName, arch)
			if tc.immutable {
				asset = fmt.Sprintf("reet_dev_%s_%s_%s.tar.gz", strings.Repeat("a", 40), osName, arch)
			}
			digest := fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))
			manifest := digest + "  " + asset + "\n"
			if tc.duplicate {
				manifest += manifest
			}
			if tc.tamper {
				archive.WriteString("corrupted download")
			}
			write(filepath.Join(root, "archive.tar.gz"), archive.String(), 0600)
			write(filepath.Join(root, "checksums.txt"), manifest, 0600)
			args := []string{script, "--dir", installDir}
			if !tc.omitVersion {
				args = append(args, "--version", tc.version)
			}
			machineName := "Sam's laptop $(printf ignored)"
			if tc.connect {
				args = append(args, "--server", "https://reet.example", "--name", machineName)
				if tc.terminal {
					args = append(args, "--terminal")
				}
			}
			cmd := exec.Command("sh", args...)
			cmd.Env = append(os.Environ(), "PATH="+mockBin+string(os.PathListSeparator)+os.Getenv("PATH"), "REET_FIXTURE="+root, "REET_VERSION="+tc.envVersion, fmt.Sprintf("REET_IMMUTABLE_FIXTURE=%t", tc.immutable))
			if tc.failConnect {
				cmd.Env = append(cmd.Env, "REET_CONNECT_FAIL=configure")
			}
			if tc.fallback {
				cmd.Env = append(cmd.Env, "REET_SERVICE_FAIL=true")
			}
			if tc.failTerminal {
				cmd.Env = append(cmd.Env, "REET_TERMINAL_FAIL=true")
			}
			// A made-up code: the fake reet enrols nothing.
			cmd.Env = append(cmd.Env, "REET_NON_INTERACTIVE=", "REET_TOKEN=", "REET_ENROL_CODE=")
			if tc.envCode {
				cmd.Env = append(cmd.Env, "REET_ENROL_CODE=reet_enrol_made_up")
			}
			if tc.failVM {
				cmd.Env = append(cmd.Env, "REET_VM_FAIL=true")
			}
			output, installErr := cmd.CombinedOutput()
			installed, err := os.ReadFile(filepath.Join(installDir, "reet"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.connect {
				commands, err := os.ReadFile(filepath.Join(root, "commands"))
				if err != nil {
					t.Fatal(err)
				}
				want := "<configure><--url><https://reet.example><--version><" + tc.version + ">\n"
				if !tc.failConnect {
					want += "<agent><enroll><--server><https://reet.example><--env><" + machineName + "><--if-needed><--skip-terminal-setup>\n"
					switch {
					case tc.terminal && !tc.failTerminal:
						want += "<agent><terminal><enable>\n<agent><service><install>\n"
					case tc.terminal:
						want += "<agent><terminal><enable>\n<agent><service><install><--sync-only>\n"
					default:
						want += "<agent><service><install><--sync-only>\n"
					}
				}
				if tc.fallback {
					want += "<agent><restart>\n"
				}
				// Where sessions were turned on, the owner is asked about VMs too; the command itself says
				// nothing where they cannot be, and asks nothing without a terminal.
				// An install handed its code by the environment is automation: it is told, never asked.
				if !tc.failConnect && tc.terminal && !tc.failTerminal {
					want += "<agent><vm><setup><--offer>"
					if tc.envCode {
						want += "<told, not asked>"
					}
					want += "\n"
				}
				if string(commands) != want {
					t.Fatalf("connection arguments changed: %q", commands)
				}
				// A reet from before the question fails it; the machine is connected all the same.
				if tc.failVM && (installErr != nil || strings.Contains(string(output), "usage: reet agent vm") || !strings.Contains(string(output), "\nConnected. ")) {
					t.Fatalf("an older reet's answer to the VM question reached the person or stopped the install: %v: %s", installErr, output)
				}
				if tc.failTerminal && !strings.Contains(string(output), "Sessions were not turned on") {
					t.Fatalf("a failed terminal enable was not reported: %s", output)
				}
				if !tc.failConnect && !tc.fallback {
					line := "Automatic startup is configured for the reet agent.\n"
					if tc.terminal && !tc.failTerminal {
						line = "Automatic startup is configured for the reet agent and sessions.\n"
					}
					if !strings.Contains(string(output), line) {
						t.Fatalf("the startup line should be %q: %s", line, output)
					}
					if strings.Contains(string(output), "the reet agent and sessions") != (tc.terminal && !tc.failTerminal) {
						t.Fatalf("sessions named wrongly in the startup line: %s", output)
					}
				}
				if tc.failConnect {
					if installErr == nil || !bytes.Equal(installed, binary) {
						t.Fatal("connection failure did not stop after verified installation", installErr)
					}
					return
				}
			}
			if tc.problem != "" {
				if installErr == nil || !strings.Contains(string(output), tc.problem) {
					t.Fatalf("expected %q, got %v: %s", tc.problem, installErr, output)
				}
				if string(installed) != "old installation" {
					t.Fatal("failed install changed the existing binary")
				}
				return
			}
			if installErr != nil {
				t.Fatalf("install: %v: %s", installErr, output)
			}
			previous, _ := os.ReadFile(filepath.Join(installDir, "reet.previous"))
			if string(previous) != "old installation" {
				t.Fatal("previous binary was not preserved")
			}
			if !bytes.Equal(installed, binary) {
				t.Fatal("installed file differs from verified release")
			}
			var pathCommand string
			for _, line := range strings.Split(string(output), "\n") {
				if strings.HasPrefix(line, "export PATH=") {
					pathCommand = line
				}
			}
			if pathCommand == "" {
				t.Fatal("installer did not provide a PATH command")
			}
			checkPath := exec.Command("sh", "-c", pathCommand+"\ncommand -v reet")
			checkPath.Env = cmd.Env
			resolved, pathErr := checkPath.CombinedOutput()
			if pathErr != nil || strings.TrimSpace(string(resolved)) != filepath.Join(installDir, "reet") {
				t.Fatalf("copyable PATH command did not preserve the install path: %v: %s", pathErr, resolved)
			}
			info, err := os.Stat(filepath.Join(installDir, "reet"))
			if err != nil || info.Mode()&0111 == 0 {
				t.Fatal("installed binary is not executable")
			}
			requests, _ := os.ReadFile(filepath.Join(root, "requests"))
			if requested != "latest" && strings.Contains(string(requests), "/releases/latest") {
				t.Fatal("a pinned version requested the latest release")
			}
		})
	}
}
