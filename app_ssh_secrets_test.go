package main

// Phase 29 (SFTP-13, CRED-07): a saved password, passphrase or private key is
// looked for everywhere Portty writes, sends or runs, while it is saved, used,
// lost, reconnected and refused. The second test plants one in each of those
// places, so that a silent first test means something.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/base64"
	"encoding/gob"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/scottkw/portty/internal/cloudsync"
	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

const (
	leakPassword   = "leak-password-7Qx2vb"
	leakPassphrase = "leak-passphrase-9Kd4mn"
)

// secretTap records both directions of every connection to the daemon's socket.
type secretTap struct {
	mu   sync.Mutex
	seen []*bytes.Buffer
}

// start listens on path and forwards to the daemon's socket.
func (p *secretTap) start(t *testing.T, path, to string) {
	t.Helper()
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	t.Cleanup(func() {
		l.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
		os.Remove(path)
	})
	copyTo := func(from, to net.Conn) {
		record := &bytes.Buffer{}
		p.mu.Lock()
		p.seen = append(p.seen, record)
		p.mu.Unlock()
		defer from.Close()
		defer to.Close()
		buf := make([]byte, 4096)
		for {
			n, err := from.Read(buf)
			p.mu.Lock()
			record.Write(buf[:n])
			p.mu.Unlock()
			if _, werr := to.Write(buf[:n]); err != nil || werr != nil {
				return
			}
		}
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			d, err := net.Dial("unix", to)
			if err != nil {
				c.Close()
				continue
			}
			mu.Lock()
			conns = append(conns, c, d)
			mu.Unlock()
			go copyTo(c, d)
			go copyTo(d, c)
		}
	}()
}

func (p *secretTap) record() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	var all bytes.Buffer
	for _, b := range p.seen {
		all.Write(b.Bytes())
		all.WriteString("\n--\n")
	}
	return all.Bytes()
}

// processes samples the command line and environment of everything this test
// binary started. macOS shows no environment for its own programs, ssh among
// them: ssh writes its own to a file from a "Match exec" in the scratch config.
type processes struct {
	mu    sync.Mutex
	lines map[string]bool
}

func (p *processes) sample() {
	ps := exec.Command("ps", "eww", "-A", "-o", "pid=,ppid=,command=")
	var out bytes.Buffer
	ps.Stdout = &out
	if ps.Run() != nil {
		return
	}
	children := map[int][]int{}
	line := map[int]string{}
	for _, l := range strings.Split(out.String(), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		ppid, _ := strconv.Atoi(f[1])
		children[ppid] = append(children[ppid], pid)
		line[pid] = strings.Join(f[2:], " ")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	queue := slices.Clone(children[os.Getpid()])
	for len(queue) > 0 {
		pid := queue[0]
		queue = append(queue[1:], children[pid]...)
		if pid != ps.Process.Pid {
			p.lines[line[pid]] = true
		}
	}
}

func (p *processes) all() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return []byte(strings.Join(slices.Collect(maps.Keys(p.lines)), "\n"))
}

// leakScene is a service, its app and every place a secret could show up.
type leakScene struct {
	t       *testing.T
	app     *App
	engine  *daemon.SessionEngine
	tap     secretTap
	ps      processes
	needles map[string][]byte // what each needle is, and its bytes
	folders map[string]string // place name to folder
	ownKeys []string          // the key files the test itself wrote
	viewers []*viewer
	pages   []*sftpPage       // what the Mac app's own page was told
	open    []string          // sessions still running
	shares  map[string]string // session to its share link
	cloud   *testutil.Cloud   // iCloud's own storage
	sync    *cloudsync.Engine // what fills it; nil: sync is off
}

func newLeakScene(t *testing.T) *leakScene {
	t.Helper()
	// Everything under /tmp: short enough for a tab's sockets, and a place the
	// test seam accepts whatever the supervisor's own temp folder is.
	base, err := os.MkdirTemp("/tmp", "plk-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	t.Setenv("TMPDIR", base)
	dir := testutil.ScratchSSH(t, "")
	home, logs, keys, synced := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", synced)
	tmp := filepath.Join(base, "t")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("SHELL", "/bin/sh") // ssh runs "Match exec" with it
	s := &leakScene{
		t:       t,
		ps:      processes{lines: map[string]bool{}},
		needles: map[string][]byte{},
		folders: map[string]string{"home folder": home, "ssh folder": dir, "temp folder": tmp, "log folder": logs, "key folder": keys, "iCloud Keychain": synced},
		shares:  map[string]string{},
	}

	// The service log: the log package and anything written to stderr.
	logFile, err := os.Create(filepath.Join(logs, "service.log"))
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = logFile
	log.SetOutput(logFile)
	t.Cleanup(func() {
		os.Stderr = stderr
		log.SetOutput(stderr)
		logFile.Close()
	})

	s.engine = daemon.NewSessionEngine()
	s.engine.SetSpawnCommandForTest("/bin/cat", nil)
	api := daemon.NewAPI(s.engine)
	if err := api.BootstrapCapabilityState(); err != nil {
		t.Fatal(err)
	}
	api.SetShareSeamsForTest(healthyTailnetForTest, loopbackShareServerForTest, func(context.Context, string) error { return nil })
	seq := testSockSeq.Add(1)
	sock := fmt.Sprintf("/tmp/ahl%d_%d.sock", os.Getpid(), seq)
	tapSock := fmt.Sprintf("/tmp/aht%d_%d_tap.sock", os.Getpid(), seq)
	if err := api.Start(sock); err != nil {
		t.Fatal(err)
	}
	if _, err := api.StartRelay(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.engine.Manager().Shutdown()
		api.Stop()
		os.Remove(sock)
	})
	s.tap.start(t, tapSock, sock)
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", tapSock) // the supervisors go through it too
	s.app = &App{ctx: context.Background(), client: daemon.NewDaemonClient(tapSock)}
	t.Cleanup(s.app.closeSFTP)
	oldHome := sftpHome
	sftpHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { sftpHome = oldHome })

	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			s.ps.sample()
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-stopped })
	return s
}

// secret adds every form a secret could be copied in.
func (s *leakScene) secret(label string, value []byte) {
	s.needles[label] = value
	s.needles[label+" in base64"] = []byte(base64.RawStdEncoding.EncodeToString(value))
	s.needles[label+" in URL base64"] = []byte(base64.RawURLEncoding.EncodeToString(value))
	s.needles[label+" in hex"] = []byte(hex.EncodeToString(value))
	s.needles[label+" in HEX"] = []byte(strings.ToUpper(hex.EncodeToString(value)))
}

// keyFile writes a fresh key locked with the passphrase, and adds the file, its
// lines and the unlocked key to what is searched for.
func (s *leakScene) keyFile(label string) (path string, public ssh.PublicKey) {
	s.t.Helper()
	path = filepath.Join(s.folders["key folder"], label)
	public = testutil.NewSSHKeyFileWithPassphrase(s.t, path, leakPassphrase)
	s.ownKeys = append(s.ownKeys, path)
	file, err := os.ReadFile(path)
	if err != nil {
		s.t.Fatal(err)
	}
	s.secret(label+" file", file)
	block, _ := pem.Decode(file)
	lines := strings.Split(strings.TrimSpace(string(pem.EncodeToMemory(block))), "\n")
	for i, line := range lines[1 : len(lines)-1] {
		s.needles[fmt.Sprintf("%s line %d", label, i+1)] = []byte(line)
	}
	raw, err := ssh.ParseRawPrivateKeyWithPassphrase(file, []byte(leakPassphrase))
	if err != nil {
		s.t.Fatal(err)
	}
	s.secret(label+" unlocked", raw.(*ed25519.PrivateKey).Seed())
	return path, public
}

// files is what every searched folder holds. The stand-in's item files and the
// test's own key files hold a secret by design.
func (s *leakScene) files(place string) []byte {
	s.t.Helper()
	var all bytes.Buffer
	err := filepath.WalkDir(s.folders[place], func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // a tab's folder can go while it is read
		}
		if err != nil {
			return err
		}
		all.WriteString(path + "\n")
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), "keychain-item-") || slices.Contains(s.ownKeys, path) {
			return nil
		}
		b, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		all.Write(b)
		all.WriteString("\n")
		return err
	})
	if err != nil {
		s.t.Fatal(err)
	}
	return all.Bytes()
}

// frames reads what a fresh connection is sent until it goes quiet.
func frames(t *testing.T, url string, o *websocket.DialOptions) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, url, o)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 22)
	var all bytes.Buffer
	for {
		quiet, done := context.WithTimeout(ctx, 250*time.Millisecond)
		_, b, err := conn.Read(quiet)
		done()
		if err != nil {
			return all.Bytes()
		}
		all.Write(b)
		all.WriteByte('\n')
	}
}

// share reads the session's share link as a browser would: the lists and a
// replay.
func (s *leakScene) share(id string) (lists, sent []byte) {
	s.t.Helper()
	link := s.shares[id]
	if link == "" {
		r := s.app.SetSessionShared(id, true)
		if !r.Shared {
			s.t.Fatalf("share = %+v", r)
		}
		link, s.shares[id] = r.URL, r.URL
	}
	u, err := url.Parse(link)
	if err != nil {
		s.t.Fatal(err)
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // the test's own server on 127.0.0.1
	defer client.CloseIdleConnections()
	base, query := u.Scheme+"://"+u.Host, "?"+u.RawQuery
	for _, path := range []string{"/api/sessions" + query, "/api/sessions/meta", "/api/sessions/" + id + "/info" + query} {
		resp, err := client.Get(base + path)
		if err != nil {
			s.t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			s.t.Fatalf("GET %s: %s %v", strings.SplitN(path, "?", 2)[0], resp.Status, err)
		}
		lists = append(append(lists, b...), '\n')
	}
	sent = frames(s.t, "wss://"+u.Host+"/sessions/"+id+"/ws"+query,
		&websocket.DialOptions{HTTPClient: &http.Client{Transport: client.Transport}, HTTPHeader: http.Header{"Origin": {base}}})
	return lists, sent
}

// places gathers everything there is to search, by place.
func (s *leakScene) places() map[string][]byte {
	s.t.Helper()
	s.ps.sample()
	p := map[string][]byte{"processes": s.ps.all()}
	for _, v := range s.viewers {
		v.mu.Lock()
		p["terminal"] = append(p["terminal"], v.out.String()+strings.Join(v.replies, "\n")...)
		v.mu.Unlock()
	}
	for _, page := range s.pages {
		page.mu.Lock()
		p["events"] = append(p["events"], bytes.Join(page.events, []byte("\n"))...)
		p["binding results"] = append(p["binding results"], bytes.Join(page.results, []byte("\n"))...)
		page.mu.Unlock()
	}
	list, err := s.app.client.ListSessions()
	if err != nil {
		s.t.Fatal(err)
	}
	for _, id := range s.open {
		hub, ok := s.engine.Manager().Get(id)
		if !ok {
			s.t.Fatalf("no hub for %s", id)
		}
		// What a handoff sends for this session: the hub's state and the
		// session's own details.
		if err := hub.Freeze(); err != nil {
			s.t.Fatal(err)
		}
		state, err := hub.Export()
		hub.Thaw()
		if err != nil {
			s.t.Fatal(err)
		}
		i := slices.IndexFunc(list, func(i daemon.SessionInfo) bool { return i.ID == id })
		var frame bytes.Buffer
		if err := gob.NewEncoder(&frame).Encode(struct {
			Info daemon.SessionInfo
			Hub  relay.HubState
		}{list[i], state}); err != nil {
			s.t.Fatal(err)
		}
		p["handoff frame"] = append(p["handoff frame"], frame.Bytes()...)
		p["history"] = append(p["history"], strings.Join(state.History.Lines, "\n")...)
		p["history"] = append(p["history"], state.Ring.Buf...)
		p["replay"] = append(p["replay"], frames(s.t, fmt.Sprintf("ws://127.0.0.1:%d/sessions/%s/ws", s.app.GetRelayPort(), id), nil)...)
		lists, sent := s.share(id)
		p["share list"] = append(p["share list"], lists...)
		p["share frames"] = append(p["share frames"], sent...)
	}
	if s.sync != nil {
		pass(s.t, s.sync)
	}
	if s.cloud != nil {
		s.cloud.Deliver()
		p["iCloud's storage"] = fmt.Append(nil, s.cloud.Server())
	}
	p["socket"] = s.tap.record() // last: it has this check's own requests
	for place := range s.folders {
		p[place] = s.files(place)
	}
	return p
}

// found lists "place: what" for every secret in any place.
func (s *leakScene) found(places map[string][]byte) (found []string) {
	for place, b := range places {
		for what, needle := range s.needles {
			if bytes.Contains(b, needle) {
				found = append(found, place+": "+what)
			}
		}
	}
	slices.Sort(found)
	return found
}

// check fails for a secret anywhere, naming the place and never the secret.
func (s *leakScene) check(step string) {
	s.t.Helper()
	for _, f := range s.found(s.places()) {
		s.t.Errorf("after %s, %s", step, f)
	}
}

// connect opens a tab on the saved connection and joins it.
func (s *leakScene) connect(conn string) (string, *viewer) {
	s.t.Helper()
	res := s.app.CreateSSHSession(daemon.SSHSessionRequest{ConnectionID: conn, Name: "leak", Cols: 200, Rows: 24})
	if res.SessionID == "" || res.ErrorCode != "" {
		s.t.Fatalf("CreateSSHSession = %+v", res)
	}
	s.t.Cleanup(func() { _ = s.app.client.KillSession(res.SessionID) })
	v := joinViewer(s.t, s.app, res.SessionID)
	s.viewers = append(s.viewers, v)
	s.open = append(s.open, res.SessionID)
	return res.SessionID, v
}

// leakSignIn is one way of signing in: what ssh asks, what is typed, and what
// Portty offers to keep.
type leakSignIn struct {
	auth, offer, keyFile string
	prompt, typed        string
	kinds                []string
	usesKey              bool
}

// run goes through one kind of secret from the first typing to the last.
func (s *leakScene) run(x leakSignIn, o testutil.SSHDOptions) {
	s.t.Helper()
	const ready = "leak-ready"
	o.Greeting = ready + "\r\n"
	srv, other := testutil.StartSSHD(s.t, o), testutil.StartSSHD(s.t, o)
	dir := s.folders["ssh folder"]
	known := srv.KnownHostsLine(srv.HostKey) + other.KnownHostsLine(other.HostKey)
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(known), 0o600); err != nil {
		s.t.Fatal(err)
	}
	record := sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(srv.Port), Auth: x.auth, Offer: x.offer, KeyFile: x.keyFile}
	record.ID = saveOK(s.t, s.app, record)

	typeIt := func(v *viewer) {
		s.t.Helper()
		v.expect(x.prompt)
		v.typeKeys(x.typed + "\r")
		s.ps.sample()
		v.expect(ready)
		s.check("typing the secret")
	}
	// The app's own sign-in for SFTP: typed, saved, and forgotten again.
	page := newSFTPPage(s.t, s.app, x.typed)
	s.pages = append(s.pages, page)
	tab := page.open(record.ID)
	s.check("typing the secret for SFTP")
	page.list(tab)
	ask := page.question(tab)
	if !slices.Equal(ask.Kinds, x.kinds) {
		s.t.Fatalf("SFTP asked about %v, want %v", ask.Kinds, x.kinds)
	}
	if got := page.got(s.app.AnswerSFTPSave(tab, ask.ID, "save")); got != "saved" {
		s.t.Fatalf("save from SFTP: %q", got)
	}
	s.check("the save from SFTP")
	s.app.CloseSFTPTab(tab)
	if got := s.app.RemoveSavedSignIn(record.ID, nil); got != "" {
		s.t.Fatal(got)
	}

	id, v := s.connect(record.ID)
	typeIt(v)
	var q *SSHQuestion
	testutil.WaitFor(s.t, 15*time.Second, func() bool { q = s.app.SSHSaveQuestion(id, false); return q != nil }, "no question to save")
	if !slices.Equal(q.Kinds, x.kinds) {
		s.t.Fatalf("asked about %v, want %v", q.Kinds, x.kinds)
	}
	if got := s.app.AnswerSSHSave(id, false, q.ID, "save"); got != "saved" {
		s.t.Fatalf("save: %q", got)
	}
	s.check("the save")
	// The search knows what the items hold, so it would know it elsewhere.
	for _, kind := range x.kinds {
		items, _ := filepath.Glob(filepath.Join(dir, "keychain-item-"+record.ID+"*"+kind))
		if len(items) != 1 {
			s.t.Fatalf("item files for %s: %v", kind, items)
		}
		item, err := os.ReadFile(items[0])
		if err != nil || len(s.found(map[string][]byte{"item": item})) == 0 {
			s.t.Errorf("the search doesn't see the %s in its item (%v)", kind, err)
		}
	}

	_, v = s.connect(record.ID)
	v.expect(ready)
	if strings.Contains(v.output(), x.prompt) {
		s.t.Error("asked in the tab although it is saved")
	}
	if x.usesKey {
		v.expect("signing in with the saved private key.")
	}
	s.check("signing in with what is saved")

	// Then for all the user's Macs. Without the own copy this Mac is one of the others, for the rest of the run.
	kind := x.kinds[len(x.kinds)-1] // a key takes its passphrase along
	if got := s.app.SyncSignIn(record.ID, kind, sshconn.SyncOn, ""); got.Status != sshconn.SyncOK {
		s.t.Fatalf("turning the switch on: %+v", got)
	}
	page.record(s.app.SavedSignIn(record.ID))
	if items, _ := filepath.Glob(filepath.Join(s.folders["iCloud Keychain"], "keychain-item-*"+record.ID+"*"+kind)); len(items) != 1 {
		s.t.Fatalf("items in iCloud Keychain: %v", items)
	}
	s.check("turning the switch on")
	_, v = s.connect(record.ID)
	v.expect(ready)
	if err := sshconn.RemoveSaved(record.ID); err != nil {
		s.t.Fatal(err)
	}
	_, v = s.connect(record.ID)
	v.expect(ready)
	if strings.Contains(v.output(), x.prompt) {
		s.t.Error("asked in the tab although it is in iCloud Keychain")
	}
	s.check("signing in with what is in iCloud Keychain")

	v.typeKeys("drop\r")
	v.expect("Press Return to reconnect")
	s.check("a lost link")
	v.typeKeys("\r")
	testutil.WaitFor(s.t, 15*time.Second, func() bool { return strings.Count(v.output(), ready) >= 2 }, "never reconnected")
	s.check("a reconnect")

	_, asked, _ := page.told(tab)
	tab = page.open(record.ID)
	page.list(tab)
	s.check("SFTP with what is saved")
	srv.Reset()
	page.until(tab, sftptab.LinkLost)
	s.check("a lost link of SFTP")
	s.app.ReconnectSFTP(tab)
	page.until(tab, sftptab.LinkUp)
	page.list(tab)
	s.check("a reconnect of SFTP")
	if _, now, _ := page.told(tab); now != asked {
		s.t.Error("SFTP asked although it is saved")
	}
	s.app.CloseSFTPTab(tab)

	// Off again: the background service makes this Mac's own copy from iCloud's.
	states := s.app.SavedSignIn(record.ID).States
	i := slices.IndexFunc(states, func(k sshconn.KindState) bool { return k.Kind == kind })
	if got := s.app.SyncSignIn(record.ID, kind, sshconn.SyncOffHere, states[i].Write); got.Status != sshconn.SyncOK {
		s.t.Fatalf("turning the switch off: %+v", got)
	}
	page.record(s.app.SavedSignIn(record.ID))
	s.check("turning the switch off")

	record.Port = strconv.Itoa(other.Port)
	saveOK(s.t, s.app, record)
	_, v = s.connect(record.ID)
	typeIt(v)    // the saved items are for the other port
	s.open = nil // the next kind rereads terminals, the log and the folders, not these hubs
}

func TestSecretsNowhere(t *testing.T) {
	s := newLeakScene(t)
	s.secret("password", []byte(leakPassword))
	s.secret("passphrase", []byte(leakPassphrase))
	dir := s.folders["ssh folder"]
	// ssh writes down its own environment, where the search reads it.
	config := fmt.Sprintf("Match exec \"/usr/bin/env >> %s\"\n", filepath.Join(dir, "ssh-env"))
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	s.cloud = testutil.NewCloud()
	s.sync = cloudsync.New(s.cloud.Mac(), catalog(), configDir())
	if err := s.sync.TurnOn(); err != nil {
		t.Fatal(err)
	}

	serve := testutil.SFTPServer(t.TempDir())
	s.run(leakSignIn{auth: sshconn.AuthPassword, prompt: "password:", typed: leakPassword, kinds: []string{"password"}},
		testutil.SSHDOptions{Password: leakPassword, SFTP: serve})
	passphraseKey, public := s.keyFile("passphrase_key")
	s.run(leakSignIn{auth: sshconn.AuthKey, keyFile: passphraseKey, prompt: "Enter passphrase for key", typed: leakPassphrase, kinds: []string{"passphrase"}},
		testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{public}, SFTP: serve})
	savedKey, public := s.keyFile("saved_key")
	s.run(leakSignIn{auth: sshconn.AuthKey, keyFile: savedKey, offer: sshconn.OfferKey, prompt: "Enter passphrase for key", typed: leakPassphrase, kinds: []string{"passphrase", "key"}, usesKey: true},
		testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{public}, SFTP: serve})

	// What the searches above looked at was really there.
	seen := string(s.ps.all())
	for _, want := range []string{"/usr/bin/ssh ", " -s -- 127.0.0.1 sftp", " ssh-run ", "PORTTY_SESSION_ID="} {
		if !strings.Contains(seen, want) {
			t.Errorf("no %q in the sampled processes", want)
		}
	}
	places := s.places()
	for place, want := range map[string]string{"iCloud's storage": "tester", "iCloud Keychain": "tester@127.0.0.1", "socket": "/ssh-signins"} {
		if !bytes.Contains(places[place], []byte(want)) {
			t.Errorf("no %q in %s", want, place)
		}
	}
	for _, want := range []string{"SSH_ASKPASS=", "PORTTY_SESSION_ID="} {
		if !bytes.Contains(s.files("ssh folder"), []byte(want)) {
			t.Errorf("no %q in ssh's environment", want)
		}
	}
}

func TestSecretsNowhere_SearchWorks(t *testing.T) {
	s := newLeakScene(t)
	s.secret("password", []byte(leakPassword))
	key, _ := s.keyFile("planted_key")
	file, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}

	// A process, with the secret in an argument and in its environment.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(exe, "argument-"+leakPassword)
	child.Env = append(os.Environ(), "PORTTY_TEST_SLEEP=1", "PLANTED="+hex.EncodeToString([]byte(leakPassword)))
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })

	// A terminal whose name and output hold it: the socket, the lists, the
	// screen, the history and every replay of them.
	id, err := s.app.client.CreateSession("name "+leakPassword, t.TempDir(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	s.open = append(s.open, id)
	v := joinViewer(t, s.app, id)
	s.viewers = append(s.viewers, v)
	v.typeKeys(leakPassword + "\r")
	v.expect(leakPassword)

	page := newSFTPPage(t, s.app, "")
	s.pages = append(s.pages, page)
	s.app.emitEvent("sftp:state", sftptab.State{Notice: leakPassword})
	page.got(leakPassword)

	s.cloud = testutil.NewCloud()
	s.cloud.Put("planted", leakPassword)

	log.Print("planted " + base64.StdEncoding.EncodeToString(file))
	for _, place := range []string{"home folder", "ssh folder", "temp folder", "key folder", "iCloud Keychain"} {
		lines := strings.Split(string(file), "\n")
		if err := os.WriteFile(filepath.Join(s.folders[place], "keychain-note-planted"), []byte(lines[1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{
		"processes: password", "processes: password in hex", "terminal: password", "history: password",
		"replay: password", "handoff frame: password", "share list: password", "share frames: password",
		"events: password", "binding results: password",
		"socket: password", "log folder: planted_key file in base64", "home folder: planted_key line 1",
		"ssh folder: planted_key line 1", "temp folder: planted_key line 1", "key folder: planted_key line 1",
		"iCloud Keychain: planted_key line 1", "iCloud's storage: password",
	}
	var got []string
	testutil.WaitFor(t, 15*time.Second, func() bool {
		got = s.found(s.places())
		return !slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(got, w) })
	}, "the search missed a planted secret")
	t.Logf("found %d", len(got))
}
