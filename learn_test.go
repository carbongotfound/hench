package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLearn(t *testing.T) {
	answer := "+ Weekly reports go out as a table, never as paragraphs.\n* The user's name is Sam.\n=1 The project lives in D:/work/shop.\nignore this line"
	f, b := setup(t, func(n int, body string) (string, [][2]string) {
		if strings.Contains(body, "You keep the memory of") {
			return answer, nil
		}
		return "Here you go.", nil
	})
	other := &Bot{Name: "Quill", Role: "Writer"}
	S.Lock()
	addBot(other)
	S.Facts = []Fact{{ID: "a", Text: "The project lives in C:/work/shop.", Bot: b.ID}, {ID: "b", Text: "Reports about the shop project are due on Fridays.", Bot: b.ID, Mine: true}}
	S.Unlock()
	quiet := func() { learnDue(time.Now().Add(time.Hour)) }

	say(b.ID, "ok thanks")
	calls := len(f.reqs)
	quiet()
	if len(f.reqs) != calls {
		t.Fatal("small talk cost a call")
	}
	say(b.ID, "no, the shop project moved to D:/work/shop, and I want weekly reports as a table. I'm Sam")
	calls = len(f.reqs)
	learnDue(time.Now())
	if len(f.reqs) != calls {
		t.Fatal("looked back while the chat was still going")
	}
	quiet()
	quiet()
	if len(f.reqs) != calls+1 || f.reqs[calls]["model"] != "small" {
		t.Fatal("wanted one look with the small model", len(f.reqs)-calls)
	}
	mem, theirs := memoryFor(b.ID, "shop"), memoryFor(other.ID, "shop")
	if !strings.Contains(mem, "D:/work") || strings.Contains(mem, "C:/work") || !strings.Contains(mem, "table") || !strings.Contains(mem, "Fridays") {
		t.Fatal(mem)
	}
	if theirs != "- The user's name is Sam.\n" {
		t.Fatalf("the other bot should only know about the user, got %q", theirs)
	}
	S.Lock()
	l := S.log(b.ID).msgs
	got := l[len(l)-1].Learned
	S.Unlock()
	if len(got) != 3 {
		t.Fatal(got)
	}

	// what the user wrote stays, whatever the model says, and the same thing isn't saved twice
	if did := takeIn(b.ID, "-1 wrong\n=1 changed by the model\n+ Weekly reports go out as a table, never paragraphs.\n+ tiny", map[int]Fact{1: {ID: "b"}}); len(did) != 0 {
		t.Fatal(did)
	}
	S.bot(b.ID).NoLearn = true
	say(b.ID, "from now on always use metric units in everything please")
	calls = len(f.reqs)
	quiet()
	if len(f.reqs) != calls {
		t.Fatal("learned with learning switched off")
	}
}

func TestLibraryAndSkillsBelongToOneBot(t *testing.T) {
	_, b := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	other := &Bot{Name: "Quill"}
	S.Lock()
	addBot(other)
	S.Unlock()
	p := filepath.Join(S.home(b.ID), "library", "boiler.md")
	os.MkdirAll(filepath.Dir(p), 0700)
	os.WriteFile(p, []byte(strings.Repeat("filler words here… ", 200)+"…\nReset the boiler by holding the green valve for nine seconds.\n"), 0600)
	if err := shelve(p); err != nil {
		t.Fatal(err)
	}
	a, _ := newRun(b.ID, b.ID, "chat").tRecall(map[string]any{"q": "how to reset the boiler valve"})
	c, _ := newRun(other.ID, other.ID, "chat").tRecall(map[string]any{"q": "how to reset the boiler valve"})
	if !strings.Contains(a, "nine seconds") || strings.Contains(c, "nine seconds") {
		t.Fatal(a, c)
	}
	if !strings.Contains(systemPrompt(b, b.ID), "boiler.md") || strings.Contains(systemPrompt(other, other.ID), "boiler.md") {
		t.Fatal("the file shows up for the wrong bot")
	}
	bad := filepath.Join(filepath.Dir(p), "scan.bin")
	os.WriteFile(bad, []byte{0, 1, 2, 3}, 0600)
	if shelve(bad) == nil || len(shelf(b.ID)) != 1 {
		t.Fatal("kept a file it can't read")
	}
	if _, err := libraryAction(in{Chat: b.ID, Do: "delete", Text: "../../../config.json"}); err != nil || len(shelf(b.ID)) != 1 {
		t.Fatal("deleted something it shouldn't", err)
	}

	one, two := newRun(b.ID, b.ID, "chat"), newRun(other.ID, other.ID, "chat")
	one.tSkill(map[string]any{"name": "Report", "steps": "mine"})
	if _, err := two.tSkill(map[string]any{"name": "report"}); err == nil {
		t.Fatal("another bot's skill leaked")
	}
	two.tSkill(map[string]any{"name": "Report", "steps": "for all", "shared": true})
	x, _ := one.tSkill(map[string]any{"name": "report"})
	y, _ := two.tSkill(map[string]any{"name": "report"})
	if x != "mine" || y != "for all" {
		t.Fatal(x, y)
	}
	one.tSkill(map[string]any{"name": "Report", "steps": "mine 2"})
	if y, _ = two.tSkill(map[string]any{"name": "report"}); y != "for all" || len(S.Skills) != 2 {
		t.Fatal(y, S.Skills)
	}
}
