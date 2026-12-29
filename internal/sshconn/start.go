package sshconn

// The one preparation of an ssh, for a tab's terminal and for SFTP: command,
// private config, known-hosts lines, saved key and askpass. Both sign in by the
// same rules because both start here.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync/atomic"
)

// attempt is one prepared ssh that has not started.
type attempt struct {
	cmd     *exec.Cmd
	own     hostConfig
	ask     *signIn // nil: ssh asks by itself
	names   bool    // ssh was told to name the accepted key
	cleanup func()  // for when ssh has ended
}

var errInterrupted = errors.New("interrupted")

// prepare makes the ssh for t. It fails with ctx's error when ctx ends while the
// config is evaluated, with errInterrupted when interrupted says so then, and
// with rejected when ssh refuses the config: one Portty can't check connects
// nowhere.
//
// Its questions go to ui. For the app they always do; in a terminal only those
// of a saved connection, and ssh asks the others by itself.
func prepare(ctx context.Context, t Target, ui Asker, app bool, notNow *atomic.Bool, interrupted func() bool) (a attempt, err error) {
	cmd, remove, err := command(t)
	if err != nil {
		return attempt{}, err
	}
	a = attempt{cmd: cmd, cleanup: remove}
	defer func() {
		if err != nil {
			a.cleanup()
		}
	}()

	// Before the connect: what the config would do to host keys.
	overrides, own, err := knownHostsOverrides(ctx, t, cmd.Args[2]) // [1] is -F
	a.own = own
	switch {
	case ctx.Err() != nil:
		return a, ctx.Err()
	case err != nil:
		return a, err
	case interrupted():
		return a, errInterrupted
	}
	if len(overrides) > 0 {
		f, err := files()
		if err != nil {
			return a, err
		}
		if err := os.WriteFile(cmd.Args[2], []byte(configText(f, overrides)), 0o600); err != nil {
			return a, fmt.Errorf("write the ssh config: %w", err)
		}
	}

	if app || askpassWanted(t) { // contract 5
		dir := filepath.Dir(cmd.Args[2])
		if a.ask = newSignIn(t, own, dir, ui, app, notNow); a.ask != nil {
			a.cleanup = func() { a.ask.end(); remove() }
			cmd.Env = append(cmd.Env, a.ask.env()...)
			if !t.PasswordOnly && t.ConnectionID != "" {
				// Options go after -F <file>, so before -i with the key file.
				cmd.Args = slices.Insert(cmd.Args, 3, a.ask.useSavedKey(dir, own.identities)...)
				if offer, _ := savedOffer(t.ConnectionID); offer == OfferKey && !t.NoOffer {
					a.names = true
					cmd.Args = slices.Insert(cmd.Args, 3, nameKeyOptions...)
				}
			}
		}
	}
	// Without its file a connection got this far because a key is saved for it:
	// ssh must neither warn about the path nor try its default keys instead.
	if i := slices.Index(cmd.Args, t.KeyFile); t.KeyFile != "" && i > 0 {
		if _, ok := FindKey(t.KeyFile); !ok {
			cmd.Args[i-1], cmd.Args[i] = "-o", "IdentityFile=none"
		}
	}
	return a, nil
}
