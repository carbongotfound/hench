//go:build !windows

package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pc is a real second copy of Hench, driven the way its window drives it.
type pc struct {
	t          *testing.T
	base, home string
	dir, token string
	out        chan string
}

func startPC(t *testing.T, bin, name string, env ...string) *pc {
	p := &pc{t: t, home: t.TempDir(), dir: t.TempDir(), out: make(chan string, 100)}
	if real, _ := os.UserHomeDir(); runtime.GOOS == "darwin" { // without a keychain in its home, macOS waits forever for someone to make one
		os.Symlink(filepath.Join(real, "Library"), filepath.Join(p.home, "Library"))
	}
	c := exec.Command(bin, "--serve") // on a Mac it would step into the background otherwise
	c.Env = append(append(os.Environ(), "HOME="+p.home, "HENCH_DATA="+p.dir), env...)
	o, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c.Process.Signal(os.Interrupt) != nil {
			c.Process.Kill()
		}
		c.Wait()
	})
	r := bufio.NewReader(o)
	l, _ := r.ReadString('\n')
	m := regexp.MustCompile(`(http://[^/]+)/open\?k=(\w+)`).FindStringSubmatch(l)
	if m == nil {
		t.Fatal("didn't start: " + l)
	}
	p.base, p.token = m[1], m[2]
	go func() {
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			p.out <- strings.TrimSpace(l)
		}
	}()
	p.do("here", map[string]any{"set": map[string]any{"name": name}})
	return p
}

func (p *pc) call(method, path string, body io.Reader, cookie bool) (int, string) {
	q, _ := http.NewRequest(method, p.base+path, body)
	if cookie {
		q.AddCookie(&http.Cookie{Name: "hench", Value: p.token})
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		p.t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func (p *pc) do(path string, v any) string {
	b, _ := json.Marshal(v)
	code, s := p.call("POST", "/api/"+path, bytes.NewReader(b), true)
	if code != 200 {
		p.t.Helper()
		p.t.Fatalf("%s: %d %s", path, code, s)
	}
	return s
}

func (p *pc) get(path string) string { _, s := p.call("GET", path, nil, true); return s }

func (p *pc) until(path, want string) string {
	p.t.Helper()
	for i := 0; ; i++ {
		s := p.get(path)
		if strings.Contains(s, want) {
			return s
		}
		if i > 100 {
			p.t.Fatalf("%s never showed %q: %s", path, want, s)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestLink(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "hench")
	git := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("Authorization") != "Bearer from-gh" {
			http.NotFound(w, q)
			return
		}
		fmt.Fprint(w, `{"tag_name":"v99.0.0","assets":[]}`)
	}))
	defer git.Close()
	if b, err := exec.Command("go", "build", "-ldflags", "-X main.releases="+git.URL, "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	script := []struct{ say, tool, args string }{
		{"list", "run", `{"cmd":"echo $HOME; cat here.txt; git push 2>/dev/null || true","on":"Windows PC"}`},
		{"note", "write", `{"path":"note.txt","text":"from the mini","on":"windows pc"}`},
		{"fetch", "copy", `{"path":"~/here.txt","on":"Windows PC","to":"Mac mini"}`},
		{"give", "copy", `{"path":"~/Downloads/here.txt","to":"Windows PC","dest":"~/copied.txt"}`},
		{"snoop", "read", `{"path":"~/data/config.json","on":"Windows PC"}`},
		{"nobody", "run", `{"cmd":"ls","on":"Fridge"}`},
	}
	ai := &fake{fn: func(n int, body string) (string, [][2]string) {
		var q struct {
			Messages []struct {
				Role    string
				Content any
			}
		}
		json.Unmarshal([]byte(body), &q)
		if len(q.Messages) == 0 {
			return "hi", nil
		}
		m := q.Messages[len(q.Messages)-1]
		last, _ := m.Content.(string)
		if m.Role == "tool" {
			return "Result was: " + last, nil
		}
		for _, x := range script {
			if strings.Contains(last, "please "+x.say) {
				return "", [][2]string{{x.tool, x.args}}
			}
		}
		return "hi", nil
	}}
	srv := httptest.NewServer(ai)
	defer srv.Close()

	gh := filepath.Join(t.TempDir(), "gh")
	os.WriteFile(gh, []byte("#!/bin/sh\necho from-gh\n"), 0755)
	mini := startPC(t, bin, "Mac mini", "HENCH_MESH=127.0.0.1", "HENCH_GH="+gh)
	opened := filepath.Join(t.TempDir(), "opened")
	win := startPC(t, bin, "Windows PC", "HENCH_OPENED="+opened, "HENCH_GH=/bin/false")
	mini.do("provider", map[string]any{"do": "save", "provider": Provider{Name: "Fake", Kind: "openai", URL: srv.URL, Model: "m"}})
	mini.do("config", map[string]any{"set": map[string]any{"ready": true}})
	mini.do("bot", map[string]any{"set": map[string]any{"name": "Boss", "about": "Runs things"}})
	var made Bot
	json.Unmarshal([]byte(win.do("bot", map[string]any{"set": map[string]any{"name": "Boss", "about": "Came along"}})), &made)
	old := made.ID
	win.do("bot", map[string]any{"set": map[string]any{"name": "Quiet", "about": "x"}})
	win.call("POST", "/api/upload?chat="+old+"&name=pic.txt", strings.NewReader("an old file"), true)
	win.do("send", map[string]any{"chat": old, "text": "old message", "files": []File{{Name: "pic.txt", Path: filepath.Join(win.dir, "files", old, "in", "pic.txt")}, {Name: "x", Path: "/etc/passwd"}}})
	win.until("/api/chat/"+old, "no AI is connected")

	// pairing
	var code struct {
		Addrs []string
		Code  string
	}
	json.Unmarshal([]byte(mini.do("code", nil2())), &code)
	if len(code.Addrs) != 1 || len(code.Code) != 9 {
		t.Fatal("no code", code)
	}
	if c, s := win.call("POST", "/api/join", strings.NewReader(`{"text":"127.0.0.1","id":"AAAA-AAAA"}`), true); c == 200 || !strings.Contains(s, "wrong or old code") {
		t.Fatal("wrong code got in", s)
	}
	if s := win.do("join", map[string]any{"text": "127.0.0.1", "id": strings.ToLower(code.Code), "on": true}); strings.Contains(s, "stayed behind") {
		t.Fatal(s)
	}
	if c, s := mini.call("POST", "/api/code", strings.NewReader("{}"), false); c != 403 {
		t.Fatal("no cookie needed?", s)
	}

	// the device now shows the host's bots, with its own along
	st := win.until("/api/state", `"online":true,"os":"`+runtime.GOOS+`","seen"`)
	for _, w := range []string{`"me":"`, "Came along", "Runs things", "Boss 2", "Quiet", `"name":"Windows PC"`} {
		if !strings.Contains(st, w) {
			t.Fatal("state misses "+w, st)
		}
	}
	for _, secret := range []string{"PRIVATE KEY", "BEGIN CERT", `"hash"`, win.token, mini.token} {
		if strings.Contains(st, secret) {
			t.Fatal("state leaks " + secret)
		}
	}
	chat := win.get("/api/chat/" + old)
	if !strings.Contains(chat, "old message") || !strings.Contains(chat, mini.dir) || strings.Contains(chat, "/etc/passwd") {
		t.Fatal("chat didn't move right: " + chat)
	}
	if b, _ := os.ReadFile(filepath.Join(mini.dir, "files", old, "in", "pic.txt")); string(b) != "an old file" {
		t.Fatal("file didn't move")
	}
	if _, s := win.call("GET", "/", nil, true); !strings.Contains(s, "app.js") {
		t.Fatal("window is empty")
	}

	// working on the device
	os.WriteFile(filepath.Join(win.home, "here.txt"), []byte("PC FILE"), 0644)
	ask := func(what, want string, allow int) {
		t.Helper()
		win.do("send", map[string]any{"chat": old, "text": "please " + what})
		for i := 0; i < allow; i++ {
			s := win.until("/api/chat/"+old, `"state":"open"`)
			m := regexp.MustCompile(`"id":"(\w+)"[^{}]*"card":\{[^{}]*"state":"open"`).FindStringSubmatch(s)
			if !strings.Contains(s, "on Windows PC") && !strings.Contains(what, "give") {
				t.Fatal("card doesn't say where: " + s)
			}
			win.do("card", map[string]any{"chat": old, "id": m[1], "do": "allow"})
		}
		win.until("/api/chat/"+old, want)
	}
	ask("list", "PC FILE", 1)
	if !strings.Contains(strings.Join(ai.raw, ""), "[sent from Windows PC]") {
		t.Fatal("the bot doesn't know where the user is")
	}
	ask("note", "Saved "+filepath.Join(win.home, "note.txt"), 0)
	ask("fetch", "Copied to "+filepath.Join(mini.home, "Downloads", "here.txt"), 0)
	ask("give", "Copied to "+filepath.Join(win.home, "copied.txt"), 0)
	if b, _ := os.ReadFile(filepath.Join(win.home, "copied.txt")); string(b) != "PC FILE" {
		t.Fatal("copy came out wrong")
	}
	os.Symlink(win.dir, filepath.Join(win.home, "data"))
	ask("snoop", "own data and off limits", 0)
	ask("nobody", "no computer called Fridge", 0)

	// only the main computer is signed in to GitHub, so the device gets its updates through it
	if _, s := win.call("POST", "/api/update", strings.NewReader(`{"do":"check"}`), true); runtime.GOOS == "linux" && !strings.Contains(s, "99.0.0") { // a Mac wants a whole .app first; test/mac.sh covers that
		t.Fatal("no update through the mini: " + s)
	}

	// files and links open where the user is
	win.do("open", map[string]any{"text": "https://example.com/x"})
	if b, _ := os.ReadFile(opened); runtime.GOOS == "linux" && string(b) != "https://example.com/x" {
		t.Fatal("link opened elsewhere")
	}
	first := regexp.MustCompile(`"id":"(\w+)"[^{}]*"text":"old message"`).FindStringSubmatch(chat)[1]
	win.do("open", map[string]any{"chat": old, "id": first, "n": 0})
	if b, _ := os.ReadFile(filepath.Join(win.home, "Downloads", "pic.txt")); string(b) != "an old file" {
		t.Fatal("file didn't come down")
	}

	// a notification goes to the computer the user was last on
	win.do("view", map[string]any{"chat": old, "on": true})
	win.do("view", map[string]any{"chat": old, "on": false})
	win.do("send", map[string]any{"chat": old, "text": "hello"})
	for late, got := time.After(5*time.Second), ""; runtime.GOOS == "linux" && !strings.Contains(got, "toast: Boss 2 | hi"); {
		select {
		case got = <-win.out:
		case <-late:
			t.Fatal("no notification on the device")
		}
	}

	// off switch, new name, and getting unlinked
	win.until("/api/chat/"+old, `"text":"hi"`) // or the next message lands in the middle of this job
	win.do("stop", map[string]any{"chat": old})
	win.do("here", map[string]any{"set": map[string]any{"noBots": true}})
	ask("list", "switched off bot access", 1)
	win.do("here", map[string]any{"set": map[string]any{"noBots": false, "name": "Gaming rig"}})
	st = win.until("/api/state", `"name":"Gaming rig"`)
	id := regexp.MustCompile(`"me":"(\w+)"`).FindStringSubmatch(st)[1]
	mini.do("drop", map[string]any{"id": id})
	if c, _ := win.call("GET", "/api/state", nil, true); c != 401 {
		t.Fatal("dropped device still in", c)
	}
	win.do("leave", nil2())
	if s := win.get("/api/state"); !strings.Contains(s, "Quiet") || strings.Contains(s, "Runs things") {
		t.Fatal("its own bots didn't come back: " + s)
	}
}

func nil2() map[string]any { return map[string]any{} }

func TestDoor(t *testing.T) {
	_, b := setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	mux := routes()
	h := door(mux)
	S.Cfg.Name = "Mini"
	S.Cfg.Devices = []Device{{ID: "abc", Name: "PC", OS: "windows", Hash: print256([]byte("key"))}}
	hit := func(path, key, origin string) int {
		q := httptest.NewRequest("GET", path, nil)
		if strings.HasPrefix(path, "/api/open") || strings.HasPrefix(path, "/api/quit") {
			q = httptest.NewRequest("POST", path, strings.NewReader("{}"))
		}
		q.Header.Set("X-Hench", key)
		if origin != "" {
			q.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		return w.Code
	}
	for _, x := range []struct {
		path, key, origin string
		want              int
	}{{"/api/state", "abc.key", "", 200}, {"/api/state", "", "", 401}, {"/api/state", "abc.nope", "", 401}, {"/api/state", "nope.key", "", 401}, {"/", "", "", 401}, {"/api/state", "abc.key", "http://evil.example", 403},
		{"/open?k=" + S.Cfg.Token, "abc.key", "", 403}, {"/api/quit", "abc.key", "", 403}, {"/api/open", "abc.key", "", 403}, {"/mcp/x", "abc.key", "", 403}, {"/link/hello", "", "", 404}} {
		if got := hit(x.path, x.key, x.origin); got != x.want {
			t.Fatalf("%+v got %d", x, got)
		}
	}
	// five wrong guesses burn a code
	pairing.code, pairing.until, pairing.tries = "ABCDEFGH", time.Now().Add(time.Minute), 0
	try := func(p string) string {
		w := httptest.NewRecorder()
		b, _ := json.Marshal(hello{Proof: p, Name: "Mini", OS: "windows"})
		h.ServeHTTP(w, httptest.NewRequest("POST", "/link/pair", bytes.NewReader(b)))
		return w.Body.String()
	}
	_, fp, _ := cert()
	for i := 0; i < 5; i++ {
		try("bad")
	}
	if s := try(proof("ABCDEFGH", "device", fp)); !strings.Contains(s, "wrong or old") {
		t.Fatal("still open after five guesses: " + s)
	}
	pairing.code, pairing.tries = "ABCDEFGH", 0
	if s := try(proof("ABCDEFGH", "device", "another certificate")); !strings.Contains(s, "wrong or old") {
		t.Fatal("a middleman got in")
	}
	if s := try(proof("ABCDEFGH", "device", fp)); !strings.Contains(s, `"key"`) || S.Cfg.Devices[1].Name != "Mini 2" {
		t.Fatal(s, S.Cfg.Devices)
	}
	// rules follow a computer's new name, and go when it does
	S.Cfg.Rules = []Rule{{Text: "run on PC: git status", Do: "allow"}, {Text: "run: git status", Do: "allow"}}
	S.Cfg.Devices[0].describe(hello{Name: "Rig", OS: "windows"})
	if S.Cfg.Rules[0].Text != "run on Rig: git status" {
		t.Fatal(S.Cfg.Rules)
	}
	dropDevice(in{ID: "abc"})
	if len(S.Cfg.Rules) != 1 || S.Cfg.Rules[0].Text != "run: git status" {
		t.Fatal(S.Cfg.Rules)
	}
	// the tools cost nothing extra until a device is linked
	S.Cfg.Devices = nil
	a, _ := json.Marshal(toolset(b)[1].schema())
	S.Cfg.Devices = []Device{{Name: "PC"}}
	c, _ := json.Marshal(toolset(b)[1].schema())
	if strings.Contains(string(a), `"on"`) || !strings.Contains(string(c), `"on"`) || strings.Contains(tools[1].Args, "on:") {
		t.Fatal(string(a), string(c))
	}
}

func TestMoveStaysInside(t *testing.T) {
	setup(t, func(int, string) (string, [][2]string) { return "x", nil })
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	put := func(n, s string) { w, _ := z.Create(n); io.WriteString(w, s) }
	put("move.json", `{"bots":[{"id":"aa11","name":"Bolt"},{"id":"../x","name":"Evil"}],"files":"C:\\Hench\\files","sep":"\\"}`)
	put("files/aa11/ok.txt", "ok")
	put("files/aa11/../../../out.txt", "bad")
	put("files/zz99/other.txt", "bad")
	put("config.json", "bad")
	put("chats/aa11.jsonl", `{"id":"m1","from":"me","text":"hey","files":[{"name":"ok.txt","path":"C:\\Hench\\files\\aa11\\ok.txt"},{"name":"b","path":"C:\\Hench\\files\\..\\..\\b"}]}`+"\n")
	z.Close()
	if err := moveFrom(&buf); err != nil {
		t.Fatal(err)
	}
	if len(S.Bots) != 2 || S.Bots[1].Name != "Bolt 2" {
		t.Fatal(S.Bots)
	}
	n := 0
	filepath.Walk(filepath.Dir(S.dir), func(p string, i os.FileInfo, err error) error {
		if strings.HasSuffix(p, ".txt") {
			n++
		}
		return nil
	})
	m := S.log("aa11").msgs[0]
	if n != 1 || len(m.Files) != 1 || m.Files[0].Path != filepath.Join(S.dir, "files", "aa11", "ok.txt") {
		t.Fatal(n, m.Files)
	}
}

// Turning on what the link runs over, with a stand-in for Tailscale.
func TestStartsTheNetwork(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	setup(t, func(int, string) (string, [][2]string) { return "", nil })
	was := meshApp
	defer func() { meshApp = was }()
	meshApp = func(string) string { return "" }
	dir := t.TempDir()
	bin := filepath.Join(dir, "tailscale")
	t.Setenv("HENCH_TAILSCALE", bin)
	put := func(s string) { os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\" >> "+dir+"/ran\n"+s), 0755) }
	put(`[ "$1" = ip ] && exit 1; [ $(grep -c up ` + dir + `/ran) -gt 1 ] || { echo "not running yet"; exit 1; }`)
	r, err := startMesh(context.Background(), "tailscale")
	if ran, _ := os.ReadFile(dir + "/ran"); err != nil || r.(map[string]string)["say"] != "Tailscale is on." || string(ran) != "up --timeout=8s\nup --timeout=8s\n" {
		t.Fatal(r, err, string(ran))
	}
	put(`echo "To authenticate, visit: https://login.tailscale.com/a/1"; exit 1`)
	if _, err := startMesh(context.Background(), "tailscale"); err == nil || !strings.Contains(err.Error(), "sign in") {
		t.Fatal(err)
	}
	for _, which := range []string{"meshnet", "/bin/sh", ""} {
		if _, err := startMesh(context.Background(), which); err == nil {
			t.Error("started", which)
		}
	}
	n, err := network(in{ctx: context.Background()})
	if has := n.(map[string][]string)["has"]; err != nil || len(has) != 1 || has[0] != "tailscale" {
		t.Fatal(n, err)
	}
}
