package sftptab

// Phase 30 (SFTP-05, SFTP-07): what counts as newer than an answer. What it is for is in
// manage_test.go and delete_test.go.

import "testing"

func TestTaken(t *testing.T) {
	t.Parallel()
	at := func(by, full string) name { return name{by, full} }
	var log taken
	is := func(what string, then int, n name, want bool) {
		t.Helper()
		if log.since(then, n) != want {
			t.Errorf("%s: %v", what, !want)
		}
	}
	first := log.time()
	is("nothing happened", first, at(byMac, "/a/b"), false)

	over := log.begin(at("server", "/a/B"))
	during := log.time()
	is("under way", during, at("server", "/a/b"), true)
	is("on another side", during, at(byMac, "/a/b"), false)
	is("beside it", during, at("server", "/a/bc"), false)
	is("inside", during, at("server", "/a/b/c"), false)
	over(false)
	is("it didn't happen", first, at("server", "/a/b"), false)

	log.begin(at("server", "/a/b"))(true)
	is("made after the answer", during, at("server", "/a/b"), true)
	is("made before it", log.time(), at("server", "/a/b"), false)
	log.begin(at("server", "/a/b"))(false)
	is("a second one that failed", during, at("server", "/a/b"), true)

	log.begin(at(byUser, "/x"))(true)
	is("the user's name", during, at(byMac, "/x"), true)
	is("in the user's folder, on any side", during, at("server", "/X/y/z"), true)
	is("beside the user's", during, at(byMac, "/xy"), false)

	over = log.begin(at(byMac, "/still"))
	log.forget()
	is("from before what is known", during, at(byMac, "/new"), true)
	is("forgotten", log.time(), at(byMac, "/x"), false)
	is("not forgotten while it goes on", log.time(), at(byMac, "/still"), true)
	over(true)
}
