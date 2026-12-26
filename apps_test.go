package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestApp signs in to a fake app the way real ones ask for it, then finds and uses its tool.
func TestApp(t *testing.T) {
	_, b := setup(t, func(int, string) (string, [][2]string) { return "", nil })
	port = 4000
	type o = map[string]any
	var srv *httptest.Server
	challenge, made := "", ""
	out := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(w http.ResponseWriter, q *http.Request) {
		out(w, o{"authorization_servers": []string{srv.URL}})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, q *http.Request) {
		out(w, o{"authorization_endpoint": srv.URL + "/authorize", "token_endpoint": srv.URL + "/token", "registration_endpoint": srv.URL + "/register"})
	})
	mux.HandleFunc("/register", func(w http.ResponseWriter, q *http.Request) { out(w, o{"client_id": "cid"}) })
	mux.HandleFunc("/token", func(w http.ResponseWriter, q *http.Request) {
		q.ParseForm()
		if q.Form.Get("code") != "good" || q.Form.Get("code_verifier") == "" || q.Form.Get("client_id") != "cid" {
			http.Error(w, "bad", 400)
			return
		}
		out(w, o{"access_token": "tok", "refresh_token": "ref", "expires_in": 3600})
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		var m struct {
			ID     json.RawMessage
			Method string
			Params struct {
				Name      string
				Arguments o
			}
		}
		json.NewDecoder(q.Body).Decode(&m)
		if len(m.ID) == 0 {
			w.WriteHeader(202)
			return
		}
		var res any
		switch m.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "s1")
			res = o{"protocolVersion": "2025-06-18", "capabilities": o{"tools": o{}}, "serverInfo": o{"name": "x", "version": "1"}}
		case "tools/list":
			res = o{"tools": []o{{"name": "send_task", "description": "Make a new task", "inputSchema": o{"type": "object", "properties": o{"title": o{"type": "string"}}, "required": []string{"title"}}}}}
		case "tools/call":
			made = fmt.Sprint(m.Params.Arguments["title"])
			res = o{"content": []o{{"type": "text", "text": "made " + made}}}
		}
		x, _ := json.Marshal(o{"jsonrpc": "2.0", "id": m.ID, "result": res})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", x)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()
	id, err := appAction(in{ctx: context.Background(), Do: "save", App: App{Name: "Tasks", URL: srv.URL + "/mcp"}})
	if err != nil {
		t.Fatal(err)
	}
	a := App{ID: id.(string)}
	if v, err := appAction(in{ctx: context.Background(), Do: "test", App: a}); err != nil || fmt.Sprint(v) != "map[signin:true]" {
		t.Fatal(v, err)
	}
	if S.Cfg.Apps[0].State != "signin" {
		t.Fatal("not signed in, but it says ", S.Cfg.Apps[0].State)
	}
	link, err := beginSignIn(context.Background(), S.Cfg.Apps[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	challenge = u.Query().Get("code_challenge")
	if challenge == "" || u.Query().Get("redirect_uri") != "http://localhost:4000/oauth" {
		t.Fatal(link)
	}
	back := func(q string) string {
		w := httptest.NewRecorder()
		finishSignIn(w, httptest.NewRequest("GET", "/oauth?"+q, nil))
		return w.Body.String()
	}
	if s := back("code=good&state=forged"); strings.Contains(s, "Connected") {
		t.Fatal("took a sign-in nobody started")
	}
	if s := back("code=good&state=" + u.Query().Get("state")); !strings.Contains(s, "Connected") {
		t.Fatal(s)
	}
	for i := 0; ; i++ { // the window hears it works without anybody pressing anything
		S.Lock()
		a := S.Cfg.Apps[0]
		S.Unlock()
		if a.State == "ok" && a.Tools == 1 {
			break
		}
		if i == 200 {
			t.Fatal("still says ", a.State)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if S.Cfg.Apps[0].Token == "tok" || unseal(S.Cfg.Apps[0].Token) != "tok" {
		t.Fatal("token isn't sealed")
	}
	r := newRun(b.ID, b.ID, "chat")
	if s := r.exec("app", json.RawMessage(`{"q":"new task"}`)); !strings.Contains(s, "Tasks/send_task") || !strings.Contains(s, "title") {
		t.Fatal(s)
	}
	done := make(chan string)
	go func() { done <- r.exec("app", json.RawMessage(`{"tool":"Tasks/send_task","args":{"title":"milk"}}`)) }()
	c := card(t, b.ID)
	if made != "" {
		t.Fatal("changed the app before a yes")
	}
	answerCard(b.ID, c.ID, "allow", c.Card.Detail)
	if s := <-done; s != "made milk" {
		t.Fatal(s)
	}
}

// The real command lines, pointed at a stand-in for the AI, have to call Hench's tools and hand back the answer.
func cliTest(t *testing.T, kind, bin string, serve http.HandlerFunc, env map[string]string) {
	p, err := exec.LookPath(bin)
	if err != nil {
		t.Skip(bin + " isn't installed")
	}
	if testing.Short() {
		t.Skip()
	}
	_ = p
	_, b := setup(t, func(int, string) (string, [][2]string) { return "", nil })
	ai := httptest.NewServer(serve)
	defer ai.Close()
	for k, v := range env {
		t.Setenv(k, strings.ReplaceAll(v, "URL", ai.URL))
	}
	if w := os.Getenv("HENCH_CODEX"); w != "" { // points Codex at the stand-in without touching what Hench passes
		os.WriteFile(w, []byte("#!/bin/sh\nshift\nexec "+bin+" exec -c model_provider=m -c model_providers.m.name=m -c model_providers.m.base_url="+ai.URL+"/v1 -c model_providers.m.env_key=OPENAI_API_KEY -c model_providers.m.wire_api=responses \"$@\"\n"), 0700)
	}
	me := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { handler(routes()).ServeHTTP(w, q) }))
	defer me.Close()
	u, _ := url.Parse(me.URL)
	fmt.Sscan(u.Port(), &port)
	S.Cfg.Providers = []Provider{{ID: "p", Kind: kind}}
	say(b.ID, "write it")
	raw, _ := os.ReadFile(filepath.Join(S.home(b.ID), "note.txt"))
	if string(raw) != "hello" || !strings.HasSuffix(texts(b.ID), "Wrote it.") {
		t.Fatalf("file %q, chat:\n%s", raw, texts(b.ID))
	}
	S.Lock()
	defer S.Unlock()
	ms := S.log(b.ID).msgs
	last := ms[len(ms)-1]
	if len(last.Steps) != 1 || last.Usage == nil || last.Usage.In == 0 {
		t.Fatal("steps or usage missing", last.Steps, last.Usage)
	}
	t.Log("tokens reported", *last.Usage)
}

func TestClaudeCode(t *testing.T) {
	soon := fmt.Sprint(time.Now().Add(2 * time.Hour).Unix())
	cliTest(t, "claude-cli", "claude", func(w http.ResponseWriter, q *http.Request) {
		body, _ := io.ReadAll(q.Body)
		if !strings.Contains(q.URL.Path, "messages") || strings.Contains(q.URL.Path, "count") {
			w.Write([]byte("{}"))
			return
		}
		t.Log("request size", len(body))
		w.Header().Set("Content-Type", "text/event-stream")
		for k, v := range map[string]string{"status": "allowed", "reset": soon, "representative-claim": "five_hour", "5h-status": "allowed", "5h-utilization": "0.34", "5h-reset": soon, "7d-status": "allowed", "7d-utilization": "0.12", "7d-reset": soon} {
			w.Header().Set("anthropic-ratelimit-unified-"+k, v)
		}
		ev := func(name, data string) { fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data) }
		ev("message_start", `{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"x","content":[],"stop_reason":null,"usage":{"input_tokens":10,"output_tokens":1}}}`)
		stop := "end_turn"
		if strings.Contains(string(body), "tool_result") {
			ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
			ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Wrote it."}}`)
		} else {
			stop = "tool_use"
			ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"t1","name":"mcp__h__write","input":{}}}`)
			ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"note.txt\",\"text\":\"hello\"}"}}`)
		}
		ev("content_block_stop", `{"type":"content_block_stop","index":0}`)
		ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"`+stop+`"},"usage":{"output_tokens":3}}`)
		ev("message_stop", `{"type":"message_stop"}`)
	}, map[string]string{"ANTHROPIC_BASE_URL": "URL", "ANTHROPIC_API_KEY": "", "CLAUDE_CODE_OAUTH_TOKEN": "made-up", "CLAUDECODE": ""})
	if p := S.Plan; p.Session == nil || p.Week == nil || p.Session.Used != .34 || p.Week.Used != .12 || fmt.Sprint(p.Week.Resets/1000) != soon {
		t.Fatal("the plan wasn't read", p.Session, p.Week)
	}
}

func TestPlan(t *testing.T) {
	setup(t, func(int, string) (string, [][2]string) { return "", nil })
	planFrom([]byte(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":4000000000,"rateLimitType":"five_hour"}}`))
	if S.Plan.T != 0 {
		t.Fatal("made up a number nobody sent")
	}
	planFrom([]byte(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed_warning","resetsAt":4000000000,"rateLimitType":"seven_day","utilization":0.9}}`))
	if S.Plan.Session != nil || S.Plan.Week == nil || S.Plan.Week.Used != .9 {
		t.Fatal(S.Plan)
	}
	if s := (&Window{Used: 1, Resets: 1}).String(); s != "just started over" {
		t.Fatal(s)
	}
}

// The help is read from the code of the settings. If that code moves, this says so.
func TestHelp(t *testing.T) {
	f, b := setup(t, func(n int, _ string) (string, [][2]string) {
		if n == 1 {
			return "", [][2]string{{"skill", `{"doing":"Checking Hench","name":"hench help"}`}}
		}
		return "Here.", nil
	})
	say(b.ID, "how do I link my pc?")
	if !strings.Contains(f.raw[1], "(hench:devices)") {
		t.Fatal("the bot didn't get it")
	}
	s := help("")
	for _, want := range []string{"[Settings, Devices](hench:devices)", "- Add a computer | ", "[Settings, Usage limits](hench:usage)", "[Settings, Report a bug](hench:bug)", "gh issue create -R carbongotfound/hench", "[Settings, Permissions](hench:rules)", "- Using the screen | ", "[Bot settings, Setup](hench:setup)", "Effort | ", "[Bot settings, Knows](hench:knows)", "[Bot settings, Routines](hench:routines)", "Google Calendar", "- Connected apps: none"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if n := est(s); n > 2800 { // only read when someone asks about Hench itself
		t.Error("too long to read for one question", n)
	}
	if !strings.Contains(help("Unpin"), "app.js: ") || !strings.HasPrefix(help("xyzzy"), "Nothing") {
		t.Error("searching the code")
	}
}

// Out of plan, Claude Code answers with the limit and then fails with the same words. That has to be one message.
func TestLimitOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	const limit = "You've hit your 5-hour limit · resets 8pm (Europe/London)"
	_, b := setup(t, func(int, string) (string, [][2]string) { return "", nil })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\ncat >/dev/null\ncat <<'X'\n"+`{"type":"assistant","message":{"content":[{"type":"text","text":"`+limit+`"}]}}
{"type":"result","is_error":true,"result":"`+limit+`"}`+"\nX\nexit 1\n"), 0700)
	t.Setenv("HENCH_CLAUDE", filepath.Join(dir, "claude"))
	S.Cfg.Providers = []Provider{{ID: "p", Kind: "claude-cli"}}
	say(b.ID, "hi")
	S.Lock()
	ms := S.log(b.ID).msgs
	bad := ms[len(ms)-1].Err
	S.Unlock()
	if s := texts(b.ID); strings.Count(s, limit) != 1 || !bad {
		t.Fatal(s, bad)
	}
}

func TestCodex(t *testing.T) {
	bin := os.Getenv("TEST_CODEX")
	if bin == "" {
		t.Skip("set TEST_CODEX to the codex program")
	}
	wrap := filepath.Join(t.TempDir(), "codex")
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("OPENAI_API_KEY", "x")
	t.Setenv("HENCH_CODEX", wrap)
	cliTest(t, "codex-cli", bin, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == "GET" || !strings.Contains(q.URL.Path, "responses") {
			w.Write([]byte(`{"data":[],"models":[]}`))
			return
		}
		body, _ := io.ReadAll(q.Body)
		t.Log("request size", len(body))
		os.WriteFile("/tmp/codexreq.json", body, 0600)
		w.Header().Set("Content-Type", "text/event-stream")
		ev := func(name, data string) { fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data) }
		ev("response.created", `{"type":"response.created","response":{"id":"r"}}`)
		if strings.Contains(string(body), `"custom_tool_call_output"`) {
			ev("response.output_item.done", `{"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","id":"i","content":[{"type":"output_text","text":"Wrote it."}]}}`)
		} else {
			ev("response.output_item.done", `{"type":"response.output_item.done","output_index":0,"item":{"type":"custom_tool_call","id":"c","call_id":"c1","name":"exec","input":"const r = await tools.mcp__h__write({path:'note.txt',text:'hello'}); text(JSON.stringify(r))"}}`)
		}
		ev("response.completed", `{"type":"response.completed","response":{"id":"r","usage":{"input_tokens":10,"input_tokens_details":{"cached_tokens":0},"output_tokens":2,"output_tokens_details":{"reasoning_tokens":0},"total_tokens":12}}}`)
	}, map[string]string{"WRAP": "URL"})
}

func TestSearchPage(t *testing.T) {
	got := results(`<tr><td><a rel="nofollow" href="https://duckduckgo.com/y.js?ad=1" class='result-link'>Buy now</a></td><td class='result-snippet'>ad</td></tr>
<tr><td><a rel="nofollow" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fa.com%2Fx" class='result-link'>One &amp; <b>only</b></a></td></tr>
<tr><td><a rel="nofollow" href="https://b.com" class="result-link">Two</a></td><td class="result-snippet">
 the <b>second</b> one</td></tr>`)
	if got != "One & only\nhttps://a.com/x\n\n\nTwo\nhttps://b.com\nthe second one\n\n" {
		t.Fatalf("%q", got)
	}
}

// Google only lets the user's own client in, so its key goes along, and nothing broader than the tools need.
func TestGoogleSignIn(t *testing.T) {
	if !atHost("https://gmailmcp.googleapis.com/mcp/v1self", ".googleapis.com") || atHost("https://gmailmcp.googleapis.com.evil.test/mcp", ".googleapis.com") || atHost("https://evilgoogleapis.com/", ".googleapis.com") || atHost("http://api.githubcopilot.com/mcp/", "api.githubcopilot.com") {
		t.Fatal("wrong host")
	}
	S = openStore(t.TempDir())
	if _, err := beginSignIn(context.Background(), App{Name: "Gmail", URL: "https://gmailmcp.googleapis.com/mcp/v1self"}, 4000); err == nil || !strings.Contains(err.Error(), "key of your own") {
		t.Fatal(err)
	}
}
