package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"2.10.0", "2.9.1", true}, {"2.2.0", "2.2.0", false}, {"2.1.9", "2.2.0", false}, {"3", "2.9.9", true}, {"2.2.1", "", true}, {"", "2.2.0", false}, {"junk", "2.2.0", false},
		{"0.2.0-beta.1", "0.1.0", true}, {"0.2.0-beta.10", "0.2.0-beta.9", true}, {"0.2.0", "0.2.0-beta.9", true}, {"0.2.0-beta.9", "0.2.0", false}, {"0.2.0-beta.1", "0.2.0-beta.1", false}, {"0.1.1", "0.2.0-beta.1", false}, {"0.2.0-beta.1", "", true}} {
		if got := newer(x.a, x.b); got != x.want {
			t.Errorf("newer(%q, %q) = %v", x.a, x.b, got)
		}
	}
}

func TestFollows(t *testing.T) {
	for _, x := range []struct {
		ready, theirs, ours string
		want                bool
	}{
		{"0.2.0", "0.2.0", "0.1.0", true},
		{"0.2.0-beta.9", "0.2.0-beta.9", "0.2.0-beta.8", true},
		{"", "0.2.0", "0.1.0", false},      // not here yet
		{"0.3.0", "0.2.0", "0.1.0", false}, // nobody said yes to 0.3.0
		{"0.2.0", "0.1.0", "0.1.0", false}, // the main one doesn't have it either
		{"0.2.0", "0.2.0", "0.2.0", false},
		{"0.1.0", "0.1.0", "0.2.0", false}, // never back
		{"0.2.0", "", "0.1.0", false},      // not connected
	} {
		if got := follows(x.ready, x.theirs, x.ours); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
	}
}

func TestSwapPutsBack(t *testing.T) {
	d := t.TempDir()
	at, next := filepath.Join(d, "Hench.exe"), filepath.Join(d, "Hench.new.exe")
	if beside(at, "new") != next {
		t.Fatal(beside(at, "new"))
	}
	if app := filepath.Join(d, "Hench.app"); beside(app, "new") != filepath.Join(d, ".hench-new", "Hench.app") {
		t.Fatal(beside(app, "new"))
	}
	os.WriteFile(at, []byte("old"), 0755)
	if swap(at, next) == nil {
		t.Fatal("a missing update was accepted")
	}
	if b, _ := os.ReadFile(at); string(b) != "old" {
		t.Fatal("the working app is gone")
	}
	os.WriteFile(next, []byte("new"), 0755)
	if err := swap(at, next); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(at); string(b) != "new" {
		t.Fatal("not swapped")
	}
	if err := undo(at); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(at); string(b) != "old" {
		t.Fatal("the version before it didn't come back")
	}
}

// Only a file that matches GitHub's checksum and starts with the promised version may wait next to the app.
func TestLookForUpdate(t *testing.T) {
	setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	S.Cfg.GitKey = seal("k1")
	if runtime.GOOS != "linux" {
		t.Skip("uses a shell script as the new version")
	}
	body, digest, tag := "#!/bin/sh\necho 9.0.0\n", "", "v9.0.0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("Authorization") != "Bearer k1" {
			http.NotFound(w, q)
			return
		}
		if q.URL.Path == "/file" {
			fmt.Fprint(w, body)
			return
		}
		fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":"Hench-test","digest":%q,"url":"http://%s/file"}]}`, tag, digest, q.Host)
	}))
	defer srv.Close()
	was := releases
	releases, assets["linux"] = srv.URL, "Hench-test"
	exe, _ := installed()
	next := beside(exe, "new")
	defer func() { releases, update.ready = was, ""; delete(assets, "linux"); os.Remove(next) }()
	sum := func() string { s := sha256.Sum256([]byte(body)); return "sha256:" + hex.EncodeToString(s[:]) }
	try := func(name string, good bool) {
		update.ready = ""
		err := lookForUpdate(context.Background())
		_, there := os.Stat(next)
		if (err == nil) != good || (there == nil) != good || (update.ready != "") != good {
			t.Errorf("%s: err %v, file there %v, ready %q", name, err, there == nil, update.ready)
		}
	}
	digest = "sha256:00"
	try("wrong checksum", false)
	body = "#!/bin/sh\necho 8.0.0\n"
	digest = sum()
	try("says another version", false)
	body = "not a program"
	digest = sum()
	try("doesn't start", false)
	body = "#!/bin/sh\necho 9.0.0\n"
	digest = sum()
	try("good", true)
	tag = "v0.0.9"
	update.ready = ""
	if err := lookForUpdate(context.Background()); err != nil || update.ready != "" {
		t.Error("took an older version", err)
	}
}

// The release job runs this right after publishing: fetch the real files from the private repo with a real sign-in.
func TestLiveRelease(t *testing.T) {
	key := os.Getenv("HENCH_LIVE_KEY")
	if key == "" {
		t.Skip("needs a sign-in to GitHub")
	}
	setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	S.Cfg.GitKey = seal(key)
	b, err := fromGitHub(context.Background(), "")
	var rel published
	if err != nil || json.Unmarshal(b, &rel) != nil || rel.Tag != "v"+version {
		t.Fatal(err, rel.Tag)
	}
	for _, want := range assets {
		b, err := fromGitHub(context.Background(), want)
		if err != nil {
			t.Fatal(want, err)
		}
		sum, ok := sha256.Sum256(b), false
		for _, a := range rel.Assets {
			ok = ok || a.Name == want && a.Digest == "sha256:"+hex.EncodeToString(sum[:])
		}
		if !ok {
			t.Fatal(want, "doesn't match its checksum")
		}
	}
}

// An update waits until every bot is done, and never starts without a yes.
func TestUpdateWaits(t *testing.T) {
	setup(t, func(int, string) (string, [][2]string) { return "", nil })
	if _, err := updateAction(in{Do: "now"}); err == nil {
		t.Fatal("nothing to install")
	}
	is := func() (string, bool) { update.Lock(); defer update.Unlock(); return update.ready, update.yes }
	update.Lock()
	update.ready = "99.0.0"
	update.Unlock()
	r := newRun("c", "b", "chat")
	claim(r, false)
	if _, err := updateAction(in{Do: "now"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	if v, yes := is(); v != "99.0.0" || !yes {
		t.Fatal("didn't wait for the bot", v, yes)
	}
	update.Lock()
	update.ready = "" // so the test program doesn't replace itself
	update.Unlock()
	release(r)
	wait(t, func() bool { _, yes := is(); return !yes }) // and goes ahead once the bot is done
}

// Betas come from the private repo, only once one was installed by hand, and a finished version that's newer wins.
func TestBetas(t *testing.T) {
	setup(t, func(int, string) (string, [][2]string) { return "", nil })
	done, asked := "v0.1.1", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":%q,"assets":[]}`, done)
		case "/betas":
			asked++
			if q.Header.Get("Authorization") != "Bearer mine" {
				http.NotFound(w, q)
				return
			}
			fmt.Fprint(w, `[{"tag_name":"v0.9.0-beta.2"},{"tag_name":"v0.9.0-beta.10","assets":[{"name":"f","url":"http://`+q.Host+`/f"}]},{"tag_name":"v7.0.0","draft":true},{"tag_name":"v0.9.0-beta.9"}]`)
		case "/f":
			if q.Header.Get("Authorization") == "Bearer mine" {
				fmt.Fprint(w, "the file")
			}
		}
	}))
	defer srv.Close()
	a, b := releases, betas
	releases, betas = srv.URL+"/latest", srv.URL+"/betas"
	defer func() { releases, betas = a, b }()
	get := func() string {
		b, err := fromGitHub(context.Background(), "")
		if err != nil {
			return err.Error()
		}
		var rel published
		json.Unmarshal(b, &rel)
		return rel.Tag
	}
	S.Cfg.GitKey = seal("mine")
	for _, off := range []string{"", "off"} {
		if S.Cfg.Beta = off; get() != "v0.1.1" || asked != 0 {
			t.Fatal("looked for betas without being told to")
		}
	}
	S.Cfg.Beta = "on"
	if got := get(); got != "v0.9.0-beta.10" {
		t.Fatal(got)
	}
	if b, err := fromGitHub(context.Background(), "f"); string(b) != "the file" {
		t.Fatal(string(b), err)
	}
	if done = "v0.9.0"; get() != "v0.9.0" {
		t.Fatal("the finished one doesn't win")
	}
	S.Cfg.GitKey = seal("someone else's")
	if got := get(); got != "v0.9.0" {
		t.Fatal("a finished version has to come through anyway: ", got)
	}
	done = "v0.0.1"
	if got := get(); got != errKey.Error() {
		t.Fatal(got)
	}
}
