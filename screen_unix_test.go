//go:build !windows

package main

import (
	"context"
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
    r={'idle':{'idle':99999},'what':{'role':'button','name':'Send' if a.get('at')=='e2' else 'Save','app':'Mail','window':'New message'},'see':{'text':'Picture 10x10','pic':'anBn'},'peek':{'pic':'anBn','px':.5,'py':.25}}.get(d,{'text':'ok'})
    if d=='press': r['pid']=42
    print(json.dumps(r),flush=True)
`), 0755)
	t.Setenv("HENCH_SCREEN", fake)
	was := screenWorks
	screenWorks = true
	defer func() { screenWorks = was; hand.drop(); eye.drop() }()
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
	// watching along: from the first step in an app, one picture for everyone who asks at the same time, and none once it's done
	look := func() string {
		t.Helper()
		v, err := watch(in{ctx: t.Context(), Chat: b.ID, ID: b.ID})
		if err != nil {
			t.Fatal(err)
		}
		out, _ := json.Marshal(v)
		return string(out)
	}
	if look() != "null" {
		t.Fatal("a picture of a run that isn't going")
	}
	if err := claim(r, false); err != nil {
		t.Fatal(err)
	}
	if l := liveRuns(); len(l) != 1 || l[0]["screen"] == nil {
		t.Fatal(l)
	}
	if a, b := look(), look(); a != `{"pic":"anBn","x":0.5,"y":0.25}` || a != b {
		t.Fatal(a, b)
	}
	if b, _ := os.ReadFile(log); strings.Count(string(b), "peek") != 1 {
		t.Fatal(string(b))
	}
	S.Cfg.Screen = "off"
	if look() != "null" {
		t.Fatal("still watching with the screen turned off")
	}
	release(r)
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

// Esc twice at the computer stops the job halfway, and the bot that asked for it. Without that it goes away when the job is done.
func TestEscape(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TestRealScreen does this for real")
	}
	dir := t.TempDir()
	fake, esc, gone := filepath.Join(dir, "hand"), filepath.Join(dir, "esc"), filepath.Join(dir, "started")
	os.WriteFile(fake, []byte(`#!/usr/bin/env python3
import sys,json,time,os
if '--esc' in sys.argv:
    open('`+gone+`','a').write(str(os.getpid())+' ')
    while not os.path.exists('`+esc+`'): time.sleep(.02)
    print('esc'); sys.exit()
for l in sys.stdin:
    d=json.loads(l)['do']; d=='type' and time.sleep(20)
    print(json.dumps({'idle':99999} if d=='idle' else {'role':'text','name':'Body','app':'Mail'} if d=='what' else {'text':'ok'}),flush=True)
`), 0755)
	t.Setenv("HENCH_SCREEN", fake)
	was := screenWorks
	screenWorks = true
	defer func() { screenWorks = was; hand.drop() }()
	_, b := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	S.Cfg.Screen, S.Cfg.Name = "on", "Mac mini"

	boss := newRun("other", b.ID, "chat")
	r := newRun(b.ID, b.ID, "bot")
	r.ctx, r.cancel = context.WithCancel(boss.ctx)
	r.up = boss
	for range 2 {
		if out := r.exec("screen", json.RawMessage(`{"doing":"x","do":"open","at":"Mail"}`)); out != "ok" {
			t.Fatal(out)
		}
	}
	time.AfterFunc(400*time.Millisecond, func() { os.WriteFile(esc, nil, 0644) })
	t0 := time.Now()
	r.exec("screen", json.RawMessage(`{"doing":"x","do":"type","text":"a long letter"}`))
	if time.Since(t0) > 4*time.Second || r.ctx.Err() == nil || boss.ctx.Err() == nil || r.braked != "Mac mini" || boss.braked != "Mac mini" {
		t.Fatal("still going", time.Since(t0), r.ctx.Err(), boss.ctx.Err(), r.braked, boss.braked)
	}
	os.Remove(esc)
	if p, _ := os.ReadFile(gone); len(strings.Fields(string(p))) != 1 {
		t.Fatal("it should listen once for a whole job: ", string(p))
	}

	r = newRun(b.ID, b.ID, "chat")
	r.exec("screen", json.RawMessage(`{"doing":"x","do":"open","at":"Mail"}`))
	time.Sleep(300 * time.Millisecond)
	r.cancel()
	time.Sleep(300 * time.Millisecond)
	p, _ := os.ReadFile(gone)
	ids := strings.Fields(string(p))
	if _, err := os.Stat("/proc/" + ids[len(ids)-1]); len(ids) != 2 || err == nil || r.braked != "" {
		t.Fatal("it still listens after the job", ids)
	}
}

// With full autonomy a Save the bot calls sending goes through unchecked, and a check on deleting hears which button it is.
func TestScreenCheck(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a pretend screen")
	}
	fake := filepath.Join(t.TempDir(), "hand")
	os.WriteFile(fake, []byte(`#!/usr/bin/env python3
import sys,json
for l in sys.stdin: print(json.dumps({'idle':99999} if '"idle"' in l else {'role':'button','name':'Remove','app':'Safari','window':'Comments'} if '"what"' in l else {'text':'ok'}),flush=True)
`), 0755)
	t.Setenv("HENCH_SCREEN", fake)
	was := screenWorks
	screenWorks = true
	defer func() { screenWorks = was; hand.drop() }()
	var asked []string
	_, b := setup(t, func(_ int, body string) (string, [][2]string) { asked = append(asked, body); return "ALLOW", nil })
	S.Cfg.Free, S.Cfg.Screen = true, "on"
	r := newRun(b.ID, b.ID, "chat")
	if out := r.exec("screen", json.RawMessage(`{"doing":"Saving it","do":"press","at":"e1","risk":"send"}`)); out != "ok" || len(asked) != 0 {
		t.Fatal(out, len(asked))
	}
	if out := r.exec("screen", json.RawMessage(`{"doing":"Removing it","do":"press","at":"e1","risk":"delete"}`)); out != "ok" || len(asked) != 1 || !strings.Contains(asked[0], "Presses Remove in Comments") {
		t.Fatal(out, asked)
	}
}

// A Mac that hasn't been told to let Hench in yet: one card with both switches, and the bot goes on by itself.
func TestMacSwitches(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a pretend Mac")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hand"), []byte(`#!/usr/bin/env python3
import sys,json,os
D='`+dir+`/'; on=lambda k: os.path.exists(D+k)
if len(sys.argv)>1:
    if sys.argv[1]=='--allow': open(D+sys.argv[2],'w')
    print(json.dumps({'hands':on('hands'),'eyes':on('eyes')})); sys.exit()
eyes=on('eyes') # like the real one: it never hears about this later
for l in sys.stdin:
    d=json.loads(l)['do']; need={'see':None if eyes else 'eyes','idle':None}.get(d,None if on('hands') else 'hands')
    print(json.dumps({'text':'no','need':need} if need else {'text':'Picture 10x10','pic':'anBn'} if d=='see' else {'text':'ok','idle':99999}),flush=True)
`), 0755)
	t.Setenv("HENCH_SCREEN", filepath.Join(dir, "hand"))
	was, wait := screenWorks, macLook
	screenWorks, macLook = true, 30*time.Millisecond
	defer func() { screenWorks, macLook = was, wait; hand.drop(); eye.drop() }()
	_, b := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	S.Cfg.Screen = "on"
	card := func(left string) (id string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			S.Lock()
			for _, m := range S.log(b.ID).msgs {
				if m.Card != nil && m.Card.State == "open" && m.Card.Kind == "mac" && strings.Join(m.Card.Options, " ") == left {
					id = m.ID
				}
			}
			S.Unlock()
			if id != "" {
				return
			}
		}
		t.Error("no card with " + left)
		return
	}
	r := newRun(b.ID, b.ID, "chat")
	step := func(s string) chan string {
		out := make(chan string, 1)
		go func() { out <- r.exec("screen", json.RawMessage(s)) }()
		return out
	}
	flip := func(k string) {
		if _, err := screens(in{Do: "allow", Text: k, ctx: r.ctx}); err != nil {
			t.Error(err)
		}
	}
	// skipped: nothing happens, and it doesn't ask twice
	out := step(`{"doing":"x","do":"open","at":"Notes"}`)
	answerCard(b.ID, card("hands eyes"), "deny", "")
	if s := <-out; !strings.Contains(s, "didn't switch that on") {
		t.Fatal(s)
	}
	if s := <-step(`{"doing":"x","do":"open","at":"Notes"}`); !strings.Contains(s, "didn't switch that on") {
		t.Fatal(s)
	}
	// one after the other, and then it goes on without anyone saying so
	r = newRun(b.ID, b.ID, "chat")
	out = step(`{"doing":"x","do":"open","at":"Notes"}`)
	card("hands eyes")
	flip("hands")
	card("eyes")
	flip("eyes")
	if s := <-out; s != "ok" {
		t.Fatal(s)
	}
	if s := <-step(`{"doing":"x","do":"see","show":true}`); !strings.Contains(s, "sees it in the chat") {
		t.Fatal(s)
	}
	ms := S.log(b.ID).msgs
	if f := ms[len(ms)-1].Files; len(f) != 1 || f[0].Mime != "image/jpeg" || !strings.HasPrefix(f[0].Name, "Screen of ") || len(r.taken()) != 1 {
		t.Fatal(f)
	}
	// only the switch this step needs
	os.Remove(filepath.Join(dir, "eyes"))
	os.Remove(filepath.Join(dir, "hands"))
	r = newRun(b.ID, b.ID, "chat")
	out = step(`{"doing":"x","do":"open","at":"Notes"}`)
	flip("hands")
	answerCard(b.ID, card("eyes"), "deny", "")
	if s := <-out; s != "ok" {
		t.Fatal(s)
	}
	if _, err := screens(in{Do: "allow", Text: "everything", ctx: r.ctx}); err == nil {
		t.Fatal("opened a switch that doesn't exist")
	}
}

// A click on something dead isn't an "ok". One that opens a menu, or an app that answers late, is.
func TestDeadClick(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TestRealScreen does this for real")
	}
	dir := t.TempDir()
	fake, log := filepath.Join(dir, "hand"), filepath.Join(dir, "log")
	os.WriteFile(fake, []byte(`#!/usr/bin/env python3
import sys,json,os
L='`+log+`'
for l in sys.stdin:
    a=json.loads(l); d=a['do']; open(L,'a').write(d+' '); done=open(L).read(); at=a.get('at','')
    after=done.count('peek') if d=='peek' else 0; hit='press' in done
    mode=open('`+dir+`/mode').read()
    r={'idle':{'idle':99999},'what':{'role':'button','name':'Save','app':'Mail','pid':7},'peek':{'pic':'YQ==','wins':'1 2'}}.get(d,{'text':'ok','pid':7})
    if d=='peek' and hit and mode=='menu': r['wins']='1 2 3'
    if d=='peek' and hit and mode=='late' and after>2: r['pic']='Yg=='
    if d=='peek' and mode=='blind': r={}
    print(json.dumps(r),flush=True)
`), 0755)
	t.Setenv("HENCH_SCREEN", fake)
	defer func() { hand.drop(); eye.drop() }()
	for mode, dead := range map[string]bool{"dead": true, "menu": false, "late": false, "blind": false} {
		os.Remove(log)
		os.WriteFile(filepath.Join(dir, "mode"), []byte(mode), 0644)
		s, err := Act{Do: "press", At: "e1"}.do(t.Context())
		if err != nil || strings.Contains(s.Text, "nothing in that window changed") != dead {
			t.Errorf("%s: %q %v", mode, s.Text, err)
		}
		if b, _ := os.ReadFile(log); !strings.HasPrefix(string(b), "idle what move peek press ") {
			t.Errorf("%s: %s", mode, b)
		}
	}
}
