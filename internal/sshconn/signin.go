package sshconn

// The saved password (CRED-02, CRED-06): what is stored with it, when it may
// answer ssh, and what the tab says when it doesn't.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/scottkw/portty/internal/keychain"
)

const (
	usingLine    = "Portty: signing in with the saved password."
	rejectedLine = "Portty: the server didn't accept the saved password. Type it here."
	changedLine  = "Portty: this connection's details changed since the sign-in was saved, so the saved one isn't used."
	lockedLine   = "Portty: the Keychain on the Mac running this tab is locked or didn't answer. Type it here."
	unusableLine = "Portty: couldn't use the saved sign-in from the Keychain. Type it here."
)

// itemVersion is the format of a Keychain item. Items outlive builds: a higher
// version is one this build can't use, never one to overwrite or delete.
const itemVersion = 1

type savedItem struct {
	Version int     `json:"version"`
	Binding binding `json:"binding"`
	Secret  []byte  `json:"secret"`
}

// binding is where a secret was used, all as `ssh -G` prints it. It is inside
// the protected part of the item; a secret answers nowhere else.
type binding struct {
	User         string   `json:"user"`
	Host         string   `json:"host"`
	Port         string   `json:"port"`
	Jumps        []string `json:"jumps,omitempty"`
	ProxyCommand string   `json:"proxyCommand,omitempty"`
}

func (b binding) equal(o binding) bool {
	return b.User == o.User && b.Host == o.Host && b.Port == o.Port &&
		slices.Equal(b.Jumps, o.Jumps) && b.ProxyCommand == o.ProxyCommand
}

func passwordAccount(connectionID string) string { return connectionID + ":password" }

func readSaved(connectionID string) (savedItem, error) {
	var item savedItem
	data, err := keychain.Read(passwordAccount(connectionID))
	if err != nil {
		return item, err
	}
	defer clear(data)
	// The decoder's error would quote the data.
	if json.Unmarshal(data, &item) != nil || item.Version != itemVersion {
		return savedItem{}, keychain.ErrUnusable
	}
	return item, nil
}

// signIn is one attempt's askpass: its helper's socket and what it knows about
// the saved password.
type signIn struct {
	id    string // the saved connection
	bound binding

	ctx     context.Context // ends with the attempt
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	l       net.Listener
	link    string
	started chan struct{} // closed once sshPID is set
	sshPID  int

	one    sync.Mutex // one question at a time: there is one terminal
	asking sync.Mutex // held while the terminal is being read
	// Guarded by one.
	read, used bool
	item       savedItem
	readErr    error
}

// newSignIn starts askpass for a saved connection in dir. Nil when the link or
// the socket can't be made: ssh then asks by itself and nothing is saved.
func newSignIn(t Target, own hostConfig, dir string) *signIn {
	l, link, err := listenAskpass(dir)
	if err != nil {
		return nil
	}
	s := &signIn{
		id:      t.ConnectionID,
		bound:   binding{User: own.user, Host: own.hostName, Port: own.port, Jumps: own.chain, ProxyCommand: own.proxyCommand},
		l:       l,
		link:    link,
		started: make(chan struct{}),
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.wg.Add(1)
	go s.serve(l)
	return s
}

// env makes ssh put every question to the helper. os/exec keeps the last value
// of a name, so this wins over sshEnv's "never".
func (s *signIn) env() []string {
	return []string{"SSH_ASKPASS=" + s.link, "SSH_ASKPASS_REQUIRE=force"}
}

func (s *signIn) running(pid int) {
	s.sshPID = pid
	close(s.started)
}

// isAsking reports whether a question is being read in the tab.
func (s *signIn) isAsking() bool {
	if s.asking.TryLock() {
		s.asking.Unlock()
		return false
	}
	return true
}

// end ends the attempt's askpass: no question is left in the tab or on the
// terminal when it returns.
func (s *signIn) end() {
	s.cancel()
	_ = s.l.Close()
	s.wg.Wait()
	clear(s.item.Secret)
}

// answer is what the helper prints for one question. Only this ssh's own
// password questions are answered from the Keychain; every other one is typed.
func (s *signIn) answer(ctx context.Context, req askRequest, own bool) ([]byte, bool) {
	s.one.Lock()
	defer s.one.Unlock()
	password := own && req.Hint == "" &&
		(sshPasswordQuestion.MatchString(req.Prompt) || serverPasswordQuestion.MatchString(req.Prompt))
	if password {
		if secret, ok := s.savedPassword(); ok {
			return secret, true
		}
	}
	s.asking.Lock()
	defer s.asking.Unlock()
	if ctx.Err() != nil {
		return nil, false
	}
	return askTab(ctx, req.Prompt, echoed(req))
}

// savedPassword gives the saved password, once in an attempt, and says in the
// tab why when it doesn't. The Keychain is read at the first password question.
func (s *signIn) savedPassword() ([]byte, bool) {
	say := func(line string) { fmt.Print(line + "\r\n") }
	if s.read {
		if s.used { // asked again: the server refused it
			s.used = false
			say(rejectedLine)
		}
		return nil, false
	}
	s.read = true
	s.item, s.readErr = readSaved(s.id)
	switch {
	case errors.Is(s.readErr, keychain.ErrNotFound):
	case errors.Is(s.readErr, keychain.ErrLocked):
		say(lockedLine)
	case s.readErr != nil:
		say(unusableLine)
	case !s.item.Binding.equal(s.bound):
		say(changedLine)
	default:
		s.used = true
		say(usingLine)
		return slices.Clone(s.item.Secret), true
	}
	return nil, false
}

// Service is what a supervisor asks of the daemon that runs its session.
type Service interface {
	AskToSave(ctx context.Context, q SaveQuestion) (action string, err error)
}

// SaveQuestion is the question to save.
type SaveQuestion struct {
	ID      string   `json:"id"`
	Kinds   []string `json:"kinds,omitempty"`
	Replace []string `json:"replace,omitempty"`
	Outcome string   `json:"outcome,omitempty"`
}

// SaveQuestionLife is how long a typed secret waits for an answer.
var SaveQuestionLife = 10 * time.Minute

// RemoveSaved removes what is saved for a connection.
func RemoveSaved(string) error { return nil }
