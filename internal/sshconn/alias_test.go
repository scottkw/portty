package sshconn

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// sshHome builds a home folder under the temp folder; names are relative to
// its .ssh.
func sshHome(t *testing.T, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		path := filepath.Join(home, ".ssh", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func expectAliases(t *testing.T, home, status string, want ...string) {
	t.Helper()
	got, s := ListAliases(home)
	if s != status || got == nil || !slices.Equal(got, want) {
		t.Errorf("ListAliases = %q, %s; want %q, %s", got, s, want, status)
	}
}

func TestListAliases_Lines(t *testing.T) {
	home := sshHome(t, map[string]string{"config": "# Host commented\n" +
		"Host one two   three # four\n" +
		"Host=five\n" +
		"Host\t six\t\r\n" +
		"host \"seven\" 'eight'\n" +
		"HOST Nine\n" +
		"  hOsT ten\n" +
		"Host = eleven\n" +
		"Host *.example.com !bad keep what? -x a@b \"with space\" ssh://x bell\ahere dup\n" +
		"Host dup Dup\n" +
		"Host *\n" +
		"Match host one exec \"true\"\n" +
		"  NoSuchKeyword value\n" +
		"HostName not-a-host\n" +
		"Host twelve#not-a-comment thirteen\n" +
		"Host last"})
	expectAliases(t, home, ConfigOK,
		"one", "two", "three", "five", "six", "seven", "eight", "Nine", "ten", "eleven", "keep", "dup", "Dup", "thirteen", "last")
}

func TestListAliases_Include(t *testing.T) {
	home := sshHome(t, map[string]string{
		"a":               "Host from-a\n",
		"b":               "Host from-b\n",
		"tilde":           "Host from-tilde\n",
		"conf.d/1.conf":   "Host from-1\n",
		"conf.d/2.conf":   "Host from-2\n",
		"conf.d/.2.conf":  "Host hidden\n", // ssh's glob skips it too
		"conf.d/2.backup": "Host backup\n",
		"with space/q":    "Host quoted\n",
		"escaped dir/e":   "Host escaped\n",
		"inside":          "Host from-inside\n",
		"self":            "Include self\nHost from-self\nInclude config\n",
	})
	abs := filepath.Join(home, "abs")
	if err := os.WriteFile(abs, []byte("Host from-abs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := "Include a b\n" +
		"include=~/.ssh/tilde\n" +
		"Include conf.d/*.conf\n" +
		"Include \"with space/q\" escaped\\ dir/e\n" +
		"Include " + abs + "\n" +
		"Include nothing/* missing\n" +
		"Host block\n" +
		"  Include inside\n" +
		"Include self\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	expectAliases(t, home, ConfigOK,
		"from-a", "from-b", "from-tilde", "from-1", "from-2", "quoted", "escaped", "from-abs", "block", "from-inside", "from-self")
}

func TestListAliases_Depth(t *testing.T) {
	for _, levels := range []int{maxIncludeDepth, maxIncludeDepth + 1} {
		files := map[string]string{"config": "Include f1\n"}
		var want []string
		for i := 1; i <= levels; i++ {
			files[fmt.Sprintf("f%d", i)] = fmt.Sprintf("Host h%d\nInclude f%d\n", i, i+1)
			if i <= maxIncludeDepth {
				want = append(want, fmt.Sprintf("h%d", i))
			}
		}
		status := ConfigOK
		if levels > maxIncludeDepth {
			status = ConfigPartial
		} else {
			// The last file's own Include would be one level too deep.
			files[fmt.Sprintf("f%d", levels)] = fmt.Sprintf("Host h%d\n", levels)
		}
		expectAliases(t, sshHome(t, files), status, want...)
	}
}

func TestListAliases_Status(t *testing.T) {
	t.Run("no file", func(t *testing.T) {
		expectAliases(t, sshHome(t, nil), ConfigNone)
		expectAliases(t, t.TempDir(), ConfigNone)
	})
	t.Run("config is a folder", func(t *testing.T) {
		expectAliases(t, sshHome(t, map[string]string{"config/x": ""}), ConfigUnreadable)
	})
	t.Run("config is a pipe", func(t *testing.T) {
		home := sshHome(t, nil)
		if err := syscall.Mkfifo(filepath.Join(home, ".ssh", "config"), 0o600); err != nil {
			t.Fatal(err)
		}
		expectAliases(t, home, ConfigUnreadable)
	})
	t.Run("no permission", func(t *testing.T) {
		home := sshHome(t, map[string]string{"config": "Host a\n"})
		if err := os.Chmod(filepath.Join(home, ".ssh", "config"), 0); err != nil {
			t.Fatal(err)
		}
		expectAliases(t, home, ConfigUnreadable)
	})
	t.Run("include no permission", func(t *testing.T) {
		home := sshHome(t, map[string]string{"config": "Include locked open\nHost a\n", "locked": "Host no\n", "open": "Host b\n"})
		if err := os.Chmod(filepath.Join(home, ".ssh", "locked"), 0); err != nil {
			t.Fatal(err)
		}
		expectAliases(t, home, ConfigPartial, "b", "a")
	})
	t.Run("include is a folder", func(t *testing.T) {
		home := sshHome(t, map[string]string{"config": "Include d\nHost a\n", "d/x": ""})
		expectAliases(t, home, ConfigPartial, "a")
	})
	t.Run("include is a pipe", func(t *testing.T) {
		home := sshHome(t, map[string]string{"config": "Include pipe\nHost a\n"})
		if err := syscall.Mkfifo(filepath.Join(home, ".ssh", "pipe"), 0o600); err != nil {
			t.Fatal(err)
		}
		expectAliases(t, home, ConfigPartial, "a")
	})
	t.Run("include that only ssh can resolve", func(t *testing.T) {
		for _, p := range []string{"%d/more", "${HOME}/more"} {
			expectAliases(t, sshHome(t, map[string]string{"config": "Include " + p + "\nHost a\n"}), ConfigPartial, "a")
		}
	})
	t.Run("empty pattern", func(t *testing.T) {
		expectAliases(t, sshHome(t, map[string]string{"config": "Include none.d/*\nHost a\n"}), ConfigOK, "a")
	})
}

// A test binary never reads outside the temp folder, so no test can reach the
// developer's ssh files. The paths here don't exist, so a broken guard reads
// nothing either.
func TestListAliases_TestBinaryStaysInTemp(t *testing.T) {
	expectAliases(t, "/usr/share/portty-no-such-home", ConfigUnreadable)
	for _, p := range []string{"/usr/share/portty-no-such-file", "/usr/share/portty-no-such-dir/*"} {
		expectAliases(t, sshHome(t, map[string]string{"config": "Include " + p + "\nHost a\n"}), ConfigPartial, "a")
	}
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(u.HomeDir, ".ssh", "config"), "/etc/ssh/ssh_config", os.TempDir() + "/../etc/ssh/ssh_config"} {
		if mayRead(p) {
			t.Error("a test binary may read an ssh file outside the temp folder")
		}
	}
}
