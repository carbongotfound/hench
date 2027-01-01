package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed ui
var ui embed.FS

// ---- live updates ----

type Hub struct {
	mu      sync.Mutex
	clients map[chan []byte]string // the device each window is on, empty for this computer
	views   map[string]view
	last    string // where the user was last
}
type view struct {
	chat  string
	focus bool
	at    time.Time
}

// open: a phone that's put away freezes its page without a word, so it has to keep saying that someone looks at it.
func (v view) open(dev string) bool {
	return v.focus && (!isPhone(dev) || time.Since(v.at) < 40*time.Second)
}

var hub = &Hub{clients: map[chan []byte]string{}, views: map[string]view{}}

func (h *Hub) send(v any) { h.post(v, func(string) bool { return true }) }

func (h *Hub) to(dev string, v any) { h.post(v, func(d string) bool { return d == dev }) }

func (h *Hub) post(v any, who func(string) bool) {
	b, _ := json.Marshal(v)
	h.mu.Lock()
	defer h.mu.Unlock()
	for c, dev := range h.clients {
		if !who(dev) {
			continue
		}
		select {
		case c <- b:
		default: // the window froze; it reloads everything when it reconnects
			delete(h.clients, c)
			close(c)
		}
	}
}

func (h *Hub) windows(dev string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, d := range h.clients {
		if d == dev {
			n++
		}
	}
	return n
}

func (h *Hub) watching(chat string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range h.clients {
		if v := h.views[d]; v.open(d) && v.chat == chat {
			return true
		}
	}
	return false
}

// inUse says whether someone is at Hench right now, on any screen and in any chat. A window left open on a computer nobody sits at
// doesn't count, or their phone would stay quiet all day.
func (h *Hub) inUse() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range h.clients {
		if v := h.views[d]; v.open(d) && time.Since(v.at) < 2*time.Minute {
			return true
		}
	}
	return false
}

// kick closes the windows of a phone that was removed.
func (h *Hub) kick(dev string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c, d := range h.clients {
		if d == dev {
			delete(h.clients, c)
			close(c)
		}
	}
}

func (h *Hub) events(w http.ResponseWriter, q *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	c := make(chan []byte, 1024)
	h.mu.Lock()
	h.clients[c] = callerOf(q).dev
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, "retry: 1000\n\n")
	f.Flush()
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	for {
		select {
		case b, ok := <-c:
			if !ok {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", b)
			f.Flush()
		case <-beat.C:
			fmt.Fprint(w, ": \n\n")
			f.Flush()
		case <-q.Context().Done():
			return
		}
	}
}

// notify tells the user, away from the chat with a notification, and with a sound in whatever Hench window they used last. sound is
// done, ask or empty.
func notify(b *Bot, chat, text, sound string) {
	S.Lock()
	quietly := b.Muted
	name := b.Name
	if c := S.bot(chat); c != nil && c.Group {
		quietly = quietly || c.Muted
		name += " in " + c.Name
	}
	on := S.Cfg.Notify && !quietly
	S.Unlock()
	hub.mu.Lock()
	last := hub.last
	hub.mu.Unlock()
	if sound != "" && !quietly {
		hub.to(last, map[string]any{"type": "sound", "what": sound})
	}
	if !on {
		return
	}
	text = clip(strings.Join(strings.Fields(strings.NewReplacer("**", "", "`", "").Replace(text)), " "), 180)
	pushed := !hub.inUse() && pushAll(name, text, chat)
	if hub.watching(chat) || pushed && isPhone(last) {
		return
	}
	if last == "" || !tell(last, map[string]string{"op": "toast", "title": name, "text": text, "chat": chat}) { // only where the user was last, so three computers don't ring at once
		toast(name, text, chat)
	}
}

// ---- routes ----

const pagePolicy = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-src 'self'; frame-ancestors 'none'"

func routes() *http.ServeMux {
	mux := http.NewServeMux()
	static := http.FileServerFS(ui)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", pagePolicy)
		q.URL.Path = "/ui" + q.URL.Path
		static.ServeHTTP(w, q)
	})
	mux.HandleFunc("GET /open", func(w http.ResponseWriter, q *http.Request) {
		if !same(q.FormValue("k"), S.Cfg.Token) {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "hench", Value: S.Cfg.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		w.Header().Set("Content-Type", "text/html")
		to := ""
		if c := q.FormValue("chat"); regexp.MustCompile(`^[a-z0-9]+$`).MatchString(c) {
			to = "#" + c
		}
		fmt.Fprintf(w, `<meta http-equiv="refresh" content="0;url=/%s">`, to) // a redirect would drop the strict cookie
	})
	for _, m := range []string{"GET", "POST", "DELETE"} { // a pattern without a method would clash with "GET /"
		mux.HandleFunc(m+" /mcp/{key}", serveMCP)
	}
	mux.HandleFunc("GET /oauth", finishSignIn)
	mux.HandleFunc("POST /hook/{id}", hook)
	auth := func(pat string, fn http.HandlerFunc) {
		mux.HandleFunc(pat, func(w http.ResponseWriter, q *http.Request) {
			if callerOf(q).dev == "" { // a device showed its key at the door
				c, err := q.Cookie("hench")
				if err != nil || !same(c.Value, S.Cfg.Token) {
					http.Error(w, "no", http.StatusForbidden)
					return
				}
			}
			fn(w, q)
		})
	}
	auth("GET /api/events", hub.events)
	auth("GET /file", serveFile)
	auth("GET /api/icon", siteIcon)
	auth("POST /api/upload", upload)
	auth("POST /api/hear", voiceHear)
	get := func(path string, fn func(*http.Request) (any, error)) {
		auth("GET "+path, func(w http.ResponseWriter, q *http.Request) { reply(w)(fn(q)) })
	}
	do := func(path string, fn func(in) (any, error)) {
		auth("POST "+path, func(w http.ResponseWriter, q *http.Request) {
			var v in
			if err := json.NewDecoder(io.LimitReader(q.Body, 8<<20)).Decode(&v); err != nil {
				reply(w)(nil, errors.New("bad request"))
				return
			}
			v.ctx, v.from = q.Context(), callerOf(q)
			reply(w)(fn(v))
		})
	}
	get("/api/state", func(q *http.Request) (any, error) { return state(callerOf(q).dev), nil })
	get("/api/here", here)
	do("/api/here", setHere)
	do("/api/screens", screens)
	do("/api/watch", watch)
	do("/api/voice", voiceDo)
	do("/api/join", join)
	do("/api/leave", leave)
	do("/api/find", findHosts)
	do("/api/mesh", network)
	do("/api/update", updateAction)
	do("/api/update/main", updateAction) // the same, but a linked computer sends this one on to its main computer
	do("/api/code", linkCode)
	do("/api/drop", dropDevice)
	do("/api/phone", phoneAction)
	get("/api/chat/{id}", chatPage)
	get("/api/search", search)
	get("/api/library/{id}", library)
	get("/api/export/{id}", exportBot)
	do("/api/view", func(v in) (any, error) {
		hub.mu.Lock()
		hub.views[v.from.dev] = view{v.Chat, v.On, time.Now()}
		if v.On {
			hub.last = v.from.dev
		}
		hub.mu.Unlock()
		S.Lock()
		defer S.Unlock()
		if b := S.bot(v.Chat); b != nil && v.On && b.Unread > 0 {
			b.Unread = 0
			S.save("bots")
			hub.send(map[string]any{"type": "read", "chat": v.Chat})
		}
		return nil, nil
	})
	do("/api/send", func(v in) (any, error) {
		if strings.TrimSpace(v.Text) == "" && len(v.Files) == 0 {
			return nil, errors.New("nothing to send")
		}
		S.Lock()
		if b := S.bot(v.Chat); b != nil {
			b.Draft, b.Attached = "", nil
			S.save("bots")
		}
		S.Unlock()
		return userSent(v.Chat, v.Text, v.Files, v.Reply, v.from.dev)
	})
	do("/api/draft", func(v in) (any, error) {
		S.Lock()
		defer S.Unlock()
		if b := S.bot(v.Chat); b != nil {
			b.Draft, b.Attached = clip(v.Text, 200000), v.Files
			S.save("bots")
		}
		return nil, nil
	})
	do("/api/stop", func(v in) (any, error) { stopChat(v.Chat); return nil, nil })
	do("/api/card", func(v in) (any, error) { return nil, answerCard(v.Chat, v.ID, v.Do, v.Text) })
	do("/api/react", func(v in) (any, error) {
		S.edit(v.Chat, v.ID, func(m *Msg) {
			if m.React == v.Text {
				m.React = ""
			} else {
				m.React = v.Text
			}
		})
		return nil, nil
	})
	do("/api/bot", saveBot)
	do("/api/bot/do", botAction)
	do("/api/import", importBot)
	do("/api/stand", saveStand)
	do("/api/routine", routineAction)
	do("/api/skill", func(v in) (any, error) {
		S.Lock()
		defer S.Unlock()
		for i, k := range S.Skills {
			if k.Bot == v.Chat && (k.Name == v.ID || (v.ID == "" && strings.EqualFold(k.Name, v.Skill.Name))) { // chat is the bot it belongs to
				S.Skills = append(S.Skills[:i:i], S.Skills[i+1:]...)
				break
			}
		}
		if v.Do != "delete" {
			if strings.TrimSpace(v.Skill.Name) == "" || strings.TrimSpace(v.Skill.Body) == "" {
				return nil, errors.New("a skill needs a name and steps")
			}
			v.Skill.T = time.Now().UnixMilli()
			S.Skills = append(S.Skills, v.Skill)
		}
		S.save("skills")
		return nil, nil
	})
	do("/api/fact", func(v in) (any, error) {
		S.Lock()
		defer S.Unlock()
		if v.Do == "import" {
			return bringMemory(S.bot(v.Chat), v.Text), nil
		}
		for i, f := range S.Facts {
			if f.ID == v.ID {
				if v.Do == "delete" {
					S.Facts = append(S.Facts[:i:i], S.Facts[i+1:]...)
				} else {
					S.Facts[i].Text, S.Facts[i].Shared, S.Facts[i].Mine = clip(v.Text, 500), v.On, true
				}
				S.save("facts")
				return nil, nil
			}
		}
		if v.Do == "save" && strings.TrimSpace(v.Text) != "" {
			S.Facts = append(S.Facts, Fact{ID: newID(), Text: clip(v.Text, 500), T: time.Now().UnixMilli(), Shared: v.On, Bot: v.Chat, Mine: true})
			S.save("facts")
		}
		return nil, nil
	})
	do("/api/library", libraryAction)
	do("/api/config", saveConfig)
	do("/api/provider", providerAction)
	do("/api/app", appAction)
	do("/api/vault", func(v in) (any, error) {
		S.Lock()
		defer S.Unlock()
		if v.Do == "delete" {
			delete(S.Vault, v.ID)
			delete(S.Keys, v.ID)
			S.save("vault", "keys")
			return nil, nil
		}
		k := Key{T: time.Now().UnixMilli()}
		if old := S.Keys[v.ID]; old != nil {
			k = *old
		}
		if err := patch(v.Set, &k, "label user site"); err != nil {
			return nil, err
		}
		id := v.ID
		if _, ok := S.Vault[id]; !ok {
			if strings.TrimSpace(k.Label) == "" || v.Text == "" {
				return nil, errors.New("it needs a name and a password")
			}
			id = envName(k.Label)
			for i := 2; S.Vault[id] != ""; i++ {
				id = fmt.Sprintf("%s_%d", envName(k.Label), i)
			}
		}
		if v.Text != "" {
			sealed := seal(v.Text)
			if sealed == "" {
				return nil, errors.New("this computer's keychain didn't open, so nothing was saved")
			}
			S.Vault[id] = sealed
		}
		k.Label, k.User, k.Site = clip(strings.TrimSpace(k.Label), 60), clip(strings.TrimSpace(k.User), 120), clip(siteOf(k.Site), 120)
		S.Keys[id] = &k
		S.save("vault", "keys")
		return nil, nil
	})
	do("/api/open", func(v in) (any, error) {
		if v.Text != "" {
			return nil, openURL(v.Text)
		}
		f, err := msgFile(v.Chat, v.ID, v.N)
		if err != nil {
			return nil, err
		}
		if v.On || !openable[strings.ToLower(filepath.Ext(f.Path))] {
			return nil, reveal(f.Path)
		}
		return nil, shellOpen(f.Path)
	})
	do("/api/quit", func(in) (any, error) { go quit(); return nil, nil })
	do("/api/show", func(in) (any, error) { showWindow(""); return nil, nil })

	return mux
}

// handler is what this computer's own window and AI tools talk to.
func handler(mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		// Only this PC, by its own address: this blocks web pages that point a domain name at 127.0.0.1.
		if h := q.Host; h != fmt.Sprintf("127.0.0.1:%d", port) && h != fmt.Sprintf("localhost:%d", port) {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		if o := q.Header.Get("Origin"); o != "" && o != "http://"+q.Host {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		if l := linked(); l != nil {
			away(l, w, q, mux)
			return
		}
		mux.ServeHTTP(w, q)
	})
}

// openable files start in their own program. Anything else, above all programs and scripts, is only shown in its folder.
var openable = map[string]bool{".pdf": true, ".txt": true, ".md": true, ".csv": true, ".json": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".docx": true, ".xlsx": true, ".pptx": true, ".html": true, ".mp4": true, ".mov": true, ".m4v": true, ".webm": true, ".mkv": true, ".m4a": true, ".mp3": true, ".wav": true, ".zip": true}

func same(a, b string) bool { return b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// in is every field a request may carry.
type in struct {
	ctx      context.Context
	from     caller
	Chat     string                     `json:"chat"`
	ID       string                     `json:"id"`
	Do       string                     `json:"do"`
	Text     string                     `json:"text"`
	Reply    string                     `json:"reply"`
	On       bool                       `json:"on"`
	N        int                        `json:"n"`
	Files    []File                     `json:"files"`
	Set      map[string]json.RawMessage `json:"set"`
	Skill    Skill                      `json:"skill"`
	Provider Provider                   `json:"provider"`
	App      App                        `json:"app"`
}

func reply(w http.ResponseWriter) func(any, error) {
	return func(v any, err error) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(v)
	}
}

const hiddenKey = "saved"

func mask(s string) string {
	if s == "" {
		return ""
	}
	return hiddenKey
}

func state(dev string) any {
	live := liveRuns()
	S.Lock()
	defer S.Unlock()
	c := S.Cfg
	c.Token, c.Cert, c.CertKey, c.Link, c.Devices = "", "", "", nil, nil
	c.PushKey, c.Phones = "", nil
	phones := []map[string]any{}
	for _, p := range S.Cfg.Phones {
		phones = append(phones, map[string]any{"id": p.ID, "name": p.Name, "seen": p.Seen, "push": p.Push != nil})
	}
	c.SearchKey, c.GoogleKey, c.GitKey = mask(c.SearchKey), mask(c.GoogleKey), ""
	c.Providers = append([]Provider{}, c.Providers...)
	for i := range c.Providers {
		c.Providers[i].Key = mask(c.Providers[i].Key)
	}
	c.Apps = append([]App{}, c.Apps...)
	for i := range c.Apps {
		a := &c.Apps[i]
		a.Token, a.Refresh, a.Secret = mask(a.Token), "", ""
		env := map[string]string{}
		for k, v := range a.Env {
			env[k] = mask(v)
		}
		a.Env = env
	}
	last := map[string]any{}
	for _, b := range S.Bots {
		ms := S.log(b.ID).msgs
		for i := len(ms) - 1; i >= 0; i-- {
			if ms[i].Text != "" || ms[i].Card != nil || len(ms[i].Files) > 0 {
				t := ms[i].Text
				if t == "" && ms[i].Card != nil {
					t = ms[i].Card.Title
				}
				if t == "" && len(ms[i].Files) > 0 {
					t = ms[i].Files[0].Name
				}
				last[b.ID] = map[string]any{"text": clip(t, 160), "t": ms[i].T, "from": ms[i].From}
				break
			}
		}
	}
	names := vaultList()
	update.Lock()
	next := map[string]any{"ready": update.ready, "yes": update.yes, "err": update.err}
	update.Unlock()
	copyBots := make([]Bot, len(S.Bots))
	for i, b := range S.Bots {
		copyBots[i] = *b
		copyBots[i].Summary = ""
	}
	rs := make([]Routine, len(S.Routines))
	for i, x := range S.Routines {
		rs[i] = *x
		rs[i].Seen = ""
	}
	// Encoded here, while the lock is held, so nothing changes underneath.
	b, _ := json.Marshal(map[string]any{"config": c, "bots": copyBots, "routines": rs, "skills": S.Skills, "facts": S.Facts, "vault": names, "days": S.Days, "plan": S.Plan, "next": next,
		"last": last, "runs": live, "version": version, "port": port, "me": dev, "computers": computers(), "phones": phones, "clis": map[string]bool{"claude": findCLI("claude") != "", "codex": findCLI("codex") != ""}})
	return json.RawMessage(b)
}

func chatPage(q *http.Request) (any, error) {
	S.Lock()
	defer S.Unlock()
	if S.bot(q.PathValue("id")) == nil {
		return nil, errors.New("no such chat")
	}
	ms := S.log(q.PathValue("id")).msgs
	end := len(ms)
	if b := q.FormValue("before"); b != "" {
		for i, m := range ms {
			if m.ID == b {
				end = i
			}
		}
	}
	start := max(0, end-60)
	if a := q.FormValue("around"); a != "" {
		for i, m := range ms {
			if m.ID == a {
				start = min(start, max(0, i-10))
			}
		}
	}
	b, _ := json.Marshal(map[string]any{"msgs": ms[start:end], "more": start > 0})
	return json.RawMessage(b), nil
}

func search(q *http.Request) (any, error) {
	want := strings.ToLower(strings.TrimSpace(q.FormValue("q")))
	only := q.FormValue("chat")
	out := []map[string]any{}
	if want == "" {
		return out, nil
	}
	S.Lock()
	defer S.Unlock()
	for _, b := range S.Bots {
		if only != "" && b.ID != only {
			continue
		}
		ms := S.log(b.ID).msgs
		n := 0
		for i := len(ms) - 1; i >= 0 && n < 8; i-- {
			t := ms[i].Text
			for _, f := range ms[i].Files {
				t += " " + f.Name
			}
			if at := strings.Index(strings.ToLower(t), want); at >= 0 {
				n++
				r := []rune(strings.ToValidUTF8(t[max(0, min(at, len(t))-40):], ""))
				out = append(out, map[string]any{"chat": b.ID, "id": ms[i].ID, "t": ms[i].T, "from": ms[i].From, "text": clip(string(r), 140)})
			}
		}
	}
	return out, nil
}

var link = regexp.MustCompile(`https?://[^\s<>()"'\]]+`)

func library(q *http.Request) (any, error) {
	S.Lock()
	defer S.Unlock()
	id := q.PathValue("id")
	out, seen := []map[string]any{}, map[string]bool{}
	ms := S.log(id).msgs
	for i := len(ms) - 1; i >= 0 && len(out) < 300; i-- {
		m := ms[i]
		for n, f := range m.Files {
			if !seen[f.Path] {
				seen[f.Path] = true
				kind := "file"
				if f.Page != "" {
					kind = "page"
				} else if t, _, _ := strings.Cut(f.Mime, "/"); t == "image" || t == "video" {
					kind = t
				}
				out = append(out, map[string]any{"kind": kind, "name": f.Name, "page": f.Page, "size": f.Size, "t": m.T, "id": m.ID, "n": n})
			}
		}
		for _, l := range link.FindAllString(m.Text, 10) {
			l = strings.TrimRight(l, ".,;:!?*`")
			if !seen[l] {
				seen[l] = true
				out = append(out, map[string]any{"kind": "link", "name": l, "t": m.T, "id": m.ID})
			}
		}
	}
	return out, nil
}

func msgFile(chat, id string, n int) (File, error) {
	S.Lock()
	defer S.Unlock()
	if m := S.log(chat).idx[id]; m != nil && n >= 0 && n < len(m.Files) {
		return m.Files[n], nil
	}
	if b := S.bot(chat); b != nil && id == "draft" && n >= 0 && n < len(b.Attached) {
		return b.Attached[n], nil
	}
	return File{}, errors.New("no such file")
}

func serveFile(w http.ResponseWriter, q *http.Request) {
	n, _ := strconv.Atoi(q.FormValue("n"))
	var path string
	if av := q.FormValue("avatar"); av != "" {
		path = filepath.Join(S.dir, "files", "avatars", filepath.Base(av))
	} else {
		f, err := msgFile(q.FormValue("chat"), q.FormValue("id"), n)
		if err != nil {
			http.NotFound(w, q)
			return
		}
		path = f.Path
	}
	// Whatever a bot made runs walled off: no network, no cookies, no access to Hench.
	if strings.EqualFold(filepath.Ext(path), ".pdf") { // the browser's PDF viewer refuses to run in a sandbox, and has its own
		w.Header().Set("Content-Type", "application/pdf")
	} else {
		w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-forms; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data: blob:; font-src data:; media-src data:")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Name", url.QueryEscape(filepath.Base(path)))
	if q.FormValue("save") != "" {
		w.Header().Set("Content-Disposition", "attachment")
	}
	http.ServeFile(w, q, path)
}

func upload(w http.ResponseWriter, q *http.Request) {
	name := q.FormValue("name")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	S.Lock()
	dir := filepath.Join(S.dir, "files", "avatars")
	if q.FormValue("avatar") == "" {
		if S.bot(q.FormValue("chat")) == nil {
			S.Unlock()
			reply(w)(nil, errors.New("no such chat"))
			return
		}
		dir = filepath.Join(S.home(q.FormValue("chat")), "in")
		if q.FormValue("library") != "" {
			dir = filepath.Join(S.home(q.FormValue("chat")), "library")
		}
	}
	S.Unlock()
	os.MkdirAll(dir, 0700)
	p := free(dir, name)
	f, err := os.Create(p)
	if err != nil {
		reply(w)(nil, err)
		return
	}
	_, err = io.Copy(f, http.MaxBytesReader(w, q.Body, 250<<20))
	f.Close()
	if err != nil {
		os.Remove(p)
		reply(w)(nil, errors.New("the upload failed; files can be up to 250 MB"))
		return
	}
	if q.FormValue("library") != "" {
		if err := shelve(p); err != nil {
			reply(w)(nil, err)
			return
		}
	}
	reply(w)(fileInfo(p))
}

// ---- bots ----

// addBot fills in the defaults and adds a bot. Call with the lock held.
func addBot(b *Bot) {
	b.ID, b.Created = newID(), time.Now().UnixMilli()
	if b.Access == "" {
		b.Access = "ask"
	}
	if b.Avatar.Color == "" {
		b.Avatar = pickAvatar(b.Name, len(S.Bots))
	}
	S.Bots = append(S.Bots, b)
	S.save("bots")
}

var colors = []string{"#f0453a", "#1fbf75", "#f59a23", "#4b8df8", "#a56bf5", "#ef6fae", "#17b8c4", "#e8c132", "#8b95a5", "#ff7a59"}

// pickAvatar starts from the name and moves on until it finds a character nobody has yet.
func pickAvatar(name string, n int) Avatar {
	h := 0
	for _, c := range name {
		h = h*31 + int(c)
	}
	used := map[int]bool{}
	for _, b := range S.Bots {
		used[b.Avatar.Shape%16] = true
	}
	h &= 0xffffff
	for i := 0; i < 16 && used[h%16]; i++ {
		h++
	}
	return Avatar{Shape: h % 16, Color: colors[n%len(colors)]}
}

func patch(set map[string]json.RawMessage, v any, allowed string) error {
	keep := map[string]json.RawMessage{}
	for k, x := range set {
		if strings.Contains(" "+allowed+" ", " "+k+" ") {
			keep[k] = x
		}
	}
	b, _ := json.Marshal(keep)
	return json.Unmarshal(b, v)
}

func saveBot(v in) (any, error) {
	S.Lock()
	defer S.Unlock()
	defer hub.send(map[string]any{"type": "bots"})
	fields := "name role about wasAbout avatar provider model effort pinned hidden muted section members folders access noLearn group"
	if v.ID == "" {
		b := &Bot{}
		if err := patch(v.Set, b, fields); err != nil {
			return nil, err
		}
		b.Name = strings.TrimSpace(clip(b.Name, 40))
		if b.Name == "" {
			return nil, errors.New("it needs a name")
		}
		if o := S.botNamed(b.Name); o != nil {
			return nil, errors.New("there's already one called " + b.Name)
		}
		if b.Group && (len(b.Members) < 2 || len(b.Members) > 6) {
			return nil, errors.New("a group needs 2 to 6 bots")
		}
		addBot(b)
		return b, nil
	}
	b := S.bot(v.ID)
	if b == nil {
		return nil, errors.New("no such bot")
	}
	c := *b
	c.Members, c.Folders = nil, nil // so a shorter list replaces the old one
	if err := patch(v.Set, &c, strings.TrimSuffix(fields, " group")); err != nil {
		return nil, err
	}
	if _, ok := v.Set["members"]; !ok {
		c.Members = b.Members
	}
	if _, ok := v.Set["folders"]; !ok {
		c.Folders = b.Folders
	}
	if strings.TrimSpace(c.Name) == "" {
		return nil, errors.New("it needs a name")
	}
	if o := S.botNamed(c.Name); o != nil && o.ID != c.ID {
		return nil, errors.New("there's already one called " + c.Name)
	}
	*b = c
	S.save("bots")
	return b, nil
}

func botAction(v in) (any, error) {
	if v.Do == "delete" || v.Do == "reset" {
		stopChat(v.ID)
	}
	S.Lock()
	defer S.Unlock()
	defer hub.send(map[string]any{"type": "bots"})
	b := S.bot(v.ID)
	if b == nil {
		return nil, errors.New("no such bot")
	}
	switch v.Do {
	case "move": // next to another bot, into its section
		to := S.bot(v.Text)
		if to == nil || to == b {
			return nil, nil
		}
		S.Bots = slices.DeleteFunc(S.Bots, func(o *Bot) bool { return o == b })
		at := slices.Index(S.Bots, to)
		if v.On {
			at++
		}
		S.Bots = slices.Insert(S.Bots, at, b)
		b.Section, b.Pinned = to.Section, to.Pinned
	case "unread":
		b.Unread = max(1, b.Unread)
	case "up", "down":
		for i, o := range S.Bots {
			if o == b {
				step := map[string]int{"up": -1, "down": 1}[v.Do]
				j := i + step
				for j >= 0 && j < len(S.Bots) && (S.Bots[j].Section != b.Section || S.Bots[j].Pinned != b.Pinned || S.Bots[j].Hidden) { // past the ones shown elsewhere
					j += step
				}
				if j >= 0 && j < len(S.Bots) {
					S.Bots[i], S.Bots[j] = S.Bots[j], S.Bots[i]
				}
				break
			}
		}
	case "duplicate":
		c := *b
		c.Name, c.Summary, c.SumTo, c.Unread, c.Learnt = b.Name+" copy", "", "", 0, ""
		for i := 2; S.botNamed(c.Name) != nil; i++ {
			c.Name = fmt.Sprintf("%s copy %d", b.Name, i)
		}
		addBot(&c)
		for _, x := range append([]*Routine{}, S.Routines...) {
			if x.Bot == b.ID {
				y := *x
				y.ID, y.Bot, y.Runs, y.Paused, y.Key = newID(), c.ID, []RunRec{}, true, ""
				S.Routines = append(S.Routines, &y)
			}
		}
		S.save("routines")
		S.save("bots")
		return c.ID, nil
	case "reset":
		os.Remove(S.logPath(b.ID))
		delete(S.logs, b.ID)
		b.Summary, b.SumTo, b.Unread = "", "", 0
		defer hub.send(map[string]any{"type": "reset", "chat": b.ID})
	case "delete":
		os.Remove(standFile(b.ID))
		for i, o := range S.Bots {
			if o == b {
				S.Bots = append(S.Bots[:i:i], S.Bots[i+1:]...)
				break
			}
		}
		for _, o := range S.Bots {
			for i, m := range o.Members {
				if m == b.ID {
					o.Members = append(o.Members[:i:i], o.Members[i+1:]...)
					break
				}
			}
		}
		rs, fs := []*Routine{}, []Fact{}
		for _, x := range S.Routines {
			if x.Bot != b.ID {
				rs = append(rs, x)
			}
		}
		for _, f := range S.Facts {
			if f.Bot != b.ID || f.Shared {
				fs = append(fs, f)
			}
		}
		S.Skills = slices.DeleteFunc(S.Skills, func(k Skill) bool { return k.Bot == b.ID })
		S.Routines, S.Facts = rs, fs
		os.Remove(S.logPath(b.ID))
		delete(S.logs, b.ID)
		os.RemoveAll(filepath.Join(S.dir, "files", b.ID))
		S.save("routines", "facts", "skills")
	default:
		return nil, errors.New("unknown action")
	}
	S.save("bots")
	return nil, nil
}

type template struct {
	Hench    int       `json:"hench"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	About    string    `json:"about"`
	Avatar   Avatar    `json:"avatar"`
	Skills   []Skill   `json:"skills,omitempty"`
	Routines []Routine `json:"routines,omitempty"`
}

func exportBot(q *http.Request) (any, error) {
	S.Lock()
	defer S.Unlock()
	b := S.bot(q.PathValue("id"))
	if b == nil {
		return nil, errors.New("no such bot")
	}
	t := template{Hench: 1, Name: b.Name, Role: b.Role, About: b.About, Avatar: b.Avatar}
	t.Avatar.Img = ""
	for _, k := range S.Skills {
		if k.Bot == "" || k.Bot == b.ID {
			k.Bot = ""
			t.Skills = append(t.Skills, k)
		}
	}
	for _, x := range S.Routines {
		if x.Bot == b.ID {
			t.Routines = append(t.Routines, Routine{Name: x.Name, Do: x.Do, When: x.When})
		}
	}
	return t, nil
}

func importBot(v in) (any, error) {
	var t template
	if json.Unmarshal([]byte(v.Text), &t) != nil || t.Name == "" {
		return nil, errors.New("that isn't a Hench bot file")
	}
	S.Lock()
	defer S.Unlock()
	defer hub.send(map[string]any{"type": "bots"})
	b := &Bot{Name: clip(t.Name, 40), Role: clip(t.Role, 80), About: clip(t.About, 8000), Avatar: t.Avatar}
	b.Avatar.Img = ""
	if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(b.Avatar.Color) {
		b.Avatar = Avatar{}
	}
	for i := 2; S.botNamed(b.Name) != nil; i++ {
		b.Name = fmt.Sprintf("%s %d", clip(t.Name, 36), i)
	}
	addBot(b)
	for _, k := range t.Skills {
		if k.Name != "" && skillAt(b.ID, k.Name) < 0 {
			k.Bot = b.ID
			S.Skills = append(S.Skills, k)
		}
	}
	for _, x := range t.Routines { // someone else's routines start paused
		if _, err := nextRun(x.When, time.Now()); err == nil && !watchesFile(x.When) {
			S.Routines = append(S.Routines, &Routine{ID: newID(), Bot: b.ID, Name: x.Name, Do: x.Do, When: x.When, Paused: true, Runs: []RunRec{}})
		}
	}
	S.save("skills", "routines")
	return b.ID, nil
}

func watchesFile(when string) bool {
	m := watchRe.FindStringSubmatch(strings.TrimSpace(when))
	return m != nil && !strings.HasPrefix(strings.ToLower(m[1]), "http")
}

func routineAction(v in) (any, error) {
	if v.Do == "test" {
		go fire(v.ID, "", true)
		return nil, nil
	}
	S.Lock()
	defer S.Unlock()
	defer hub.send(map[string]any{"type": "routines"})
	x := S.routine(v.ID)
	if x == nil && v.Do != "save" {
		return nil, errors.New("no such routine")
	}
	switch v.Do {
	case "pause":
		x.Paused = true
	case "resume":
		next, err := nextRun(x.When, time.Now())
		if err != nil {
			return nil, err
		}
		x.Paused, x.Next = false, ms(next)
	case "delete":
		S.dropRoutine(v.ID)
	case "save":
		n := Routine{ID: newID(), Bot: v.Chat, Runs: []RunRec{}}
		if x != nil {
			n = *x
		}
		was := n.When
		if err := patch(v.Set, &n, "name do when"); err != nil {
			return nil, err
		}
		if strings.TrimSpace(n.Name) == "" || strings.TrimSpace(n.Do) == "" || S.bot(n.Bot) == nil {
			return nil, errors.New("a routine needs a name and something to do")
		}
		next, err := nextRun(n.When, time.Now())
		if err != nil {
			return nil, err
		}
		if n.When != was {
			n.Seen = ""
			if watchRe.MatchString(n.When) {
				next = time.Now()
			}
		}
		n.Next = ms(next)
		if strings.EqualFold(strings.TrimSpace(n.When), "webhook") && n.Key == "" {
			n.Key = newID() + newID()
		}
		if x != nil {
			*x = n
		} else {
			S.Routines = append(S.Routines, &n)
		}
	}
	S.save("routines")
	return nil, nil
}

func hook(w http.ResponseWriter, q *http.Request) {
	S.Lock()
	x := S.routine(q.PathValue("id"))
	ok := x != nil && !x.Paused && same(strings.TrimPrefix(q.Header.Get("Authorization"), "Bearer "), x.Key)
	S.Unlock()
	if !ok {
		http.Error(w, "no", http.StatusForbidden)
		return
	}
	b, _ := io.ReadAll(io.LimitReader(q.Body, 100<<10))
	go fire(q.PathValue("id"), clip(string(b), 8000), false)
	w.Write([]byte("ok\n"))
}

// ---- settings ----

func saveConfig(v in) (any, error) {
	S.Lock()
	defer S.Unlock()
	defer hub.send(map[string]any{"type": "config"})
	old, auto := S.Cfg.SearchKey, S.Cfg.Autostart
	if _, ok := v.Set["rules"]; ok {
		S.Cfg.Rules = nil
	}
	if err := patch(v.Set, &S.Cfg, "user theme accent default rules review free screen dayCap autostart notify beta searchKey ready"); err != nil {
		return nil, err
	}
	switch k := S.Cfg.SearchKey; {
	case k == hiddenKey:
		S.Cfg.SearchKey = old
	case k != old && k != "":
		S.Cfg.SearchKey = seal(k)
	}
	if S.Cfg.Autostart != auto {
		if err := setAutostart(S.Cfg.Autostart); err != nil {
			S.Cfg.Autostart = auto
			return nil, err
		}
	}
	S.save("config")
	return nil, nil
}

func providerAction(v in) (any, error) {
	S.Lock()
	old := S.provider(v.Provider.ID)
	p := v.Provider
	if old != nil && p.ID != "" && p.Key == hiddenKey {
		if p.URL != old.URL {
			S.Unlock()
			return nil, errors.New("type the key again when you change the address") // else a new address would receive the old key
		}
		p.Key = old.Key
	} else if p.Key != "" {
		p.Key = seal(p.Key)
	}
	S.Unlock()
	switch v.Do {
	case "models":
		p.Key = unseal(p.Key)
		return listModels(p)
	case "test":
		p.Key = unseal(p.Key)
		ctx, cancel := context.WithTimeout(v.ctx, 90*time.Second)
		defer cancel()
		res, err := ask(ctx, p, Req{System: "Reply with one word.", Msgs: []LMsg{{Role: "user", Text: "Say ready."}}, Dir: os.TempDir()}, Sink{Delta: func(string) {}, Say: func(string) {}})
		if err != nil {
			return nil, err
		}
		return map[string]any{"text": clip(res.Text, 60), "usage": res.Usage}, nil
	}
	S.Lock()
	defer S.Unlock()
	defer hub.send(map[string]any{"type": "config"})
	if v.Do == "delete" {
		for i, o := range S.Cfg.Providers {
			if o.ID == p.ID {
				S.Cfg.Providers = append(S.Cfg.Providers[:i:i], S.Cfg.Providers[i+1:]...)
				break
			}
		}
		if S.Cfg.Default == p.ID {
			S.Cfg.Default = ""
			if len(S.Cfg.Providers) > 0 {
				S.Cfg.Default = S.Cfg.Providers[0].ID
			}
		}
		S.save("config")
		return nil, nil
	}
	if p.URL != "" {
		if err := safeURL(p.URL); err != nil {
			return nil, err
		}
	}
	if p.ID != "" && old != nil {
		*S.provider(p.ID) = p
	} else {
		p.ID = newID()
		S.Cfg.Providers = append(S.Cfg.Providers, p)
	}
	if S.Cfg.Default == "" {
		S.Cfg.Default = p.ID
	}
	S.save("config")
	return p.ID, nil
}

// safeURL refuses to send keys over plain http, except to this computer.
func safeURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return errors.New("that's not a full address")
	}
	if h := u.Hostname(); u.Scheme != "https" && h != "localhost" && h != "127.0.0.1" {
		return errors.New("use an https address")
	}
	return nil
}

func appAction(v in) (any, error) {
	a := v.App
	S.Lock()
	var old *App
	for i := range S.Cfg.Apps {
		if S.Cfg.Apps[i].ID == a.ID && a.ID != "" {
			old = &S.Cfg.Apps[i]
		}
	}
	switch v.Do {
	case "google":
		defer S.Unlock()
		id, key := strings.TrimSpace(a.Client), strings.TrimSpace(a.Secret)
		if !strings.HasSuffix(id, ".apps.googleusercontent.com") || key == "" {
			return nil, errors.New("the client ID ends in .apps.googleusercontent.com, and the secret goes in the second box")
		}
		S.Cfg.GoogleID, S.Cfg.GoogleKey = id, seal(key)
		S.save("config")
		hub.send(map[string]any{"type": "config"})
		return nil, nil
	case "delete", "toggle":
		if old == nil {
			S.Unlock()
			return nil, errors.New("no such app")
		}
		if v.Do == "toggle" {
			old.Off = !old.Off
		} else {
			for i := range S.Cfg.Apps {
				if &S.Cfg.Apps[i] == old {
					S.Cfg.Apps = append(S.Cfg.Apps[:i:i], S.Cfg.Apps[i+1:]...)
					break
				}
			}
		}
		S.save("config")
		S.Unlock()
		apps.drop(a.ID)
		hub.send(map[string]any{"type": "config"})
		return nil, nil
	case "signin", "test":
		if old == nil {
			S.Unlock()
			return nil, errors.New("no such app")
		}
		a = *old
		S.Unlock()
		if v.Do == "signin" {
			u, err := beginSignIn(v.ctx, a, v.from.port)
			if err != nil {
				return nil, err
			}
			return map[string]string{"open": u}, nil // the window opens it, on whichever computer that is
		}
		c, err := apps.get(v.ctx, a.ID)
		if errors.Is(err, errSignIn) {
			return map[string]any{"signin": true}, nil
		}
		if err != nil {
			return nil, err
		}
		names := []string{}
		for _, t := range c.tools {
			names = append(names, t.Name)
		}
		return map[string]any{"tools": names}, nil
	}
	defer S.Unlock()
	a.Name = strings.ReplaceAll(strings.TrimSpace(a.Name), "/", "-")
	if a.Name == "" || (a.Cmd == "") == (a.URL == "") {
		return nil, errors.New("an app needs a name and either an address or a command")
	}
	if a.URL != "" {
		if err := safeURL(a.URL); err != nil {
			return nil, err
		}
	}
	env := map[string]string{}
	for k, x := range a.Env {
		if x == hiddenKey && old != nil {
			env[k] = old.Env[k]
		} else {
			env[k] = seal(x)
		}
	}
	a.Env = env
	if old != nil && a.Token == hiddenKey && a.URL == old.URL {
		a.Token, a.Refresh, a.Client, a.Secret, a.TokenEP, a.Back, a.Expires = old.Token, old.Refresh, old.Client, old.Secret, old.TokenEP, old.Back, old.Expires
	} else if a.Token != "" && a.Token != hiddenKey {
		a.Token = seal(a.Token)
	} else {
		a.Token = ""
	}
	a.State, a.Tools = "", 0 // unknown until it is tried
	if old != nil {
		*old = a
	} else {
		a.ID = newID()
		S.Cfg.Apps = append(S.Cfg.Apps, a)
	}
	S.save("config")
	go apps.drop(a.ID)
	hub.send(map[string]any{"type": "config"})
	return a.ID, nil
}
