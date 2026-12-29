package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type Img struct{ Mime, B64 string }

type Call struct {
	ID   string
	Name string
	Args json.RawMessage
}

type LMsg struct {
	Role   string // user, assistant, tool
	Text   string
	Imgs   []Img
	Calls  []Call
	CallID string
	Raw    json.RawMessage // Anthropic blocks, replayed untouched so thinking signatures stay valid
}

type Req struct {
	System string
	Tools  []Tool
	Msgs   []LMsg
	Model  string
	Effort string
	MCP    string // URL the CLI engines call back for tools
	Dir    string
	Live   func(send func(text string) bool) // gets the way to say something while it works. That's false once it's too late
}

type Res struct {
	Text  string
	Calls []Call
	Raw   json.RawMessage
	Usage Usage
}

// Sink receives output as it arrives. Say marks the end of one bubble.
type Sink struct {
	Delta func(string)
	Say   func(string)
	Reads func() // the AI starts on the next answer, with everything it got so far
}

var web = &http.Client{Timeout: 15 * time.Minute}

type apiError struct {
	code int
	msg  string
}

func (e apiError) Error() string { return e.msg }

func ask(ctx context.Context, p Provider, r Req, sink Sink) (Res, error) {
	if r.Model == "" {
		r.Model = p.Model
	}
	switch p.Kind {
	case "claude-cli":
		return claudeCLI(ctx, r, sink)
	case "codex-cli":
		return codexCLI(ctx, r, sink)
	}
	if r.Model == "" {
		return Res{}, errors.New("no model picked for " + p.Name + ". Pick one in Settings, Models.")
	}
	call := openAI
	if p.Kind == "anthropic" {
		call = anthropic
	}
	var err error
	for try := 0; try < 4; try++ {
		var res Res
		started := false
		s := Sink{Delta: func(t string) { started = true; sink.Delta(t) }, Say: sink.Say}
		res, err = call(ctx, p, r, s)
		if err == nil || ctx.Err() != nil || started {
			return res, err
		}
		var ae apiError
		if errors.As(err, &ae) {
			if ae.code == 400 && r.Effort != "" {
				r.Effort = "" // model has no effort setting
				continue
			}
			if ae.code != 429 && ae.code != 529 && ae.code < 500 {
				return res, err
			}
		}
		select {
		case <-time.After(time.Duration(1<<try) * time.Second):
		case <-ctx.Done():
			return Res{}, ctx.Err()
		}
	}
	return Res{}, err
}

func post(ctx context.Context, url string, body any, head map[string]string) (*http.Response, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	q, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	q.Header.Set("Content-Type", "application/json")
	for k, v := range head {
		q.Header.Set(k, v)
	}
	res, err := web.Do(q)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4000))
		var e struct {
			Error json.RawMessage `json:"error"`
		}
		msg := string(raw)
		if json.Unmarshal(raw, &e) == nil && len(e.Error) > 0 {
			var o struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(e.Error, &o) == nil && o.Message != "" {
				msg = o.Message
			} else {
				msg = strings.Trim(string(e.Error), `"`)
			}
		}
		return nil, apiError{res.StatusCode, fmt.Sprintf("%d: %s", res.StatusCode, clip(msg, 400))}
	}
	return res, nil
}

// sse calls fn with the data of every server-sent event.
func sse(body io.Reader, fn func([]byte) error) error {
	r := bufio.NewReaderSize(body, 64<<10)
	for {
		line, err := r.ReadBytes('\n')
		if d, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:")); ok {
			d = bytes.TrimSpace(d)
			if string(d) == "[DONE]" {
				return nil
			}
			if e := fn(d); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func bearer(p Provider) map[string]string {
	if p.Key == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + p.Key}
}

func openAI(ctx context.Context, p Provider, r Req, sink Sink) (Res, error) {
	type m = map[string]any
	msgs := []m{{"role": "system", "content": r.System}}
	pictures := func(role, text string, imgs []Img) {
		parts := []m{{"type": "text", "text": text}}
		for _, i := range imgs {
			parts = append(parts, m{"type": "image_url", "image_url": m{"url": "data:" + i.Mime + ";base64," + i.B64}})
		}
		msgs = append(msgs, m{"role": role, "content": parts})
	}
	var seen []Img // a tool's answer can't hold a picture here, so it follows once all of them have answered
	for n, x := range r.Msgs {
		switch {
		case x.Role == "tool":
			msgs = append(msgs, m{"role": "tool", "tool_call_id": x.CallID, "content": x.Text})
			if seen = append(seen, x.Imgs...); len(seen) > 0 && (n+1 == len(r.Msgs) || r.Msgs[n+1].Role != "tool") {
				pictures("user", "[The picture the screen tool took. Not a message from the user.]", seen)
				seen = nil
			}
		case len(x.Calls) > 0:
			var calls []m
			for _, c := range x.Calls {
				calls = append(calls, m{"id": c.ID, "type": "function", "function": m{"name": c.Name, "arguments": string(c.Args)}})
			}
			msgs = append(msgs, m{"role": "assistant", "content": x.Text, "tool_calls": calls})
		case len(x.Imgs) > 0:
			pictures(x.Role, x.Text, x.Imgs)
		default:
			msgs = append(msgs, m{"role": x.Role, "content": x.Text})
		}
	}
	body := m{"model": r.Model, "messages": msgs, "stream": true, "stream_options": m{"include_usage": true}}
	if len(r.Tools) > 0 {
		var ts []m
		for _, t := range r.Tools {
			ts = append(ts, m{"type": "function", "function": m{"name": t.Name, "description": t.Desc, "parameters": t.schema()}})
		}
		body["tools"] = ts
	}
	if r.Effort != "" {
		body["reasoning_effort"] = r.Effort
	}
	res, err := post(ctx, strings.TrimRight(p.URL, "/")+"/chat/completions", body, bearer(p))
	if err != nil {
		return Res{}, err
	}
	defer res.Body.Close()
	var out Res
	type part struct {
		id, name string
		args     strings.Builder
	}
	parts := map[int]*part{}
	var text strings.Builder
	err = sse(res.Body, func(d []byte) error {
		var e struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				Prompt     int `json:"prompt_tokens"`
				Completion int `json:"completion_tokens"`
				Details    struct {
					Cached int `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
			} `json:"usage"`
		}
		if json.Unmarshal(d, &e) != nil {
			return nil
		}
		if e.Error != nil {
			return errors.New(e.Error.Message)
		}
		if e.Usage != nil {
			out.Usage = Usage{In: e.Usage.Prompt, Out: e.Usage.Completion, Cached: e.Usage.Details.Cached, Calls: 1}
		}
		for _, c := range e.Choices {
			if c.Delta.Content != "" {
				text.WriteString(c.Delta.Content)
				sink.Delta(c.Delta.Content)
			}
			for _, t := range c.Delta.ToolCalls {
				q := parts[t.Index]
				if q == nil {
					q = &part{}
					parts[t.Index] = q
				}
				if t.ID != "" {
					q.id = t.ID
				}
				if t.Function.Name != "" {
					q.name = t.Function.Name
				}
				q.args.WriteString(t.Function.Arguments)
			}
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	keys := make([]int, 0, len(parts))
	for k := range parts {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		q := parts[k]
		a := q.args.String()
		if strings.TrimSpace(a) == "" {
			a = "{}"
		}
		if q.id == "" {
			q.id = "c" + newID()
		}
		if !json.Valid([]byte(a)) {
			b, _ := json.Marshal(map[string]string{"_bad": a})
			a = string(b)
		}
		out.Calls = append(out.Calls, Call{q.id, q.name, json.RawMessage(a)})
	}
	out.Text = text.String()
	return out, nil
}

func anthropic(ctx context.Context, p Provider, r Req, sink Sink) (Res, error) {
	type m = map[string]any
	eph := m{"type": "ephemeral"}
	var msgs []m
	push := func(role string, parts []m) {
		if n := len(msgs); n > 0 && msgs[n-1]["role"] == role {
			if have, ok := msgs[n-1]["content"].([]m); ok {
				msgs[n-1]["content"] = append(have, parts...)
				return
			}
		}
		msgs = append(msgs, m{"role": role, "content": parts})
	}
	for _, x := range r.Msgs {
		switch {
		case x.Role == "tool":
			var what any = x.Text
			if len(x.Imgs) > 0 {
				parts := []m{{"type": "text", "text": x.Text}}
				for _, i := range x.Imgs {
					parts = append(parts, m{"type": "image", "source": m{"type": "base64", "media_type": i.Mime, "data": i.B64}})
				}
				what = parts
			}
			push("user", []m{{"type": "tool_result", "tool_use_id": x.CallID, "content": what}})
		case len(x.Raw) > 0:
			msgs = append(msgs, m{"role": "assistant", "content": x.Raw})
		default:
			var parts []m
			for _, i := range x.Imgs {
				parts = append(parts, m{"type": "image", "source": m{"type": "base64", "media_type": i.Mime, "data": i.B64}})
			}
			if strings.TrimSpace(x.Text) != "" {
				parts = append(parts, m{"type": "text", "text": x.Text})
			}
			if len(parts) > 0 {
				push(x.Role, parts)
			}
		}
	}
	// Cache everything up to the newest message; the next step reads it back at a tenth of the price.
	if n := len(msgs); n > 0 {
		if parts, ok := msgs[n-1]["content"].([]m); ok {
			parts[len(parts)-1]["cache_control"] = eph
		}
	}
	body := m{"model": r.Model, "max_tokens": 16000, "stream": true, "messages": msgs,
		"system": []m{{"type": "text", "text": r.System, "cache_control": eph}}}
	if len(r.Tools) > 0 {
		var ts []m
		for _, t := range r.Tools {
			ts = append(ts, m{"name": t.Name, "description": t.Desc, "input_schema": t.schema()})
		}
		body["tools"] = ts
	}
	if r.Effort != "" {
		body["output_config"] = m{"effort": r.Effort}
	}
	url := strings.TrimRight(p.URL, "/")
	if url == "" {
		url = "https://api.anthropic.com/v1"
	}
	res, err := post(ctx, url+"/messages", body, map[string]string{"x-api-key": p.Key, "anthropic-version": "2023-06-01"})
	if err != nil {
		return Res{}, err
	}
	defer res.Body.Close()
	var out Res
	var blocks []m
	var buf []*strings.Builder
	var text strings.Builder
	stop := ""
	err = sse(res.Body, func(d []byte) error {
		var e struct {
			Type    string `json:"type"`
			Index   int    `json:"index"`
			Block   m      `json:"content_block"`
			Message struct {
				Usage struct {
					In    int `json:"input_tokens"`
					Read  int `json:"cache_read_input_tokens"`
					Write int `json:"cache_creation_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage struct {
				Out int `json:"output_tokens"`
			} `json:"usage"`
			Delta struct {
				Type      string `json:"type"`
				Text      string `json:"text"`
				Thinking  string `json:"thinking"`
				Signature string `json:"signature"`
				Partial   string `json:"partial_json"`
				Stop      string `json:"stop_reason"`
			} `json:"delta"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(d, &e) != nil {
			return nil
		}
		switch e.Type {
		case "error":
			return errors.New(e.Error.Message)
		case "message_start":
			u := e.Message.Usage
			out.Usage = Usage{In: u.In + u.Read + u.Write, Cached: u.Read, Calls: 1}
		case "message_delta":
			out.Usage.Out = e.Usage.Out
			stop = e.Delta.Stop
		case "content_block_start":
			blocks = append(blocks, e.Block)
			buf = append(buf, &strings.Builder{})
		case "content_block_delta":
			if e.Index >= len(blocks) {
				return nil
			}
			b := blocks[e.Index]
			switch e.Delta.Type {
			case "text_delta":
				buf[e.Index].WriteString(e.Delta.Text)
				text.WriteString(e.Delta.Text)
				sink.Delta(e.Delta.Text)
			case "thinking_delta":
				buf[e.Index].WriteString(e.Delta.Thinking)
			case "signature_delta":
				b["signature"] = e.Delta.Signature
			case "input_json_delta":
				buf[e.Index].WriteString(e.Delta.Partial)
			}
		case "content_block_stop":
			if e.Index >= len(blocks) {
				return nil
			}
			b, s := blocks[e.Index], buf[e.Index].String()
			switch b["type"] {
			case "text":
				b["text"] = s
			case "thinking":
				b["thinking"] = s
			case "tool_use":
				if !json.Valid([]byte(s)) {
					s = "{}"
				}
				b["input"] = json.RawMessage(s)
				id, _ := b["id"].(string)
				name, _ := b["name"].(string)
				out.Calls = append(out.Calls, Call{id, name, json.RawMessage(s)})
			}
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	keep := blocks[:0]
	for _, b := range blocks {
		if t, ok := b["text"].(string); b["type"] == "text" && ok && strings.TrimSpace(t) == "" {
			continue // the API rejects empty text blocks on replay
		}
		keep = append(keep, b)
	}
	if stop == "max_tokens" && len(out.Calls) > 0 {
		return out, errors.New("the reply was cut off mid-action. Ask for a smaller piece.")
	}
	out.Raw, _ = json.Marshal(keep)
	out.Text = text.String()
	return out, nil
}

// flat turns a conversation into one prompt for the CLI engines, which only take user turns.
func flat(msgs []LMsg) (string, []Img) {
	if len(msgs) == 0 {
		return "", nil
	}
	last := msgs[len(msgs)-1]
	if len(msgs) == 1 {
		return last.Text, last.Imgs
	}
	var sb strings.Builder
	sb.WriteString("<chat_so_far>\n")
	for _, m := range msgs[:len(msgs)-1] {
		who := "User"
		if m.Role == "assistant" {
			who = "You"
		}
		fmt.Fprintf(&sb, "%s: %s\n", who, m.Text)
	}
	sb.WriteString("</chat_so_far>\n\n")
	sb.WriteString(last.Text)
	return sb.String(), last.Imgs
}

func findCLI(name string) string {
	if p := os.Getenv("HENCH_" + strings.ToUpper(name)); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, c := range []string{
		filepath.Join(home, ".local", "bin", name+".exe"),
		filepath.Join(home, ".local", "bin", name), // the rest of this line is for Macs
		filepath.Join("/opt/homebrew/bin", name), filepath.Join("/usr/local/bin", name), filepath.Join(home, ".claude", "local", name),
		filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", name+".exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "GitHub CLI", name+".exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", name+".exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "OpenAI", "Codex", "bin", name+".exe"),
	} {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if p := "/Applications/Tailscale.app/Contents/MacOS/Tailscale"; name == "tailscale" && runtime.GOOS == "darwin" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p := filepath.Join(os.Getenv("APPDATA"), "npm", name+".cmd"); name != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func claudeCLI(ctx context.Context, r Req, sink Sink) (Res, error) {
	bin := findCLI("claude")
	if bin == "" {
		return Res{}, errors.New("Claude Code isn't installed. Get it from claude.com/claude-code, run it once to sign in, then try again.")
	}
	tmp, err := os.MkdirTemp("", "hench")
	if err != nil {
		return Res{}, err
	}
	defer os.RemoveAll(tmp)
	sys, mcp := filepath.Join(tmp, "system.txt"), filepath.Join(tmp, "mcp.json")
	os.WriteFile(sys, []byte(r.System), 0600)
	servers := map[string]any{}
	tools := "WebSearch"
	if r.MCP != "" {
		servers["h"] = map[string]string{"type": "http", "url": r.MCP}
	} else {
		tools = ""
	}
	b, _ := json.Marshal(map[string]any{"mcpServers": servers})
	os.WriteFile(mcp, b, 0600)
	args := []string{"-p", "--output-format=stream-json", "--input-format=stream-json", "--verbose", "--include-partial-messages",
		"--system-prompt-file=" + sys, "--strict-mcp-config", "--mcp-config=" + mcp, "--setting-sources=", "--no-session-persistence",
		"--disable-slash-commands", "--tools=" + tools, "--allowedTools=mcp__h,WebSearch"}
	if r.Model != "" {
		args = append(args, "--model="+r.Model)
	}
	if r.Effort != "" {
		args = append(args, "--effort="+r.Effort)
	}
	prompt, imgs := flat(r.Msgs)
	parts := []map[string]any{}
	for _, i := range imgs {
		parts = append(parts, map[string]any{"type": "image", "source": map[string]string{"type": "base64", "media_type": i.Mime, "data": i.B64}})
	}
	parts = append(parts, map[string]any{"type": "text", "text": prompt})
	in, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": parts}})

	var out Res
	var fail string
	asks := false
	var feed io.Reader = bytes.NewReader(append(in, '\n'))
	enough := func() {}
	if r.Live != nil { // what the user writes meanwhile goes in the same way as the first message, so it's really theirs and not a line in a tool's result
		pr, pw := io.Pipe()
		var mu sync.Mutex
		over := false
		feed = open{pr, pw}
		enough = func() {
			mu.Lock()
			defer mu.Unlock()
			over = true
			pw.Close() // what's in there already still gets its answer
		}
		defer enough()
		go pw.Write(append(in, '\n'))
		r.Live(func(text string) bool {
			mu.Lock()
			defer mu.Unlock()
			b, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []map[string]any{{"type": "text", "text": text}}}})
			if over {
				return false
			}
			_, err := pw.Write(append(b, '\n'))
			return err == nil
		})
	}
	err = runCLI(ctx, bin, args, r.Dir, feed, []string{"ENABLE_TOOL_SEARCH=false", "MCP_TOOL_TIMEOUT=3600000", "MCP_TIMEOUT=20000",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "DISABLE_AUTOUPDATER=1"}, func(line []byte) {
		var e struct {
			Type    string `json:"type"`
			Status  string `json:"status"`
			IsError bool   `json:"is_error"`
			Result  string `json:"result"`
			Event   struct {
				Type  string `json:"type"`
				Delta struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"delta"`
			} `json:"event"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
			Usage struct {
				In    int `json:"input_tokens"`
				Read  int `json:"cache_read_input_tokens"`
				Write int `json:"cache_creation_input_tokens"`
				Out   int `json:"output_tokens"`
			} `json:"usage"`
			Turns int `json:"num_turns"`
		}
		if json.Unmarshal(line, &e) != nil {
			return
		}
		switch e.Type {
		case "rate_limit_event":
			planFrom(line)
		case "system":
			if e.Status == "requesting" && sink.Reads != nil { // what comes in from now on it only sees the next time
				asks = true
				sink.Reads()
			}
		case "stream_event":
			if e.Event.Type == "message_start" && sink.Reads != nil && !asks {
				sink.Reads()
			}
			if e.Event.Delta.Type == "text_delta" {
				sink.Delta(e.Event.Delta.Text)
			}
		case "assistant":
			var parts []struct{ Type, Text string }
			json.Unmarshal(e.Message.Content, &parts)
			for _, p := range parts {
				if p.Type == "text" && strings.TrimSpace(p.Text) != "" {
					out.Text = p.Text
					sink.Say(p.Text)
				}
			}
		case "result":
			u := e.Usage
			out.Usage.add(Usage{In: u.In + u.Read + u.Write, Cached: u.Read, Out: u.Out, Calls: max(1, e.Turns)})
			enough()
			if e.IsError {
				fail = e.Result
				if fail == "" {
					fail = "Claude Code stopped without an answer."
				}
			}
		}
	})
	if fail != "" {
		return out, errors.New(clip(fail, 400))
	}
	return out, err
}

// codexDiet turns off the parts of Codex that Hench replaces. It cuts what every message sends from 48 KB to about 14 KB.
var codexDiet = func() []string {
	a := []string{"--no-subagents", "--no-read-memories", "-c", "include_permissions_instructions=false", "-c", "include_environment_context=false",
		"-c", "skills.include_instructions=false"}
	for _, f := range strings.Fields("apps browser_use browser_use_external computer_use goals image_generation in_app_browser multi_agent plugins remote_plugin shell_tool unified_exec view_image sleep_tool skill_mcp_dependency_install tool_suggest hooks shell_snapshot workspace_dependencies defer_async_user_messaging") {
		a = append(a, "--disable", f)
	}
	return a
}()

func codexCLI(ctx context.Context, r Req, sink Sink) (Res, error) {
	res, err := codexRun(ctx, r, sink, codexDiet)
	// Another Codex version may not know one of these switches and quits before doing anything. Then run it plain.
	if err != nil && ctx.Err() == nil && res.Text == "" && regexp.MustCompile(`(?i)unknown|unexpected argument|unrecognized|invalid value`).MatchString(err.Error()) {
		return codexRun(ctx, r, sink, nil)
	}
	return res, err
}

func codexRun(ctx context.Context, r Req, sink Sink, diet []string) (Res, error) {
	bin := findCLI("codex")
	if bin == "" {
		return Res{}, errors.New("Codex isn't installed. Get it from openai.com/codex, run it once to sign in, then try again.")
	}
	tmp, err := os.MkdirTemp("", "hench")
	if err != nil {
		return Res{}, err
	}
	defer os.RemoveAll(tmp)
	sys := filepath.Join(tmp, "system.md")
	os.WriteFile(sys, []byte(r.System), 0600)
	// Values without quotes: Codex reads what isn't TOML as plain text, and quotes don't survive npm's .cmd launcher.
	args := []string{"exec", "--json", "--skip-git-repo-check", "--ephemeral", "--ignore-user-config", "--ignore-rules", "-s", "read-only",
		"-c", "model_instructions_file=" + filepath.ToSlash(sys), "-c", "project_doc_max_bytes=0"}
	args = append(args, diet...)
	if r.MCP != "" {
		args = append(args, "-c", "mcp_servers.h.url="+r.MCP, "-c", "mcp_servers.h.tool_timeout_sec=3600", "-c", "mcp_servers.h.default_tools_approval_mode=approve")
	}
	if r.Model != "" {
		args = append(args, "-m", r.Model)
	}
	if r.Effort != "" {
		args = append(args, "-c", "model_reasoning_effort="+r.Effort)
	}
	prompt, imgs := flat(r.Msgs)
	for i, im := range imgs {
		b, _ := base64.StdEncoding.DecodeString(im.B64)
		p := filepath.Join(tmp, fmt.Sprintf("image%d.%s", i, strings.TrimPrefix(im.Mime, "image/")))
		os.WriteFile(p, b, 0600)
		args = append(args, "-i", p)
	}
	args = append(args, "-")
	var out Res
	var fail string
	err = runCLI(ctx, bin, args, r.Dir, strings.NewReader(prompt), nil, func(line []byte) {
		var e struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Item    struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
			Usage struct {
				In     int `json:"input_tokens"`
				Cached int `json:"cached_input_tokens"`
				Out    int `json:"output_tokens"`
			} `json:"usage"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &e) != nil {
			return
		}
		switch e.Type {
		case "item.completed":
			if e.Item.Type == "agent_message" && strings.TrimSpace(e.Item.Text) != "" {
				out.Text = e.Item.Text
				sink.Say(e.Item.Text)
			}
		case "turn.completed":
			out.Usage = Usage{In: e.Usage.In, Cached: e.Usage.Cached, Out: e.Usage.Out, Calls: 1}
			fail = ""
		case "turn.failed":
			fail = e.Error.Message
		case "error":
			fail = e.Message
		}
	})
	if fail != "" {
		return out, errors.New(clip(fail, 400))
	}
	return out, err
}

// open is an input that stays open while the program works.
type open struct {
	io.Reader
	w *io.PipeWriter
}

func (o open) Close() error { return o.w.Close() }

func runCLI(ctx context.Context, bin string, args []string, dir string, in io.Reader, env []string, line func([]byte)) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = in
	var errs tail
	cmd.Stderr = &errs
	quiet(cmd)
	cmd.Cancel = func() error { return killTree(cmd) }
	cmd.WaitDelay = 3 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r := bufio.NewReaderSize(out, 64<<10)
	for {
		l, err := r.ReadBytes('\n')
		if len(l) > 1 {
			line(l)
		}
		if err != nil {
			break
		}
	}
	if c, ok := in.(io.Closer); ok {
		c.Close() // or Wait would wait for more of it
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%s: %s", filepath.Base(bin), clip(strings.TrimSpace(errs.String()+" "+err.Error()), 400))
	}
	return nil
}

// tail keeps the last few kilobytes written to it.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = append([]byte(nil), t.b[len(t.b)-4096:]...)
	}
	return len(p), nil
}
func (t *tail) String() string { return string(t.b) }

func listModels(p Provider) ([]string, error) {
	switch p.Kind {
	case "claude-cli":
		return []string{"haiku", "sonnet", "opus", "fable"}, nil
	case "codex-cli":
		return nil, nil
	}
	url, head := strings.TrimRight(p.URL, "/"), bearer(p)
	if p.Kind == "anthropic" {
		if url == "" {
			url = "https://api.anthropic.com/v1"
		}
		head = map[string]string{"x-api-key": p.Key, "anthropic-version": "2023-06-01"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	q, err := http.NewRequestWithContext(ctx, "GET", url+"/models", nil)
	if err != nil {
		return nil, err
	}
	for k, v := range head {
		q.Header.Set(k, v)
	}
	res, err := web.Do(q)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return nil, fmt.Errorf("%d: %s", res.StatusCode, b)
	}
	var l struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&l); err != nil {
		return nil, err
	}
	var ids []string
	for _, d := range l.Data {
		ids = append(ids, d.ID)
	}
	sort.Strings(ids)
	return ids, nil
}

// makeImage returns a new image from the provider's image model.
func makeImage(ctx context.Context, p Provider, prompt string) ([]byte, error) {
	res, err := post(ctx, strings.TrimRight(p.URL, "/")+"/images/generations", map[string]any{"model": p.Image, "prompt": prompt, "n": 1}, bearer(p))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var o struct {
		Data []struct {
			URL string `json:"url"`
			B64 string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 60<<20)).Decode(&o); err != nil {
		return nil, err
	}
	if len(o.Data) == 0 {
		return nil, errors.New("no image came back")
	}
	if o.Data[0].B64 != "" {
		return base64.StdEncoding.DecodeString(o.Data[0].B64)
	}
	b, _, err := getPublic(ctx, o.Data[0].URL, 40<<20)
	return b, err
}
