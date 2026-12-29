// Package sshconn runs /usr/bin/ssh for one SSH tab: the per-tab config with
// the options Portty forces, and the supervisor behind `portty ssh-run`.
package sshconn

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// testDirEnv names the scratch folder a test binary must give ssh. A product
// build never reads it.
const testDirEnv = "PORTTY_TEST_SSH_DIR"

// forced are the options no file of the user's can change. They are in a config
// file above the includes, and not on the command line, because ssh takes the
// first value it reads and starts a ProxyJump hop with -F and no -o.
const forced = `StrictHostKeyChecking ask
ControlMaster no
ControlPath none
ForkAfterAuthentication no
StdinNull no
NoHostAuthenticationForLocalhost no
VerifyHostKeyDNS no
`

// keepalive notices a dead link in about a minute. Below the includes, so a
// value of the user's own wins, also a longer one.
const keepalive = `ServerAliveInterval 15
ServerAliveCountMax 3
`

// sshFiles is what one ssh run may read and write besides the forced options.
type sshFiles struct {
	above    string   // lines above the includes
	includes []string // the config files ssh reads
	below    string   // lines below the includes: defaults
	// knownHosts is the file a host gets when its config throws known hosts away.
	knownHosts string
	agentDir   string // "" keeps the agent; else only a socket in this folder
}

// files returns the files ssh may use. ssh finds the home folder in the
// password database, so a temporary HOME protects nothing: a test binary gets
// a scratch folder or nothing at all.
func files() (sshFiles, error) {
	if !testing.Testing() {
		// shortcut: ssh looks up a relative Include of the system file in ~/.ssh,
		// because it comes in through -F; macOS's own file uses absolute ones.
		return sshFiles{
			includes:   []string{"~/.ssh/config", "/etc/ssh/ssh_config"},
			below:      "Host *\n" + keepalive,
			knownHosts: "~/.ssh/known_hosts",
		}, nil
	}
	dir, err := scratchDir()
	if err != nil {
		return sshFiles{}, fmt.Errorf("test binary without a scratch folder (%s): %w", testDirEnv, err)
	}
	known := filepath.Join(dir, "known_hosts")
	return sshFiles{
		above:      "IdentityFile none\nGlobalKnownHostsFile /dev/null\nUseKeychain no\nAddKeysToAgent no\n",
		includes:   []string{filepath.Join(dir, "config"), filepath.Join(dir, "system_config")},
		below:      "Host *\nUserKnownHostsFile " + known + "\n" + keepalive,
		agentDir:   dir,
		knownHosts: known,
	}, nil
}

// scratchDir checks the folder in testDirEnv and returns it resolved.
func scratchDir() (string, error) {
	dir := os.Getenv(testDirEnv)
	if !filepath.IsAbs(dir) || strings.ContainsFunc(dir, unicode.IsSpace) {
		return "", errors.New("not an absolute path without spaces")
	}
	u, err := user.Current()
	if err != nil || u.HomeDir == "" {
		return "", fmt.Errorf("real home unknown: %v", err)
	}
	// Refused before anything looks at it; the volume ignores case.
	if within(strings.ToLower(filepath.Clean(dir)), strings.ToLower(filepath.Join(u.HomeDir, ".ssh"))) {
		return "", errors.New("inside the real .ssh")
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if !underTemp(dir) || strings.ContainsFunc(dir, unicode.IsSpace) {
		return "", errors.New("not a folder under the temp folder")
	}
	for _, name := range []string{"config", "system_config"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		// ssh expands both to the real home.
		if s := string(b); strings.Contains(s, "~") || strings.Contains(s, "%d") {
			return "", fmt.Errorf("%s names the home folder", name)
		}
	}
	return dir, nil
}

// underTemp reports whether path, as written or with the temp folder's own
// links resolved, lies under a temp folder.
func underTemp(path string) bool {
	path = filepath.Clean(path)
	for _, root := range []string{os.TempDir(), "/tmp"} {
		if within(path, filepath.Clean(root)) {
			return true
		}
		if r, err := filepath.EvalSymlinks(root); err == nil && within(path, r) {
			return true
		}
	}
	return false
}

// within reports whether path is dir or lies under it.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// writeWrapper writes the per-tab config into a new 0700 folder and returns its
// path; remove deletes the folder.
func writeWrapper(f sshFiles) (path string, remove func(), err error) {
	dir, err := os.MkdirTemp("", "portty-ssh-")
	if err != nil {
		return "", nil, fmt.Errorf("make a temporary folder: %w", err)
	}
	remove = func() { _ = os.RemoveAll(dir) }
	path = filepath.Join(dir, "config")
	// ssh puts this path unquoted into the command of a ProxyJump hop.
	if strings.ContainsFunc(path, unicode.IsSpace) {
		remove()
		return "", nil, errors.New("the temporary folder's path has a space in it")
	}
	if err := os.WriteFile(path, []byte(configText(f, nil)), 0o600); err != nil {
		remove()
		return "", nil, fmt.Errorf("write the ssh config: %w", err)
	}
	return path, remove, nil
}

// configText is the per-tab config. overrides (knownHostsOverrides) go above
// the includes, because ssh takes the first value it reads; "Host *" then ends
// their last block, or the includes would apply to that host only.
func configText(f sshFiles, overrides []string) string {
	text := forced + f.above
	if len(overrides) > 0 {
		text += strings.Join(overrides, "\n") + "\nHost *\n"
	}
	for _, inc := range f.includes {
		text += "Include " + inc + "\n"
	}
	return text + f.below
}
