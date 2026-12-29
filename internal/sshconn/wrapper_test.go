package sshconn

// Phase 28 (SSHT-04): the per-tab ssh config, and the seam that keeps a test
// binary away from the real ~/.ssh, /etc/ssh, agent and Keychain.

import (
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

// realHome is the home ssh would use: the password database's, not $HOME.
func realHome(t *testing.T) string {
	t.Helper()
	u, err := user.Current()
	if err != nil || u.HomeDir == "" {
		t.Fatalf("user.Current: %v", err)
	}
	return u.HomeDir
}

func TestWrapper_RefusesRealFilesUnderTest(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp) // a wrapper written by mistake would land here
	mk := func(name, config string) string {
		t.Helper()
		dir := filepath.Join(tmp, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if config != "" {
			if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	home := realHome(t)
	for name, dir := range map[string]string{
		"unset":           "",
		"relative":        ".",
		"missing":         filepath.Join(tmp, "nope"),
		"space":           mk("has space", ""),
		"outside temp":    "/usr/share",
		"real .ssh":       filepath.Join(home, ".ssh"),
		"below real .ssh": filepath.Join(home, ".ssh", "x"),
		"tilde":           mk("tilde", "Include ~/.ssh/config\n"),
		"percent d":       mk("percentd", "IdentityFile %d/.ssh/id_ed25519\n"),
	} {
		t.Setenv(testDirEnv, dir)
		cmd, cleanup, err := command(Target{Host: "box"})
		if err == nil || cmd != nil {
			cleanup()
			t.Errorf("%s: command() = %v, %v; want a refusal", name, cmd, err)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*")); len(m) != 0 {
		t.Errorf("a refused run wrote %v", m)
	}

	// The control: a good folder is accepted, so the refusals above mean something.
	t.Setenv(testDirEnv, mk("good", "Host box\n  HostName 127.0.0.1\n"))
	cmd, cleanup, err := command(Target{Host: "box"})
	if err != nil {
		t.Fatalf("command() with a scratch folder: %v", err)
	}
	m, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*", "config"))
	if len(m) != 1 || cmd.Path != sshPath {
		t.Fatalf("wrapper files %v, path %q", m, cmd.Path)
	}
	for path, want := range map[string]os.FileMode{m[0]: 0o600, filepath.Dir(m[0]): 0o700} {
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: mode %v, %v; want %v", path, fi.Mode().Perm(), err, want)
		}
	}
	cleanup()
	if _, err := os.Stat(filepath.Dir(m[0])); !os.IsNotExist(err) {
		t.Errorf("cleanup left the wrapper folder: %v", err)
	}
}

// scratch points the seam at a new folder holding config and returns it.
func scratch(t *testing.T, config string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(testDirEnv, dir)
	return dir
}

// ssh itself says which files it would use: none may be the developer's.
func TestWrapper_OnlyScratchPaths(t *testing.T) {
	scratch(t, "Host box\n  HostName 127.0.0.1\n  User tester\n")
	t.Setenv("SSH_AUTH_SOCK", "/var/run/not-the-scratch-agent")
	cmd, cleanup, err := command(Target{Host: "box"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, e := range cmd.Env {
		if strings.HasPrefix(e, "SSH_AUTH_SOCK=") {
			t.Errorf("the agent variable reaches ssh: %s", e)
		}
	}
	// -G does not print Apple's UseKeychain, so it is read from the file.
	if b, err := os.ReadFile(cmd.Args[2]); err != nil || !strings.Contains(string(b), "\nUseKeychain no\n") {
		t.Errorf("wrapper %q, %v; want UseKeychain no", b, err)
	}
	// -G prints the configuration and connects to nothing.
	cmd.Args = append([]string{cmd.Args[0], "-G"}, cmd.Args[1:]...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ssh -G: %v", err)
	}
	got := string(out)
	home := realHome(t)
	for _, line := range strings.Split(got, "\n") {
		// escapechar ~ is the key, not a path.
		if strings.Contains(line, home) || strings.Contains(line, "/etc/ssh") || (strings.Contains(line, "~") && line != "escapechar ~") {
			t.Errorf("ssh would use a real file: %s", line)
		}
	}
	for _, want := range []string{
		"hostname 127.0.0.1", "user tester", "stricthostkeychecking ask",
		"identityfile none", "globalknownhostsfile /dev/null",
		"addkeystoagent false", "controlmaster false",
		"forkafterauthentication no", "stdinnull no",
		"nohostauthenticationforlocalhost no", "verifyhostkeydns false",
	} {
		if !strings.Contains(got, "\n"+want+"\n") {
			t.Errorf("ssh -G has no line %q", want)
		}
	}
	if !strings.Contains(got, "/known_hosts\n") {
		t.Error("ssh -G has no scratch known_hosts")
	}
}
