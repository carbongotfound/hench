package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A question to a busy bot is answered next to the job, also while it only thinks. The job isn't stopped and isn't asked twice.
func TestAnswersNextToTheJob(t *testing.T) {
	f, b := setup(t, func(n int, body string) (string, [][2]string) {
		if n == 1 {
			time.Sleep(1500 * time.Millisecond) // it thinks, so no tool can take the message along
			return "Timing it.", [][2]string{{"run", `{"doing":"Timing every number","cmd":"sleep 2; echo TIMED"}`}}
		}
		if strings.Contains(body, "You already answered that next to the job: The one about TDS.") && strings.Contains(body, "TIMED") {
			return "Timed, it's done.", nil
		}
		return "LOST: " + clip(body, 3000), nil
	})
	f.side = func(body string) string {
		if !strings.Contains(body, "They just wrote: whats the video again") || !strings.Contains(body, "fix the sync") {
			return "ANSWER It didn't see the chat: " + body
		}
		return "ANSWER: The one about TDS."
	}
	posted := func(what string, most time.Duration) bool {
		for end := time.Now().Add(most); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if strings.Contains(texts(b.ID), what) {
				return true
			}
		}
		return false
	}
	fresh := func(fn func(int, string) (string, [][2]string), side func(string) string) {
		for end := time.Now().Add(9 * time.Second); len(liveRuns()) > 0 && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		f.fn, f.side = fn, side
		S.Lock()
		addBot(&Bot{Name: "Bolt", Role: "Helper"})
		b = S.Bots[len(S.Bots)-1]
		S.Unlock()
	}

	userSent(b.ID, "fix the sync", nil, "", "")
	time.Sleep(300 * time.Millisecond)
	userSent(b.ID, "whats the video again", nil, "", "")
	if !posted("The one about TDS.", time.Second) || strings.Contains(texts(b.ID), "Timing it.") {
		t.Fatal("no answer while it was thinking: " + texts(b.ID))
	}
	if !posted("Timed, it's done.", 8*time.Second) || strings.Count(texts(b.ID), "The one about TDS.") != 1 {
		t.Fatal(texts(b.ID))
	}

	// something to do as well: the job gets that, and hears that the question is answered
	fresh(func(n int, body string) (string, [][2]string) {
		if !strings.Contains(body, "make it louder") {
			return "On it.", [][2]string{{"run", `{"doing":"Timing","cmd":"sleep 2; echo TIMED"}`}}
		}
		if !strings.Contains(body, "Don't answer it again, do the rest") {
			return "LOST", nil
		}
		return "Louder now.", nil
	}, func(string) string { return "BOTH The TDS one." })
	userSent(b.ID, "fix the sync again", nil, "", "")
	time.Sleep(400 * time.Millisecond)
	userSent(b.ID, "which one is it? and make it louder", nil, "", "")
	if !posted("The TDS one.", time.Second) || !posted("Louder now.", 6*time.Second) {
		t.Fatal(texts(b.ID))
	}

	// the job ends first: what there's still to do isn't lost. After Stop nothing comes anymore
	for _, stops := range []bool{false, true} {
		fresh(func(n int, body string) (string, [][2]string) {
			if strings.Contains(body, "now do the intro") {
				return "Did the intro.", nil
			}
			time.Sleep(300 * time.Millisecond)
			return "Finished that.", nil
		}, func(string) string { time.Sleep(time.Second); return "PASS" })
		userSent(b.ID, "do the outro", nil, "", "")
		time.Sleep(100 * time.Millisecond)
		userSent(b.ID, "now do the intro", nil, "", "")
		if stops {
			time.Sleep(50 * time.Millisecond)
			stopChat(b.ID)
		}
		if posted("Did the intro.", 2500*time.Millisecond) == stops {
			t.Fatal(stops, texts(b.ID))
		}
	}

	// written right after Stop, while the old job is still packing up: that starts a new one
	fresh(func(n int, body string) (string, [][2]string) {
		if strings.Contains(body, "mail sara") {
			return "Mailed her.", nil
		}
		return "", [][2]string{{"run", `{"doing":"x","cmd":"sleep 2"}`}}
	}, nil)
	userSent(b.ID, "tidy up", nil, "", "")
	time.Sleep(400 * time.Millisecond)
	runMu.Lock()
	r := runs[b.ID+"|"+b.ID]
	runMu.Unlock()
	r.stop()
	userSent(b.ID, "mail sara", nil, "", "")
	if !posted("Mailed her.", 6*time.Second) {
		t.Fatal(texts(b.ID))
	}

	for s, want := range map[string]string{"ANSWER: Yes.": "ANSWER", "**BOTH** Yes.": "BOTH", "PASS": "PASS", "DONE.": "DONE", "Done, it's the TDS one": "", "I'd pass on that": ""} {
		m := asideWord.FindStringSubmatch(s)
		if got := append(m, "", "")[min(1, len(m))]; got != want {
			t.Errorf("%q: %q", s, got)
		}
	}
}

// Claude Code gets what the user writes meanwhile as a message of theirs, not as a line in a tool's result. Also when it's just finishing.
func TestTellsClaudeWhileItWorks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a script")
	}
	_, b := setup(t, func(int, string) (string, [][2]string) { return "", nil })
	bin := filepath.Join(t.TempDir(), "claude")
	os.WriteFile(bin, []byte(`#!/usr/bin/env python3
import sys,json,time
def out(**v): print(json.dumps(v),flush=True)
def text(l): return json.loads(l)['message']['content'][-1]['text']
def says(t): out(type='assistant',message={'content':[{'type':'text','text':t}]})
def ends(): out(type='result',result='x',num_turns=1,usage={'input_tokens':10,'output_tokens':1})
first=text(sys.stdin.readline())
if 'quick answer next to your job' in first: says('PASS'); ends(); sys.exit()
out(type='system',subtype='status',status='requesting'); says('On it.')
if 'the short one' in first: # done before the message comes: the pipe is closed, and whatever got in still counts
    time.sleep(.6); ends()
    for l in sys.stdin: says('AFTER: '+text(l)); ends()
    sys.exit()
l=text(sys.stdin.readline()); out(type='system',subtype='status',status='requesting'); says('HEARD: '+l); ends(); sys.stdin.read()
`), 0700)
	t.Setenv("HENCH_CLAUDE", bin)
	S.Cfg.Providers = []Provider{{ID: "p", Kind: "claude-cli"}}
	sees := func(what string) {
		t.Helper()
		for end := time.Now().Add(6 * time.Second); !strings.Contains(texts(b.ID), what); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("no %q in:\n%s", what, texts(b.ID))
			}
		}
	}
	userSent(b.ID, "fix the sync", nil, "", "")
	sees("On it.")
	userSent(b.ID, "make it louder", []File{{Name: "a.png", Path: "/tmp/a.png", Mime: "image/png"}}, "", "")
	sees("HEARD: make it louder\n[file: /tmp/a.png]")
	for end := time.Now().Add(6 * time.Second); len(liveRuns()) > 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it never finished")
		}
	}

	// right when it finishes: through the pipe, or in a new round, but never lost
	runMu.Lock()
	r := newRun(b.ID, b.ID, "chat")
	runMu.Unlock()
	res, err := claudeCLI(r.ctx, Req{System: "x", Msgs: []LMsg{{Role: "user", Text: "the short one"}}, MCP: "http://127.0.0.1:1", Live: func(send func(string) bool) {
		go func() {
			time.Sleep(300 * time.Millisecond)
			if !send("one more thing") {
				t.Error("too early to say no")
			}
			time.Sleep(time.Second)
			if send("too late") {
				t.Error("said yes to something nobody reads")
			}
		}()
	}}, Sink{Delta: func(string) {}, Say: func(string) {}})
	time.Sleep(1500 * time.Millisecond)
	if err != nil || res.Text != "AFTER: one more thing" || res.Usage.Out != 2 {
		t.Fatal(res.Text, res.Usage, err)
	}
}

// "this is second", as a reply to a message with only a file in it. The bot has to hear which one, busy or not, or it takes it for nothing.
func TestHearsWhatYouReplyTo(t *testing.T) {
	heard := make(chan string, 9)
	f, b := setup(t, func(n int, body string) (string, [][2]string) {
		if !strings.Contains(body, "this is") {
			return "On it.", [][2]string{{"run", `{"doing":"Rendering","cmd":"sleep 2; echo RENDERED"}`}}
		}
		heard <- "job: " + body
		return "Got it.", nil
	})
	f.side = func(body string) string { heard <- "aside: " + body; return "PASS" }
	next := func(who string) {
		t.Helper()
		for late := time.After(9 * time.Second); ; {
			select {
			case s := <-heard:
				if !strings.HasPrefix(s, who) {
					continue
				}
				if !strings.Contains(s, "[replying to your message: ") || !strings.Contains(s, "launch_v3.mp4") {
					t.Fatal(who + " doesn't know what it's about: " + clip(s, 4000))
				}
				return
			case <-late:
				t.Fatal(who + " never heard it: " + texts(b.ID))
			}
		}
	}
	v3 := S.post(b.ID, Msg{From: b.ID, Files: []File{{Name: "launch_v3.mp4", Path: "/x/launch_v3.mp4"}}})
	userSent(b.ID, "this is first", nil, v3.ID, "")
	next("job: ")
	for end := time.Now().Add(9 * time.Second); len(liveRuns()) > 0 && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	S.Lock()
	addBot(&Bot{Name: "Bolt", Role: "Helper"})
	b = S.Bots[len(S.Bots)-1]
	S.Unlock()
	v3 = S.post(b.ID, Msg{From: b.ID, Files: []File{{Name: "launch_v3.mp4", Path: "/x/launch_v3.mp4"}}})
	userSent(b.ID, "combine them", nil, "", "")
	time.Sleep(400 * time.Millisecond)
	userSent(b.ID, "this is second", nil, v3.ID, "")
	next("aside: ")
	next("job: ")
}
