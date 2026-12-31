package cloudsync

// Phase 32 (SYNC-01, SYNC-02): one pass. iCloud is testutil.Cloud, in memory; the merge's own rules
// are internal/sshconn/merge_test.go's.

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// syncedMac is a Mac with sync on and a folder of its own.
func syncedMac(t *testing.T, mac *testutil.CloudMac) (*Engine, *sshconn.Catalog) {
	t.Helper()
	dir := t.TempDir()
	list := sshconn.OpenCatalog(dir)
	e := New(mac, list, dir)
	if err := e.TurnOn(); err != nil {
		t.Fatal(err)
	}
	return e, list
}

func saved(t *testing.T, list *sshconn.Catalog, host string) string {
	t.Helper()
	id, err := list.Save(sshconn.Connection{Host: host, Auth: sshconn.AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// hosts are the servers in a list, by ID.
func hosts(t *testing.T, list *sshconn.Catalog) map[string]string {
	t.Helper()
	entries, status := list.List()
	if status != sshconn.CatalogOK {
		t.Fatalf("the list is %s", status)
	}
	all := map[string]string{}
	for _, e := range entries {
		all[e.ID] = e.Host
	}
	return all
}

func TestSync_KeysAndOddValues(t *testing.T) {
	cloud := testutil.NewCloud()
	good := strings.Repeat("a", 32)
	record := `{"format":1,"host":"good.example"}`
	others := map[string]any{ // none of these is a connection this Portty can use
		"c." + strings.Repeat("b", 32):    []byte("data"),
		"c." + strings.Repeat("c", 32):    5,
		"c." + strings.Repeat("d", 31):    record,
		"c." + strings.Repeat("e", 32):    `{"format":2,"host":"later.example"}`,
		"c." + strings.Repeat("f", 5000):  record,
		"x." + good:                       record,
		good:                              record,
		"C." + good:                       record,
		"rm." + good:                      7,
		"probe." + strings.Repeat("0", 9): "left by the probe",
	}
	for key, value := range others {
		cloud.Put(key, value)
	}
	cloud.Put("c."+good, record)
	mac := cloud.Mac()
	e, list := syncedMac(t, mac)
	mine := saved(t, list, "mine.example")
	cloud.Deliver()

	o := e.Pass()
	if o.Err != nil || !reflect.DeepEqual(o.Changed, []string{good}) || len(o.Deleted) != 0 || o.Refused != 5 {
		t.Errorf("%+v, want %s changed and 5 refused", o, good)
	}
	if got := hosts(t, list); !reflect.DeepEqual(got, map[string]string{good: "good.example", mine: "mine.example"}) {
		t.Errorf("the list is %v", got)
	}
	cloud.Deliver()
	server := cloud.Server()
	if s, _ := server["c."+mine].(string); !strings.Contains(s, "mine.example") {
		t.Errorf("mine is %v in iCloud", server["c."+mine])
	}
	for key, value := range others {
		if !reflect.DeepEqual(server[key], value) {
			t.Errorf("%.40s was changed to %v", key, server[key])
		}
	}
	if len(server) != len(others)+2 {
		t.Errorf("%d keys in iCloud, want %d", len(server), len(others)+2)
	}
	if _, reads, writes := mac.Calls(); reads != 1 || writes != 1 {
		t.Errorf("%d reads and %d writes, want one each", reads, writes)
	}
	if o := e.Pass(); len(o.Changed) != 0 || o.Refused != 5 {
		t.Errorf("the next pass: %+v", o)
	}
	if _, _, writes := mac.Calls(); writes != 1 {
		t.Error("the next pass wrote again")
	}
}

// Without an identity, or with another one than sync was turned on for, a pass does nothing at all.
func TestSync_OtherAccount(t *testing.T) {
	cloud := testutil.NewCloud()
	cloud.Put("c."+strings.Repeat("a", 32), `{"format":1,"host":"foreign.example"}`)
	for name, c := range map[string]struct {
		atTurnOn, later, whileReading []byte
	}{
		"none at all":           {nil, nil, nil},
		"signed out since":      {[]byte("one"), nil, nil},
		"another one since":     {[]byte("one"), []byte("two"), nil},
		"none at turning on":    {nil, []byte("one"), []byte("one")},
		"changed while reading": {[]byte("one"), []byte("one"), []byte("two")},
	} {
		t.Run(name, func(t *testing.T) {
			mac := cloud.Mac()
			mac.Token = c.atTurnOn
			e, list := syncedMac(t, mac)
			mac.Token = c.later
			mac.OnRead = func() { mac.Token = c.whileReading }
			saved(t, list, "mine.example")
			cloud.Deliver()
			before, err := os.ReadFile(list.Path())
			if err != nil {
				t.Fatal(err)
			}
			if o := e.Pass(); !reflect.DeepEqual(o, Outcome{}) {
				t.Errorf("%+v", o)
			}
			if after, _ := os.ReadFile(list.Path()); string(after) != string(before) {
				t.Errorf("the list is now %s", after)
			}
			if _, _, writes := mac.Calls(); writes != 0 || len(cloud.Server()) != 1 {
				t.Errorf("%d writes, iCloud holds %d keys", writes, len(cloud.Server()))
			}
			if !e.On() {
				t.Error("sync is off")
			}
		})
	}
}

// A list that can't be used is an error, and iCloud keeps what it has.
func TestSync_UnusableList(t *testing.T) {
	cloud := testutil.NewCloud()
	cloud.Put("c."+strings.Repeat("a", 32), `{"format":1,"host":"a.example"}`)
	mac := cloud.Mac()
	e, list := syncedMac(t, mac)
	cloud.Deliver()
	if err := os.WriteFile(list.Path(), []byte(`{"schemaVersion":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if o := e.Pass(); o.Err == nil || len(o.Changed)+len(o.Deleted) != 0 {
		t.Errorf("%+v", o)
	}
	if _, _, writes := mac.Calls(); writes != 0 {
		t.Error("it wrote")
	}
}
