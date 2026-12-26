//go:build !windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The whole way through with a pretend screen: asked once, a Send button needs a yes, and the picture reaches the model.
func TestScreenTool(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TestRealScreen does this for real")
	}
	log := filepath.Join(t.TempDir(), "log")
	fake := filepath.Join(t.TempDir(), "hand")
	os.WriteFile(fake, []byte(`#!/usr/bin/env python3
import sys,json
for l in sys.stdin:
    a=json.loads(l); d=a['do']; open('`+log+`','a').write(d+('!' if a.get('sure') else '')+('(%d,%d,%d,%d)'%(a['x'],a['y'],a['tox'],a['toy']) if d=='drag' else '')+' ')
    r={'idle':{'idle':99999},'what':{'role':'button','name':'Send' if a.get('at')=='e2' else 'Save','app':'Mail','window':'New message'},'see':{'text':'Picture 10x10','pic':'anBn'}}.get(d,{'text':'ok'})
    print(json.dumps(r),flush=True)
`), 0755)
	t.Setenv("HENCH_SCREEN", fake)
	was := screenWorks
	screenWorks = true
	defer func() { screenWorks = was; handMu.Lock(); dropHand(); handMu.Unlock() }()
	_, b := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	r := newRun(b.ID, b.ID, "chat")
	step := func(s string) string { return r.exec("screen", json.RawMessage(s)) }
	say := func(do string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			S.Lock()
			ms := S.log(b.ID).msgs
			var id string
			for _, m := range ms {
				if m.Card != nil && m.Card.State == "open" {
					id = m.ID
				}
			}
			S.Unlock()
			if id != "" {
				if err := answerCard(b.ID, id, do, ""); err != nil {
					t.Error(err)
				}
				return
			}
		}
		t.Error("no card came up")
	}
	go say("allow")
	if out := step(`{"doing":"x","do":"press","at":"e1"}`); out != "ok" {
		t.Fatal(out)
	}
	if out := step(`{"doing":"x","do":"press","at":"e1"}`); out != "ok" || S.Cfg.Screen != "on" { // no second card
		t.Fatal(out)
	}
	go say("deny")
	if out := step(`{"doing":"x","do":"press","at":"e2"}`); !strings.Contains(out, "said no") {
		t.Fatal(out)
	}
	if b, _ := os.ReadFile(log); strings.Count(string(b), "press") != 2 {
		t.Fatal("pressed Send without a yes: " + string(b))
	}
	r.denied = map[string]bool{}
	go say("allow")
	if out := step(`{"doing":"x","do":"press","at":"e2"}`); out != "ok" {
		t.Fatal(out)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "press! ") {
		t.Fatal(string(b))
	}
	if out := step(`{"doing":"x","do":"drag","xy":"10,20 to 300,400"}`); out != "ok" {
		t.Fatal(out)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "drag(10,20,300,400)") {
		t.Fatal(string(b))
	}
	if out := step(`{"doing":"x","do":"see"}`); out != "Picture 10x10" {
		t.Fatal(out)
	}
	if p := r.taken(); len(p) != 1 || p[0].B64 != "anBn" || len(r.taken()) != 0 {
		t.Fatal(p)
	}
	S.Cfg.Screen = "off"
	if out := step(`{"doing":"x","do":"see"}`); !strings.Contains(out, "turned off") {
		t.Fatal(out)
	}
	for _, x := range toolset(b) {
		if x.Name == "screen" {
			t.Fatal("the tool is still offered")
		}
	}
}
