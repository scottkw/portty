package sshconn

// Phase 28: ssh's environment. Every agent socket here is the test's own.

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// socketDir is a folder short enough for a unix socket (104 bytes), resolved
// like the scratch folder.
func socketDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "a-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func listen(t *testing.T, path string) net.Listener {
	t.Helper()
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

// loginSession makes launchd's answer for SSH_AUTH_SOCK the given socket.
func loginSession(t *testing.T, sock string) {
	t.Helper()
	old := launchctlGetenv
	launchctlGetenv = func(name string) string {
		if name != "SSH_AUTH_SOCK" {
			t.Errorf("asked launchd for %s", name)
		}
		return sock
	}
	t.Cleanup(func() { launchctlGetenv = old })
}

// values returns every value env has for name.
func values(env []string, name string) []string {
	var out []string
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, name+"="); ok {
			out = append(out, v)
		}
	}
	return out
}

func TestSSHEnv_NoRealLaunchctlInTests(t *testing.T) {
	if got := launchctlGetenv("SSH_AUTH_SOCK"); got != "" {
		t.Errorf("a test binary got %q from launchd", got)
	}
}

func TestSSHEnv_AgentOrder(t *testing.T) {
	dir := socketDir(t)
	login, own := filepath.Join(dir, "login"), filepath.Join(dir, "own")
	listen(t, login)
	listen(t, own)
	dead := filepath.Join(dir, "dead")
	l := listen(t, dead).(*net.UnixListener)
	l.SetUnlinkOnClose(false) // the file stays, nothing answers
	_ = l.Close()

	outside := filepath.Join(socketDir(t), "other")
	listen(t, outside)

	for name, c := range map[string]struct {
		login, inherited string
		want             []string
	}{
		"the login session wins":      {login, own, []string{login}},
		"inherited when no login one": {"", own, []string{own}},
		"a dead login socket":         {dead, own, []string{own}},
		"a missing login socket":      {filepath.Join(dir, "gone"), own, []string{own}},
		"both dead":                   {dead, dead, nil},
		"neither":                     {"", "", nil},
		"outside the scratch folder":  {outside, outside, nil},
		"climbing out of it":          {"", dir + "/../" + filepath.Base(filepath.Dir(outside)) + "/other", nil},
	} {
		loginSession(t, c.login)
		base := []string{"HOME=/h"}
		if c.inherited != "" {
			base = append(base, "SSH_AUTH_SOCK="+c.inherited)
		}
		if got := values(sshEnv(base, dir), "SSH_AUTH_SOCK"); !slices.Equal(got, c.want) {
			t.Errorf("%s: SSH_AUTH_SOCK = %q, want %q", name, got, c.want)
		}
	}
}

func TestSSHEnv_NoWindowQuestions(t *testing.T) {
	env := sshEnv([]string{"SSH_ASKPASS=/x", "DISPLAY=:0", "SSH_ASKPASS_REQUIRE=force", "PATH=/bin"}, "")
	if got := values(env, "SSH_ASKPASS_REQUIRE"); !slices.Equal(got, []string{"never"}) {
		t.Errorf("SSH_ASKPASS_REQUIRE = %q", got)
	}
	if len(values(env, "SSH_ASKPASS")) != 0 || len(values(env, "DISPLAY")) != 0 {
		t.Errorf("env %q", env)
	}
	if got := values(env, "PATH"); !slices.Equal(got, []string{"/bin"}) {
		t.Errorf("PATH = %q", got)
	}
}

func TestSSHEnv_Language(t *testing.T) {
	for name, c := range map[string]struct {
		base []string
		want []string // every LANG
	}{
		"none":      {nil, []string{"en_US.UTF-8"}},
		"all empty": {[]string{"LC_ALL=", "LC_CTYPE="}, []string{"en_US.UTF-8"}},
		"LANG":      {[]string{"LANG=de_DE.UTF-8"}, []string{"de_DE.UTF-8"}},
		"LC_ALL":    {[]string{"LC_ALL=C"}, nil},
		"LC_CTYPE":  {[]string{"LC_CTYPE=UTF-8"}, nil},
	} {
		if got := values(sshEnv(c.base, ""), "LANG"); !slices.Equal(got, c.want) {
			t.Errorf("%s: LANG = %q, want %q", name, got, c.want)
		}
	}
}
