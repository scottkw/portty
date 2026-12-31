package testutil

import (
	"bytes"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// Cloud is iCloud's key-value storage for tests, in memory: a server and one copy per Mac. It
// does what macOS does: a Mac sees its own writes at once and another Mac's only once they are
// delivered, and at the server the last write of a key wins.
type Cloud struct {
	mu     sync.Mutex
	server map[string]any
	macs   []*CloudMac
}

// NewCloud is an iCloud without a key and without a Mac.
func NewCloud() *Cloud { return &Cloud{server: map[string]any{}} }

// CloudMac is one Mac's copy. It has the methods of cloudsync.Store.
type CloudMac struct {
	Token   []byte // the Apple Account; nil is a Mac without an iCloud identity. SignIn while the app runs
	OnRead  func() // runs before each Read
	ReadErr error  // what each Read fails with
	OnWrite func() // runs before each Write
	Quiet   bool   // this Mac never gets a notice, as one of the two real ones

	offline       bool
	cloud         *Cloud
	seen          map[string]any  // this Mac's copy
	out           map[string]bool // own keys that aren't at the server yet
	reads, writes int
	starts        int
	notice        func(reason int)
}

// Mac adds a Mac that is signed in and has nothing of the server yet.
func (c *Cloud) Mac() *CloudMac {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := &CloudMac{Token: []byte("account"), cloud: c, seen: map[string]any{}, out: map[string]bool{}}
	c.macs = append(c.macs, m)
	return m
}

// Put sets a key at the server, as somebody else's program would. A value that isn't a string is
// one that Portty never writes.
func (c *Cloud) Put(key string, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.server[key] = value
}

// Server is what the server holds.
func (c *Cloud) Server() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.server)
}

// Deliver brings every Mac's writes to the server, in the order of the Macs, and then the server's
// keys to every Mac.
func (c *Cloud) Deliver() {
	for _, m := range c.macs {
		m.Upload()
	}
	for _, m := range c.macs {
		m.Download()
	}
}

// Offline cuts this Mac off from the server, or connects it again. It goes on seeing its own writes.
func (m *CloudMac) Offline(off bool) {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	m.offline = off
}

// Upload brings this Mac's writes to the server: those of the keys, or all without one.
func (m *CloudMac) Upload(keys ...string) {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	for key := range m.out {
		if !m.offline && among(key, keys) {
			set(m.cloud.server, key, m.seen[key])
			delete(m.out, key)
		}
	}
}

// Unsent are the keys this Mac has written that aren't at the server yet.
func (m *CloudMac) Unsent() map[string]bool {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	return maps.Clone(m.out)
}

// Drop loses this Mac's writes that aren't at the server yet, as macOS may do when the server had
// something newer or before the first download: the server's values take their place.
func (m *CloudMac) Drop(keys ...string) {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	for key := range m.out {
		if among(key, keys) {
			set(m.seen, key, m.cloud.server[key])
			delete(m.out, key)
		}
	}
}

func among(key string, keys []string) bool { return len(keys) == 0 || slices.Contains(keys, key) }

// Download brings the server's keys here, those named or all without one, and gives notice if one of
// them is different. A key this Mac has written and not sent yet stays.
func (m *CloudMac) Download(keys ...string) {
	m.cloud.mu.Lock()
	changed := false
	for _, copied := range []map[string]any{m.cloud.server, maps.Clone(m.seen)} {
		for key := range copied {
			if value := m.cloud.server[key]; !m.offline && among(key, keys) && !m.out[key] && !reflect.DeepEqual(m.seen[key], value) {
				set(m.seen, key, value)
				changed = true
			}
		}
	}
	notice := m.notice
	m.cloud.mu.Unlock()
	if changed && notice != nil && !m.Quiet {
		notice(0) // NSUbiquitousKeyValueStoreServerChange
	}
}

// SignIn makes token this Mac's account, nil for none, and gives notice for each of the reasons. What
// the storage holds stays: macOS doesn't say when it changes.
func (m *CloudMac) SignIn(token []byte, reasons ...int) {
	m.cloud.mu.Lock()
	m.Token = token
	m.cloud.mu.Unlock()
	for _, reason := range reasons {
		m.Notify(reason)
	}
}

// Notify is a notice of macOS's own.
func (m *CloudMac) Notify(reason int) {
	m.cloud.mu.Lock()
	notice := m.notice
	m.cloud.mu.Unlock()
	if notice != nil {
		notice(reason)
	}
}

func set(m map[string]any, key string, value any) {
	if value == nil {
		delete(m, key)
		return
	}
	m[key] = value
}

// Calls is how often this Mac's storage was started, read and written.
func (m *CloudMac) Calls() (starts, reads, writes int) {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	return m.starts, m.reads, m.writes
}

func (m *CloudMac) Start(notice func(reason int)) {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	m.starts++
	m.notice = notice
}

func (m *CloudMac) Account() []byte {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	return m.Token
}

func (m *CloudMac) SameAccount(saved []byte) bool {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	return m.Token != nil && bytes.Equal(m.Token, saved)
}

func (m *CloudMac) HasCopy() bool {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	for key := range m.seen {
		if strings.HasPrefix(key, "c.") {
			return true
		}
	}
	return false
}

func (m *CloudMac) Read() (values map[string]string, odd []string, err error) {
	if m.OnRead != nil {
		m.OnRead()
	}
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	m.reads++
	if m.ReadErr != nil {
		return nil, nil, m.ReadErr
	}
	values = map[string]string{}
	for key, value := range m.seen {
		if s, ok := value.(string); ok {
			values[key] = s
		} else {
			odd = append(odd, key)
		}
	}
	return values, odd, nil
}

func (m *CloudMac) Write(values map[string]string, remove []string) error {
	if m.OnWrite != nil {
		m.OnWrite()
	}
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	m.writes++
	for key, value := range values {
		m.seen[key], m.out[key] = value, true
	}
	for _, key := range remove {
		delete(m.seen, key)
		m.out[key] = true
	}
	return nil
}
