package testutil

import (
	"bytes"
	"maps"
	"reflect"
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
	Token  []byte // the Apple Account; nil is a Mac without an iCloud identity
	OnRead func() // runs before each Read

	cloud         *Cloud
	seen          map[string]any  // this Mac's copy
	out           map[string]bool // own keys that aren't at the server yet
	reads, writes int
	starts        int
	notice        func()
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

// Upload brings this Mac's writes to the server.
func (m *CloudMac) Upload() {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	for key := range m.out {
		set(m.cloud.server, key, m.seen[key])
		delete(m.out, key)
	}
}

// Download brings the server's keys here and gives notice if one of them is different. A key this
// Mac has written and not sent yet stays.
func (m *CloudMac) Download() {
	m.cloud.mu.Lock()
	changed := false
	for _, copied := range []map[string]any{m.cloud.server, maps.Clone(m.seen)} {
		for key := range copied {
			if value := m.cloud.server[key]; !m.out[key] && !reflect.DeepEqual(m.seen[key], value) {
				set(m.seen, key, value)
				changed = true
			}
		}
	}
	notice := m.notice
	m.cloud.mu.Unlock()
	if changed && notice != nil {
		notice()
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

func (m *CloudMac) Start(notice func()) {
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	m.starts++
	m.notice = notice
}

func (m *CloudMac) Account() []byte { return m.Token }

func (m *CloudMac) SameAccount(saved []byte) bool {
	return m.Token != nil && bytes.Equal(m.Token, saved)
}

func (m *CloudMac) Read() (values map[string]string, odd []string) {
	if m.OnRead != nil {
		m.OnRead()
	}
	m.cloud.mu.Lock()
	defer m.cloud.mu.Unlock()
	m.reads++
	values = map[string]string{}
	for key, value := range m.seen {
		if s, ok := value.(string); ok {
			values[key] = s
		} else {
			odd = append(odd, key)
		}
	}
	return values, odd
}

func (m *CloudMac) Write(values map[string]string, remove []string) error {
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
