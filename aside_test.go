package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A question to a busy bot is answered next to the job, also while it only thinks. The job isn't stopped and isn't asked twice.
func TestAnswersNextToTheJob(t *testing.T) {
	flag := filepath.Join(t.TempDir(), "done")
	f, b := setup(t, func(n int, body string) (string, [][2]string) {
		if n == 1 {
			time.Sleep(1500 * time.Millisecond) // it thinks, so no tool can take the message along
			return "Timing it.", [][2]string{{"run", `{"doing":"Timing every number","cmd":"sleep 2; touch ` + flag + `; echo TIMED"}`}}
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
	if _, err := os.Stat(flag); err != nil {
		t.Fatal("the command was stopped")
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

	for s, want := range map[string]string{"ANSWER: Yes.": "ANSWER", "**BOTH** Yes.": "BOTH", "PASS": "PASS", "DONE.": "DONE", "Done, it's the TDS one": "", "I'd pass on that": ""} {
		m := asideWord.FindStringSubmatch(s)
		if got := append(m, "", "")[min(1, len(m))]; got != want {
			t.Errorf("%q: %q", s, got)
		}
	}
}
