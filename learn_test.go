package main

import (
	"fmt"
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
	mem, theirs := memoryFor(b.ID, "shop", ""), memoryFor(other.ID, "shop", "")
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

// A memory from another AI: rules go into the instructions, the rest into what this one bot knows, and nothing gets lost on the way.
func TestBringMemory(t *testing.T) {
	_, b := setup(t, nil)
	other := &Bot{Name: "Other", Role: "x"}
	addBot(other)
	b.About = "Be kind."
	long := strings.TrimSpace(strings.Repeat("a long summary of one week ", 50))
	text := "Sure, here it is:\n\n**RULES**\n- Talk short.\n- Never upload without asking.\n- Be kind.\n\n## FACTS\n1. 3 kids, all in school\n* 2026-09-01: shipped the first game\n- 2 PCs and a Mac\n" + long + "\n```\n"
	did := bringMemory(b, text)
	if b.About != "Be kind.\nTalk short.\nNever upload without asking." || b.WasAbout != "Be kind." || did["rules"] != 2 {
		t.Errorf("%q %v", b.About, did)
	}
	var got []string
	for _, f := range S.Facts {
		if f.Bot != b.ID || f.Shared || !f.Mine {
			t.Errorf("%+v", f)
		}
		got = append(got, f.Text)
	}
	all := strings.Join(got, " ")
	for _, want := range []string{"3 kids, all in school", "2026-09-01: shipped the first game", "2 PCs and a Mac", long} {
		if !strings.Contains(all, want) {
			t.Errorf("lost %q in %q", want, got)
		}
	}
	if strings.Contains(all, "Sure") {
		t.Error("took the small talk for a fact")
	}
	if again := bringMemory(b, "RULES\nTalk short.\nFACTS\n2 pcs and a mac"); again["facts"]+again["rules"] != 0 {
		t.Error("the same came in twice", again)
	}
	if did := bringMemory(nil, "RULES\n- Lives in Kuwait"); did["facts"] != 1 || !S.Facts[len(S.Facts)-1].Shared {
		t.Error("without a bot it's for all of them", did)
	}
	n := len(S.Facts)
	if did := bringMemory(other, "RULES\n"+strings.Repeat("x", 9000)); other.About != "" || len(S.Facts) == n || did["left"] != 0 {
		t.Error("too long for the instructions is kept as facts", did)
	}
	var many strings.Builder
	for i := range bringMax + 5 {
		fmt.Fprintf(&many, "fact number %d\n", i)
	}
	if did := bringMemory(other, many.String()); did["facts"] != bringMax || did["left"] != 5 {
		t.Error("says what it left out", did)
	}
}
