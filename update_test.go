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
	}{{"2.10.0", "2.9.1", true}, {"2.2.0", "2.2.0", false}, {"2.1.9", "2.2.0", false}, {"3", "2.9.9", true}, {"2.2.1", "", true}, {"", "2.2.0", false}, {"junk", "2.2.0", false}} {
		if got := newer(x.a, x.b); got != x.want {
			t.Errorf("newer(%q, %q) = %v", x.a, x.b, got)
		}
	}
}

func TestSwapPutsBack(t *testing.T) {
	d := t.TempDir()
	at, next := filepath.Join(d, "Hench.exe"), filepath.Join(d, "Hench.new.exe")
	if beside(at, "new") != next {
		t.Fatal(beside(at, "new"))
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
