package cloudsync

// Phase 32 (SYNC-02): offline, late, dropped, in any order, with clocks that are off: every Mac ends
// with the same list, what was deleted stays deleted, nothing else is lost, and nobody goes on
// writing. iCloud is testutil.Cloud, in memory.

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// files are the records of a list as they are on disk.
func files(t testing.TB, list *sshconn.Catalog) map[string]map[string]any {
	t.Helper()
	var f struct{ Connections map[string]map[string]any }
	b, err := os.ReadFile(list.Path())
	if os.IsNotExist(err) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	if err != nil {
		t.Fatal(err)
	}
	return f.Connections
}

// world is some Macs with one iCloud. Its time stands still unless a test moves it, so that a run
// can be repeated.
type world struct {
	now     time.Time
	clocks  []time.Duration // how far each Mac's clock is off
	t       testing.TB
	cloud   *testutil.Cloud
	macs    []*testutil.CloudMac
	engines []*Engine
	lists   []*sshconn.Catalog
	rings   []*ring
}

func newWorld(t testing.TB, macs int) *world {
	t.Helper()
	w := &world{t: t, cloud: testutil.NewCloud(), now: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), clocks: make([]time.Duration, macs)}
	for i := range macs {
		dir := t.TempDir()
		mac, list := w.cloud.Mac(), sshconn.OpenCatalog(dir)
		list.Now = func() time.Time { return w.now.Add(w.clocks[i]) }
		w.macs = append(w.macs, mac)
		w.lists = append(w.lists, list)
		w.rings = append(w.rings, newRing(t))
		w.engines = append(w.engines, w.rings[i].engine(mac, list))
		w.must(w.engines[i].TurnOn())
	}
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// pass is one pass on a Mac; it reports whether the Mac wrote to iCloud.
func (w *world) pass(mac int) (wrote bool) {
	w.t.Helper()
	_, _, before := w.macs[mac].Calls()
	w.must(w.engines[mac].Pass().Err)
	_, _, after := w.macs[mac].Calls()
	return after != before
}

// settle lets every Mac do passes, everything delivered in between, until nobody writes. It returns
// the number of rounds in which somebody wrote. In a round no Mac has seen what the others write in
// it, which is the hardest case.
func (w *world) settle() (rounds int) {
	w.t.Helper()
	w.cloud.Deliver()
	for ; rounds < 20; rounds++ {
		wrote := false
		for i := range w.macs {
			wrote = w.pass(i) || wrote
		}
		if !wrote {
			break
		}
		w.cloud.Deliver()
	}
	return rounds
}

// agree fails unless every Mac has the same connections, field for field; it returns them. Those that
// were deleted elsewhere and stay on one Mac aren't among them.
func (w *world) agree() map[string]map[string]any {
	w.t.Helper()
	var first map[string]map[string]any
	for i, list := range w.lists {
		live := map[string]map[string]any{}
		for id, r := range files(w.t, list) {
			if r["deletedAt"] == nil && r["local"] == nil {
				live[id] = r
			}
		}
		if i == 0 {
			first = live
		} else if !reflect.DeepEqual(live, first) {
			w.t.Errorf("Mac %d has %v, Mac 0 has %v", i, live, first)
		}
	}
	return first
}

// The seeds are 1 to 500. PORTTY_SYNC_SEED=n starts at another one, to repeat a failure or to look
// further.
func TestConverge_Random(t *testing.T) {
	first := uint64(1)
	if s := os.Getenv("PORTTY_SYNC_SEED"); s != "" {
		var err error
		if first, err = strconv.ParseUint(s, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	// 15,000 writes that wait for the disk one by one take a minute.
	sshconn.SyncFile = func(*os.File) error { return nil }
	t.Cleanup(func() { sshconn.SyncFile = (*os.File).Sync })
	seeds := make(chan uint64)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for seed := range seeds {
				t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) { randomRun(t, seed) })
			}
		})
	}
	for seed := first; seed < first+500; seed++ {
		seeds <- seed
	}
	close(seeds)
	wg.Wait()

	t.Run("the same seed is the same run", func(t *testing.T) {
		if one, two := randomRun(t, first), randomRun(t, first); one != two {
			t.Errorf("once\n%s\nand once\n%s", one, two)
		}
	})
}

// randomRun returns its steps and how it ended.
func randomRun(t *testing.T, seed uint64) string {
	rng := rand.New(rand.NewPCG(seed, 0))
	w := newWorld(t, 3)
	var steps []string
	note := func(format string, args ...any) { steps = append(steps, fmt.Sprintf(format, args...)) }
	defer func() {
		if t.Failed() {
			t.Logf("seed %d:\n%s", seed, strings.Join(steps, "\n"))
		}
	}()

	var ids []string // every connection ever made, in this order
	deleted := map[string]bool{}
	newest := map[string]string{} // the latest time that any Mac gave a connection
	seen := func(mac int, id string) {
		if at := files(t, w.lists[mac])[id]["updatedAt"].(string); at > newest[id] {
			newest[id] = at
		}
	}
	some := func(mac int) (keys []string) { // of all keys, each with a chance of a half
		for _, id := range ids {
			if rng.IntN(2) == 0 {
				keys = append(keys, connectionKey+id)
			}
		}
		for _, kind := range []string{turnOnKey, markerKey} { // these are random, so all of a kind or none
			if rng.IntN(2) == 0 {
				continue
			}
			known, _, _ := w.macs[mac].Read()
			for _, all := range []map[string]string{texts(w.cloud.Server()), known} {
				for key := range all {
					if strings.HasPrefix(key, kind) {
						keys = append(keys, key)
					}
				}
			}
			for key := range w.macs[mac].Unsent() {
				if strings.HasPrefix(key, kind) {
					keys = append(keys, key)
				}
			}
		}
		return append(keys, "none") // so that no key at all isn't taken for all
	}

	for step := range 40 {
		if step == 13 || step == 26 { // now and then all are together, or a deletion rarely meets a saved key
			note("all meet")
			for i := range w.macs {
				w.macs[i].Offline(false)
			}
			w.settle() // whoever is named in a marker turns off now
			for i := range w.macs {
				w.must(w.engines[i].TurnOn())
			}
			w.settle()
		}
		w.now = w.now.Add(time.Duration(rng.IntN(3)) * time.Millisecond) // often the same one
		mac := rng.IntN(3)
		m, list, engine := w.macs[mac], w.lists[mac], w.engines[mac]
		var live []string
		here := files(t, list)
		for _, id := range ids {
			if r := here[id]; r != nil && r["deletedAt"] == nil {
				live = append(live, id)
			}
		}
		act := rng.IntN(18)
		if len(live) == 0 && (act < 6 || act > 14) {
			act = 0
		}
		switch act {
		case 0, 1:
			b := make([]byte, 16)
			for i := range b {
				b[i] = byte(rng.Uint32())
			}
			id := hex.EncodeToString(b)
			note("%d saves %.4s", mac, id)
			_, err := list.Save(sshconn.Connection{ID: id, Host: fmt.Sprintf("h%d.example", step), Auth: sshconn.AuthAuto}, nil)
			w.must(err)
			ids = append(ids, id)
			seen(mac, id)
		case 2, 3:
			id := live[rng.IntN(len(live))]
			note("%d edits %.4s", mac, id)
			_, err := list.Save(sshconn.Connection{ID: id, Host: fmt.Sprintf("h%d.example", step), Auth: sshconn.AuthAuto}, nil)
			w.must(err)
			seen(mac, id)
		case 4:
			id := live[rng.IntN(len(live))]
			note("%d deletes %.4s", mac, id)
			w.must(list.Delete(id))
			w.rings[mac].removedHere(id)
			deleted[id] = true
		case 5:
			id := live[rng.IntN(len(live))]
			note("%d offers never for %.4s", mac, id)
			w.must(list.SetOffer(id, sshconn.OfferNever))
			seen(mac, id)
		case 6:
			off := rng.IntN(2) == 0
			note("%d offline: %v", mac, off)
			m.Offline(off)
		case 7:
			w.clocks[mac] = time.Duration(rng.IntN(7)-3) * []time.Duration{time.Millisecond, 24 * time.Hour}[rng.IntN(2)]
			note("%d has a clock %v off", mac, w.clocks[mac])
		case 8:
			keys := some(mac)
			note("%d sends some keys", mac)
			m.Upload(keys...)
		case 9:
			keys := some(mac)
			note("%d gets some keys", mac)
			m.Download(keys...)
		case 10:
			keys := some(mac)
			note("%d loses some writes", mac)
			m.Drop(keys...)
		case 11:
			if on := engine.On(); on {
				note("%d turns sync off", mac)
				w.must(engine.TurnOff())
			} else {
				note("%d turns sync on", mac)
				w.must(engine.TurnOn())
			}
		case 12:
			note("%d removes the copy", mac)
			w.must(engine.RemoveCopy())
		case 13:
			note("%d starts Portty again", mac)
			w.restart(mac)
		case 14:
			w.rings[mac].locked = !w.rings[mac].locked
			note("%d has a locked Keychain: %v", mac, w.rings[mac].locked)
		case 15:
			id := live[rng.IntN(len(live))]
			note("%d saves the password of %.4s", mac, id)
			w.rings[mac].others[id] = true
		case 16:
			id := live[rng.IntN(len(live))]
			note("%d saves the private key of %.4s", mac, id)
			w.rings[mac].keys[id] = true
		case 17:
			for _, id := range live {
				if here[id]["local"] != nil {
					note("%d keeps %.4s", mac, id)
					w.must(list.Keep(id))
				}
			}
		}
		if rng.IntN(2) == 0 {
			note("%d does a pass", mac)
			w.pass(mac)
		}
	}

	for i := range w.macs {
		w.macs[i].Offline(false)
		w.rings[i].locked = false
	}
	w.settle() // whoever is named in a marker turns off now
	for i := range w.macs {
		w.must(w.engines[i].TurnOn())
	}
	defer func() {
		for i, e := range w.engines {
			if s := e.Status(); !s.On || s.Banner != "" {
				t.Errorf("a marker of before turned Mac %d off: %+v", i, s)
			}
		}
	}()
	if rounds := w.settle(); rounds > 3 {
		t.Errorf("somebody wrote in %d rounds, want at most 3", rounds)
	}
	all := w.agree()
	for _, id := range ids {
		switch r := all[id]; {
		case deleted[id] && r != nil:
			t.Errorf("%.4s was deleted and is back", id)
		case !deleted[id] && r == nil:
			t.Errorf("%.4s is lost, and nobody deleted it", id)
		case r != nil && r["updatedAt"] != newest[id]:
			t.Errorf("%.4s is from %v, the last edit from %s", id, r["updatedAt"], newest[id])
		}
	}
	if len(all)+len(deleted) != len(ids) {
		t.Errorf("%d connections and %d deleted ones of %d", len(all), len(deleted), len(ids))
	}
	server := texts(w.cloud.Server())
	for id := range deleted {
		if s := server[connectionKey+id]; !strings.Contains(s, "deletedAt") || strings.Contains(s, "example") {
			t.Errorf("iCloud holds %s of the deleted %.4s", s, id)
		}
	}
	for i, list := range w.lists {
		here := hosts(t, list)
		for id := range w.rings[i].keys {
			if here[id] == "" {
				t.Errorf("Mac %d has its own key for %.4s and lost the connection", i, id)
			}
		}
		for id := range w.rings[i].others {
			if here[id] == "" {
				t.Errorf("Mac %d still has a password of %.4s, which is deleted", i, id)
			}
		}
	}
	return strings.Join(append(steps, fmt.Sprint(all)), "\n")
}

// A Mac that was off for a deletion and has edited the old record since: gone everywhere.
func TestConverge_LateMac(t *testing.T) {
	w := newWorld(t, 3)
	id := saved(t, w.lists[0], "box.example")
	stays := saved(t, w.lists[0], "stays.example")
	w.settle()

	late := w.macs[2]
	late.Offline(true)
	w.must(w.lists[0].Delete(id))
	w.pass(0)
	w.cloud.Deliver()
	w.pass(1)
	w.clocks[2] = 90 * 24 * time.Hour
	_, err := w.lists[2].Save(sshconn.Connection{ID: id, Host: "edited.example", Auth: sshconn.AuthAuto}, nil)
	w.must(err)
	w.pass(2)

	late.Offline(false)
	w.settle()
	if all := w.agree(); len(all) != 1 || all[stays] == nil {
		t.Errorf("left are %v", all)
	}
	if s, _ := w.cloud.Server()[connectionKey+id].(string); !strings.Contains(s, "deletedAt") || strings.Contains(s, "example") {
		t.Errorf("iCloud holds %s", s)
	}
}

// Every order in which n things can happen.
func orders(n int) (all [][]int) {
	if n == 0 {
		return [][]int{nil}
	}
	for _, o := range orders(n - 1) {
		for i := range n {
			all = append(all, slices.Insert(slices.Clone(o), i, n-1))
		}
	}
	return all
}

func TestConverge_SameSecond(t *testing.T) {
	for _, macs := range []int{2, 3} {
		for _, deletes := range []int{-1, 0, 1} { // the Mac that deletes instead of editing
			winner := ""
			for _, sends := range orders(macs) {
				for _, looks := range orders(macs) {
					t.Run(fmt.Sprintf("%d Macs, %d deletes, sent %v, looked %v", macs, deletes, sends, looks), func(t *testing.T) {
						w := newWorld(t, macs)
						id := strings.Repeat("a", 32)
						_, err := w.lists[0].Save(sshconn.Connection{ID: id, Host: "before.example", Auth: sshconn.AuthAuto}, nil)
						w.must(err)
						w.settle()
						w.now = w.now.Add(time.Hour)
						for i, list := range w.lists {
							if i == deletes {
								w.must(list.Delete(id))
								continue
							}
							_, err := list.Save(sshconn.Connection{ID: id, Host: fmt.Sprintf("mac%d.example", i), Auth: sshconn.AuthAuto}, nil)
							w.must(err)
						}
						for i := range w.macs {
							w.pass(i)
						}
						for _, i := range sends {
							w.macs[i].Upload()
						}
						// One after the other sees iCloud, answers, and is heard at once.
						for _, i := range looks {
							w.macs[i].Download()
							w.pass(i)
							w.macs[i].Upload()
						}
						if rounds := w.settle(); rounds > macs {
							t.Errorf("they went on writing for %d rounds", rounds)
						}
						all := w.agree()
						if deletes >= 0 {
							if len(all) != 0 {
								t.Errorf("the deletion lost to %v", all)
							}
							return
						}
						host, _ := all[id]["host"].(string)
						if winner == "" {
							winner = host
						}
						if host != winner || !strings.HasPrefix(host, "mac") {
							t.Errorf("%q won, before it was %q", host, winner)
						}
						for i := range w.macs {
							if w.pass(i) {
								t.Errorf("Mac %d wrote again", i)
							}
						}
					})
				}
			}
		}
	}
}

// macOS can drop what is written before its first download.
func TestConverge_DroppedFirstWrite(t *testing.T) {
	w := newWorld(t, 2)
	theirs := saved(t, w.lists[0], "theirs.example")
	w.settle()

	mine := saved(t, w.lists[1], "mine.example")
	if !w.pass(1) {
		t.Fatal("it sent nothing")
	}
	w.macs[1].Drop()
	w.cloud.Deliver()
	if w.cloud.Server()[connectionKey+mine] != nil {
		t.Fatal("the write wasn't lost")
	}
	if !w.pass(1) {
		t.Error("the next pass didn't send it again")
	}
	w.settle()
	if all := w.agree(); len(all) != 2 || all[theirs] == nil || all[mine] == nil {
		t.Errorf("they have %v", all)
	}
}
