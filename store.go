package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Avatar struct {
	Shape int    `json:"shape"`
	Color string `json:"color"`
	Face  int    `json:"face"`
	Top   int    `json:"top"`
	Img   string `json:"img,omitempty"`
}

// Bot is one teammate, or a group chat when Group is set.
type Bot struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Role     string   `json:"role"`
	About    string   `json:"about"`
	WasAbout string   `json:"wasAbout,omitempty"` // from before the bot last changed it itself
	Avatar   Avatar   `json:"avatar"`
	Provider string   `json:"provider"`
	Model    string   `json:"model"`
	Effort   string   `json:"effort"`
	Pinned   bool     `json:"pinned"`
	Hidden   bool     `json:"hidden"`
	Muted    bool     `json:"muted"`
	Section  string   `json:"section"`
	Group    bool     `json:"group"`
	Members  []string `json:"members"`
	Folders  []string `json:"folders"`
	Access   string   `json:"access"` // ask (like the others), careful, auto, free, off
	NoLearn  bool     `json:"noLearn"`
	Created  int64    `json:"created"`
	Unread   int      `json:"unread"`
	Draft    string   `json:"draft"`
	Attached []File   `json:"attached,omitempty"` // the files of the draft

	// Rolling summary of everything up to and including message SumTo.
	Summary string `json:"summary"`
	SumTo   string `json:"sumTo"`

	ToLearn bool   `json:"toLearn,omitempty"` // something was said since the last look back
	Learnt  string `json:"learnt,omitempty"`  // the last message it looked at
	Stand   string `json:"stand,omitempty"`   // which look its figure on the screen was drawn from (ui/stand.js)
}

type File struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	Mime string `json:"mime"`
	Page string `json:"page,omitempty"`
}

type Step struct {
	Tool string `json:"tool"`
	What string `json:"what"`
	OK   bool   `json:"ok"`
	Bot  string `json:"bot,omitempty"`
}

type Card struct {
	Kind    string   `json:"kind"`           // approve, ask, secret, mac, login
	Sort    string   `json:"sort,omitempty"` // for approve: send, buy, delete, danger, self, ask
	Title   string   `json:"title"`
	Detail  string   `json:"detail"`
	Say     string   `json:"say,omitempty"` // what a command does, in words. The command itself is a click away
	Warn    string   `json:"warn,omitempty"`
	Rule    string   `json:"rule,omitempty"`
	Options []string `json:"options,omitempty"`
	State   string   `json:"state"` // open, allowed, denied, expired, answered
	Edit    bool     `json:"edit,omitempty"`
}

type Usage struct {
	In     int `json:"in"`
	Out    int `json:"out"`
	Cached int `json:"cached"`
	Calls  int `json:"calls"`
}

func (u *Usage) add(v Usage) { u.In += v.In; u.Out += v.Out; u.Cached += v.Cached; u.Calls += v.Calls }

type Msg struct {
	ID      string   `json:"id"`
	T       int64    `json:"t"`
	From    string   `json:"from"` // "me" or a bot id
	Text    string   `json:"text"`
	Files   []File   `json:"files,omitempty"`
	Reply   string   `json:"reply,omitempty"`
	Via     string   `json:"via,omitempty"` // the device it was typed on
	React   string   `json:"react,omitempty"`
	Steps   []Step   `json:"steps,omitempty"`
	Card    *Card    `json:"card,omitempty"`
	Routine string   `json:"routine,omitempty"`
	Usage   *Usage   `json:"usage,omitempty"`
	Err     bool     `json:"err,omitempty"`
	Gone    bool     `json:"gone,omitempty"`
	Learned []string `json:"learned,omitempty"` // what a bot took from this chat afterwards
}

type Fact struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	T      int64  `json:"t"`
	Shared bool   `json:"shared"`
	Bot    string `json:"bot"`
	Mine   bool   `json:"mine,omitempty"` // the user wrote it, so learning leaves it alone
}

type Skill struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
	Body string `json:"body"`
	T    int64  `json:"t"`
	Bot  string `json:"bot,omitempty"` // whose it is, empty for every bot
}

type RunRec struct {
	T     int64  `json:"t"`
	State string `json:"state"`
	Note  string `json:"note"`
	Tok   int    `json:"tok"`
}

type Routine struct {
	ID     string   `json:"id"`
	Bot    string   `json:"bot"`
	Name   string   `json:"name"`
	Do     string   `json:"do"`
	When   string   `json:"when"`
	Paused bool     `json:"paused"`
	Next   int64    `json:"next"`
	Key    string   `json:"key,omitempty"`
	Seen   string   `json:"seen,omitempty"`
	Runs   []RunRec `json:"runs"`
	Skips  int      `json:"skips"` // checks that found nothing new and cost no tokens
}

type Provider struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // openai, anthropic, claude-cli, codex-cli
	URL   string `json:"url"`
	Key   string `json:"key"` // sealed on disk
	Model string `json:"model"`
	Cheap string `json:"cheap"`
	Image string `json:"image"`
}

type App struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Cmd     string            `json:"cmd"`
	URL     string            `json:"url"`
	Env     map[string]string `json:"env,omitempty"`
	Token   string            `json:"token"` // sealed
	Refresh string            `json:"refresh"`
	Expires int64             `json:"expires"`
	Client  string            `json:"client"`
	Secret  string            `json:"secret"`
	TokenEP string            `json:"tokenEP"`
	Back    string            `json:"back"` // the address it was registered to return to
	Off     bool              `json:"off"`
	State   string            `json:"state"` // "ok", "signin", or what went wrong last time; empty before the first try
	Tools   int               `json:"tools"`
}

type Rule struct {
	Text string `json:"text"`
	Do   string `json:"do"` // allow, ask
	Bot  string `json:"bot,omitempty"`
}

type Config struct {
	User      string     `json:"user"`
	Port      int        `json:"port"`
	Token     string     `json:"token"`
	Theme     string     `json:"theme"`
	Accent    string     `json:"accent"`
	Providers []Provider `json:"providers"`
	Default   string     `json:"default"`
	Apps      []App      `json:"apps"`
	Rules     []Rule     `json:"rules"`
	Review    bool       `json:"review"`
	Free      bool       `json:"free,omitempty"` // full autonomy, see level
	Screen    string     `json:"screen"`         // on once the user said bots may use it, off, or empty before anyone asked
	DayCap    int        `json:"dayCap"`         // routines stop above this many tokens a day
	Autostart bool       `json:"autostart"`
	Docked    bool       `json:"docked,omitempty"` // put in the Mac's Dock once
	Beta      string     `json:"beta,omitempty"`   // on or off, once a beta ran here
	Notify    bool       `json:"notify"`
	Dictate   bool       `json:"dictate,omitempty"` // the hotkeys for talking are on, on this computer
	SearchKey string     `json:"searchKey"`         // sealed, Brave Search
	GoogleID  string     `json:"googleID"`          // the user's own Google client: Gmail, Calendar and Drive only let those in
	GoogleKey string     `json:"googleKey"`         // sealed
	Ready     bool       `json:"ready"`
	GitKey    string     `json:"gitKey"` // sealed, lets this computer fetch updates from a private repo

	Name    string   `json:"name"` // this computer
	Kind    string   `json:"kind"`
	NoBots  bool     `json:"noBots"`  // a linked device that lends the host nothing but its screen
	Link    *Link    `json:"link"`    // set on a device: the computer that runs everything
	Hosting bool     `json:"hosting"` // set on the host once it takes devices
	Devices []Device `json:"devices"`
	Cert    string   `json:"cert"`
	CertKey string   `json:"certKey"` // sealed

	Phones    []Phone `json:"phones,omitempty"`
	PhonePort int     `json:"phonePort,omitempty"` // of the phone door on 127.0.0.1
	PhoneHost string  `json:"phoneHost,omitempty"` // its address on Tailscale
	PushKey   string  `json:"pushKey,omitempty"`   // sealed
}

type Store struct {
	sync.Mutex
	dir      string
	Cfg      Config
	Bots     []*Bot
	Facts    []Fact
	Skills   []Skill
	Routines []*Routine
	Vault    map[string]string            // name to sealed value
	Keys     map[string]*Key              // what each of those is, for people
	Days     map[string]map[string]*Usage // day, bot id
	Plan     Plan
	logs     map[string]*chatLog
	dirty    map[string]bool
	wake     chan struct{}
}

type chatLog struct {
	msgs []*Msg
	idx  map[string]*Msg
	used time.Time
}

var S *Store

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func readJSON(path string, v any) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if json.Unmarshal(b, v) != nil {
		os.Rename(path, path+".broken-"+time.Now().Format("20060102150405"))
	}
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func openStore(dir string) *Store {
	os.MkdirAll(filepath.Join(dir, "chats"), 0700)
	s := &Store{dir: dir, logs: map[string]*chatLog{}, dirty: map[string]bool{}, wake: make(chan struct{}, 1), Vault: map[string]string{}, Keys: map[string]*Key{}, Days: map[string]map[string]*Usage{}}
	s.Cfg = Config{Theme: "dark", Accent: "bot", Review: true, Notify: true, DayCap: 400000}
	readJSON(s.p("config"), &s.Cfg)
	readJSON(s.p("bots"), &s.Bots)
	readJSON(s.p("facts"), &s.Facts)
	readJSON(s.p("skills"), &s.Skills)
	readJSON(s.p("routines"), &s.Routines)
	readJSON(s.p("vault"), &s.Vault)
	readJSON(s.p("keys"), &s.Keys)
	readJSON(s.p("usage"), &s.Days)
	readJSON(s.p("plan"), &s.Plan)
	if s.Cfg.Token == "" {
		s.Cfg.Token = newID() + newID() + newID()
	}
	for _, b := range s.Bots { // the old crew got new names and faces; one the user changed in any way stays as it is
		if n, ok := recast[b.Name]; ok && b.Role == n.role && b.Avatar == n.was {
			b.Name, b.Avatar = n.name, n.now
			s.save("bots")
		}
	}
	if s.Cfg.Name == "" {
		s.Cfg.Name, s.Cfg.Kind = computerName(), computerKind()
	}
	go s.saver()
	return s
}

func (s *Store) p(name string) string { return filepath.Join(s.dir, name+".json") }

// save marks a file as changed; the saver writes it a moment later. Call with the lock held.
func (s *Store) save(names ...string) {
	for _, n := range names {
		s.dirty[n] = true
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Store) saver() {
	for range s.wake {
		time.Sleep(300 * time.Millisecond)
		s.flush()
	}
}

var flushMu sync.Mutex

func (s *Store) flush() {
	flushMu.Lock()
	defer flushMu.Unlock()
	s.Lock()
	out := map[string][]byte{}
	for n := range s.dirty {
		var v any
		switch n {
		case "config":
			v = s.Cfg
		case "bots":
			v = s.Bots
		case "facts":
			v = s.Facts
		case "skills":
			v = s.Skills
		case "routines":
			v = s.Routines
		case "vault":
			v = s.Vault
		case "keys":
			v = s.Keys
		case "usage":
			v = s.Days
		case "plan":
			v = s.Plan
		}
		if b, err := json.Marshal(v); err == nil {
			out[n] = b
		}
	}
	s.dirty = map[string]bool{}
	s.Unlock()
	for n, b := range out {
		if err := writeAtomic(s.p(n), b); err != nil {
			s.Lock()
			s.dirty[n] = true
			s.Unlock()
		}
	}
}

func (s *Store) bot(id string) *Bot {
	for _, b := range s.Bots {
		if b.ID == id {
			return b
		}
	}
	return nil
}

func (s *Store) botNamed(name string) *Bot {
	name = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	for _, b := range s.Bots {
		if strings.ToLower(b.Name) == name || b.ID == name {
			return b
		}
	}
	return nil
}

func (s *Store) provider(id string) *Provider {
	if id == "" {
		id = s.Cfg.Default
	}
	for i := range s.Cfg.Providers {
		if s.Cfg.Providers[i].ID == id {
			return &s.Cfg.Providers[i]
		}
	}
	return nil
}

func (s *Store) logPath(chat string) string { return filepath.Join(s.dir, "chats", chat+".jsonl") }

// home is the folder a bot works in without asking.
func (s *Store) home(bot string) string {
	d := filepath.Join(s.dir, "files", bot)
	os.MkdirAll(d, 0700)
	return d
}

// log returns a chat's messages, reading them from disk the first time. Call with the lock held.
func (s *Store) log(chat string) *chatLog {
	if l := s.logs[chat]; l != nil {
		l.used = time.Now()
		return l
	}
	l := &chatLog{idx: map[string]*Msg{}, used: time.Now()}
	lines := 0
	if f, err := os.Open(s.logPath(chat)); err == nil {
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadBytes('\n')
			if len(line) > 1 {
				var m Msg
				if json.Unmarshal(line, &m) == nil && m.ID != "" {
					lines++
					l.put(&m)
				}
			}
			if err != nil {
				break
			}
		}
		f.Close()
	}
	// The log only ever grows by appending, so rewrite it once edits outnumber messages.
	if lines > 200 && lines > 2*len(l.msgs) {
		var sb strings.Builder
		for _, m := range l.msgs {
			b, _ := json.Marshal(m)
			sb.Write(b)
			sb.WriteByte('\n')
		}
		writeAtomic(s.logPath(chat), []byte(sb.String()))
	}
	s.logs[chat] = l
	return l
}

func (l *chatLog) put(m *Msg) {
	if old := l.idx[m.ID]; old != nil {
		if m.Gone {
			delete(l.idx, m.ID)
			for i, x := range l.msgs {
				if x == old {
					l.msgs = append(l.msgs[:i:i], l.msgs[i+1:]...)
					break
				}
			}
			return
		}
		*old = *m
		return
	}
	if !m.Gone {
		l.msgs = append(l.msgs, m)
		l.idx[m.ID] = m
	}
}

// post adds or updates a message, writes it to disk and tells the window.
func (s *Store) post(chat string, m Msg) Msg {
	s.Lock()
	if m.ID == "" {
		m.ID = newID()
	}
	if m.T == 0 {
		m.T = time.Now().UnixMilli()
	}
	l := s.log(chat)
	fresh := l.idx[m.ID] == nil
	c := m
	l.put(&c)
	if f, err := os.OpenFile(s.logPath(chat), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600); err == nil {
		b, _ := json.Marshal(m)
		f.Write(append(b, '\n'))
		f.Close()
	}
	b := s.bot(chat)
	if fresh && m.From != "me" && b != nil && !hub.watching(chat) {
		b.Unread++
		s.save("bots")
	}
	s.Unlock()
	hub.send(map[string]any{"type": "msg", "chat": chat, "msg": m})
	return m
}

// edit changes one message in place and saves it.
func (s *Store) edit(chat, id string, fn func(*Msg)) (Msg, bool) {
	s.Lock()
	m := s.log(chat).idx[id]
	if m == nil {
		s.Unlock()
		return Msg{}, false
	}
	c := *m
	if m.Card != nil {
		card := *m.Card
		c.Card = &card
	}
	s.Unlock()
	fn(&c)
	return s.post(chat, c), true
}

// idle drops chats nobody has opened for a while from memory.
func (s *Store) idle() {
	s.Lock()
	defer s.Unlock()
	for id, l := range s.logs {
		if time.Since(l.used) > 10*time.Minute && !hub.watching(id) {
			delete(s.logs, id)
		}
	}
}

func today() string { return time.Now().Format("2006-01-02") }

func (s *Store) spend(bot string, u Usage) {
	s.Lock()
	defer s.Unlock()
	d := s.Days[today()]
	if d == nil {
		d = map[string]*Usage{}
		s.Days[today()] = d
		keys := make([]string, 0, len(s.Days))
		for k := range s.Days {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for len(keys) > 60 {
			delete(s.Days, keys[0])
			keys = keys[1:]
		}
	}
	if d[bot] == nil {
		d[bot] = &Usage{}
	}
	d[bot].add(u)
	s.save("usage")
}

// spentToday is what routines used, chats don't count. What the AI had read before costs a tenth.
func (s *Store) spentToday() int {
	s.Lock()
	defer s.Unlock()
	if u := s.Days[today()][byRoutines]; u != nil {
		return u.In - u.Cached*9/10 + u.Out
	}
	return 0
}

const byRoutines = "routines" // next to the bots in Days

var recast = map[string]struct {
	role string
	was  Avatar
	name string
	now  Avatar
}{
	"Boss":   {"Chief of staff", Avatar{Shape: 0, Color: "#f0453a", Face: 3, Top: 6}, "Guv", Avatar{Shape: 0, Color: "#f25d50", Face: 0, Top: 6}},
	"Scout":  {"Research", Avatar{Shape: 6, Color: "#17b8c4", Face: 0, Top: 0}, "Snoop", Avatar{Shape: 4, Color: "#35bcc6", Face: 1, Top: 0}},
	"Wrench": {"Coder", Avatar{Shape: 2, Color: "#f59a23", Face: 0, Top: 1}, "Kludge", Avatar{Shape: 6, Color: "#f59a45", Face: 0, Top: 1}},
	"Quill":  {"Writer", Avatar{Shape: 8, Color: "#a56bf5", Face: 0, Top: 0}, "Blurb", Avatar{Shape: 8, Color: "#a884f3", Face: 0, Top: 4}},
	"Sweep":  {"Computer janitor", Avatar{Shape: 7, Color: "#1fbf75", Face: 0, Top: 2}, "Smudge", Avatar{Shape: 5, Color: "#3fbf7f", Face: 0, Top: 2}},
	"Penny":  {"Numbers", Avatar{Shape: 1, Color: "#ef6fae", Face: 2, Top: 5}, "Budge", Avatar{Shape: 7, Color: "#f083b4", Face: 1, Top: 5}},
	"Prof":   {"Tutor", Avatar{Shape: 3, Color: "#4b8df8", Face: 0, Top: 0}, "Noggin", Avatar{Shape: 1, Color: "#5593f5", Face: 0, Top: 0}},
	"Spark":  {"Ideas", Avatar{Shape: 4, Color: "#e8c132", Face: 0, Top: 0}, "Whim", Avatar{Shape: 9, Color: "#f0c03f", Face: 0, Top: 3}},
}
