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

// The whole way with a pretend browser: the card, the toggle, the vault, and every way a page could try to get a password.
func TestLogin(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TestRealLogin does this in a real browser")
	}
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	os.WriteFile(at("hand"), []byte(`#!/usr/bin/env python3
import sys,json,os
D='`+dir+`/'
for l in sys.stdin:
    a=json.loads(l); d=a['do']; w=json.load(open(D+'page')); open(D+'log','a').write(json.dumps([d,a.get('at',''),a.get('text','')])+'\n')
    box=a.get('at') or w.get('focus','')
    if d=='what': r={'app':w['app'],'window':'Sign in','site':w['site'],'pid':7,'role':'edit','name':box,'secret':box=='pass'}
    elif d=='hold': w['focus']=w.get('steals') or box; w['site']=w.get('then') or w['site']; json.dump(w,open(D+'page','w')); r={'text':'ok'}
    elif d=='read': r={'text':'it says hunter2-secret here'}
    else: r={'idle':99999} if d=='idle' else {'text':'ok'}
    print(json.dumps(r),flush=True)
`), 0755)
	t.Setenv("HENCH_SCREEN", at("hand"))
	was := screenWorks
	screenWorks = true
	defer func() { screenWorks = was; hand.drop(); eye.drop() }()
	_, b := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	S.Cfg.Screen, S.Cfg.Name = "on", "Mac mini"
	page := func(v map[string]any) {
		w := map[string]any{"app": "Google Chrome", "site": []string{"https://x.com/login"}}
		for k, x := range v {
			w[k] = x
		}
		j, _ := json.Marshal(w)
		os.WriteFile(at("page"), j, 0600)
		os.Remove(at("log"))
	}
	typed := func() string {
		out := ""
		l, _ := os.ReadFile(at("log"))
		for _, s := range strings.Split(string(l), "\n") {
			var x []string
			if json.Unmarshal([]byte(s), &x); len(x) == 3 && x[0] == "type" {
				out += x[2] + ";"
			}
		}
		return out
	}
	cards := func() (all []*Msg) {
		S.Lock()
		defer S.Unlock()
		for _, m := range S.log(b.ID).msgs {
			if m.Card != nil && m.Card.Kind == "login" {
				all = append(all, m)
			}
		}
		return
	}
	// runs one login, and answers the card that comes up
	step := func(r *Run, box, text, do string, fill any) string {
		t.Helper()
		n, out := len(cards()), make(chan string, 1)
		go func() {
			out <- r.exec("screen", json.RawMessage(`{"doing":"Signing in","do":"login","at":"`+box+`","text":"`+text+`"}`))
		}()
		if do != "" {
			for end := time.Now().Add(5 * time.Second); len(cards()) == n; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("no card came up")
				}
			}
			j, _ := json.Marshal(fill)
			if err := answerCard(b.ID, cards()[n].ID, do, string(j)); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case s := <-out:
			if c := len(cards()); do == "" && c != n {
				t.Fatal("asked again")
			}
			return s
		case <-time.After(5 * time.Second):
			t.Fatal("still waiting")
			return ""
		}
	}
	on, off := typedIn{"sam@mail.com", "hunter2-secret", true}, typedIn{"sam@mail.com", "hunter2-secret", false}

	// once, not saved: one card for both boxes, and it's gone with the job
	page(nil)
	r := newRun(b.ID, b.ID, "chat")
	if s := step(r, "mail", "email", "login", off); !strings.HasPrefix(s, "Filled in the email for x.com") {
		t.Fatal(s)
	}
	if s := step(r, "pass", "password", "", nil); !strings.HasPrefix(s, "Filled in the password") || strings.Contains(s, "hunter2") {
		t.Fatal(s)
	}
	if typed() != "sam@mail.com;hunter2-secret;" || len(S.Vault) != 0 {
		t.Fatal(typed(), S.Vault)
	}
	if s := r.exec("screen", json.RawMessage(`{"doing":"x","do":"read","at":"pass"}`)); strings.Contains(s, "hunter2") || !strings.Contains(s, "••••") {
		t.Fatal("the bot can read it: " + s)
	}
	raw, _ := os.ReadFile(S.logPath(b.ID))
	if strings.Contains(string(raw), "hunter2") {
		t.Fatal("it's in the chat's file")
	}
	// saved: the next job needs no card, commands don't get it, and it only fits this website
	r = newRun(b.ID, b.ID, "chat")
	step(r, "pass", "password", "login", on)
	r = newRun(b.ID, b.ID, "chat")
	page(nil)
	if s := step(r, "pass", "password", "", nil); typed() != "hunter2-secret;" {
		t.Fatal(s, typed())
	}
	if s := r.exec("run", json.RawMessage(`{"doing":"x","cmd":"echo [$X_COM]"}`)); !strings.Contains(s, "[]") {
		t.Fatal("a command got it: " + s)
	}
	// the live picture stays for something short in between, and goes when the bot is really done with the screen
	defer func(was time.Duration) { awayAfter = was }(awayAfter)
	awayAfter = 300 * time.Millisecond
	live := func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.live()["screen"] != nil }
	r.eye = &Eye{name: "Mac mini"}
	does := func(name, a string) { r.exec(name, json.RawMessage(a)) }
	if does("remember", `{"fact":"x"}`); !live() {
		t.Fatal("a note in between hid the screen")
	}
	if does("run", `{"doing":"x","cmd":"echo hi"}`); !live() {
		t.Fatal("a short command hid the screen")
	}
	if does("screen", `{"doing":"x","do":"find"}`); r.away != nil {
		t.Fatal("back on the screen, and it still wants to close")
	}
	if time.Sleep(500 * time.Millisecond); !live() {
		t.Fatal("it closed although the bot went back")
	}
	does("run", `{"doing":"x","cmd":"echo hi"}`)
	does("run", `{"doing":"x","cmd":"echo hi"}`)
	if time.Sleep(500 * time.Millisecond); live() {
		t.Fatal("still showing a screen nobody uses")
	}
	S.Lock()
	sys := systemPrompt(b, b.ID)
	S.Unlock()
	if !strings.Contains(sys, "Logins saved for screen, do=login: x.com sam@mail.com") || strings.Contains(sys, "X_COM") {
		t.Fatal(sys)
	}
	for _, x := range []struct {
		why  string
		page map[string]any
		box  string
		text string
	}{
		{"another website", map[string]any{"site": []string{"https://evil.net/"}, "steals": ""}, "pass", "card"},
		{"x.com drawn inside another page", map[string]any{"site": []string{"https://x.com/", "https://evil.net/"}}, "pass", ""},
		{"not a browser", map[string]any{"app": "Notes"}, "pass", ""},
		{"the page went somewhere else", map[string]any{"then": []string{"https://evil.net/"}}, "pass", ""},
		{"another box took the keyboard", map[string]any{"steals": "comment"}, "pass", ""},
		{"a plain box", nil, "comment", ""},
		{"a bank", map[string]any{"site": []string{"https://online.nbk.com/"}}, "pass", ""},
	} {
		page(x.page)
		r := newRun(b.ID, b.ID, "chat")
		s := ""
		if x.text == "card" {
			s = step(r, x.box, "password", "deny", nil)
		} else {
			s = step(r, x.box, "password", "", nil)
		}
		if typed() != "" || !strings.HasPrefix(s, "Error: ") {
			t.Errorf("%s: typed %q, said %s", x.why, typed(), s)
		}
	}
	// the page said it's wrong: a new card with the email in it, and the saved one is replaced
	page(nil)
	r = newRun(b.ID, b.ID, "chat")
	step(r, "pass", "password new", "login", typedIn{"sam@mail.com", "better-one", true})
	c := cards()[len(cards())-1].Card
	if typed() != "better-one;" || len(S.Vault) != 1 || c.Detail != "sam@mail.com" || c.Warn == "" {
		t.Fatal(typed(), len(S.Vault), c)
	}
	// two accounts: it has to know which
	r = newRun(b.ID, b.ID, "chat")
	step(r, "pass", "password new", "login", typedIn{"work@mail.com", "work-secret", true})
	r = newRun(b.ID, b.ID, "chat")
	if s := step(r, "pass", "password", "", nil); !strings.Contains(s, "sam@mail.com, work@mail.com") {
		t.Fatal(s)
	}
	page(nil)
	if s := step(r, "pass", "password work@mail.com", "", nil); typed() != "work-secret;" {
		t.Fatal(s, typed())
	}
	// codes always ask, and are never saved
	page(nil)
	step(r, "code", "code", "login", typedIn{"", "482913", true})
	if typed() != "482913;" || len(S.Vault) != 2 {
		t.Fatal(typed(), len(S.Vault))
	}
	// a code out of the user's mail: only with full autonomy, unless they said so
	S.Lock()
	b.Access = "auto"
	S.Unlock()
	page(nil)
	if step(r, "code", "code 111222", "login", typedIn{"", "333444", false}); typed() != "333444;" {
		t.Fatal("the bot's own code went in: ", typed())
	}
	S.Lock()
	b.Access = "free"
	S.Unlock()
	r.mailed = false
	if s := step(r, "code", "code", "", nil); !strings.Contains(s, "Get it yourself") {
		t.Fatal(s)
	}
	for _, x := range []struct {
		access, about, said string
		want                bool
	}{
		{"free", "", "", true},
		{"auto", "", "", false},
		{"careful", "", "", false},
		{"auto", "", "if it wants a code just check my email", true},
		{"auto", "", "you're allowed to get codes from my gmail", true},
		{"auto", "", "don't ask me for the code, grab it from my inbox", true},
		{"free", "", "never take login codes from my email", false},
		{"free", "", "you’re not allowed to get codes from my email. ask me", false},
		{"free", "You may not read codes in my mail.", "", false},
		{"auto", "You can get sign-in codes from my email.", "", true},
		{"free", "You can get sign-in codes from my email.", "dont get the code from my mail this time", false},
		{"auto", "", "fix the code in the login form", false},
		{"auto", "", "the code is 731264", false},
	} {
		S.Lock()
		b.Access, b.About = x.access, x.about
		n := len(S.log(b.ID).msgs)
		if x.said != "" {
			S.log(b.ID).msgs = append(S.log(b.ID).msgs, &Msg{ID: newID(), T: time.Now().UnixMilli(), From: "me", Text: x.said})
		}
		S.Unlock()
		if got := r.mayMail("555666"); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
		if x.said == "the code is 731264" && !r.mayMail("731264") {
			t.Error("the user gave that code themselves")
		}
		S.Lock()
		S.log(b.ID).msgs = S.log(b.ID).msgs[:n]
		b.Access, b.About = "free", ""
		S.Unlock()
	}
	page(nil)
	if s := step(r, "code", "code 731 264", "", nil); typed() != "731264;" {
		t.Fatal(s, typed())
	}
	page(map[string]any{"site": []string{"https://x.com/", "https://evil.net/"}})
	if s := step(r, "code", "code 731264", "", nil); typed() != "" {
		t.Fatal(s, typed())
	}
	page(nil)
	if s := step(r, "code", "code https://evil.net/reset", "", nil); typed() != "" || !strings.HasPrefix(s, "Error: ") {
		t.Fatal(s, typed())
	}
	if s := r.exec("screen", json.RawMessage(`{"doing":"x","do":"set","at":"pass","text":"guess"}`)); !strings.Contains(s, "do=login") {
		t.Fatal(s)
	}
	for _, bad := range []string{`{"user":"a","pass":""}`, `{"user":"a","pass":"x\ny"}`, `nonsense`} {
		if _, err := checkLogin(Card{Rule: "x.com"}, bad); err == nil {
			t.Error("took", bad)
		}
	}
}
