package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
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
	X    int     `json:"x,omitempty"`    // in the last picture. For peek: how wide its picture may be, 0 for a small one
	Y    int     `json:"y,omitempty"`
	ToX  int     `json:"tox,omitempty"`
	ToY  int     `json:"toy,omitempty"`
	Secs float64 `json:"secs,omitempty"`
	Sure bool    `json:"sure,omitempty"` // the user said yes to this one
	PID  int     `json:"pid,omitempty"`  // peek: the app to look at
	Fill string  `json:"fill,omitempty"` // fill: email, password or code
	Page string  `json:"page,omitempty"` // fill: the only website it may go to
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
	Role   string   `json:"role,omitempty"`
	Name   string   `json:"name,omitempty"`
	App    string   `json:"app,omitempty"`
	Window string   `json:"window,omitempty"`
	Secret bool     `json:"secret,omitempty"` // a password box
	Own    bool     `json:"own,omitempty"`    // Hench's own window
	Site   []string `json:"site,omitempty"`   // the addresses of the page a control is in and the ones around it, from the browser
	Idle   int      `json:"idle,omitempty"`   // milliseconds since anyone touched the mouse or keyboard
	Need   string   `json:"need,omitempty"`   // nothing was done yet: macOS doesn't allow hands or eyes
	Hands  bool     `json:"hands,omitempty"`  // what macOS allows: using apps, and looking at the screen
	Eyes   bool     `json:"eyes,omitempty"`
	Err    string   `json:"err,omitempty"`

	PID  int     `json:"pid,omitempty"` // the app a step was in, for peek
	PX   float64 `json:"px,omitempty"`  // peek: where the pointer is in the picture, 0 to 1
	PY   float64 `json:"py,omitempty"`
	Wins string  `json:"wins,omitempty"` // peek: every window there is, so a menu or box that opens counts
}

var screenTool = Tool{"screen", "Use apps on the screen when no command or connected app can do it. open an app, find lists controls with ids, then press, set or read them. see takes a picture, xy are its pixels. End with see and show, to check it and show the user.",
	"do:str! open, focus, close, find, press, set, read, see, click, double, right, drag, scroll, type, key, login or wait; at:str id like e12, app or window; text:str to type, set or find, keys like ctrl+s, up or down, for login which box at is: email, password or code; xy:str 640,360, two spots for drag; secs:int; show:bool picture into the chat; risk:str send, buy or delete, if it does that; ok:str as for run", (*Run).tScreen}

// screenWorks is off where there's no screen to use, like a server.
var screenWorks = runtime.GOOS != "linux" || os.Getenv("HENCH_SCREEN") != ""

var (
	touches  = map[string]bool{"open": true, "focus": true, "close": true, "press": true, "set": true, "click": true, "double": true, "right": true, "move": true, "drag": true, "scroll": true, "type": true, "key": true}
	screenMu sync.Mutex // one pair of hands per computer
	lastAct  time.Time

	paysFor = regexp.MustCompile(`(?i)\b(pay|buy|purchase|check ?out|(place|confirm|submit) (your )?order|order now|subscribe|donate|transfer|book now)\b|شراء|ادفع|دفع`)
	// names that only talk about it: "1 video, 1 subscribe" counts what's in a template, "Check out our blog" is no till. An amount in
	// front ("$5 Buy", "5 Subscribe") doesn't count as that, those buttons do charge.
	onlySays = regexp.MustCompile(`(?i), \d{1,2} subscribes?\b|\bhow to (pay|buy|purchase|subscribe|donate|transfer)\b|\bcheck out (our|this|these|what|how|more)\b`)
	chooses  = regexp.MustCompile(`^(radio|radiobutton|checkbox|tab)$`) // choosing how to pay isn't paying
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
	costs := onlySays.ReplaceAllString(name, "")
	if role == "menuitem" && strings.EqualFold(strings.TrimSpace(name), "subscribe") { // a menu adds or opens that, what charges is a button after it
		costs = ""
	}
	switch {
	case paysFor.MatchString(costs) && !chooses.MatchString(role):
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
	if a.Do == "allowed" || a.Do == "allow" {
		return allowed(ctx, a)
	}
	if a.Do == "peek" { // beside the step that's going on, never after it
		return peek(ctx, a)
	}
	if a.Do == "esc" { // the whole job long, also while the bot thinks between two steps
		return escaped(ctx)
	}
	screenMu.Lock()
	defer screenMu.Unlock()
	if a.Do == "fill" {
		return a.fill(ctx)
	}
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
	pid := 0
	if a.Do != "open" && a.Do != "focus" && a.Do != "move" && a.Do != "scroll" {
		w, err := screenDo(ctx, Act{Do: "what", At: a.At, Text: a.Do, X: a.X, Y: a.Y})
		if err != nil || w.Need != "" {
			return w, err
		}
		if err := offLimits(a.Do, w); err != nil {
			return Seen{}, err
		}
		if press, _ := presses(a.Text); reveals.MatchString(w.Name) && !labelled.MatchString(w.Role) && (a.Do == "press" || a.Do == "click" || a.Do == "double" || a.Do == "key" && press) {
			return Seen{}, errors.New("that would put a password on the screen, so it wasn't pressed")
		}
		if (a.Do == "set" || a.Do == "type") && len(w.Site) > 0 && codeBox.MatchString(w.Name) {
			return Seen{}, errors.New("that's for a sign-in code. Use do=login with at=its id and text=code")
		}
		if kind := a.risk(w); kind != "" && !a.Sure {
			return Seen{Hold: kind, What: w.button()}, nil
		}
		pid = w.PID
	}
	was := Seen{}
	if points[a.Do] { // first the pointer goes there: one sees what's next, and a button lighting up under it is no answer yet
		m := a
		if m.Do = "move"; a.Do != "press" && a.Do != "set" {
			m.At = ""
		}
		if s, err := screenDo(ctx, m); err != nil || s.Need != "" {
			return s, err
		}
	}
	if answers[a.Do] && pid > 0 {
		was, _ = peek(ctx, Act{Do: "peek", PID: pid})
	}
	s, err := screenDo(ctx, a)
	lastAct = time.Now()
	if err == nil && s.Need == "" && len(was.Pic) > 0 && still(ctx, pid, was, a.Do == "type") {
		s.Text += ". But nothing in that window changed, so it may not have worked. Look with see before you go on. If it didn't, try another way, not the same again"
	}
	return s, err
}

var (
	points  = map[string]bool{"press": true, "set": true, "click": true, "double": true, "right": true, "drag": true}
	answers = map[string]bool{"press": true, "click": true, "double": true, "right": true, "type": true}
)

// still says whether an app looks exactly the way it did, also after giving it a second. The pictures stay on that computer and are gone after this.
func still(ctx context.Context, pid int, was Seen, typed bool) bool {
	for i := range 3 {
		if i > 0 {
			select {
			case <-time.After(400 * time.Millisecond):
			case <-ctx.Done():
				return false
			}
		}
		now, err := peek(ctx, Act{Do: "peek", PID: pid})
		if err != nil || now.Wins != was.Wins || !unmoved(was.Pic, now.Pic, typed) {
			return false
		}
	}
	return true
}

// unmoved compares two small pictures. A tick in a box is a change. A thin upright bar isn't, that's the cursor in a text field blinking,
// except right after typing.
func unmoved(a, b []byte, typed bool) bool {
	if bytes.Equal(a, b) {
		return true
	}
	x, err1 := jpeg.Decode(bytes.NewReader(a))
	y, err2 := jpeg.Decode(bytes.NewReader(b))
	if err1 != nil || err2 != nil || x.Bounds() != y.Bounds() {
		return false
	}
	n, r, at := 0, x.Bounds(), image.Rectangle{}
	for v := r.Min.Y; v < r.Max.Y; v++ {
		for u := r.Min.X; u < r.Max.X; u++ {
			p, q := color.GrayModel.Convert(x.At(u, v)).(color.Gray).Y, color.GrayModel.Convert(y.At(u, v)).(color.Gray).Y
			if max(p, q)-min(p, q) > 24 {
				n++
				at = at.Union(image.Rect(u, v, u+1, v+1))
			}
		}
	}
	return n < 4 || !typed && at.Dx() <= 6 && at.Dy() >= 2*at.Dx() && at.Dy() <= 60
}

// trip is how the pointer gets somewhere: it swings wide, never the same way twice, goes a little too far and settles on the spot.
// How wide and how far is up to the bot. It's there to be watched and gives menus time to open. It isn't a disguise: clicks and keys
// have no made-up hesitation, and it ends on the exact spot. mac/screen.swift has the same.
func trip(who string, ax, ay, bx, by int32) (secs float64, at func(u float64) (int32, int32)) {
	dx, dy := float64(bx-ax), float64(by-ay)
	far := math.Hypot(dx, dy)
	if far < 4 {
		return 0, func(float64) (int32, int32) { return bx, by }
	}
	mine := 0.0
	for _, c := range []byte(who) {
		mine = math.Mod(mine*31+float64(c), 9973)
	}
	luck := func(n float64) float64 { // 0 to 1, the same for the same trip
		_, f := math.Modf(math.Abs(math.Sin(n)) * 43758.5453)
		return f
	}
	here := float64(ax) + float64(ay)*3 + float64(bx)*7 + float64(by)*13
	top, low := float64(min(ay, by)), max(ay, by)
	wide := min(far*(.3+.25*luck(mine+2)+.2*luck(here+1)), 320)
	under := top < 140 || low < 500 && luck(here+2) < .5 // below the line instead of over it: the top edge opens menus, the bottom one the Dock
	if !under {
		wide = min(wide, (top-40)*1.3)
	}
	if under != (dx < 0) {
		wide = -wide
	}
	// two handles, neither in the middle nor as strong as the other, so the arc leans to one side
	a1, a2, s1, s2 := .1+.3*luck(here+3), .55+.35*luck(here+4), .45+.75*luck(here+5), .15+.75*luck(here+6)
	past := min(far*.05, 26) * (.35 + .8*luck(mine+3)) / far
	return min(.2+far/3200, .55) * (.9 + .25*luck(here+7)), func(u float64) (int32, int32) {
		if u >= 1 {
			return bx, by
		}
		t := min(u/.86, 1)
		t = 1 - math.Pow(1-math.Pow(t, 1.5), 2.4)
		over := 0.0
		if u > .55 {
			over = past * math.Pow(math.Sin(math.Pi*(u-.55)/.45), 2)
		}
		p := func(from, d, side float64) float64 { // a cubic Bezier
			return from + 3*(1-t)*(1-t)*t*(d*a1+side*s1) + 3*(1-t)*t*t*(d*a2+side*s2) + t*t*t*d + d*over
		}
		x, y := p(float64(ax), dx, dy*wide/far), p(float64(ay), dy, -dx*wide/far)
		return int32(math.Round(x)), int32(math.Round(max(y, min(top, 40))))
	}
}

// pace is the time between two letters: short text at a speed one can follow, long text as fast as apps can take it.
func pace(letters int) time.Duration {
	return min(max(2500*time.Millisecond/time.Duration(max(letters, 1)), 4*time.Millisecond), 22*time.Millisecond)
}

// button is what a step presses, in words.
func (w Seen) button() string {
	where := w.App
	if w.Window != "" && w.Window != w.App {
		where = w.Window
	}
	return strings.TrimSpace(clip(w.Name, 40) + " in " + clip(where, 60))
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
		return errors.New("that's a password box, and only Hench types there. On a website use do=login with at=its id and text=password, and the same for the box for the email or a code. The user fills in a card, or it's in the vault. Anywhere else ask them to type it themselves")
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
	if act.Do != "wait" && act.Do != "find" && act.Do != "see" && act.Do != "read" && act.Do != "login" && !touches[act.Do] {
		return "", errors.New("do is one of open, focus, close, find, press, set, read, see, click, double, right, move, drag, scroll, type, key, login and wait")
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
		if _, err := r.permit("Let bots use the screen"+d.on()+"?", "They can look at your windows, and click and type in your apps, on every computer you linked. Pictures of the screen go to the AI they think with.\n\nYou're only asked this once. Settings, Permissions turns it off.", "", worry{"screen", "", false}, "", false); err != nil {
			return "", err
		}
		S.Lock()
		S.Cfg.Screen = "on"
		S.save("config")
		S.Unlock()
		hub.send(map[string]any{"type": "config"})
	}
	if act.Do == "login" {
		r.brake(d)
		return r.login(d, act.Sign, act.At, act.Text)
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
		what := ""
		if act.Do == "press" || act.Do == "click" || act.Do == "double" { // whoever decides has to know which button, the bot's word for it isn't enough
			if w, err := r.onScreen(d, Act{Do: "what", At: act.At, Text: act.Do, X: act.X, Y: act.Y}); err == nil && w.Need == "" {
				what = w.button()
			}
		}
		if err := r.sure(d, act, k, what, argStr(a, "ok")); err != nil {
			return "", err
		}
		act.Sure = true
	}
	r.brake(d)
	s, err := r.step(d, act)
	if err == nil && s.Hold != "" {
		if err := r.sure(d, act, s.Hold, s.What, argStr(a, "ok")); err != nil {
			return "", err
		}
		act.Sure = true
		s, err = r.step(d, act)
	}
	if err != nil {
		return "", err
	}
	r.onto(d, s.PID)
	if len(s.Pic) > 0 {
		r.mu.Lock()
		r.pics = append(r.pics, Img{"image/jpeg", base64.StdEncoding.EncodeToString(s.Pic)})
		r.mu.Unlock()
		if a["show"] == true {
			if err := r.showScreen(d, s.Pic); err != nil {
				return "", err
			}
			s.Text += ". The user sees it in the chat too"
		}
	}
	return s.Text, nil
}

// Eye is where a bot is working on a screen, for whoever wants to watch.
type Eye struct {
	dev  *Device
	pid  int
	name string // the computer's

	mu   sync.Mutex // one picture at a time, shared by every window that's watching
	last map[string]any
	at   time.Time
}

// brake lets whoever sits at that computer stop the job with Esc, twice. Bots waiting on this one stop too, or they'd send it back.
func (r *Run) brake(d *Device) {
	id, name := "", ""
	if d != nil {
		id, name = d.ID, d.Name
	} else {
		S.Lock()
		name = S.Cfg.Name
		S.Unlock()
	}
	r.mu.Lock()
	on := r.brakes[id]
	if r.brakes == nil {
		r.brakes = map[string]bool{}
	}
	r.brakes[id] = true
	r.mu.Unlock()
	if on {
		return
	}
	go func() {
		s, err := r.onScreen(d, Act{Do: "esc"})
		if err != nil || s.Text != "esc" { // an older Hench there, or macOS doesn't allow it yet: the next step asks again
			r.mu.Lock()
			delete(r.brakes, id)
			r.mu.Unlock()
			return
		}
		top := r
		for x := r; x != nil; x = x.up {
			x.mu.Lock()
			x.braked = name
			x.mu.Unlock()
			top = x
		}
		top.stop() // and with it everyone who works for it
	}()
}

// onto notes the app a step was in. The window shows it from then on.
func (r *Run) onto(d *Device, pid int) {
	if pid == 0 { // Hench's own window, the desktop, or an older Hench there
		return
	}
	name := ""
	if d != nil {
		name = d.Name
	} else {
		S.Lock()
		name = S.Cfg.Name
		S.Unlock()
	}
	r.mu.Lock()
	if r.eye != nil && r.eye.pid == pid && r.eye.name == name {
		r.mu.Unlock()
		return
	}
	r.eye = &Eye{dev: d, pid: pid, name: name}
	state, tool := r.state, r.tool
	r.mu.Unlock()
	r.status(state, tool)
}

const peekEvery = 400 * time.Millisecond

// watch gives the window one small picture of the app a bot is using. It has to ask for each one, so nothing is taken or sent
// when nobody looks, and nothing is kept.
func watch(v in) (any, error) {
	runMu.Lock()
	r := runs[v.Chat+"|"+v.ID]
	runMu.Unlock()
	if r == nil {
		return nil, nil
	}
	S.Lock()
	off := S.Cfg.Screen == "off"
	S.Unlock()
	r.mu.Lock()
	e := r.eye
	r.mu.Unlock()
	if e == nil || off {
		return nil, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if time.Since(e.at) < peekEvery {
		return e.last, nil
	}
	ctx, stop := context.WithTimeout(v.ctx, 8*time.Second)
	defer stop()
	j := Job{Op: "screen", Act: &Act{Do: "peek", PID: e.pid, X: min(v.N, 2000)}}
	var out string
	var err error
	if e.dev == nil {
		out, err = j.do(ctx)
	} else {
		out, err = e.dev.do(ctx, j)
	}
	var s Seen
	if err == nil {
		err = json.Unmarshal([]byte(out), &s)
	}
	if err != nil {
		return nil, err
	}
	e.at, e.last = time.Now(), nil
	if len(s.Pic) > 0 {
		e.last = map[string]any{"pic": s.Pic, "x": s.PX, "y": s.PY}
	}
	return e.last, nil
}

// showScreen puts a picture of a screen in the chat.
func (r *Run) showScreen(d *Device, pic []byte) error {
	S.Lock()
	dir, name := filepath.Join(S.home(r.Bot), "screens"), S.Cfg.Name
	S.Unlock()
	if d != nil {
		name = d.Name
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	p := free(dir, "Screen of "+name+".jpg")
	if err := os.WriteFile(p, pic, 0600); err != nil {
		return err
	}
	f, err := fileInfo(p)
	if err != nil {
		return err
	}
	S.post(r.Chat, Msg{From: r.Bot, Files: []File{f}, Routine: r.Routine})
	return nil
}

// step does one thing on a screen, and helps the user through macOS's own switches when those are in the way.
func (r *Run) step(d *Device, a Act) (Seen, error) {
	s, err := r.onScreen(d, a)
	if err != nil || s.Need == "" {
		return s, err
	}
	if err := r.letMac(d, s.Need); err != nil {
		return Seen{}, err
	}
	if s, err = r.onScreen(d, a); err == nil && s.Need != "" {
		err = errors.New("macOS still says no there, so nothing was done. Tell the user to quit Hench on that Mac, open it again and ask again")
	}
	return s, err
}

func (s Seen) missing() (out []string) {
	if !s.Hands {
		out = append(out, "hands")
	}
	if !s.Eyes {
		out = append(out, "eyes")
	}
	return
}

var macLook = 2 * time.Second // how often it checks whether the switches are on

// letMac puts up a card with macOS's two switches and goes on by itself once they're on. Both at once, because the other one is
// always next. need is the one this step can't do without.
func (r *Run) letMac(d *Device, need string) error {
	name, id := "", ""
	if d != nil {
		name, id = d.Name, d.ID
	}
	S.Lock()
	b := S.bot(r.Bot)
	if d == nil {
		name = S.Cfg.Name
	}
	S.Unlock()
	no := fmt.Errorf("the user didn't switch that on for Hench on %s, so nothing was done. Say what you couldn't do and don't try again unless they ask", name)
	key := "mac " + id + " " + need
	r.mu.Lock()
	denied := r.denied[key]
	r.mu.Unlock()
	if b == nil || denied {
		return no
	}
	look := func() (Seen, error) { return r.onScreen(d, Act{Do: "allowed"}) }
	has, err := look()
	if err != nil {
		return err
	}
	open := has.missing()
	if len(open) == 0 {
		return nil
	}
	ch := make(chan answer, 1)
	m := Msg{ID: newID(), From: r.Bot, Routine: r.Routine, Card: &Card{Kind: "mac", Title: "Let Hench use " + name + "?", Rule: id, Options: open, State: "open"}}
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
	notify(b, r.Chat, "macOS has to let me use "+name, "ask")
	end := time.Now().Add(30 * time.Minute)
	for {
		skip := false
		select {
		case <-ch:
			skip = true
		case <-time.After(macLook):
		case <-r.ctx.Done():
			setCard(r.Chat, m.ID, "expired")
			return r.ctx.Err()
		}
		if s, err := look(); err == nil { // it may be away for a moment, when macOS reopens Hench there
			has = s
		}
		left := has.missing()
		switch {
		case len(left) == 0:
			setCard(r.Chat, m.ID, "allowed")
			return nil
		case skip && !slices.Contains(left, need): // good enough for this step
			return nil
		case skip || time.Now().After(end):
			setCard(r.Chat, m.ID, "expired")
			r.mu.Lock()
			r.denied[key] = true
			r.mu.Unlock()
			return no
		case !slices.Equal(left, open):
			open = left
			S.edit(r.Chat, m.ID, func(m *Msg) { m.Card.Options = left })
		}
	}
}

// screens is for the window: what macOS allows on one computer, or its switch for it.
func screens(v in) (any, error) {
	a := Act{Do: v.Do, Text: v.Text}
	if a.Do != "allow" {
		a.Do = "allowed"
	}
	ctx, stop := context.WithTimeout(v.ctx, 20*time.Second)
	defer stop()
	j := Job{Op: "screen", Act: &a}
	var out string
	var err error
	if v.ID == "" {
		out, err = j.do(ctx)
	} else {
		var d *Device
		S.Lock()
		for i := range S.Cfg.Devices {
			if S.Cfg.Devices[i].ID == v.ID {
				c := S.Cfg.Devices[i]
				d = &c
			}
		}
		S.Unlock()
		if d == nil {
			return nil, errors.New("that computer isn't linked anymore")
		}
		out, err = d.do(ctx, j)
	}
	if err != nil {
		if strings.Contains(err.Error(), "can't do that yet") {
			err = errors.New("Hench is too old there. Update it first")
		}
		return nil, err
	}
	var s Seen
	err = json.Unmarshal([]byte(out), &s)
	return map[string]bool{"hands": s.Hands, "eyes": s.Eyes}, err
}

// A bot often does something short in between, like reading a file, and goes right back. Closing the live picture each time made it look like it had stopped.
var awayAfter = 45 * time.Second

// lookAway is for a step without the screen. The live picture and the bot over there only go when it doesn't come back.
func (r *Run) lookAway() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.away != nil || r.eye == nil && len(r.shown) == 0 {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(awayAfter, func() {
		r.mu.Lock()
		if r.away != t { // it came back, or the job is over
			r.mu.Unlock()
			return
		}
		r.eye = nil
		state, tool := r.state, r.tool
		r.mu.Unlock()
		r.leaveScreens(true)
		r.shows(state, tool)
	})
	r.away = t
}

// leaveScreens lets it wave and go once the job is over.
func (r *Run) leaveScreens(ok bool) {
	r.mu.Lock()
	r.away = nil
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
	_, err := r.permit(verb+d.on()+"?", detail, rule, worry{kind, "", false}, ok, false)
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
