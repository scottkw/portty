package sshconn

// The saved sign-in (CRED-02, CRED-06): what is stored with a secret, when it may
// answer ssh, what the tab says when it doesn't, what may be saved after a
// sign-in, and the question that saves it.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/scottkw/portty/internal/keychain"
)

const (
	usingPasswordLine   = "Portty: signing in with the saved password."
	usingPassphraseLine = "Portty: signing in with the saved key passphrase."
	rejectedLine        = "Portty: the server didn't accept the saved password. Type it here."
	wrongPassphraseLine = "Portty: the saved passphrase doesn't open this key. Type it here."
	changedLine         = "Portty: this connection's details changed since the sign-in was saved, so the saved one isn't used."
	lockedLine          = "Portty: the Keychain on the Mac running this tab is locked or didn't answer. Type it here."
	keyRefusedLine      = "Portty: the server didn't accept the saved private key. Remove it in Edit Connection to use other keys."
	unusableLine        = "Portty: couldn't use the saved sign-in from the Keychain. Type it here."
)

// The kinds of secret, as the question to save names them. Each has one item
// for a connection, and all the accounts are named in this file.
const SecretPassword, SecretPassphrase, SecretKey = "password", "passphrase", "key"

// Service is what a supervisor asks of the daemon that runs its session.
type Service interface {
	// AskToSave shows q and returns what was answered; it waits as long as ctx.
	AskToSave(ctx context.Context, q SaveQuestion) (action string, err error)
	// ReportLink tells the daemon the link state, once it has answered.
	ReportLink(ctx context.Context, r LinkReport) error
}

// SaveQuestion is the question to save. It never holds a secret.
type SaveQuestion struct {
	ID      string   `json:"id"`                // random, made by the supervisor, kept when it asks again
	Kinds   []string `json:"kinds,omitempty"`   // Secret* values
	Replace []string `json:"replace,omitempty"` // those of Kinds that replace a saved one
	Outcome string   `json:"outcome,omitempty"` // what became of the action before
}

// What is answered to the question, and what becomes of the answer.
const (
	ActionSave   = "save"
	ActionNever  = "never" // the daemon has written it to the connection
	ActionNotNow = "not_now"

	OutcomeSaved   = "saved"
	OutcomeDone    = "done" // never, not now
	OutcomeLocked  = "locked"
	OutcomeFailed  = "failed"
	OutcomeExpired = "expired" // there was no such question any more, or no connection
	// OutcomeUnusable: the key can't be used from the Keychain; the rest is saved.
	OutcomeUnusable = "unusable"
)

// SaveQuestionLife is how long a typed secret waits for an answer. A var for
// tests.
var SaveQuestionLife = 10 * time.Minute

// savedKinds are the kinds that have a Keychain item.
var savedKinds = []string{SecretPassword, SecretPassphrase, SecretKey}

func account(connectionID, kind string) string { return connectionID + ":" + kind }

// Saved is what is saved for a connection, without any of it.
type Saved struct {
	Kinds   []string // SecretPassword, SecretPassphrase, SecretKey
	Target  string   // user@host:port, unset parts left out, " via {jump}"
	Differs bool     // the connection has other details now
}

// SavedFor says what is saved for c, from the items' notes: no secret is read.
// A Keychain that can't be read is an error, never an empty answer.
func SavedFor(c Connection) (Saved, error) {
	saved := Saved{Target: targetName(Target{Host: c.Host, User: c.User}.Server(), c.Port)}
	for _, kind := range savedKinds {
		note, err := keychain.Note(account(c.ID, kind))
		if errors.Is(err, keychain.ErrNotFound) {
			continue
		}
		if err != nil {
			return Saved{}, err
		}
		saved.Kinds = append(saved.Kinds, kind)
		// An item without a note shows the connection's own details.
		n := parseNote(note)
		if n.target == "" || saved.Differs {
			continue
		}
		saved.Target, saved.Differs = n.target, n.differs(c)
	}
	return saved, nil
}

// RemoveSaved removes everything saved for a connection in this Mac's own Keychain; nothing saved is
// fine. What is in iCloud Keychain stays.
//
// shortcut: a Keychain that refuses one item keeps the ones already removed
// gone, because restoring them would mean reading secrets in the app.
func RemoveSaved(connectionID string) error {
	for _, kind := range savedKinds {
		if err := keychain.Delete(account(connectionID, kind)); err != nil {
			return err
		}
	}
	return nil
}

// anySaved asks, without reading a secret, whether something may be saved for a
// connection, here or in iCloud Keychain.
func anySaved(connectionID string) bool {
	return slices.ContainsFunc(savedKinds, func(kind string) bool {
		if _, err := keychain.Note(account(connectionID, kind)); !errors.Is(err, keychain.ErrNotFound) {
			return true
		}
		_, err := keychain.NoteSynced(account(connectionID, kind))
		return !errors.Is(err, keychain.ErrNotFound) && !errors.Is(err, keychain.ErrNoAccess)
	})
}

// keySaved: a key that can sign in without its file is saved for c, or one that
// fits is in iCloud Keychain. Only the notes are asked for.
func keySaved(c Connection) bool {
	_, err := keychain.Note(account(c.ID, SecretKey))
	return err == nil || syncedKeyFits(c)
}

// OwnKey says whether this Mac's own Keychain has a private key for a connection.
type OwnKey int

const (
	KeyNotAsked OwnKey = iota
	KeyNone
	KeySaved
	KeyMaybe // the Keychain didn't say
)

// OwnKeys asks for the private key of each connection, without reading one. A Keychain that is locked,
// or doesn't answer in time, isn't asked again. A key that is only in iCloud Keychain isn't this Mac's own.
func OwnKeys(connectionIDs []string) map[string]OwnKey {
	keys := map[string]OwnKey{}
	locked := false
	for _, id := range connectionIDs {
		keys[id] = KeyMaybe
		if locked {
			continue
		}
		_, err := keychain.Note(account(id, SecretKey))
		switch {
		case err == nil:
			keys[id] = KeySaved
		case errors.Is(err, keychain.ErrNotFound):
			keys[id] = KeyNone
		}
		locked = errors.Is(err, keychain.ErrLocked)
	}
	return keys
}

// targetName is where a sign-in goes, as the sheet shows it: user@host:port,
// unset parts left out.
func targetName(server, port string) string {
	if port == "" {
		return server
	}
	return server + ":" + port
}

// savedOffer is what the connection offers to save, as it is now; false when it
// isn't among the saved ones or they can't be read.
func savedOffer(connectionID string) (string, bool) {
	dir, err := catalogDir()
	if err != nil {
		return "", false
	}
	entries, _ := OpenCatalog(dir).List()
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.ID == connectionID })
	if i < 0 {
		return "", false
	}
	return entries[i].Offer, true
}

// askpassWanted: without it the tab is one of a config host, where ssh asks by
// itself and Portty sees nothing typed.
func askpassWanted(t Target) bool {
	if t.ConnectionID == "" {
		return false
	}
	offer, _ := savedOffer(t.ConnectionID)
	return !t.NoOffer && offer != OfferNever || anySaved(t.ConnectionID)
}

// itemVersion is the format of a Keychain item. Items outlive builds: a higher
// version is one this build can't use, never one to overwrite or delete.
const itemVersion = 1

type savedItem struct {
	Version int     `json:"version"`
	Binding binding `json:"binding"`
	Secret  []byte  `json:"secret"`
	// Only in iCloud Keychain (synced.go): the passphrase of a key, and the write that put the item there.
	Passphrase []byte `json:"passphrase,omitempty"`
	Write      string `json:"write,omitempty"`
}

// binding is where a secret was used, all as `ssh -G` prints it. It is inside
// the protected part of the item; a secret answers nowhere else.
type binding struct {
	User         string   `json:"user"`
	Host         string   `json:"host"`
	Port         string   `json:"port"`
	Jumps        []string `json:"jumps,omitempty"`
	ProxyCommand string   `json:"proxyCommand,omitempty"`
	KeyFile      string   `json:"keyFile,omitempty"`     // a passphrase's key, as ssh names it, or a key's path
	Fingerprint  string   `json:"fingerprint,omitempty"` // of a saved key
}

// sameTarget: the sign-in goes to the same place the same way.
func (b binding) sameTarget(o binding) bool {
	return b.User == o.User && b.Host == o.Host && b.Port == o.Port &&
		slices.Equal(b.Jumps, o.Jumps) && b.ProxyCommand == o.ProxyCommand
}

func (b binding) equal(o binding) bool {
	return b.sameTarget(o) && b.KeyFile == o.KeyFile && b.Fingerprint == o.Fingerprint
}

// keyName is a key file's path as ssh's passphrase question has it: "%.100s".
func keyName(path string) string { return path[:min(len(path), keyNameLimit)] }

const keyNameLimit = 100

// holds: the item is this secret, used in this place.
func (i savedItem) holds(b binding, secret []byte) bool {
	return i.Binding.equal(b) && bytes.Equal(i.Secret, secret)
}

// same: both hold the same sign-in, whichever write put them there.
func (i savedItem) same(o savedItem) bool {
	return i.holds(o.Binding, o.Secret) && bytes.Equal(i.Passphrase, o.Passphrase)
}

func (i savedItem) clear() {
	clear(i.Secret)
	clear(i.Passphrase)
}

func readSaved(account string) (savedItem, error) {
	data, err := keychain.Read(account)
	if err != nil {
		return savedItem{}, err
	}
	defer clear(data)
	return parseSaved(data)
}

func parseSaved(data []byte) (savedItem, error) {
	var item savedItem
	// The decoder's error would quote the data.
	if json.Unmarshal(data, &item) != nil || item.Version != itemVersion {
		return savedItem{}, keychain.ErrUnusable
	}
	return item, nil
}

// savedRead is what this attempt found of a kind. Only used, usedFor and again change.
type savedRead struct {
	item savedItem // the one that counts
	err  error
	// This Mac's own one, which is the only one that a save replaces.
	own    savedItem
	ownErr error
	synced bool // item is the one in iCloud Keychain
	// The saved one has answered, for the key usedFor; again: that wasn't the end of it. They change
	// under both of signIn's locks.
	used    bool
	usedFor string
	again   bool
}

// askedKey is a key ssh has asked the passphrase of.
type askedKey struct {
	name  string
	times int
	typed []byte // the last answer typed, if any
}

// signIn is one attempt's askpass: its helper's socket and what it knows about
// what is saved and what was typed.
type signIn struct {
	id      string // the saved connection
	keyFile string // its key file, "" = none chosen
	bound   binding
	prompts int          // how often ssh asks for one passphrase
	note    string       // where a sign-in goes, as the items' notes say it
	stopKey func()       // closes the saved key's agent; nil without one
	keyRead atomic.Bool  // ssh has asked its agent what it holds, so it got to signing in
	keyUsed atomic.Bool  // the server accepted the saved key
	notNow  *atomic.Bool // Not Now was answered, in this tab

	ctx     context.Context // ends with the attempt
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	l       net.Listener
	link    string
	ui      Asker
	app     bool          // ui is the app's dialogs, and its ssh has no terminal
	refused func()        // the app's user gave the attempt up
	line    string        // why the next question is asked, for the app; guarded by one
	started chan struct{} // closed once sshPID is set
	sshPID  int

	one    sync.Mutex      // one question at a time: there is one terminal, or one dialog
	asking sync.Mutex      // held while ui is being asked
	said   map[string]bool // the lines shown; guarded by one

	states   []KindState // what is where, once load has asked; guarded by one
	hasAsked bool

	mu       sync.Mutex // what was learnt, until the sign-in has worked
	saved    map[string]*savedRead
	password []byte // the last password typed
	keys     []*askedKey
}

// newSignIn starts askpass in dir. Nil when the link or the socket can't be
// made: ssh then asks by itself and nothing is saved.
func newSignIn(t Target, own hostConfig, dir string, ui Asker, app bool, notNow *atomic.Bool) *signIn {
	l, link, err := listenAskpass(dir)
	if err != nil {
		return nil
	}
	port := ""
	if t.Port != 0 {
		port = strconv.Itoa(t.Port)
	}
	note := targetName(t.Server(), port)
	if len(own.chain) > 0 {
		note += " via " + strings.Join(own.chain, ",")
	}
	s := &signIn{
		note:    note,
		id:      t.ConnectionID,
		keyFile: t.KeyFile,
		bound:   binding{User: own.user, Host: own.hostName, Port: own.port, Jumps: own.chain, ProxyCommand: own.proxyCommand},
		prompts: own.prompts,
		notNow:  notNow,
		l:       l,
		link:    link,
		ui:      ui,
		app:     app,
		started: make(chan struct{}),
		said:    map[string]bool{},
		saved:   map[string]*savedRead{},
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

// isAsking reports whether ui is being asked.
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
	s.mu.Lock() // an SFTP stream can be read on another goroutine
	defer s.mu.Unlock()
	for _, got := range s.saved {
		got.item.clear()
		got.own.clear()
	}
	clear(s.password)
	for _, k := range s.keys {
		clear(k.typed)
	}
}

// answer is what the helper prints for one question. Only this ssh's own
// password and passphrase questions are answered from the Keychain; every other
// one is typed.
func (s *signIn) answer(ctx context.Context, req askRequest, own bool) ([]byte, bool) {
	s.one.Lock()
	defer s.one.Unlock()
	q := Question{Text: clean(req.Prompt), Other: !own}
	q.Kind, q.Key = questionKind(req, own)
	secret := q.Kind == AskPassword || q.Kind == AskPassphrase
	if secret {
		if answer, ok := s.fromSaved(q.Kind, q.Key); ok {
			return answer, true
		}
	}
	if s.app && (secret || q.Kind == AskAnswer) {
		if q.Line, s.line = s.line, ""; q.Line == "" && secret {
			q.Line = s.again(q.Kind, q.Key)
		}
	}
	s.asking.Lock()
	defer s.asking.Unlock()
	if ctx.Err() != nil {
		return nil, false
	}
	typed, ok := s.ui.Ask(ctx, q)
	if secret {
		s.keep(q.Kind, q.Key, typed)
	} else if own && newPasswordQuestion.MatchString(req.Prompt) {
		s.keep(SecretPassword, "", nil) // the one typed before is being replaced
		s.mu.Lock()
		if got := s.saved[SecretPassword]; got != nil {
			got.again = true // and so is the saved one
		}
		s.mu.Unlock()
	}
	if !ok && s.app && ctx.Err() == nil {
		// Without an answer ssh would send an empty one, so it is ended first.
		s.refused()
		<-ctx.Done()
	}
	return typed, ok
}

// passphraseQuestion is ssh's own; a server's text has "(user@host) " before it.
var passphraseQuestion = regexp.MustCompile(`^Enter passphrase for key '(.+)': $`)

// newPasswordQuestion is the server making the user choose another password.
var newPasswordQuestion = regexp.MustCompile(`(?i)\bnew\b.*\bpassword\b`)

// say shows a line, once in an attempt; the caller holds one. In the app only
// what is being done is shown at once; the others say why the next question comes.
func (s *signIn) say(line string) {
	if s.said[line] {
		return
	}
	s.said[line] = true
	if !s.app {
		s.ui.Say(line)
		return
	}
	text, _ := strings.CutPrefix(line, "Portty: ")
	text = strings.ToUpper(text[:1]) + text[1:]
	switch line {
	case usingPasswordLine, usingPassphraseLine, usingKeyLine:
		s.ui.Say(text)
	case lockedLine:
		s.line = "The Keychain on this Mac is locked or didn't answer. Type it here."
	default:
		s.line = text
	}
}

// again is why a secret that was typed before is asked for once more, "" when
// it wasn't. A terminal has ssh's own line for that.
func (s *signIn) again(kind, key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case kind == SecretPassword && s.password != nil:
		return "The server didn't accept that password. Type it again."
	case kind == SecretPassphrase && s.key(key).typed != nil:
		return "That passphrase doesn't open this key. Type it again."
	}
	return ""
}

// key finds or adds the key ssh names; the caller holds mu.
func (s *signIn) key(name string) *askedKey {
	i := slices.IndexFunc(s.keys, func(k *askedKey) bool { return k.name == name })
	if i < 0 {
		i, s.keys = len(s.keys), append(s.keys, &askedKey{name: name})
	}
	return s.keys[i]
}

// keep remembers what was typed, which replaces what was typed before; nil is no
// answer.
func (s *signIn) keep(kind, key string, typed []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	last := &s.password
	if kind == SecretPassphrase {
		last = &s.key(key).typed
	}
	clear(*last)
	*last = slices.Clone(typed)
}

// load reads the item of kind that counts, once in an attempt, and says when the
// Keychain fails; the caller holds one. The one in iCloud Keychain gives way to
// this Mac's own when it can't be read or is for other details.
func (s *signIn) load(kind string) *savedRead {
	s.mu.Lock()
	got := s.saved[kind]
	s.mu.Unlock()
	if got != nil {
		return got
	}
	got = &savedRead{}
	got.own, got.ownErr = readSaved(account(s.id, kind))
	got.item, got.err = got.own, got.ownErr
	if s.fromICloud(kind) {
		data, err := keychain.ReadSynced(account(s.id, kind))
		var item savedItem
		if err == nil {
			item, err = parseSynced(data)
			clear(data)
		}
		none := errors.Is(got.ownErr, keychain.ErrNotFound)
		if err == nil && (none || s.fits(kind, item.Binding)) {
			got.item, got.err, got.synced = item, nil, true
		} else if none {
			got.err = err
		}
	}
	s.mu.Lock()
	s.saved[kind] = got
	s.mu.Unlock()
	switch {
	case got.err == nil, errors.Is(got.err, keychain.ErrNotFound):
	case errors.Is(got.err, keychain.ErrLocked):
		s.say(lockedLine)
	default:
		s.say(unusableLine)
	}
	return got
}

// fromICloud: the item of kind in iCloud Keychain counts. What is where is asked once in an attempt.
// When either side doesn't say, this Mac's own item is tried, as without iCloud.
func (s *signIn) fromICloud(kind string) bool {
	if !s.hasAsked {
		s.hasAsked = true
		if own, err := notesOf(s.id, false); err == nil {
			synced, _ := notesOf(s.id, true)
			s.states = states(own, synced)
		}
	}
	return slices.ContainsFunc(s.states, func(k KindState) bool { return k.Kind == kind && k.fromICloud() })
}

// fits: an item with b can answer for this connection, as far as that is known before a question.
func (s *signIn) fits(kind string, b binding) bool {
	return b.sameTarget(s.bound) && (kind == SecretPassword || s.keyFile == "" || keyName(b.KeyFile) == keyName(s.keyFile))
}

// fromSaved answers from the Keychain, once in an attempt, and says in the tab
// why when it doesn't. An item is read at the first use of its kind. The caller
// holds one.
func (s *signIn) fromSaved(kind, key string) ([]byte, bool) {
	if s.id == "" { // a host of the ssh config: the Keychain is never asked
		return nil, false
	}
	if kind == SecretPassphrase {
		s.mu.Lock()
		s.key(key).times++
		s.mu.Unlock()
	}
	got := s.load(kind)
	using, refused := usingPasswordLine, rejectedLine
	if kind == SecretPassphrase {
		using, refused = usingPassphraseLine, wrongPassphraseLine
	}
	if got.used {
		if got.usedFor == key { // asked again: it didn't do
			s.mu.Lock()
			got.again = true
			s.mu.Unlock()
			s.say(refused)
		}
		return nil, false
	}
	if got.err != nil {
		return nil, false
	}
	want := s.bound
	want.KeyFile = key
	saved := got.item.Binding
	if saved.equal(want) {
		s.mu.Lock()
		got.used, got.usedFor = true, key
		s.mu.Unlock()
		s.say(using)
		return slices.Clone(got.item.Secret), true
	}
	// A question about some other key says nothing about the saved one, unless
	// the connection names another key file now.
	if !saved.sameTarget(want) || kind == SecretPassphrase && s.keyFile != "" && saved.KeyFile != keyName(s.keyFile) {
		s.say(changedLine)
	}
	return nil, false
}

// typedSecret is one thing to save.
type typedSecret struct {
	kind   string
	bound  binding
	secret []byte
	// passphrase opens a key, whose bytes are read at the press.
	passphrase []byte
	// ownOnly: it is offered although iCloud Keychain has it, because the own copy is missing.
	ownOnly bool
}

// toSave is what this sign-in may offer to save: what was typed, was accepted
// and isn't saved already, and the key that signed in. Everything else typed is
// forgotten.
func (s *signIn) toSave(key acceptedKey) (q SaveQuestion, secrets []typedSecret) {
	offer, listed := savedOffer(s.id)
	s.mu.Lock()
	defer s.mu.Unlock()
	typed := []typedSecret{{kind: SecretPassword, bound: s.bound, secret: s.password}}
	s.password = nil
	// ssh stops asking for a passphrase once one opens the key. After as many
	// questions as it may ask, nobody knows what became of the last answer.
	var opened *askedKey
	signed := keyName(key.path) // of the accepted key, preferred
	for _, k := range s.keys {
		if k.times < s.prompts && len(k.typed) > 0 && (opened == nil || opened.name != signed) {
			opened = k
		}
	}
	// What opened the accepted key: typed, or the saved one at its first try.
	var passphrase []byte
	if opened != nil && opened.name == signed {
		passphrase = slices.Clone(opened.typed)
	} else if got := s.saved[SecretPassphrase]; got != nil && got.used && got.usedFor == signed && s.key(signed).times == 1 {
		passphrase = slices.Clone(got.item.Secret)
	}
	defer clear(passphrase)
	for _, k := range s.keys {
		if k != opened {
			clear(k.typed)
		}
	}
	if opened != nil {
		bound := s.bound
		bound.KeyFile = opened.name
		typed = append(typed, typedSecret{kind: SecretPassphrase, bound: bound, secret: opened.typed})
	}
	s.keys = nil
	// Never after a failed read: something may be saved already, and must not be
	// overwritten.
	never := !listed || offer == OfferNever || s.notNow.Load()
	for _, got := range s.saved {
		never = never || got.ownErr != nil && !errors.Is(got.ownErr, keychain.ErrNotFound)
	}
	if offer == OfferKey {
		if t, ok := s.keyCandidate(key, passphrase); ok {
			// Beside an own key iCloud's passphrase isn't used, so the key takes it along.
			if got := s.saved[SecretPassphrase]; opened == nil && len(t.passphrase) > 0 && got.synced {
				typed = append(typed, typedSecret{kind: SecretPassphrase, bound: got.item.Binding, secret: slices.Clone(t.passphrase), ownOnly: true})
			}
			typed = append(typed, t)
		}
	}
	q.ID = rand.Text()
	for _, t := range typed {
		got := s.saved[t.kind]
		replaces := got != nil && got.ownErr == nil
		if never || t.kind != SecretKey && len(t.secret) == 0 ||
			replaces && got.own.holds(t.bound, t.secret) && (t.ownOnly || !got.synced) ||
			got != nil && got.synced && got.item.holds(t.bound, t.secret) && !t.ownOnly {
			forget([]typedSecret{t})
			continue
		}
		secrets = append(secrets, t)
		q.Kinds = append(q.Kinds, t.kind)
		if replaces {
			q.Replace = append(q.Replace, t.kind)
		}
	}
	return q, secrets
}

// signedIn closes the saved key's agent and asks whether to save what was typed
// for the sign-in that just worked, and the key that did it.
func (s *signIn) signedIn(service Service, key acceptedKey) {
	if s.stopKey != nil {
		s.stopKey()
	}
	for _, kind := range []string{SecretPassword, SecretPassphrase} {
		if accepted, ok := s.newInICloud(kind, key); ok {
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer accepted.clear()
				s.follow(kind, accepted)
			}()
		}
	}
	q, secrets := s.toSave(key)
	if service == nil || len(secrets) == 0 {
		forget(secrets)
		return
	}
	s.wg.Add(1)
	go s.offer(service, q, secrets)
}

// newInICloud is the item of iCloud Keychain that has just signed in, when this Mac has an own copy with
// something else: another Mac replaced it since the switch was turned on here.
func (s *signIn) newInICloud(kind string, key acceptedKey) (savedItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	got := s.saved[kind]
	if got == nil || !got.synced || !got.used || got.again || got.ownErr != nil || got.own.same(got.item) {
		return savedItem{}, false
	}
	switch kind {
	case SecretPassword:
		if s.password != nil {
			return savedItem{}, false
		}
	case SecretPassphrase:
		// It opened the key when ssh could have asked again and didn't, or when that key signed in.
		if s.key(got.usedFor).times != 1 || s.prompts < 2 && got.usedFor != keyName(key.path) {
			return savedItem{}, false
		}
	}
	item := got.item
	item.Secret = bytes.Clone(item.Secret)
	return item, true
}

// follow brings this Mac's own copy up to date with accepted, unless something was saved here since.
func (s *signIn) follow(kind string, accepted savedItem) {
	s.mu.Lock()
	found := s.saved[kind].own
	found.Secret = bytes.Clone(found.Secret)
	s.mu.Unlock()
	defer found.clear()
	own := place{false, account(s.id, kind)}
	before, err := own.read()
	if err != nil {
		return // it is tried again after the next sign-in
	}
	defer clear(before)
	now, err := parseSaved(before)
	defer now.clear()
	note, noteErr := own.note()
	if err != nil || noteErr != nil || !now.same(found) {
		return
	}
	n := parseNote(note)
	if n.write == "" { // the switch was turned off since
		return
	}
	n.target, n.write = s.note, accepted.Write
	if kind == SecretPassphrase {
		n.keyFile = accepted.Binding.KeyFile
	}
	accepted.Write = "" // an own item has it in its note
	data, err := json.Marshal(accepted)
	if err != nil {
		return
	}
	defer clear(data)
	r := &rewrite{noted: note} // the switch can still be turned off meanwhile, by the background service
	if r.put(own, before, n.String(), data) != nil {
		r.undo()
	}
	r.forget()
}

func forget(secrets []typedSecret) {
	for _, t := range secrets {
		clear(t.secret)
		clear(t.passphrase)
	}
}

// offer keeps q open until it is answered, ssh ends or SaveQuestionLife is over,
// and then forgets the secrets. Every answer is reported by asking again, which
// keeps the question after a save that didn't work.
func (s *signIn) offer(service Service, q SaveQuestion, secrets []typedSecret) {
	defer s.wg.Done()
	defer forget(secrets)
	ctx, cancel := context.WithTimeout(s.ctx, SaveQuestionLife)
	defer cancel()
	for {
		action, err := service.AskToSave(ctx, q)
		if err != nil || ctx.Err() != nil {
			return
		}
		switch action {
		case ActionSave:
			q.Outcome = s.save(secrets)
		case ActionNever:
			q.Outcome = OutcomeDone
		case ActionNotNow:
			s.notNow.Store(true)
			q.Outcome = OutcomeDone
		default: // nothing more to do, as after a report that ends it
			return
		}
		if q.Outcome == OutcomeSaved || q.Outcome == OutcomeDone || q.Outcome == OutcomeUnusable {
			forget(secrets)
		}
	}
}

// newer: what is saved for t now, data, is neither what this attempt found nor
// what it would save: another tab saved it since.
func (s *signIn) newer(t typedSecret, data []byte) bool {
	now, err := parseSaved(data)
	if err != nil { // a newer build's
		return true
	}
	defer clear(now.Secret)
	s.mu.Lock()
	found := s.saved[t.kind]
	s.mu.Unlock()
	return !now.holds(t.bound, t.secret) &&
		(found == nil || found.ownErr != nil || !now.holds(found.own.Binding, found.own.Secret))
}

// save writes the items and says what became of it: all of them are written, or
// the Keychain is left as it was. A key this build can't use is left out.
func (s *signIn) save(secrets []typedSecret) string {
	// A connection deleted meanwhile would leave a secret that nothing names.
	if _, listed := savedOffer(s.id); !listed {
		return OutcomeExpired
	}
	outcome := OutcomeSaved
	// The key is last. It is read now: the file as it is at the press.
	if n := len(secrets); n > 0 && secrets[n-1].kind == SecretKey {
		key := secrets[n-1]
		data, err := readKey(key.bound.KeyFile, key.bound.Fingerprint, key.passphrase)
		defer clear(data)
		switch {
		case errors.Is(err, errKeyUnusable):
			outcome, secrets = OutcomeUnusable, secrets[:n-1]
		case err != nil:
			return OutcomeFailed
		default:
			key.secret = data
			secrets = append(secrets[:n-1:n-1], key)
		}
	}
	type item struct {
		note string
		data []byte // nil when there was none
	}
	var before []item // what each written item held
	undo := func(err error) string {
		for i, old := range before {
			// shortcut: a Keychain that stops answering between the writes keeps
			// the first one; the next save replaces it.
			if old.data == nil {
				_ = keychain.Delete(account(s.id, secrets[i].kind))
			} else {
				_ = keychain.Write(account(s.id, secrets[i].kind), old.note, old.data)
				clear(old.data)
			}
		}
		if errors.Is(err, keychain.ErrLocked) {
			return OutcomeLocked
		}
		return OutcomeFailed
	}
	for _, t := range secrets {
		var old item
		var err error
		if old.data, err = keychain.Read(account(s.id, t.kind)); err == nil {
			old.note, err = keychain.Note(account(s.id, t.kind))
		}
		if err != nil && !errors.Is(err, keychain.ErrNotFound) {
			return undo(err)
		}
		if err == nil && s.newer(t, old.data) {
			clear(old.data)
			_ = undo(nil)
			return OutcomeExpired
		}
		// The sheet tells a changed key file by the note. It names no write: this one isn't what is in
		// iCloud Keychain, so its switch is off here now.
		note := itemNote{target: s.note, keyFile: t.bound.KeyFile}.String()
		data, err := json.Marshal(savedItem{Version: itemVersion, Binding: t.bound, Secret: t.secret})
		if err == nil {
			err = keychain.Write(account(s.id, t.kind), note, data)
			clear(data)
		}
		if err != nil {
			clear(old.data)
			return undo(err)
		}
		before = append(before, old)
	}
	for _, old := range before {
		clear(old.data)
	}
	return outcome
}
