package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Tool struct {
	Name, Desc string
	Args       string // "name:type! what it is; ..." where ! means required
	fn         func(*Run, map[string]any) (string, error)
}

// schema turns the short argument notation into JSON Schema.
func (t Tool) schema() map[string]any {
	props, need := map[string]any{}, []string{}
	for _, a := range strings.Split("doing:str!; "+t.Args, ";") {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		head, desc, _ := strings.Cut(a, " ")
		name, typ, _ := strings.Cut(head, ":")
		if strings.HasSuffix(typ, "!") {
			typ = strings.TrimSuffix(typ, "!")
			need = append(need, name)
		}
		var p map[string]any
		switch typ {
		case "int":
			p = map[string]any{"type": "integer"}
		case "bool":
			p = map[string]any{"type": "boolean"}
		case "list":
			p = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
		case "obj":
			p = map[string]any{"type": "object"}
		default:
			p = map[string]any{"type": "string"}
		}
		if desc != "" {
			p["description"] = desc
		}
		props[name] = p
	}
	s := map[string]any{"type": "object", "properties": props}
	if len(need) > 0 {
		s["required"] = need
	}
	return s
}

var tools []Tool

func init() {
	tools = []Tool{
		{"run", "Run a PowerShell command on the user's PC.", "cmd:str!; dir:str; seconds:int time limit, default 120; ok:str the user's exact words, if they already told you to send or buy this", (*Run).tRun},
		{"wait", "Wait for something slow: an upload, download, render or install. Costs nothing.", "check:str a command that only looks, run again and again, printing done once it's finished; seconds:int up to 240, then call it again; dir:str", (*Run).tWait},
		{"read", "Read a file (text, code, pdf, docx, xlsx, pptx, picture) or list a folder.", "path:str!; from:int character offset", (*Run).tRead},
		{"write", "Create or replace a file. Relative paths go in your folder.", "path:str!; text:str!", (*Run).tWrite},
		{"edit", "Replace one exact snippet in a file.", "path:str!; old:str!; new:str!", (*Run).tEdit},
		{"find", "Search a folder by file name, or inside files with text=true.", "q:str!; dir:str; text:bool", (*Run).tFind},
		{"web", "Search the web, or read a page when q is a URL.", "q:str!; from:int character offset", (*Run).tWeb},
		{"remember", "Save one lasting fact, rule or preference.", "fact:str!; shared:bool about the user, for every bot; forget:bool delete the fact instead", (*Run).tRemember},
		{"recall", "Search your memory, your files and old messages.", "q:str!", (*Run).tRecall},
		{"skill", "Load a skill's steps, or save one when steps is given.", "name:str!; steps:str; use:str one line on when to use it; shared:bool for every bot", (*Run).tSkill},
		{"routine", "Manage work that runs by itself.", "op:str! list, save, pause, resume or delete; name:str; do:str instructions; when:str 'every 30m', 'weekdays 08:00', 'mon,thu 09:30', 'daily 21:00', '2026-01-31 14:00', 'webhook', or 'watch <url or file> every 15m' (only runs on a change)", (*Run).tRoutine},
		{"bot", "Give another bot its part, or have it message you once something is done. \"I want you to\" means you: keep that job and tell the other only what's meant for it. A new name plus label and instructions makes a bot. Your own name plus instructions replaces yours: give them all.", "to:str!; job:str; label:str 1 to 3 words; instructions:str; ok:str user's words asking to change yours", (*Run).tBot},
		{"show", "Put a file in the chat, or make or update a page (one self-contained HTML file, like a report or tracker). A page button can start a routine: parent.postMessage({run:'routine name'},'*').", "path:str; page:str page title; html:str", (*Run).tShow},
		{"ask", "Ask the user something and stop until they answer.", "q:str!; options:list; secret:str name to store a password or key under; run gets it as $env:NAME on Windows, $NAME on a Mac", (*Run).tAsk},
	}
}

var imageTool = Tool{"image", "Make an image.", "prompt:str!; name:str file name", (*Run).tImage}
var copyTool = Tool{"copy", "Copy a file between computers.", "path:str!; on:str computer it's on; to:str! computer; dest:str", (*Run).tCopy}

// remote tools can work on another computer when one is linked.
var remote = map[string]bool{"run": true, "wait": true, "read": true, "write": true, "edit": true, "find": true, "show": true, "screen": true}
var appTool = Tool{"app", "Use the user's connected apps. Without a tool name it lists matching tools.", "q:str words to look for; tool:str; args:obj; ok:str same as for run", (*Run).tApp}

// toolset leaves out tools that can't do anything yet, since every definition costs tokens on every message.
func toolset(b *Bot) []Tool {
	S.Lock()
	defer S.Unlock()
	ts := append([]Tool{}, tools...)
	if runtime.GOOS != "windows" || len(S.Cfg.Devices) > 0 {
		ts[0].Desc = "Run a shell command: zsh on a Mac, PowerShell on Windows."
	}
	if S.Cfg.Screen != "off" && b.Access != "off" && (screenWorks || len(S.Cfg.Devices) > 0) {
		ts = append(ts, screenTool)
	}
	if len(S.Cfg.Devices) > 0 {
		for i := range ts {
			if remote[ts[i].Name] {
				ts[i].Args += "; on:str computer"
			}
		}
		ts = append(ts, copyTool)
	}
	for _, a := range S.Cfg.Apps {
		if !a.Off {
			ts = append(ts, appTool)
			break
		}
	}
	if p := S.provider(b.Provider); p != nil && p.Image != "" {
		ts = append(ts, imageTool)
	}
	return ts
}

// exec runs one tool call and returns text for the model, however badly it goes.
func (r *Run) exec(name string, raw json.RawMessage) string {
	a := map[string]any{}
	json.Unmarshal(raw, &a)
	var t *Tool
	for _, x := range append(append([]Tool{}, tools...), appTool, imageTool, copyTool, screenTool) {
		if x.Name == name {
			t = &x
			break
		}
	}
	if t == nil {
		return "Error: there is no tool called " + name
	}
	if _, bad := a["_bad"]; bad {
		return "Error: the arguments weren't valid JSON. Try again."
	}
	what := describe(name, a)
	if d, _ := deviceNamed(argStr(a, "on")); d != nil && remote[name] {
		what += d.on()
	}
	if name != "screen" && name != "remember" && name != "ask" { // it went on without the screen, so nobody needs to see what's on there
		r.mu.Lock()
		r.eye = nil
		r.mu.Unlock()
		r.leaveScreens(true)
	}
	r.status(redact(label(name, a)), name)
	delete(a, "doing")
	if !slow[name] {
		return r.heard(r.do(t, a, what))
	}
	g := &going{what: what, done: make(chan struct{})}
	go func() {
		defer close(g.done)
		defer func() {
			if p := recover(); p != nil {
				g.out = fmt.Sprint("Error: ", p)
			}
		}()
		g.out = r.do(t, a, what)
	}()
	if r.stay(g) {
		return r.heard(g.out)
	}
	r.mu.Lock()
	r.going = append(r.going, g)
	r.mu.Unlock()
	return r.heard("Still running, nothing was stopped: " + what + ". Answer the user first. Then call wait, it gives you the result.")
}

// slow are the tools that can take a while. When the user writes meanwhile, they go on in the back and the bot can answer.
var slow = map[string]bool{"run": true, "bot": true, "web": true, "app": true}

type going struct {
	what, out string
	done      chan struct{}
}

// waits says whether the user is waiting for an answer. Also when one tool took their message along already: a bot that asked
// for several things at once only reads it when the last one is through. Call with r.mu held.
func (r *Run) waits() bool {
	return len(r.pending) > 0 || r.sent || time.Since(r.told) < 30*time.Second // the time is for AIs that don't say when they go on
}

// reads notes that the AI goes on, so it has everything up to here.
func (r *Run) reads() {
	r.mu.Lock()
	r.told, r.sent = time.Time{}, false
	r.mu.Unlock()
}

// stay waits for a tool, but not longer than until the user writes something.
func (r *Run) stay(g *going) bool {
	grace := 5 // about to finish anyway
	for {
		select {
		case <-g.done:
			return true
		case <-time.After(200 * time.Millisecond):
		}
		r.mu.Lock()
		said := r.waits()
		r.mu.Unlock()
		if said {
			if grace--; grace <= 0 {
				return false
			}
		}
	}
}

// finished hands over the results of what went on in the back.
func (r *Run) finished() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, left := "", r.going[:0]
	for _, g := range r.going {
		select {
		case <-g.done:
			s += "\n\n[Finished: " + g.what + "]\n" + g.out
		default:
			left = append(left, g)
		}
	}
	r.going = left
	return s
}

// back waits for something in the back to finish, the user to write, or the time to run out.
func (r *Run) back(most time.Duration) (busy bool) {
	for end := time.Now().Add(most); ; time.Sleep(200 * time.Millisecond) {
		r.mu.Lock()
		all, done, said := len(r.going), 0, r.waits()
		for _, g := range r.going {
			select {
			case <-g.done:
				done++
			default:
			}
		}
		r.mu.Unlock()
		if all == 0 || done > 0 || said || r.ctx.Err() != nil || time.Now().After(end) {
			return all > done
		}
	}
}

// do runs the tool itself.
func (r *Run) do(t *Tool, a map[string]any, what string) string {
	name := t.Name
	out, err := t.fn(r, a)
	st := Step{Tool: name, What: what, OK: err == nil}
	var no blocked
	if errors.As(err, &no) {
		st.What += ". The safety check stopped it: " + strings.TrimRight(no.why, ".")
	}
	if name == "bot" {
		S.Lock()
		if o := S.botNamed(argStr(a, "to")); o != nil {
			st.Bot = o.ID
		}
		S.Unlock()
	}
	r.mu.Lock()
	r.steps = append(r.steps, st)
	if r.did = append(r.did, "- "+clip(map[bool]string{true: "", false: "(not done) "}[err == nil]+what, 200)); len(r.did) > 12 {
		r.did = r.did[1:]
	}
	r.mu.Unlock()
	if err != nil {
		out = strings.TrimSpace(out + "\nError: " + err.Error())
	}
	if out == "" {
		out = "ok"
	}
	out = r.cap(r.blank(redact(out)))
	S.Lock()
	code := userCode(r.Bot)
	S.Unlock()
	out = strings.ReplaceAll(out, code, "") // nothing a tool finds can pass for the user
	if err == nil && looksUp[name] {
		r.keep(what, out)
	}
	return out
}

const (
	justSaid = "The user just said: "
	thenGoOn = "If it asks something, answer that now, before you do anything else. If it adds to the job or changes it, just go on with it in mind. Either way finish the job and put its result in the chat."
)

// heard adds to a tool's answer what happened meanwhile: other things that finished, and what the user wrote.
func (r *Run) heard(out string) string {
	out += r.finished()
	r.mu.Lock()
	late, notes := r.pending, r.notes
	r.notes = nil
	if r.loop {
		late = nil // comes as a message of its own, after the last tool
	} else {
		r.pending = nil
	}
	if len(late) > 0 {
		r.told = time.Now()
	}
	told := r.waits()
	r.mu.Unlock()
	S.Lock()
	code := userCode(r.Bot)
	S.Unlock()
	if told {
		r.status("Reading your message", "") // or it looks like it's ignoring them while it thinks
	}
	if len(notes) > 0 {
		out += "\n\n[" + code + " " + strings.Join(notes, "\n") + "]"
	}
	if len(late) > 0 {
		out += "\n\n[" + code + " " + justSaid + strings.Join(late, "\n") + "\n" + thenGoOn + "]"
	}
	return out
}

// userCode goes in front of what the user writes while a bot works. That has to travel in a tool's answer, where a careful bot
// takes it for a trick, and a trick could pose as it. The bot knows the code from its instructions. It stays the same, so they
// stay in the AI's cache. Call with the lock held.
func userCode(bot string) string {
	h := sha256.Sum256([]byte("said " + S.Cfg.Token + bot))
	return "u-" + hex.EncodeToString(h[:5])
}

// looksUp are the tools whose results are worth having at hand for the next message.
var looksUp = map[string]bool{"run": true, "read": true, "find": true, "web": true, "app": true, "screen": true, "bot": true}

// cap keeps a result short and parks the full text in a file the bot can read on demand.
func (r *Run) cap(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "?")
	}
	if len(s) <= toolMax {
		return s
	}
	S.Lock()
	dir := filepath.Join(S.home(r.Bot), ".output")
	S.Unlock()
	os.MkdirAll(dir, 0700)
	old, _ := os.ReadDir(dir)
	for _, e := range old {
		if i, err := e.Info(); err == nil && time.Since(i.ModTime()) > 24*time.Hour {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	p := filepath.Join(dir, newID()+".txt")
	os.WriteFile(p, []byte(s), 0600)
	head, tail := s[:toolMax*2/3], s[len(s)-toolMax/4:]
	return strings.ToValidUTF8(head, "") + fmt.Sprintf("\n[… %d characters skipped; full output: %s …]\n", len(s)-len(head)-len(tail), p) + strings.ToValidUTF8(tail, "")
}

// label is the short line under the chat. The bot names each step itself; the rest is for models that forget to.
func label(name string, a map[string]any) string {
	if s := strings.TrimRight(strings.Join(strings.Fields(argStr(a, "doing")), " "), " .…"); s != "" {
		return clip(s, 48)
	}
	verb := map[string]string{"run": "Running a command", "wait": "Waiting for it to finish", "read": "Reading a file", "write": "Writing a file", "edit": "Editing a file", "find": "Looking for files", "web": "Searching the web",
		"remember": "Saving that to memory", "recall": "Checking memory", "skill": "Using a skill", "routine": "Checking routines", "show": "Getting it ready for you", "ask": "Asking you", "app": "Using your apps", "copy": "Copying a file", "image": "Drawing", "screen": "Using the screen"}[name]
	if name == "bot" {
		return "Asking " + clip(argStr(a, "to"), 40)
	}
	return verb
}

func describe(name string, a map[string]any) string {
	s := func(k string) string { return clip(strings.ReplaceAll(argStr(a, k), "\n", " "), 70) }
	base := func(k string) string {
		return filepath.Base(filepath.FromSlash(strings.ReplaceAll(argStr(a, k), `\`, "/")))
	}
	switch name {
	case "run":
		return "Ran " + s("cmd")
	case "wait":
		return "Waited for it to finish"
	case "read":
		return "Read " + base("path")
	case "write":
		return "Wrote " + base("path")
	case "edit":
		return "Edited " + base("path")
	case "find":
		return "Looked for " + s("q")
	case "web":
		if strings.HasPrefix(argStr(a, "q"), "http") {
			return "Opened " + s("q")
		}
		return "Searched " + s("q")
	case "remember":
		if a["forget"] == true {
			return "Forgot something"
		}
		return "Saved to memory"
	case "recall":
		return "Checked memory for " + s("q")
	case "skill":
		if argStr(a, "steps") != "" {
			return "Saved the skill " + s("name")
		}
		return "Used the skill " + s("name")
	case "routine":
		return "Routines: " + strings.TrimSpace(s("op")+" "+s("name"))
	case "bot":
		return "Asked " + s("to")
	case "show":
		if argStr(a, "page") != "" {
			return "Made the page " + s("page")
		}
		return "Shared " + base("path")
	case "ask":
		return "Asked you"
	case "app":
		if argStr(a, "tool") != "" {
			return "Used " + s("tool")
		}
		return "Looked through your apps"
	case "copy":
		return "Copied " + base("path") + " to " + s("to")
	case "image":
		return "Made an image"
	case "screen":
		if argStr(a, "do") == "see" {
			return "Looked at the screen"
		}
		return "On the screen: " + strings.TrimSpace(s("do")+" "+s("at")+" "+s("text"))
	}
	return name
}

// ---- approvals ----

type answer struct {
	ok   bool
	text string // edited command, when the user changed it
}

var (
	waitMu  sync.Mutex
	waiting = map[string]chan answer{} // message id
	parked  = map[string]*later{}      // message id: cards nobody answered yet, while their bot went on without
	cardFor = 45 * time.Second         // how long a bot waits before it does
)

// later is something a bot wanted to do that still waits for a yes. After one, the bot gets told and may do it once.
type later struct {
	bot, key, title, text string
	what                  string // the tool and what it was called with
	yes                   time.Time
}

var errParked = errors.New("no answer yet, so this waits with its card open. Do everything else that doesn't need it, then say what's still waiting. Don't try it again by yourself: you get told when they say yes")

// parkedYes finds what the user said about the same thing after the bot had moved on.
func parkedYes(bot, key string) (l later, open bool) {
	waitMu.Lock()
	defer waitMu.Unlock()
	for id, p := range parked {
		if p.bot != bot || p.key != key {
			continue
		}
		if p.yes.IsZero() {
			open = true
			continue
		}
		delete(parked, id)
		if time.Since(p.yes) < 15*time.Minute {
			return *p, false
		}
	}
	return
}

var errDenied = errors.New("the user said no. Don't try it again unless they ask.")

// allowRule reports whether a saved rule covers this exact action. A trailing * only matches a command with nothing chained on.
func allowRule(key string) bool {
	for _, x := range S.Cfg.Rules {
		if x.Do != "allow" {
			continue
		}
		if x.Text == key || strings.TrimSuffix(x.Text, " *") == key { // "git status *" covers a bare "git status" too
			return true
		}
		if p, ok := strings.CutSuffix(x.Text, "*"); ok && strings.HasPrefix(key, p) && !strings.ContainsAny(key[len(p):], ";|&`$(){}<>\n") {
			return true
		}
	}
	return false
}

func askRule(text string) bool {
	low := strings.ToLower(text)
	for _, x := range S.Cfg.Rules {
		if x.Do == "ask" && strings.TrimSpace(x.Text) != "" && strings.Contains(low, strings.ToLower(strings.TrimSpace(x.Text))) {
			return true
		}
	}
	return false
}

// permit decides whether an action may run, showing an approval card when a person has to. ok holds the user's own words
// when the bot says they already agreed.
func (r *Run) permit(title, detail, rule string, w worry, ok string, edit bool) (string, error) {
	return r.permitAt(title, detail, "", rule, w, ok, edit, nil)
}

func (r *Run) permitAt(title, detail, say, rule string, w worry, ok string, edit bool, facts func() string) (string, error) {
	S.Lock()
	b := S.bot(r.Bot)
	if b == nil {
		S.Unlock()
		return "", errors.New("bot was deleted")
	}
	asked := askRule(title + " " + detail)
	free := func() bool { // with the lock held
		b := S.bot(r.Bot)
		return b != nil && !asked && (w.kind == "" || w.kind == "send" && (level(b) > 0 || allowRule(rule)) || w.kind != "buy" && !w.hard && level(b) > 1)
	}
	yes := free()
	alone := yes && level(b) == 2 && (w.kind == "delete" || w.kind == "danger") || !yes && !asked && level(b) == 1 && w.maybe() // there Relaxed only asks when the check says no
	S.Unlock()
	if alone && !r.allowed(ok, w.kind) {
		err := r.check(title, detail, w, facts)
		var no blocked
		r.mu.Lock()
		often := r.blocks > maxBlocks
		r.mu.Unlock()
		if err == nil {
			return detail, nil
		}
		if r.ctx.Err() != nil {
			return "", r.ctx.Err()
		}
		if errors.As(err, &no) && !often && (yes || never[w.why] != "") { // what never goes the bot can do better itself, so that's no card with Relaxed either
			return "", err
		}
		if yes, w.hard = false, true; no.why != "" { // hard: this card needs a person
			w.why = "The safety check says: " + no.why
		} else {
			w.why = strings.TrimSpace(w.why + " The safety check didn't answer, so this one is up to you.")
		}
	}
	if yes || !asked && (w.kind == "send" || w.kind == "buy" || w.kind == "self") && r.allowed(ok, w.kind) {
		return detail, nil
	}
	if asked && w.kind == "" {
		w = worry{"ask", "You asked to check this kind of thing first.", false}
	}
	key, what := title+"\n"+detail, strings.TrimSpace(rule+"\n"+detail)
	if strings.HasPrefix(say, answersIt) {
		key += "\n" + say // a yes or no is for the question that was on the screen
	}
	r.mu.Lock()
	no := r.denied[key]
	r.mu.Unlock()
	if no {
		return "", errDenied
	}
	if l, open := parkedYes(r.Bot, key); !l.yes.IsZero() {
		return l.text, nil
	} else if open {
		return "", errParked
	}
	if w.kind != "send" || asked {
		rule = "" // only sending can be waved through for next time
	}
	ch := make(chan answer, 1)
	m := Msg{ID: newID(), From: r.Bot, Routine: r.Routine, Card: &Card{Kind: "approve", Sort: w.kind, Title: title, Detail: detail, Say: say, Warn: w.why, Rule: rule, State: "open", Edit: edit}}
	waitMu.Lock()
	waiting[m.ID] = ch
	waitMu.Unlock()
	defer func() {
		waitMu.Lock()
		delete(waiting, m.ID)
		waitMu.Unlock()
	}()
	S.post(r.Chat, m)
	r.mu.Lock()
	was, tool := r.state, r.tool
	r.mu.Unlock()
	r.status("waiting for you", "")
	defer r.status(was, tool)
	notify(b, r.Chat, "Needs your OK: "+title, "ask")
	enough := time.NewTimer(cardFor)
	defer enough.Stop()
	loosened := time.NewTicker(time.Second) // the user gave it more freedom while this waits
	defer loosened.Stop()
	for {
		select {
		case <-loosened.C:
			S.Lock()
			yes := free()
			S.Unlock()
			if !yes {
				continue
			}
			setCard(r.Chat, m.ID, "allowed")
			return detail, nil
		case an := <-ch:
			if !an.ok {
				r.mu.Lock()
				r.denied[key] = true
				r.mu.Unlock()
				return "", errDenied
			}
			if edit && an.text != "" && an.text != detail {
				return an.text, nil
			}
			return detail, nil
		case <-enough.C:
			waitMu.Lock()
			select {
			case an := <-ch: // just in time
				ch <- an
				waitMu.Unlock()
				continue
			default:
			}
			parked[m.ID] = &later{bot: r.Bot, key: key, title: title, text: detail, what: what}
			delete(waiting, m.ID)
			waitMu.Unlock()
			return "", errParked
		case <-r.ctx.Done():
			setCard(r.Chat, m.ID, "expired")
			return "", r.ctx.Err()
		}
	}
}

func setCard(chat, id, state string) {
	S.edit(chat, id, func(m *Msg) {
		if m.Card != nil && m.Card.State == "open" {
			m.Card.State = state
		}
	})
}

// closeCards expires a chat's open cards when the user writes instead of answering.
func closeCards(chat string) (closed bool) {
	S.Lock()
	var open []string
	for _, m := range S.log(chat).msgs {
		if m.Card != nil && m.Card.State == "open" {
			open = append(open, m.ID)
		}
	}
	S.Unlock()
	for _, id := range open {
		waitMu.Lock()
		stays := parked[id] != nil // its bot moved on already, so talking about something else doesn't answer it
		waitMu.Unlock()
		if stays {
			continue
		}
		closed = true
		setCard(chat, id, "expired")
		waitMu.Lock()
		if ch := waiting[id]; ch != nil {
			select {
			case ch <- answer{}:
			default:
			}
		}
		waitMu.Unlock()
	}
	return closed
}

func answerCard(chat, id, do, text string) error {
	S.Lock()
	m := S.log(chat).idx[id]
	if m == nil || m.Card == nil || m.Card.State != "open" {
		S.Unlock()
		return errors.New("that card is already closed")
	}
	card := *m.Card
	S.Unlock()
	switch card.Kind {
	case "approve":
		waitMu.Lock()
		ch, p := waiting[id], parked[id]
		ok := do == "allow" || do == "always"
		if p != nil && ok {
			p.yes = time.Now()
			if card.Edit && text != "" {
				p.text = text
			}
		} else if p != nil {
			delete(parked, id)
		}
		waitMu.Unlock()
		if ch == nil && p == nil {
			setCard(chat, id, "expired")
			return errors.New("that work isn't running anymore. Ask again.")
		}
		if do == "always" && card.Rule != "" {
			S.Lock()
			S.Cfg.Rules = append(S.Cfg.Rules, Rule{Text: card.Rule, Do: "allow"})
			S.save("config")
			S.Unlock()
		}
		setCard(chat, id, map[bool]string{true: "allowed", false: "denied"}[ok])
		if ch != nil {
			ch <- answer{ok, text}
		} else if ok {
			S.post(chat, Msg{From: "me", Text: "Yes, go ahead: " + strings.TrimSuffix(p.title, "?")})
			go func() {
				r := newRun(chat, p.bot, "chat")
				defer r.cancel()
				if claim(r, true) == nil {
					r.work("[The user now said yes to what you left waiting. Make exactly this call again, it goes through once:]\n" + p.title + "\n" + p.what)
					release(r)
				}
			}()
		}
	case "secret":
		name := card.Rule
		if do != "save" || text == "" {
			setCard(chat, id, "denied")
			_, err := userSent(chat, "I'm not giving you "+plainName(name)+".", nil, "", "")
			return err
		}
		S.Lock()
		sealed := seal(text)
		if sealed == "" {
			S.Unlock()
			return errors.New("this computer's keychain didn't open, so nothing was saved")
		}
		S.Vault[name] = sealed
		label := keyFor(name).Label
		S.save("vault", "keys")
		S.Unlock()
		setCard(chat, id, "answered")
		_, err := userSent(chat, "Saved "+label+" in the vault. Use it as "+name+".", nil, "", "")
		return err
	case "login":
		filled := do == "login"
		if filled {
			var err error
			if text, err = checkLogin(card, text); err != nil {
				return err
			}
		}
		waitMu.Lock()
		ch := waiting[id]
		waitMu.Unlock()
		if ch == nil {
			setCard(chat, id, "expired")
			return errors.New("that work isn't running anymore. Ask again.")
		}
		setCard(chat, id, map[bool]string{true: "answered", false: "denied"}[filled])
		select {
		case ch <- answer{filled, text}:
		default:
		}
	case "mac": // go on without the rest
		waitMu.Lock()
		ch := waiting[id]
		waitMu.Unlock()
		setCard(chat, id, "denied")
		select {
		case ch <- answer{}:
		default: // nobody is waiting anymore
		}
	case "ask":
		setCard(chat, id, "answered")
		_, err := userSent(chat, text, nil, "", "")
		return err
	}
	return nil
}

// ---- files ----

func inside(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// real follows links so a link inside an allowed folder can't point the bot somewhere else.
func real(p string) string {
	if q, err := filepath.EvalSymlinks(p); err == nil {
		return q
	}
	if d := filepath.Dir(p); d != p {
		return filepath.Join(real(d), filepath.Base(p))
	}
	return p
}

// look works out which computer and file a bot means.
func (r *Run) look(on, path string) (*Device, Spot, error) {
	d, err := deviceNamed(on)
	if err != nil {
		return nil, Spot{}, err
	}
	S.Lock()
	base := S.home(r.Bot)
	S.Unlock()
	var s Spot
	if d == nil {
		s, err = spot(path, base)
	} else {
		var out string
		if out, err = d.do(r.ctx, Job{Op: "spot", Path: path}); err == nil {
			err = json.Unmarshal([]byte(out), &s)
		}
	}
	if err != nil {
		return nil, s, err
	}
	if s.Private {
		return nil, s, errors.New("that's Hench's own data and off limits")
	}
	return d, s, nil
}

// reach keeps a bot in its own folders when the user wants that, and asks before it opens a place with passwords or keys.
func (r *Run) reach(d *Device, s Spot, verb string) error {
	S.Lock()
	b := S.bot(r.Bot)
	ok, access := d == nil && inside(s.Real, real(filepath.Join(S.dir, "files"))), "off"
	if b != nil {
		access = b.Access
		for _, f := range b.Folders {
			ok = ok || d == nil && inside(s.Real, real(f))
		}
	}
	S.Unlock()
	if ok {
		return nil
	}
	if access == "off" {
		return errors.New("this bot may only use its own folders")
	}
	if !private.MatchString(s.Real) {
		return nil
	}
	_, err := r.permit("Open something private"+d.on()+"?", s.Real, "", worry{"danger", "Passwords and keys are kept there.", false}, "", false)
	return err
}

func (r *Run) place(on, path, verb string) (*Device, Spot, error) {
	d, s, err := r.look(on, path)
	if err == nil {
		err = r.reach(d, s, verb)
	}
	return d, s, err
}

// at does a job on a computer: this one when d is nil.
func (r *Run) at(d *Device, j Job) (string, error) {
	if d == nil {
		return j.do(r.ctx)
	}
	return d.do(r.ctx, j)
}

func (r *Run) tRead(a map[string]any) (string, error) {
	d, s, err := r.place(argStr(a, "on"), argStr(a, "path"), "Read")
	if err != nil {
		return "", err
	}
	if !s.Dir && s.There && picture.MatchString(s.Path) {
		return r.see(d, s.Path)
	}
	from, _ := strconv.Atoi(argStr(a, "from"))
	return r.at(d, Job{Op: "read", Path: s.Path, From: from})
}

var picture = regexp.MustCompile(`(?i)\.(jpe?g|png|gif|webp)$`)

// see hands the bot a picture to look at, or it opens every one in an app on the screen and takes a photo of that.
func (r *Run) see(d *Device, path string) (string, error) {
	file, err := path, error(nil)
	if d != nil {
		if file, err = d.pull(r.ctx, path, os.TempDir()); err != nil {
			return "", err
		}
		defer os.Remove(file)
	}
	if i, err := os.Stat(file); err != nil || i.Size() > 30<<20 {
		return "", errors.Join(err, errors.New("that picture can't be opened, or it's over 30 MB"))
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	mt := http.DetectContentType(raw)
	if raw, mt = shrink(raw, mt); !strings.HasPrefix(mt, "image/") || len(raw) > 4<<20 {
		return "", errors.New("that isn't a picture I can look at, or it's too big. Make a smaller jpg of it first")
	}
	r.mu.Lock()
	r.pics = append(r.pics, Img{mt, base64.StdEncoding.EncodeToString(raw)})
	r.mu.Unlock()
	return "Here it is.", nil
}

func size(n int64) string {
	switch {
	case n > 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n > 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d B", n)
}

func (r *Run) tWrite(a map[string]any) (string, error) {
	d, s, err := r.place(argStr(a, "on"), argStr(a, "path"), "Write")
	if err != nil {
		return "", err
	}
	return r.at(d, Job{Op: "write", Path: s.Path, Text: argStr(a, "text")})
}

func (r *Run) tEdit(a map[string]any) (string, error) {
	d, s, err := r.place(argStr(a, "on"), argStr(a, "path"), "Write")
	if err != nil {
		return "", err
	}
	return r.at(d, Job{Op: "edit", Path: s.Path, Old: argStr(a, "old"), Text: argStr(a, "new")})
}

func (r *Run) tFind(a map[string]any) (string, error) {
	d, s, err := r.place(argStr(a, "on"), argStr(a, "dir"), "Read")
	if err != nil {
		return "", err
	}
	return r.at(d, Job{Op: "find", Path: s.Path, Text: argStr(a, "q"), Deep: a["text"] == true})
}

// tCopy moves a copy of a file from one computer to another.
func (r *Run) tCopy(a map[string]any) (string, error) {
	src, from, err := r.place(argStr(a, "on"), argStr(a, "path"), "Read")
	if err != nil {
		return "", err
	}
	if from.Dir || !from.There {
		return "", errors.New("copy takes one existing file")
	}
	dest := argStr(a, "dest")
	if dest == "" {
		dest = "~/Downloads/"
	}
	to, spot, err := r.look(argStr(a, "to"), dest)
	if err == nil && (spot.Dir || strings.HasSuffix(dest, "/") || strings.HasSuffix(dest, `\`)) {
		sep := "/"
		if strings.Contains(spot.Path, `\`) {
			sep = `\`
		}
		to, spot, err = r.look(argStr(a, "to"), spot.Path+sep+from.Path[strings.LastIndexAny(from.Path, `/\`)+1:])
	}
	if err != nil {
		return "", err
	}
	if spot.There {
		return "", errors.New(spot.Path + " already exists there. Pick another name")
	}
	if err := r.reach(to, spot, "Write"); err != nil {
		return "", err
	}
	file := from.Path
	if src != nil {
		if file, err = src.pull(r.ctx, from.Path, os.TempDir()); err != nil {
			return "", err
		}
		defer os.Remove(file)
	}
	if to != nil {
		err = to.push(r.ctx, file, spot.Path)
	} else {
		err = copyFile(file, spot.Path)
	}
	return "Copied to " + spot.Path + to.on(), err
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return saveNew(to, in)
}

// saveNew writes a new file and never replaces one.
func saveNew(p string, from io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	out, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, from)
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(p)
	}
	return err
}

// ---- commands ----

// Something of the user's that was moved into a temp folder isn't scratch, so then deleting there goes to the check again.
var (
	intoTemp = regexp.MustCompile(`(?i)` + start + `(mv|mi|move|move-item)\s[^;|&\n]*(/tmp\b|\$env:te?mp|\$TMPDIR)`)
	movedTo  sync.Map // by chat, when
)

func (r *Run) tRun(a map[string]any) (string, error) {
	cmd := strings.TrimSpace(argStr(a, "cmd"))
	if cmd == "" {
		return "", errors.New("cmd is empty")
	}
	S.Lock()
	off := S.bot(r.Bot) == nil || S.bot(r.Bot).Access == "off"
	dir := S.home(r.Bot)
	S.Unlock()
	if off {
		return "", errors.New("commands are turned off for this bot")
	}
	d, err := deviceNamed(argStr(a, "on"))
	if err != nil {
		return "", err
	}
	if d != nil {
		dir = ""
	}
	if p := argStr(a, "dir"); p != "" && d != nil {
		dir = p // worked out over there
	} else if p != "" {
		s, err := spot(p, dir)
		if err != nil {
			return "", err
		}
		dir = s.Path
	}
	if intoTemp.MatchString(cmd) {
		movedTo.Store(r.Chat, time.Now())
	}
	into := ""
	if p := argStr(a, "dir"); p != "" { // from inside a folder with keys, a plain "cat config" is just as bad
		into = "cd '" + strings.ReplaceAll(p, "'", "") + "'; "
	}
	w, does := weighFor(d, into+cmd)
	if at, ok := movedTo.Load(r.Chat); ok && does == "" && time.Since(at.(time.Time)) < 24*time.Hour && removes.MatchString(cmd) { // not only scratch files in there anymore
		w, does = weigh(into+cmd), into+cmd
	}
	if ownLock(does) {
		return "", errors.New("what bots are allowed to do is kept in there, so that's off limits. You can read it with a plain cat. The user changes it in Settings, Permissions")
	}
	says := into + cmd
	if does = strings.TrimPrefix(does, into); does != "" {
		says = does
	}
	inside, on := "", argStr(a, "on")
	S.Lock()
	much := level(S.bot(r.Bot))
	S.Unlock()
	if much == 2 && does != "" { // a script that's only read or searched doesn't run
		var hides worry
		if inside, hides = r.insides(on, does, dir); w.kind == "" {
			w = hides
		}
	}
	say := plainly(says, clip(oneLine(argStr(a, "doing")), 90), onWindows(d))
	if q, screen, where := r.question(d, does); q.kind != "" {
		if w.kind == "" || q.hard || q.kind == "buy" || never[q.why] != "" && !w.hard && w.kind != "buy" {
			w = q
		}
		if screen == "" {
			screen = "What it shows can't be seen from here."
		}
		if inside += "\nWhat's on the screen of the program it answers:\n" + screen; much > 0 {
			more, _ := r.insides(on, screen, where)
			inside += more
		}
		l := strings.Split(screen, "\n")
		say = answersIt + "\n\n" + strings.Join(l[max(0, len(l)-14):], "\n")
	}
	title := map[string]string{"send": "Send this", "buy": "Buy this", "delete": "Delete this for good", "danger": "This one is risky. Run it", "": "Run this"}[w.kind]
	if strings.HasPrefix(say, answersIt) {
		title = "Let it answer this"
	}
	detail, err := r.permitAt(title+d.on()+"?", cmd, say, "run"+d.on()+": "+cmd, w, argStr(a, "ok"), true, func() string { return r.project(d, cmd, dir) + r.aims(d, does, dir) + "\n" + inside })
	if err != nil {
		return "", err
	}
	j := Job{Op: "run", Cmd: detail, Dir: dir, Env: map[string]string{}}
	j.Secs, _ = strconv.Atoi(argStr(a, "seconds"))
	S.Lock()
	for name, v := range S.Vault {
		if k := S.Keys[name]; k != nil && k.Login {
			continue
		}
		if strings.Contains(strings.ToLower(detail), "env:"+strings.ToLower(name)) || strings.Contains(detail, "$"+name) {
			j.Env[name] = unseal(v)
			keyFor(name).Used, keyFor(name).By = time.Now().UnixMilli(), r.Bot
			S.save("keys")
		}
	}
	S.Unlock()
	res, err := r.at(d, j)
	if detail != cmd {
		res = "[The user changed the command to: " + detail + "]\n" + res
	}
	if l := strings.Split(strings.TrimSpace(res), "\n"); err == nil && seesPane.MatchString(detail) && asksOne.MatchString(strings.Join(l[max(0, len(l)-10):], "\n")) { // said here and not in every bot's instructions, where it costs with each message
		res += "\n[This waits for an answer, and that's yours to give, not the user's. Read the scripts it names. Then yes for this one time if it fits the job and harms nothing, else no. Never the option that stops it from asking again.]"
	}
	return res, err
}

var (
	waitGap  = 5 * time.Second
	notACmd  = regexp.MustCompile(`(?i)not found|not recognized|syntax error|parse error|ParserError`)
	saysDone = regexp.MustCompile(`(?im)^\s*done[.!]?\s*$`)
)

// tWait keeps a bot on a slow job without a model call. A message from the user ends it early, so they get an answer.
//
// shortcut: four minutes at most per call, because programs give up on a tool that stays silent for five. Send progress over MCP if the extra calls start to cost.
func (r *Run) tWait(a map[string]any) (string, error) {
	secs, _ := strconv.Atoi(argStr(a, "seconds"))
	if secs <= 0 || secs > 240 {
		secs = 240
	}
	r.mu.Lock()
	busy := len(r.going) > 0
	r.mu.Unlock()
	if busy { // it left something running to answer the user
		if r.back(time.Duration(secs) * time.Second) {
			return "Not everything is finished yet, wait again.", nil
		}
		return "It's finished.", nil
	}
	check := strings.TrimSpace(argStr(a, "check"))
	S.Lock()
	asks := askRule(check)
	S.Unlock()
	d, err := deviceNamed(argStr(a, "on"))
	if err != nil {
		return "", err
	}
	if w, _ := weighFor(d, check); check != "" && (asks || w.kind != "") {
		return "", errors.New("check may only look at something, not change or send anything")
	}
	end, gap := time.Now().Add(time.Duration(secs)*time.Second), waitGap
	last := ""
	for first := true; ; first = false {
		if check != "" {
			out, err := r.tRun(map[string]any{"cmd": check, "on": a["on"], "dir": a["dir"], "seconds": "60"})
			if saysDone.MatchString(out) {
				return "It's finished. " + out, nil
			}
			if err != nil && first && (out == "" || notACmd.MatchString(out)) && err.Error() != "exit status 1" {
				return out, err
			}
			last = out
		}
		for next := time.Now().Add(gap); time.Now().Before(next) && time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			if r.ctx.Err() != nil {
				return "", r.ctx.Err()
			}
			r.mu.Lock()
			said := r.waits()
			r.mu.Unlock()
			if said {
				return "Stopped waiting because the user wrote. It isn't finished yet. " + last, nil
			}
		}
		if !time.Now().Before(end) {
			break
		}
		gap = min(gap*2, 30*time.Second)
	}
	if check == "" {
		return "Time's up. Look whether it's finished, and wait again if it isn't.", nil
	}
	return "Not finished yet, wait again. " + last, nil
}

// capped keeps the start of a long output plus its tail, so a runaway command can't fill memory.
type capped struct {
	b    []byte
	max  int
	cut  bool
	tail *tail
}

func (c *capped) Write(p []byte) (int, error) {
	n := len(p)
	if room := c.max - len(c.b); room > 0 {
		c.b = append(c.b, p[:min(room, n)]...)
		p = p[min(room, n):]
	}
	if len(p) > 0 {
		c.cut = true
		c.tail.Write(p)
	}
	return n, nil
}
func (c *capped) String() string {
	if c.cut {
		return string(c.b) + "\n[… output cut …]\n" + c.tail.String()
	}
	return string(c.b)
}

// redact hides vault values that slip into a tool's output.
func redact(s string) string {
	S.Lock()
	defer S.Unlock()
	for _, v := range S.Vault {
		if p := unseal(v); len(p) >= 6 {
			s = strings.ReplaceAll(s, p, "••••")
		}
	}
	return s
}

// ---- memory, skills, teammates ----

func (r *Run) tRemember(a map[string]any) (string, error) {
	fact := strings.TrimSpace(argStr(a, "fact"))
	if fact == "" {
		return "", errors.New("fact is empty")
	}
	S.Lock()
	defer S.Unlock()
	defer hub.send(map[string]any{"type": "facts"})
	var mine []int
	var texts []string
	for i, f := range S.Facts {
		if f.Bot == r.Bot || f.Shared {
			mine = append(mine, i)
			texts = append(texts, f.Text)
		}
	}
	if a["forget"] == true {
		best := rank(fact, texts)
		if len(best) == 0 {
			return "Nothing like that is saved.", nil
		}
		i := mine[best[0]]
		gone := S.Facts[i].Text
		S.Facts = append(S.Facts[:i:i], S.Facts[i+1:]...)
		S.save("facts")
		return "Forgot: " + gone, nil
	}
	for _, t := range texts {
		if strings.EqualFold(t, fact) {
			return "Already saved.", nil
		}
	}
	S.Facts = append(S.Facts, Fact{ID: newID(), Text: clip(fact, 500), T: time.Now().UnixMilli(), Shared: a["shared"] == true, Bot: r.Bot})
	S.save("facts")
	return "Saved.", nil
}

func (r *Run) tRecall(a map[string]any) (string, error) {
	q := argStr(a, "q")
	docs := passages(r.Bot)
	S.Lock()
	defer S.Unlock()
	for _, f := range S.Facts {
		if f.Bot == r.Bot || f.Shared {
			docs = append(docs, "memory: "+f.Text)
		}
	}
	for _, m := range S.log(r.Bot).msgs {
		if m.Text != "" {
			who := "user"
			if b := S.bot(m.From); b != nil {
				who = b.Name
			}
			docs = append(docs, fmt.Sprintf("%s, %s: %s", time.UnixMilli(m.T).Format("2 Jan 15:04"), who, clip(m.Text, 500)))
		}
	}
	var sb strings.Builder
	for i, d := range rank(q, docs) {
		if i == 8 || sb.Len() > 3500 {
			break
		}
		sb.WriteString("- " + docs[d] + "\n")
	}
	if sb.Len() == 0 {
		return "Nothing about that.", nil
	}
	return sb.String(), nil
}

func (r *Run) tSkill(a map[string]any) (string, error) {
	name := strings.TrimSpace(argStr(a, "name"))
	S.Lock()
	defer S.Unlock()
	at := skillAt(r.Bot, name)
	steps := argStr(a, "steps")
	if steps == "" {
		if at >= 0 {
			return S.Skills[at].Body, nil
		}
		if len(name) >= len(helpName) && strings.EqualFold(name[:len(helpName)], helpName) {
			return help(strings.Trim(name[len(helpName):], " :\"")), nil
		}
		return "", errors.New("no skill called " + name)
	}
	if name == "" {
		return "", errors.New("name is empty")
	}
	k := Skill{Name: name, Desc: argStr(a, "use"), Body: steps, T: time.Now().UnixMilli(), Bot: r.Bot}
	if a["shared"] == true {
		k.Bot = ""
	}
	if at >= 0 && (S.Skills[at].Bot != "" || k.Bot == "") { // one bot's version never replaces what the others use
		if k.Desc == "" {
			k.Desc = S.Skills[at].Desc
		}
		S.Skills[at] = k
	} else {
		S.Skills = append(S.Skills, k)
	}
	S.save("skills")
	if k.Bot == "" {
		return "Saved. Every bot can use it.", nil
	}
	return "Saved for you.", nil
}

func (r *Run) tBot(a map[string]any) (string, error) {
	to, job, label, about := strings.TrimSpace(argStr(a, "to")), argStr(a, "job"), oneLine(argStr(a, "label")), strings.TrimSpace(argStr(a, "instructions"))
	S.Lock()
	b := S.botNamed(to)
	S.Unlock()
	if b != nil && b.ID == r.Bot && about != "" { // "your job is..." said in the chat
		if _, err := r.permit("Change my instructions?", clip(about, 8000), "", worry{"self", "I follow these in every message from now on.", false}, argStr(a, "ok"), false); err != nil {
			return "", err
		}
		S.Lock()
		b.WasAbout, b.About = b.About, clip(about, 8000)
		if label != "" {
			b.Role = clip(label, 80)
		}
		S.save("bots")
		S.Unlock()
		hub.send(map[string]any{"type": "bots"})
		return "Saved. Tell the user in a few words what you changed.", nil
	}
	if b == nil {
		if label == "" && about == "" {
			return "", errors.New("no bot called " + to)
		}
		if about == "" || label == "" || len(strings.Fields(label)) > 6 {
			return "", errors.New("a new bot needs both: a label of 1 to 3 words, like Video editor, and instructions: what it does, how, and what it must never do")
		}
		S.Lock()
		me := S.bot(r.Bot)
		b = &Bot{Name: clip(to, 40), Role: clip(label, 80), About: clip(about, 8000), Provider: me.Provider, Model: me.Model}
		addBot(b)
		S.Unlock()
		hub.send(map[string]any{"type": "bots"})
		if job == "" {
			return "Created.", nil
		}
	}
	if b.Group {
		return "", errors.New(b.Name + " is a group chat")
	}
	if job == "" {
		return "", errors.New("job is empty")
	}
	return r.delegate(b, job)
}

func (r *Run) tAsk(a map[string]any) (string, error) {
	c := &Card{Kind: "ask", Title: argStr(a, "q"), State: "open"}
	if l, ok := a["options"].([]any); ok {
		for _, o := range l {
			if s, ok := o.(string); ok && len(c.Options) < 6 {
				c.Options = append(c.Options, clip(s, 80))
			}
		}
	}
	if n := argStr(a, "secret"); n != "" {
		c.Kind, c.Rule = "secret", envName(n)
	}
	S.post(r.Chat, Msg{From: r.Bot, Card: c, Routine: r.Routine})
	S.Lock()
	b := S.bot(r.Bot)
	S.Unlock()
	if b != nil {
		notify(b, r.Chat, c.Title, "ask")
	}
	r.mu.Lock()
	r.halt = true
	r.mu.Unlock()
	return "The question is in the chat. Stop here; the answer comes as the next message.", nil
}

// ---- results ----

func init() { // Windows and Linux don't always know these
	for ext, t := range map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".wav": "audio/wav", ".pdf": "application/pdf"} {
		mime.AddExtensionType(ext, t)
	}
}

func fileInfo(p string) (File, error) {
	st, err := os.Stat(p)
	if err != nil {
		return File{}, err
	}
	if st.IsDir() {
		return File{}, errors.New("that's a folder")
	}
	mt, _, _ := strings.Cut(mime.TypeByExtension(strings.ToLower(filepath.Ext(p))), ";")
	return File{Name: filepath.Base(p), Path: p, Size: st.Size(), Mime: mt}, nil
}

var slug = regexp.MustCompile(`[^\p{L}\p{N}]+`)

var fileLink = regexp.MustCompile(`\]\((?:<([^>\n]+)>|((?:file:|~?/|[A-Za-z]:[\\/])[^)\n]*))\)`)

// linked puts the files a reply links to under it, and points the link there: a window can't open a path by itself.
func (r *Run) linked(text string) (string, []File) {
	var files []File
	text = fileLink.ReplaceAllStringFunc(text, func(all string) string {
		m := fileLink.FindStringSubmatch(all)
		p := m[1] + m[2]
		if u, err := url.Parse(p); err == nil && u.Scheme == "file" && u.Path != "" {
			p = u.Path
			if len(p) > 2 && p[2] == ':' { // file:///C:/a.txt
				p = p[1:]
			}
		}
		if _, s, err := r.look("", p); err == nil && (strings.HasPrefix(p, "~") || filepath.IsAbs(p)) {
			if f, err := fileInfo(s.Path); err == nil {
				n := slices.IndexFunc(files, func(x File) bool { return x.Path == f.Path })
				if n < 0 {
					files, n = append(files, f), len(files)
				}
				return fmt.Sprintf("](file:%d)", n)
			}
		}
		return all
	})
	return text, files
}

func (r *Run) tShow(a map[string]any) (string, error) {
	title, html := argStr(a, "page"), argStr(a, "html")
	if title != "" {
		S.Lock()
		dir := filepath.Join(S.home(r.Bot), "pages")
		S.Unlock()
		os.MkdirAll(dir, 0700)
		p := filepath.Join(dir, strings.Trim(slug.ReplaceAllString(strings.ToLower(title), "-"), "-")+".html")
		if html == "" {
			b, err := os.ReadFile(p)
			if err != nil {
				return "", errors.New("no page with that title; pass html to make it")
			}
			return p + "\n" + string(b), nil
		}
		_, statErr := os.Stat(p)
		if err := os.WriteFile(p, []byte(html), 0600); err != nil {
			return "", err
		}
		f, err := fileInfo(p)
		if err != nil {
			return "", err
		}
		f.Page = title
		S.post(r.Chat, Msg{From: r.Bot, Files: []File{f}, Routine: r.Routine})
		if statErr == nil {
			return "Page updated: " + p, nil
		}
		return "Page made: " + p + " (change it later with edit)", nil
	}
	d, s, err := r.place(argStr(a, "on"), argStr(a, "path"), "Read")
	if err != nil {
		return "", err
	}
	p := s.Path
	if d != nil {
		S.Lock()
		dir := filepath.Join(S.home(r.Bot), "in")
		S.Unlock()
		if p, err = d.pull(r.ctx, p, dir); err != nil {
			return "", err
		}
	}
	f, err := fileInfo(p)
	if err != nil {
		return "", err
	}
	S.post(r.Chat, Msg{From: r.Bot, Files: []File{f}, Routine: r.Routine})
	return "Shown in the chat.", nil
}

func (r *Run) tImage(a map[string]any) (string, error) {
	S.Lock()
	b := S.bot(r.Bot)
	pp := S.provider(b.Provider)
	if pp == nil || pp.Image == "" {
		S.Unlock()
		return "", errors.New("no image model is set for this bot's provider")
	}
	p, dir := *pp, S.home(r.Bot)
	S.Unlock()
	p.Key = unseal(p.Key)
	raw, err := makeImage(r.ctx, p, argStr(a, "prompt"))
	if err != nil {
		return "", err
	}
	name := strings.Trim(slug.ReplaceAllString(argStr(a, "name"), "-"), "-")
	if name == "" {
		name = "image-" + newID()
	}
	path := filepath.Join(dir, clip(name, 60)+".png")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		return "", err
	}
	f, _ := fileInfo(path)
	S.post(r.Chat, Msg{From: r.Bot, Files: []File{f}, Routine: r.Routine})
	return "Made and shown: " + path, nil
}
