package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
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

// Bots can use the apps on a screen: read and press controls, click, type, take a picture. This came out of Reach (Windows)
// and reach-mac. What every system shares is here, screen_windows.go and mac/screen.swift do the work.

// Act is one thing done on a screen.
type Act struct {
	Do   string  `json:"do"`
	At   string  `json:"at,omitempty"`   // a control's id, or a window or app
	Text string  `json:"text,omitempty"` // to type, set or look for, a chord, or which way to scroll
	X    int     `json:"x,omitempty"`    // in the last picture
	Y    int     `json:"y,omitempty"`
	ToX  int     `json:"tox,omitempty"`
	ToY  int     `json:"toy,omitempty"`
	Secs float64 `json:"secs,omitempty"`
	Sure bool    `json:"sure,omitempty"` // the user said yes to this one
	Sign
}

// Sign is the bot as it stands next to the pointer: ui/stand.js drew it, the systems move it around.
type Sign struct {
	Who   string `json:"who,omitempty"`
	Say   string `json:"say,omitempty"`   // what it's doing, in its own words
	Stand []byte `json:"stand,omitempty"` // a PNG strip of cells: an empty one, snow, then the bot's moves
	From  int    `json:"from,omitempty"`  // the cells for this step
	To    int    `json:"to,omitempty"`
	Once  bool   `json:"once,omitempty"` // then it just stands there
	Light bool   `json:"light,omitempty"`
}

const (
	cellW, cellH, cellCount = 24, 28, 30
	standK                  = 2 // screen pixels per pixel of the bot. The Mac has its own, k in mac/screen.swift
)

// moves says which cells go with a step. The order is the one in ui/stand.js.
func (s *Sign) moves(do string) {
	switch do {
	case "type", "set", "key":
		s.From, s.To = 4, 7
	case "see", "find", "read":
		s.From, s.To = 8, 15
	case "bye":
		s.From, s.To = 26, 29
	case "press", "click", "double", "right", "drag":
		s.From, s.To, s.Once = 16, 23, true
	default:
		s.From, s.To = 2, 3
	}
}

func standFile(id string) string { return filepath.Join(S.dir, "stands", filepath.Base(id)+".png") }

// saveStand keeps the strip the window drew.
func saveStand(v in) (any, error) {
	b, err := base64.StdEncoding.DecodeString(v.Text)
	c, e := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || e != nil || len(b) > 64<<10 || c.Width != cellW*cellCount || c.Height != cellH {
		return nil, errors.New("that isn't a strip of cells")
	}
	S.Lock()
	defer S.Unlock()
	o := S.bot(v.ID)
	if o == nil {
		return nil, errors.New("that bot is gone")
	}
	os.MkdirAll(filepath.Join(S.dir, "stands"), 0700)
	if err := writeAtomic(standFile(o.ID), b); err != nil {
		return nil, err
	}
	o.Stand = clip(v.Do, 200)
	S.save("bots")
	return nil, nil
}

type Seen struct {
	Text string `json:"text,omitempty"`
	Pic  []byte `json:"pic,omitempty"`  // a JPEG
	Hold string `json:"hold,omitempty"` // nothing was done yet: send, buy or delete needs a yes first
	What string `json:"what,omitempty"` // the control that's about

	// what "what" finds out before anything is touched
	Role   string `json:"role,omitempty"`
	Name   string `json:"name,omitempty"`
	App    string `json:"app,omitempty"`
	Window string `json:"window,omitempty"`
	Secret bool   `json:"secret,omitempty"` // a password box
	Own    bool   `json:"own,omitempty"`    // Hench's own window
	Idle   int    `json:"idle,omitempty"`   // milliseconds since anyone touched the mouse or keyboard
	Err    string `json:"err,omitempty"`
}

var screenTool = Tool{"screen", "Use apps on the screen, for what no command or connected app can do. open an app, find lists its controls with ids, then press, set or read those. see takes a picture; xy are pixels in it.",
	"do:str! open, focus, close, find, press, set, read, see, click, double, right, drag, scroll, type, key or wait; at:str id like e12, app or window; text:str to type, set or find, keys like ctrl+s, or up or down; xy:str 640,360, and two spots for drag; secs:int to hold or wait; risk:str send, buy or delete, if this step does that; ok:str as for run", (*Run).tScreen}

// screenWorks is off where there's no screen to use, like a server.
var screenWorks = runtime.GOOS != "linux" || os.Getenv("HENCH_SCREEN") != ""

var (
	touches  = map[string]bool{"open": true, "focus": true, "close": true, "press": true, "set": true, "click": true, "double": true, "right": true, "move": true, "drag": true, "scroll": true, "type": true, "key": true}
	screenMu sync.Mutex // one pair of hands per computer
	lastAct  time.Time

	paysFor  = regexp.MustCompile(`(?i)\b(pay|buy|purchase|check ?out|(place|confirm|submit) (your )?order|order now|subscribe|donate|transfer|book now)\b|شراء|ادفع|دفع`)
	goesOut  = regexp.MustCompile(`(?i)\b(send|post|publish|submit|tweet)\b|إرسال|ارسال|نشر`)
	gone4ev  = regexp.MustCompile(`(?i)\b(delete|erase|uninstall|discard|empty (the )?(trash|recycle bin|bin)|don.?t save)\b|حذف`)
	labelled = regexp.MustCompile(`(?i)text|edit|document|field|area|window|image|pane|group`) // these have names that aren't what pressing them does
	shells   = regexp.MustCompile(`(?i)^(terminal|iterm2?|warp|ghostty|kitty|alacritty|wezterm(-gui)?|hyper|windowsterminal|openconsole|conhost|cmd|powershell|pwsh|powershell_ise|script editor)(\.exe)?$`)
	ownPage  = regexp.MustCompile(`^Hench( [-\x{2013}\x{2014}] .*)?$`) // a browser showing Hench, where there's no window of its own
)

// wouldDo says what pressing a control does, going by its name.
func wouldDo(role, name string) string {
	if labelled.MatchString(role) || utf8.RuneCountInString(name) > 40 {
		return ""
	}
	switch {
	case paysFor.MatchString(name):
		return "buy"
	case gone4ev.MatchString(name):
		return "delete"
	case goesOut.MatchString(name):
		return "send"
	}
	return ""
}

// presses says whether a key works like a click on what has the focus, and whether it's the usual shortcut for sending.
func presses(chord string) (press, send bool) {
	for _, c := range strings.Split(strings.ToLower(chord), ",") {
		ks := strings.Split(strings.ReplaceAll(c, " ", ""), "+")
		last := ks[len(ks)-1]
		if last == "enter" || last == "return" {
			press = true
			send = send || len(ks) > 1 && ks[0] != "shift"
		}
		press = press || last == "space" && len(ks) == 1
	}
	return
}

// do checks one step and then does it. It runs on the computer the screen belongs to.
func (a Act) do(ctx context.Context) (Seen, error) {
	screenMu.Lock()
	defer screenMu.Unlock()
	if a.Do == "scroll" {
		a.Text = strings.ToLower(a.Text)
	}
	if a.Do == "wait" {
		select {
		case <-time.After(time.Duration(min(max(a.Secs, .2), 30) * float64(time.Second))):
			return Seen{Text: "ok"}, nil
		case <-ctx.Done():
			return Seen{}, ctx.Err()
		}
	}
	if !touches[a.Do] {
		return screenDo(ctx, a)
	}
	if err := handsOff(ctx); err != nil {
		return Seen{}, err
	}
	if a.Do != "open" && a.Do != "focus" && a.Do != "move" && a.Do != "scroll" {
		w, err := screenDo(ctx, Act{Do: "what", At: a.At, Text: a.Do, X: a.X, Y: a.Y})
		if err != nil {
			return Seen{}, err
		}
		if err := offLimits(a.Do, w); err != nil {
			return Seen{}, err
		}
		if kind := a.risk(w); kind != "" && !a.Sure {
			where := w.App
			if w.Window != "" && w.Window != w.App {
				where = w.Window
			}
			return Seen{Hold: kind, What: strings.TrimSpace(clip(w.Name, 40) + " in " + clip(where, 60))}, nil
		}
	}
	s, err := screenDo(ctx, a)
	lastAct = time.Now()
	return s, err
}

func (a Act) risk(w Seen) string {
	switch a.Do {
	case "press", "click", "double":
		return wouldDo(w.Role, w.Name)
	case "key":
		press, send := presses(a.Text)
		if send {
			return "send"
		}
		if press {
			return wouldDo(w.Role, w.Name)
		}
	}
	return ""
}

// offLimits keeps a bot from approving its own cards, running commands nobody checked and touching passwords.
func offLimits(do string, w Seen) error {
	writes := do == "type" || do == "set" || do == "key"
	switch {
	case w.Own || ownPage.MatchString(w.Window):
		return errors.New("that's Hench itself, and bots can't use its window. Open or focus the app you mean first")
	case writes && shells.MatchString(w.App):
		return errors.New("typing into a terminal isn't allowed. Use run, so the command gets checked")
	case w.Secret && do != "key":
		return errors.New("that's a password box. Ask the user to fill it in themselves")
	}
	return nil
}

// handsOff waits while someone is using the mouse or keyboard, so nobody fights over them. A bot's own clicks don't count.
func handsOff(ctx context.Context) error {
	for end := time.Now().Add(45 * time.Second); ; {
		s, err := screenDo(ctx, Act{Do: "idle"})
		if err != nil {
			return err
		}
		idle := time.Duration(s.Idle) * time.Millisecond
		if idle > 1500*time.Millisecond || idle > time.Since(lastAct)-250*time.Millisecond {
			return nil
		}
		if time.Now().After(end) {
			return errors.New("someone is using that computer right now, so nothing was touched. Try again later or tell the user")
		}
		select {
		case <-time.After(300 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// ---- the tool ----

func (r *Run) tScreen(a map[string]any) (string, error) {
	var xy [4]int
	for i, n := range regexp.MustCompile(`\d+`).FindAllString(argStr(a, "xy"), 4) {
		xy[i], _ = strconv.Atoi(n)
	}
	secs, _ := strconv.ParseFloat(argStr(a, "secs"), 64)
	act := Act{Do: strings.ToLower(argStr(a, "do")), At: argStr(a, "at"), Text: argStr(a, "text"), X: xy[0], Y: xy[1], ToX: xy[2], ToY: xy[3], Secs: secs}
	if act.Do != "wait" && act.Do != "find" && act.Do != "see" && act.Do != "read" && !touches[act.Do] {
		return "", errors.New("do is one of open, focus, close, find, press, set, read, see, click, double, right, move, drag, scroll, type, key and wait")
	}
	d, err := deviceNamed(argStr(a, "on"))
	if err != nil {
		return "", err
	}
	S.Lock()
	b := S.bot(r.Bot)
	if b == nil || b.Access == "off" || S.Cfg.Screen == "off" {
		S.Unlock()
		return "", errors.New("using the screen is turned off")
	}
	first := S.Cfg.Screen == ""
	act.Who, act.Light = b.Name, S.Cfg.Theme == "light"
	if b.Avatar.Img == "" {
		act.Stand, _ = os.ReadFile(standFile(b.ID)) // none yet if no window was open since it was hired: then it's just the pointer's box
	}
	S.Unlock()
	if d == nil && !screenWorks {
		return "", errors.New("this computer has no screen to use")
	}
	if first {
		if _, err := r.permit("Let bots use the screen"+d.on()+"?", "They can look at your windows, and click and type in your apps, on every computer you linked. Pictures of the screen go to the AI they think with.\n\nYou're only asked this once. Settings, Permissions turns it off.", "", worry{"screen", ""}, "", false); err != nil {
			return "", err
		}
		S.Lock()
		S.Cfg.Screen = "on"
		S.save("config")
		S.Unlock()
		hub.send(map[string]any{"type": "config"})
	}
	act.moves(act.Do)
	r.mu.Lock()
	act.Say = r.state
	if r.shown == nil {
		r.shown = map[string]Act{}
	}
	r.shown[argStr(a, "on")] = Act{Do: "bye", Sign: Sign{Who: act.Who, Say: "Done", Stand: act.Stand, Light: act.Light}}
	r.mu.Unlock()
	if k := argStr(a, "risk"); k == "send" || k == "buy" || k == "delete" {
		if err := r.sure(d, act, k, "", argStr(a, "ok")); err != nil {
			return "", err
		}
		act.Sure = true
	}
	s, err := r.onScreen(d, act)
	if err == nil && s.Hold != "" {
		if err := r.sure(d, act, s.Hold, s.What, argStr(a, "ok")); err != nil {
			return "", err
		}
		act.Sure = true
		s, err = r.onScreen(d, act)
	}
	if err != nil {
		return "", err
	}
	if len(s.Pic) > 0 {
		r.mu.Lock()
		r.pics = append(r.pics, Img{"image/jpeg", base64.StdEncoding.EncodeToString(s.Pic)})
		r.mu.Unlock()
	}
	return s.Text, nil
}

// leaveScreens lets it wave and go once the job is over.
func (r *Run) leaveScreens(ok bool) {
	r.mu.Lock()
	shown := r.shown
	r.shown = nil
	r.mu.Unlock()
	for on, a := range shown {
		a.moves("bye")
		if !ok {
			a.Say = "Stopped"
		}
		if d, err := deviceNamed(on); err == nil {
			go func() {
				ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
				defer stop()
				if d == nil {
					a.do(ctx)
				} else {
					d.do(ctx, Job{Op: "screen", Act: &a})
				}
			}()
		}
	}
}

func (r *Run) onScreen(d *Device, a Act) (Seen, error) {
	out, err := r.at(d, Job{Op: "screen", Act: &a})
	var s Seen
	if err == nil {
		err = json.Unmarshal([]byte(out), &s)
	}
	return s, err
}

// sure asks before a step that sends, buys or deletes, with the same rules as for a command.
func (r *Run) sure(d *Device, a Act, kind, what, ok string) error {
	verb := map[string]string{"send": "Send this", "buy": "Buy this", "delete": "Delete this for good"}[kind]
	r.mu.Lock()
	detail := r.state
	r.mu.Unlock()
	if what != "" {
		detail = strings.TrimSpace(detail + "\nPresses " + what)
	} else if a.Text != "" {
		detail = strings.TrimSpace(detail + "\n" + clip(a.Text, 600))
	}
	rule := ""
	if what != "" {
		rule = "screen: " + what
	}
	_, err := r.permit(verb+d.on()+"?", detail, rule, worry{kind, ""}, ok, false)
	return err
}

// screen is the job as a computer gets it.
func (j Job) screen(ctx context.Context) (string, error) {
	if j.Act == nil {
		return "", errors.New("nothing to do")
	}
	if !screenWorks {
		return "", errors.New("this computer has no screen to use")
	}
	s, err := j.Act.do(ctx)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(s)
	return string(b), nil
}

// ---- shared by the systems ----

// chord splits "ctrl+shift+t" into its keys, with the names both systems use.
func chord(s string) ([]string, error) {
	var ks []string
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasSuffix(s, "++") { // ctrl++
		s = strings.TrimSuffix(s, "+") + "plus"
	}
	for _, k := range strings.Split(s, "+") {
		k = strings.TrimSpace(k)
		if to := map[string]string{"control": "ctrl", "command": "cmd", "win": "cmd", "windows": "cmd", "meta": "cmd", "super": "cmd", "option": "alt", "opt": "alt", "return": "enter", "esc": "escape", "del": "delete", "arrowup": "up", "arrowdown": "down", "arrowleft": "left", "arrowright": "right", "pgup": "pageup", "pgdn": "pagedown", " ": "space", "plus": "="}[k]; to != "" {
			k = to
		}
		if k == "" {
			return nil, fmt.Errorf("%q isn't a key", s)
		}
		ks = append(ks, k)
	}
	// these lock the user out, or open a box that runs commands
	if len(ks) > 1 && slices.Contains(ks, "cmd") && runtime.GOOS == "windows" && slices.Contains([]string{"l", "r", "x"}, ks[len(ks)-1]) {
		return nil, errors.New("that shortcut isn't allowed")
	}
	return ks, nil
}

// chords splits "ctrl+a, ctrl+c".
func chords(s string) (out [][]string, err error) {
	if strings.TrimSpace(s) == "," || strings.HasSuffix(strings.TrimSpace(s), "+,") {
		s = strings.TrimSuffix(strings.TrimSpace(s), ",") + "comma"
	}
	for _, c := range strings.Split(s, ",") {
		ks, err := chord(c)
		if err != nil {
			return nil, err
		}
		out = append(out, ks)
	}
	return out, nil
}

// control is one line of what find shows.
type control struct {
	ID, Role, Name, Value, State string
}

func (c control) String() string {
	s := c.ID + " " + c.Role
	if c.Name != "" {
		s += " " + strconv.Quote(clip(oneLine(c.Name), 60))
	}
	if c.Value != "" && c.Value != c.Name {
		s += " = " + strconv.Quote(clip(oneLine(c.Value), 60))
	}
	return s + c.State
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
