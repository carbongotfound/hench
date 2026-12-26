package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func postAPI(t *testing.T, path, body string) (string, int) {
	q := httptest.NewRequest("POST", path, strings.NewReader(body))
	q.Header.Set("Cookie", "hench="+S.Cfg.Token)
	w := httptest.NewRecorder()
	routes().ServeHTTP(w, q)
	return w.Body.String(), w.Code
}

func TestVault(t *testing.T) {
	_, b := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	add := func(body string) {
		t.Helper()
		if s, c := postAPI(t, "/api/vault", body); c != 200 {
			t.Fatal(s)
		}
	}
	S.Vault["OLD_API_KEY"] = seal("old-value-1") // from before entries had names
	add(`{"text":"hunter2-secret","set":{"label":"My GitHub","user":"sam","site":"https://www.github.com/login"}}`)
	add(`{"text":"other-secret","set":{"label":"my github"}}`)
	add(`{"text":"arabic-secret","set":{"label":"بنك"}}`)
	if unseal(S.Vault["MY_GITHUB"]) != "hunter2-secret" || unseal(S.Vault["MY_GITHUB_2"]) != "other-secret" || unseal(S.Vault["KEY"]) != "arabic-secret" || S.Keys["MY_GITHUB"].Site != "github.com" {
		t.Fatal(S.Vault, S.Keys)
	}
	add(`{"id":"MY_GITHUB","set":{"label":"GitHub"}}`) // no value: the old one stays
	if unseal(S.Vault["MY_GITHUB"]) != "hunter2-secret" || S.Keys["MY_GITHUB"].Label != "GitHub" || S.Keys["MY_GITHUB"].User != "sam" {
		t.Fatal("editing changed too much")
	}
	if _, c := postAPI(t, "/api/vault", `{"set":{"label":"Empty"}}`); c == 200 {
		t.Fatal("saved an entry with nothing in it")
	}
	p := systemPrompt(b, b.ID)
	if !strings.Contains(p, "MY_GITHUB = GitHub (user sam)") || !strings.Contains(p, "OLD_API_KEY = Old API key") || strings.Contains(p, "hunter2") {
		t.Fatal(p)
	}
	if s := string(state("").(json.RawMessage)); strings.Contains(s, "hunter2") || strings.Contains(s, "old-value") {
		t.Fatal("a value reached the window")
	}
	add(`{"id":"MY_GITHUB","do":"delete"}`)
	if _, ok := S.Vault["MY_GITHUB"]; ok || S.Keys["MY_GITHUB"] != nil {
		t.Fatal("still there")
	}
}

func TestMoveBots(t *testing.T) {
	_, a := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	b, c := &Bot{Name: "B", Section: "School"}, &Bot{Name: "C"}
	addBot(b)
	addBot(c)
	names := func() (s string) {
		for _, x := range S.Bots {
			s += x.Name + "/" + x.Section + " "
		}
		return
	}
	botAction(in{ID: c.ID, Do: "up"}) // B sits in a section in between
	if names() != "C/ B/School Bolt/ " {
		t.Fatal(names())
	}
	botAction(in{ID: a.ID, Do: "move", Text: b.ID, On: false})
	if names() != "C/ Bolt/School B/School " {
		t.Fatal(names())
	}
}
