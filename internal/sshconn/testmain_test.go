package sshconn

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runDelayEnv makes the supervisor wait before Run, so a test can type while a
// new process image has no signal handlers of its own yet.
const runDelayEnv = "PORTTY_TEST_RUN_DELAY"

// reportFileEnv names a file the supervisor's link reports go to.
const reportFileEnv = "PORTTY_TEST_REPORTS"

// answerFileEnv names a file whose content answers the question to save, once it
// is there.
const answerFileEnv = "PORTTY_TEST_ANSWER"

// reportFile is the daemon of a test that reads what is reported.
type reportFile string

func (f reportFile) AskToSave(ctx context.Context, q SaveQuestion) (string, error) {
	b, err := json.Marshal(q)
	if err == nil {
		err = f.add("ask " + string(b))
	}
	if file := os.Getenv(answerFileEnv); err == nil && file != "" && q.Outcome == "" {
		for ; ctx.Err() == nil; time.Sleep(10 * time.Millisecond) {
			if action, err := os.ReadFile(file); err == nil {
				return string(action), nil
			}
		}
	}
	return "", err // no answer: the question ends here
}

func (f reportFile) ReportLink(_ context.Context, r LinkReport) error {
	return f.add(strings.TrimSpace(r.State + " " + r.Server))
}

func (f reportFile) add(line string) error {
	h, err := os.OpenFile(string(f), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer h.Close()
	_, err = h.WriteString(line + "\n")
	return err
}

// TestMain also serves as the supervisor: a test (or a session a test starts)
// runs this binary with "ssh-run" and gets the real Run.
//
// HOME is a temp folder so nothing in the package sees the real one. ssh itself
// reads the password database instead, which is why the scratch seam exists
// (wrapper.go).
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == AskpassName { // ssh asking, as main.go tells it
		os.Exit(Askpass(os.Args))
	}
	if len(os.Args) > 1 && os.Args[1] == RunCommand {
		if d, err := time.ParseDuration(os.Getenv(runDelayEnv)); err == nil {
			time.Sleep(d)
		}
		var service Service // none: nothing is offered to save
		if f := os.Getenv(reportFileEnv); f != "" {
			service = reportFile(f)
		}
		os.Exit(Run(os.Args[2:], service))
	}
	home, err := os.MkdirTemp("", "portty-sshconn-home-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", home)
	os.Unsetenv("SSH_AUTH_SOCK")
	// ssh runs LocalCommand through $SHELL: none of the developer's shell files.
	os.Setenv("SHELL", "/bin/sh")
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
