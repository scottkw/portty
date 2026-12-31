package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Everything the release build links, and every runtime package of the page, is named in THIRD_PARTY_NOTICES.txt.
// scripts/notices.sh writes the file.
func TestNotices(t *testing.T) {
	notices, err := os.ReadFile("THIRD_PARTY_NOTICES.txt")
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	for _, line := range strings.Split(string(notices), "\n") {
		named[line] = true
	}

	out, err := goListDeps("desktop,production,wailsassets", ".", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}{{end}}{{end}}")
	if err != nil {
		t.Fatal(err)
	}
	want := append(strings.Fields(out), "The Go standard library")
	if len(want) < 100 {
		t.Fatalf("go list named only %d packages (the check would be vacuous)", len(want))
	}

	data, err := os.ReadFile("frontend/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var page struct{ Dependencies map[string]string }
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Dependencies) == 0 {
		t.Fatal("frontend/package.json names no runtime package (the check would be vacuous)")
	}
	for name := range page.Dependencies {
		want = append(want, name)
	}

	missing := map[string]bool{}
	for _, name := range want {
		if !named[name] && !missing[name] {
			missing[name] = true
			t.Errorf("THIRD_PARTY_NOTICES.txt lacks %s: run scripts/notices.sh", name)
		}
	}
}
