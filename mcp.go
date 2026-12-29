package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ---- connected apps: a client for MCP servers ----

type appTools struct {
	Name     string          `json:"name"`
	Desc     string          `json:"description"`
	Schema   json.RawMessage `json:"inputSchema"`
	Annotate struct {
		ReadOnly    bool `json:"readOnlyHint"`
		Destructive bool `json:"destructiveHint"`
	} `json:"annotations"`
}

type conn struct {
	boot    sync.Mutex // one start at a time
	mu      sync.Mutex
	app     App
	cmd     *exec.Cmd
	in      io.WriteCloser
	calls   map[int]chan rpc
	next    int
	session string
	tools   []appTools
	used    time.Time
	ready   bool
	gh      string // GitHub's own sign-in on this computer
}

type rpc struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type appPool struct {
	mu    sync.Mutex
	conns map[string]*conn
}

var apps = &appPool{conns: map[string]*conn{}}

var errSignIn = errors.New("nobody signed in to it yet. The user can do that in Connect apps")

// idle closes app helpers nobody has used for five minutes; they start again on demand.
func (p *appPool) idle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, c := range p.conns {
		if c.mu.TryLock() {
			if time.Since(c.used) > 5*time.Minute && len(c.calls) == 0 {
				c.close()
				delete(p.conns, id)
			}
			c.mu.Unlock()
		}
	}
}

func (p *appPool) drop(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c := p.conns[id]; c != nil {
		c.mu.Lock()
		c.close()
		c.mu.Unlock()
		delete(p.conns, id)
	}
}

func (c *conn) close() {
	if c.cmd != nil {
		c.in.Close()
		killTree(c.cmd)
	}
	c.cmd, c.ready = nil, false
	for id, ch := range c.calls {
		close(ch)
		delete(c.calls, id)
	}
}

// get connects if needed, and writes down whether that worked, so the window never calls a dead app connected.
func (p *appPool) get(ctx context.Context, id string) (*conn, error) {
	c, err := p.dial(ctx, id)
	state, n := "ok", 0
	switch {
	case err == nil:
		n = len(c.tools)
	case ctx.Err() != nil: // we gave up, which says nothing about the app
		return c, err
	case errors.Is(err, errSignIn):
		state = "signin"
	default:
		state = clip(err.Error(), 200)
	}
	S.Lock()
	defer S.Unlock()
	for i := range S.Cfg.Apps {
		if a := &S.Cfg.Apps[i]; a.ID == id && (a.State != state || err == nil && a.Tools != n) {
			a.State = state
			if err == nil {
				a.Tools = n
			}
			S.save("config")
			hub.send(map[string]any{"type": "config"})
		}
	}
	return c, err
}

func (p *appPool) dial(ctx context.Context, id string) (*conn, error) {
	S.Lock()
	var a *App
	for i := range S.Cfg.Apps {
		if S.Cfg.Apps[i].ID == id {
			x := S.Cfg.Apps[i]
			a = &x
		}
	}
	S.Unlock()
	if a == nil {
		return nil, errors.New("that app was removed")
	}
	p.mu.Lock()
	c := p.conns[id]
	if c == nil {
		c = &conn{calls: map[int]chan rpc{}}
		p.conns[id] = c
	}
	p.mu.Unlock()
	c.boot.Lock()
	defer c.boot.Unlock()
	c.mu.Lock()
	c.used, c.app = time.Now(), *a
	ready := c.ready
	c.mu.Unlock()
	if ready {
		return c, nil
	}
	if a.Cmd != "" {
		if err := c.start(); err != nil {
			return nil, err
		}
	}
	params := map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "Hench", "version": version}}
	if _, err := c.call(ctx, "initialize", params); err != nil {
		p.drop(id)
		return nil, err
	}
	c.note(ctx, "notifications/initialized")
	cursor := ""
	var all []appTools
	for i := 0; i < 20; i++ {
		q := map[string]any{}
		if cursor != "" {
			q["cursor"] = cursor
		}
		raw, err := c.call(ctx, "tools/list", q)
		if err != nil {
			p.drop(id)
			return nil, err
		}
		var l struct {
			Tools []appTools `json:"tools"`
			Next  string     `json:"nextCursor"`
		}
		json.Unmarshal(raw, &l)
		all = append(all, l.Tools...)
		if cursor = l.Next; cursor == "" {
			break
		}
	}
	c.mu.Lock()
	c.tools, c.ready = all, true
	c.mu.Unlock()
	return c, nil
}

func (c *conn) start() error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe")
		rawArgs(cmd, `/d /s /c "`+c.app.Cmd+`"`)
	} else {
		cmd = exec.Command("sh", "-c", c.app.Cmd)
	}
	cmd.Env = os.Environ()
	for k, v := range c.app.Env {
		cmd.Env = append(cmd.Env, k+"="+unseal(v))
	}
	quiet(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.mu.Lock()
	c.cmd, c.in = cmd, in
	c.mu.Unlock()
	go func() {
		r := bufio.NewReaderSize(out, 64<<10)
		for {
			line, err := r.ReadBytes('\n')
			var m rpc
			if json.Unmarshal(line, &m) == nil && len(m.ID) > 0 {
				if m.Method != "" { // the server is asking us something; we offer nothing
					c.write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32601, "message": "not supported"}})
				} else {
					var id int
					json.Unmarshal(m.ID, &id)
					c.mu.Lock()
					if ch := c.calls[id]; ch != nil {
						ch <- m
						delete(c.calls, id)
					}
					c.mu.Unlock()
				}
			}
			if err != nil {
				cmd.Wait()
				c.mu.Lock()
				if c.cmd == cmd {
					c.close()
				}
				c.mu.Unlock()
				return
			}
		}
	}()
	return nil
}

func (c *conn) write(v any) error {
	b, _ := json.Marshal(v)
	c.mu.Lock()
	in := c.in
	c.mu.Unlock()
	if in == nil {
		return errors.New("the app isn't running")
	}
	_, err := in.Write(append(b, '\n'))
	return err
}

func (c *conn) note(ctx context.Context, method string) {
	m := map[string]any{"jsonrpc": "2.0", "method": method}
	if c.app.Cmd != "" {
		c.write(m)
		return
	}
	if res, err := c.http(ctx, m); err == nil {
		res.Body.Close()
	}
}

func (c *conn) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	c.mu.Lock()
	c.next++
	id := c.next
	c.used = time.Now()
	c.mu.Unlock()
	m := map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
	var got rpc
	if c.app.Cmd != "" {
		ch := make(chan rpc, 1)
		c.mu.Lock()
		c.calls[id] = ch
		c.mu.Unlock()
		if err := c.write(m); err != nil {
			return nil, err
		}
		var ok bool
		select {
		case got, ok = <-ch:
			if !ok {
				return nil, errors.New(c.app.Name + " quit unexpectedly. Check its command in Settings, Apps.")
			}
		case <-ctx.Done():
			c.mu.Lock()
			delete(c.calls, id)
			c.mu.Unlock()
			return nil, errors.New(c.app.Name + " took too long to answer")
		}
	} else {
		res, err := c.http(ctx, m)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if s := res.Header.Get("Mcp-Session-Id"); s != "" {
			c.mu.Lock()
			c.session = s
			c.mu.Unlock()
		}
		if strings.Contains(res.Header.Get("Content-Type"), "event-stream") {
			done := errors.New("done")
			err = sse(res.Body, func(d []byte) error {
				var x rpc
				if json.Unmarshal(d, &x) == nil && string(x.ID) == fmt.Sprint(id) && x.Method == "" {
					got = x
					return done
				}
				return nil
			})
			if err != nil && err != done {
				return nil, err
			}
		} else if err := json.NewDecoder(io.LimitReader(res.Body, 20<<20)).Decode(&got); err != nil {
			return nil, err
		}
	}
	if got.Error != nil {
		return nil, errors.New(got.Error.Message)
	}
	return got.Result, nil
}

func (c *conn) http(ctx context.Context, body any) (*http.Response, error) {
	for try := 0; ; try++ {
		b, _ := json.Marshal(body)
		q, err := http.NewRequestWithContext(ctx, "POST", c.app.URL, strings.NewReader(string(b)))
		if err != nil {
			return nil, err
		}
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Accept", "application/json, text/event-stream")
		q.Header.Set("MCP-Protocol-Version", "2025-06-18")
		c.mu.Lock()
		if c.session != "" {
			q.Header.Set("Mcp-Session-Id", c.session)
		}
		c.mu.Unlock()
		t := unseal(c.app.Token)
		if t == "" && atHost(c.app.URL, "api.githubcopilot.com") { // GitHub doesn't let apps sign in by themselves, but its own tool on this computer is signed in
			if c.gh == "" {
				c.gh = gitHubKey()
			}
			t = c.gh
		}
		if t != "" {
			q.Header.Set("Authorization", "Bearer "+t)
		}
		res, err := web.Do(q)
		if err != nil {
			return nil, err
		}
		switch {
		case res.StatusCode < 300:
			return res, nil
		case res.StatusCode == 401 && try == 0 && c.app.Refresh != "":
			res.Body.Close()
			a, err := refreshToken(ctx, c.app)
			if err != nil {
				return nil, errSignIn
			}
			c.mu.Lock()
			c.app = a
			c.mu.Unlock()
		case res.StatusCode == 401:
			res.Body.Close()
			return nil, errSignIn
		default:
			raw, _ := io.ReadAll(io.LimitReader(res.Body, 300))
			res.Body.Close()
			return nil, fmt.Errorf("%s answered %d: %s", c.app.Name, res.StatusCode, raw)
		}
	}
}

// tApp keeps app tools out of the prompt: the bot searches for the one it needs and sees only that one's inputs.
func (r *Run) tApp(a map[string]any) (string, error) {
	S.Lock()
	var on []App
	for _, x := range S.Cfg.Apps {
		if !x.Off {
			on = append(on, x)
		}
	}
	S.Unlock()
	if len(on) == 0 {
		return "", errors.New("no apps are connected")
	}
	tool := argStr(a, "tool")
	if tool == "" {
		var docs, out []string
		var bad []string
		for _, x := range on {
			c, err := apps.get(r.ctx, x.ID)
			if err != nil {
				bad = append(bad, x.Name+": "+err.Error())
				continue
			}
			for _, t := range c.tools {
				docs = append(docs, x.Name+" "+strings.NewReplacer("_", " ", "-", " ").Replace(t.Name)+" "+t.Desc)
				out = append(out, fmt.Sprintf("%s/%s: %s\n  args: %s", x.Name, t.Name, clip(strings.ReplaceAll(t.Desc, "\n", " "), 200), slim(t.Schema)))
			}
		}
		var sb strings.Builder
		idx := rank(argStr(a, "q"), docs)
		if len(idx) == 0 {
			for i := range docs {
				idx = append(idx, i)
			}
		}
		for i, d := range idx {
			if i == 6 || sb.Len() > 4500 {
				fmt.Fprintf(&sb, "(%d more; search with other words)\n", len(idx)-i)
				break
			}
			sb.WriteString(out[d] + "\n")
		}
		for _, b := range bad {
			sb.WriteString("Not available, " + b + "\n")
		}
		return sb.String(), nil
	}
	appName, name, ok := strings.Cut(tool, "/")
	if !ok {
		return "", errors.New("tool must look like App/tool_name; search first")
	}
	for _, x := range on {
		if !strings.EqualFold(x.Name, appName) {
			continue
		}
		c, err := apps.get(r.ctx, x.ID)
		if err != nil {
			return "", err
		}
		for _, t := range c.tools {
			if t.Name != name {
				continue
			}
			args := a["args"]
			if s, ok := args.(string); ok { // some models send the object as text
				json.Unmarshal([]byte(s), &args)
			}
			if args == nil {
				args = map[string]any{}
			}
			show, _ := json.MarshalIndent(args, "", "  ")
			w := weighApp(name, string(show), t.Annotate.Destructive, t.Annotate.ReadOnly)
			title := map[string]string{"send": "Send this with ", "buy": "Buy this with ", "delete": "Delete this for good in ", "danger": "Do this in ", "": "Do this in "}[w.kind]
			text, err := r.permit(title+x.Name+"?", string(show), "app: "+x.Name+"/"+name, w, argStr(a, "ok"), true)
			if err != nil {
				return "", err
			}
			if text != string(show) {
				if err := json.Unmarshal([]byte(text), &args); err != nil {
					return "", errors.New("the edited values aren't valid JSON")
				}
			}
			raw, err := c.call(r.ctx, "tools/call", map[string]any{"name": name, "arguments": args})
			if err != nil {
				return "", err
			}
			var res struct {
				Content []struct{ Type, Text string } `json:"content"`
				Data    json.RawMessage               `json:"structuredContent"`
				IsError bool                          `json:"isError"`
			}
			json.Unmarshal(raw, &res)
			var parts []string
			for _, p := range res.Content {
				if p.Text != "" {
					parts = append(parts, p.Text)
				}
			}
			if len(parts) == 0 && len(res.Data) > 0 {
				parts = append(parts, string(res.Data))
			}
			s := strings.Join(parts, "\n")
			if res.IsError {
				return "", errors.New(clip(s, 1500))
			}
			return s, nil
		}
		return "", errors.New(x.Name + " has no tool " + name)
	}
	return "", errors.New("no app called " + appName)
}

// slim rewrites a JSON Schema as one short line.
func slim(raw json.RawMessage) string {
	var s struct {
		Props map[string]struct {
			Type any    `json:"type"`
			Desc string `json:"description"`
			Enum []any  `json:"enum"`
		} `json:"properties"`
		Need []string `json:"required"`
	}
	if json.Unmarshal(raw, &s) != nil || len(s.Props) == 0 {
		return "none"
	}
	need := map[string]bool{}
	for _, n := range s.Need {
		need[n] = true
	}
	var a, b []string
	for k, v := range s.Props {
		t := fmt.Sprint(v.Type)
		if len(v.Enum) > 0 {
			t = clip(strings.Trim(fmt.Sprint(v.Enum), "[]"), 80)
		}
		if need[k] {
			a = append(a, k+"* ("+t+") "+clip(v.Desc, 60))
		} else {
			b = append(b, k+" ("+t+")")
		}
	}
	return clip(strings.Join(append(a, b...), "; "), 700)
}

// ---- signing in to apps ----

type signIn struct {
	app      App
	verifier string
	redirect string
}

var (
	signMu sync.Mutex
	signs  = map[string]signIn{}
)

func getJSON(ctx context.Context, u string, v any) error {
	q, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	q.Header.Set("Accept", "application/json")
	res, err := web.Do(q)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s answered %d", u, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(v)
}

// beginSignIn finds the app's login server, registers Hench with it and returns the page to open.
func beginSignIn(ctx context.Context, a App, back int) (string, error) {
	if back == 0 {
		back = port
	}
	u, err := url.Parse(a.URL)
	if err != nil {
		return "", err
	}
	google := atHost(a.URL, ".googleapis.com")
	S.Lock()
	noKey := google && S.Cfg.GoogleID == ""
	S.Unlock()
	if noKey {
		return "", errors.New("Google wants a key of your own first")
	}
	origin := u.Scheme + "://" + u.Host
	server := origin
	var res struct {
		Servers []string `json:"authorization_servers"`
		Scopes  []string `json:"scopes_supported"`
	}
	for _, w := range []string{origin + "/.well-known/oauth-protected-resource" + strings.TrimRight(u.Path, "/"), origin + "/.well-known/oauth-protected-resource"} {
		if getJSON(ctx, w, &res) == nil && len(res.Servers) > 0 {
			server = strings.TrimRight(res.Servers[0], "/")
			break
		}
	}
	s, err := url.Parse(server)
	if err != nil {
		return "", err
	}
	var meta struct {
		Auth  string `json:"authorization_endpoint"`
		Token string `json:"token_endpoint"`
		Reg   string `json:"registration_endpoint"`
	}
	base := s.Scheme + "://" + s.Host
	for _, w := range []string{base + "/.well-known/oauth-authorization-server" + s.Path, server + "/.well-known/openid-configuration", base + "/.well-known/oauth-authorization-server"} {
		if getJSON(ctx, w, &meta) == nil && meta.Auth != "" {
			break
		}
	}
	if meta.Auth == "" || meta.Token == "" {
		return "", errors.New(a.Name + " doesn't offer browser sign-in here. Paste an access token instead.")
	}
	redirect := fmt.Sprintf("http://localhost:%d/oauth", back) // by name: several services refuse the number
	if google {
		S.Lock()
		a.Client, a.Secret, a.Back = S.Cfg.GoogleID, S.Cfg.GoogleKey, redirect
		S.Unlock()
		res.Scopes = nil // it lists every one it knows; ask only for what its guide says the tools need
		for _, x := range googleScopes[u.Host] {
			res.Scopes = append(res.Scopes, "https://www.googleapis.com/auth/"+x)
		}
	}
	if a.Client != "" && a.Back != "" && a.Back != redirect && meta.Reg != "" {
		a.Client, a.Secret = "", "" // registered from another computer; the address it returns to has to match
	}
	if a.Client == "" {
		if meta.Reg == "" {
			return "", errors.New(a.Name + " doesn't let new apps register themselves. Paste an access token instead.")
		}
		r, err := post(ctx, meta.Reg, map[string]any{"client_name": "Hench", "redirect_uris": []string{redirect}, "grant_types": []string{"authorization_code", "refresh_token"},
			"response_types": []string{"code"}, "token_endpoint_auth_method": "none"}, nil)
		if err != nil {
			return "", err
		}
		var c struct {
			ID     string `json:"client_id"`
			Secret string `json:"client_secret"`
		}
		err = json.NewDecoder(r.Body).Decode(&c)
		r.Body.Close()
		if err != nil || c.ID == "" {
			return "", errors.New("registering with " + a.Name + " failed")
		}
		a.Client, a.Back = c.ID, redirect
		if c.Secret != "" {
			a.Secret = seal(c.Secret)
		}
	}
	a.TokenEP = meta.Token
	state, ver := newID()+newID()+newID(), newID()+newID()+newID()+newID()
	h := sha256.Sum256([]byte(ver))
	signMu.Lock()
	signs[state] = signIn{a, ver, redirect}
	signMu.Unlock()
	q := url.Values{"response_type": {"code"}, "client_id": {a.Client}, "redirect_uri": {redirect}, "state": {state}, "resource": {a.URL},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(h[:])}, "code_challenge_method": {"S256"}}
	if len(res.Scopes) > 0 {
		q.Set("scope", strings.Join(res.Scopes, " "))
	}
	if google { // or the sign-in ends after an hour
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	sep := "?"
	if strings.Contains(meta.Auth, "?") {
		sep = "&"
	}
	return meta.Auth + sep + q.Encode(), nil
}

var googleScopes = map[string][]string{
	"gmailmcp.googleapis.com":    {"gmail.readonly", "gmail.compose", "gmail.modify"},
	"calendarmcp.googleapis.com": {"calendar.calendarlist.readonly", "calendar.events.freebusy", "calendar.events.readonly", "calendar.events"},
	"drivemcp.googleapis.com":    {"drive.readonly", "drive.file"},
	"sheetsmcp.googleapis.com":   {"drive.readonly", "drive.file", "spreadsheets.readonly", "spreadsheets"},
}

// atHost says whether an address is on that host. One that starts with a dot matches everything under it.
func atHost(addr, host string) bool {
	u, err := url.Parse(addr)
	return err == nil && u.Scheme == "https" && (u.Host == host || host[0] == '.' && strings.HasSuffix(u.Host, host))
}

func tokenCall(ctx context.Context, a App, f url.Values) (App, error) {
	f.Set("client_id", a.Client)
	f.Set("resource", a.URL)
	if a.Secret != "" {
		f.Set("client_secret", unseal(a.Secret))
	}
	q, err := http.NewRequestWithContext(ctx, "POST", a.TokenEP, strings.NewReader(f.Encode()))
	if err != nil {
		return a, err
	}
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	q.Header.Set("Accept", "application/json")
	res, err := web.Do(q)
	if err != nil {
		return a, err
	}
	defer res.Body.Close()
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		In      int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&t); err != nil || t.Access == "" {
		return a, fmt.Errorf("sign-in was refused (%d)", res.StatusCode)
	}
	a.Token = seal(t.Access)
	if t.Refresh != "" {
		a.Refresh = seal(t.Refresh)
	}
	if t.In > 0 {
		a.Expires = time.Now().Unix() + t.In
	}
	S.Lock()
	for i := range S.Cfg.Apps {
		if S.Cfg.Apps[i].ID == a.ID {
			S.Cfg.Apps[i] = a
		}
	}
	S.save("config")
	S.Unlock()
	return a, nil
}

func refreshToken(ctx context.Context, a App) (App, error) {
	return tokenCall(ctx, a, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {unseal(a.Refresh)}})
}

func finishSignIn(w http.ResponseWriter, q *http.Request) {
	signMu.Lock()
	s, ok := signs[q.FormValue("state")]
	delete(signs, q.FormValue("state"))
	signMu.Unlock()
	msg := "Connected. You can close this tab."
	if !ok || q.FormValue("code") == "" {
		msg = "That sign-in didn't go through. Close this tab and try again from Hench."
	} else if _, err := tokenCall(q.Context(), s.app, url.Values{"grant_type": {"authorization_code"}, "code": {q.FormValue("code")}, "redirect_uri": {s.redirect}, "code_verifier": {s.verifier}}); err != nil {
		msg = "Sign-in failed. Close this tab and try again from Hench."
	} else {
		apps.drop(s.app.ID)
		go func() { // try it right away, so the window can say it works
			ctx, stop := context.WithTimeout(context.Background(), time.Minute)
			defer stop()
			apps.get(ctx, s.app.ID)
			hub.send(map[string]any{"type": "config"})
		}()
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><title>Hench</title><body style="font:18px system-ui;background:#17181b;color:#f1f1ef;display:grid;place-items:center;height:100vh;margin:0">%s`, msg)
}

// ---- Hench's own tools, served to Claude Code and Codex ----

func serveMCP(w http.ResponseWriter, q *http.Request) {
	runMu.Lock()
	r := byKey[q.PathValue("key")]
	runMu.Unlock()
	if r == nil {
		http.Error(w, "gone", http.StatusNotFound)
		return
	}
	if q.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var m rpc
	if json.NewDecoder(io.LimitReader(q.Body, 20<<20)).Decode(&m) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(m.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var result any
	switch m.Method {
	case "initialize":
		var p struct {
			V string `json:"protocolVersion"`
		}
		json.Unmarshal(m.Params, &p)
		if p.V == "" {
			p.V = "2025-06-18"
		}
		result = map[string]any{"protocolVersion": p.V, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "h", "version": version}}
	case "tools/list":
		S.Lock()
		b := S.bot(r.Bot)
		S.Unlock()
		list := []map[string]any{}
		if b != nil {
			for _, t := range toolset(b) {
				list = append(list, map[string]any{"name": t.Name, "description": t.Desc, "inputSchema": t.schema()})
			}
		}
		result = map[string]any{"tools": list}
	case "tools/call":
		var p struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"arguments"`
		}
		json.Unmarshal(m.Params, &p)
		text := r.exec(p.Name, p.Args)
		content := []map[string]string{{"type": "text", "text": text}}
		for _, i := range r.taken() {
			content = append(content, map[string]string{"type": "image", "data": i.B64, "mimeType": i.Mime})
		}
		result = map[string]any{"content": content, "isError": strings.HasPrefix(text, "Error: ")}
	case "ping":
		result = map[string]any{}
	}
	w.Header().Set("Content-Type", "application/json")
	if result == nil {
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32601, "message": "not supported"}})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
}
