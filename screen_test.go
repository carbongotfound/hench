package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestScreenRules(t *testing.T) {
	for _, x := range []struct{ role, name, want string }{
		{"button", "Send", "send"}, {"button", "Post", "send"}, {"button", "Place order", "buy"}, {"button", "Place your order", "buy"}, {"link", "Checkout", "buy"}, {"menuitem", "Delete", "delete"}, {"button", "Don’t Save", "delete"}, {"button", "إرسال", "send"},
		{"button", "Save", ""}, {"button", "Sender", ""}, {"textfield", "Send to", ""}, {"edit", "Send a message", ""}, {"button", "Reply", ""}, {"statictext", "Delete", ""}, {"button", "Post Malone and friends live in concert this summer", ""}, {"button", "Payment history", ""},
		{"button", "1 video, 1 subscribe", ""}, {"listitem", "1 video, 1 playlist, 1 subscribe", ""}, {"menuitem", "Subscribe", ""}, {"link", "Check out our new video", ""}, {"link", "How to pay", ""}, {"radio", "Pay with card", ""}, {"radiobutton", "Buy it now", ""},
		{"button", "Subscribe", "buy"}, {"button", "Subscribe now", "buy"}, {"button", "$5 Buy", "buy"}, {"button", "5 Subscribe", "buy"}, {"button", "KD 9,5 Subscribe", "buy"}, {"button", "1 item, pay now", "buy"}, {"button", "1 video, 1 subscribe, pay $5", "buy"}, {"button", "Check out", "buy"}, {"button", "Check out as guest", "buy"}, {"button", "Check out my cart", "buy"}, {"button", "Check out the cart and pay", "buy"}, {"menuitem", "Buy now", "buy"}, {"button", "Confirm and pay", "buy"}, {"button", "Shop Pay", "buy"},
	} {
		if got := wouldDo(x.role, x.name); got != x.want {
			t.Errorf("%s %q: got %q, want %q", x.role, x.name, got, x.want)
		}
	}
	for c, want := range map[string][2]bool{"enter": {true, false}, "cmd+enter": {true, true}, "ctrl+Return": {true, true}, "shift+enter": {true, false}, "space": {true, false}, "w+space": {false, false}, "ctrl+s": {false, false}, "tab, enter": {true, false}} {
		if p, s := presses(c); p != want[0] || s != want[1] {
			t.Errorf("%s: %v %v", c, p, s)
		}
	}
	for _, x := range []struct {
		do  string
		w   Seen
		bad bool
	}{
		{"click", Seen{App: "Hench", Own: true}, true}, {"press", Seen{App: "Safari", Window: "Hench"}, true}, {"click", Seen{App: "Google Chrome", Window: "Hench - Google Chrome"}, true},
		{"type", Seen{App: "Terminal"}, true}, {"key", Seen{App: "WindowsTerminal"}, true}, {"set", Seen{App: "powershell"}, true}, {"click", Seen{App: "Terminal"}, false},
		{"type", Seen{App: "Safari", Secret: true}, true}, {"key", Seen{App: "Safari", Secret: true}, false}, {"type", Seen{App: "TextEdit", Window: "Henchmen.txt"}, false},
	} {
		if err := offLimits(x.do, x.w); (err != nil) != x.bad {
			t.Errorf("%s in %+v: %v", x.do, x.w, err)
		}
	}
	for in, want := range map[string]string{"Ctrl+Shift+T": "ctrl shift t", "Return": "enter", "command + v": "cmd v", "ctrl++": "ctrl =", "w+space": "w space", "a,": ""} {
		ks, err := chord(in)
		if got := strings.Join(ks, " "); want != "" && (got != want || err != nil) {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
	if cs, err := chords("ctrl+a, ctrl+c"); err != nil || len(cs) != 2 {
		t.Error(cs, err)
	}
	if cs, err := chords("cmd+,"); err != nil || len(cs) != 1 || cs[0][1] != "comma" {
		t.Error(cs, err)
	}
}

// GitHub runs this on a real Mac and a real Windows machine: write in an editor the way a bot would, and read it back.
// The pointer ends exactly where it should, in a curve one can see, slower towards the end and away from the top edge, and no two bots move alike.
func TestTrip(t *testing.T) {
	for _, x := range [][4]int32{{100, 500, 900, 600}, {900, 600, 100, 500}, {500, 900, 520, 200}, {500, 200, 480, 900}, {10, 10, 1900, 1000}, {1900, 1000, 10, 10}, {-1500, 300, 200, 400}, {5, 500, 5, 501}, {300, 300, 300, 300}, {400, 400, 430, 410}} {
		secs, at := trip("Guv", x[0], x[1], x[2], x[3])
		if secs > .64 {
			t.Fatal(x, secs)
		}
		if a, b := at(1); a != x[2] || b != x[3] {
			t.Fatal(x, a, b)
		}
		far := func(ax, ay, bx, by int32) float64 { return math.Hypot(float64(bx-ax), float64(by-ay)) }
		if secs == 0 {
			continue
		}
		px, py, wide := x[0], x[1], 0.0
		var steps []float64
		for i := 1; i <= 60; i++ {
			a, b := at(float64(i) / 60)
			if b < min(x[1], x[3], 40) || far(x[0], x[1], a, b) > 1.35*far(x[0], x[1], x[2], x[3])+3 { // the top edge, or off on its own
				t.Fatal(x, i, a, b)
			}
			wide = max(wide, math.Abs(float64(x[2]-x[0])*float64(b-x[1])-float64(x[3]-x[1])*float64(a-x[0]))/far(x[0], x[1], x[2], x[3]))
			steps, px, py = append(steps, far(px, py, a, b)), a, b
		}
		if d := far(x[0], x[1], x[2], x[3]); d > 200 && (wide < d*.06 && wide < 40 || slices.Max(steps) < 5*steps[59]) {
			t.Fatal("too straight, or it doesn't slow down: ", x, wide, steps)
		}
	}
	paths := map[string]bool{}
	for _, who := range []string{"Guv", "Tube", "Snoop"} {
		for _, y := range []int32{600, 640, 700} {
			_, at := trip(who, 100, 900, 1200, y)
			s := ""
			for i := range 20 {
				a, b := at(float64(i) / 20)
				s += fmt.Sprintf("%d,%d ", a, b-int32(float64(y-900)*float64(a-100)/1100)) // how far beside the straight line
			}
			paths[s] = true
		}
	}
	if len(paths) != 9 {
		t.Fatal("they all look the same: ", len(paths))
	}
	if pace(1) != 22*time.Millisecond || pace(500) != 5*time.Millisecond || pace(20000) != 4*time.Millisecond || pace(0) <= 0 {
		t.Fatal(pace(1), pace(500), pace(20000))
	}
}

func TestUnmoved(t *testing.T) {
	pic := func(w, h int) []byte {
		m := image.NewRGBA(image.Rect(0, 0, 300, 200))
		draw.Draw(m, m.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(m, image.Rect(101, 60, 101+w, 60+h), image.Black, image.Point{}, draw.Src)
		var b bytes.Buffer
		jpeg.Encode(&b, m, &jpeg.Options{Quality: 55})
		return b.Bytes()
	}
	for _, x := range []struct {
		w, h  int
		typed bool
		want  bool
	}{{0, 0, false, true}, {1, 18, false, true}, {2, 22, false, true}, {2, 22, true, false}, {9, 9, false, false}, {60, 20, false, false}, {1, 150, false, false}} {
		if got := unmoved(pic(0, 0), pic(x.w, x.h), x.typed); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
	}
	if unmoved(pic(0, 0), nil, false) {
		t.Error("a window that's gone is a change")
	}
}

func TestRealScreen(t *testing.T) {
	if os.Getenv("HENCH_REAL") == "" {
		t.Skip("needs a real screen")
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Minute)
	defer stop()
	step := func(a Act) Seen {
		t.Helper()
		a.Who, a.Say = "Guv", map[string]string{"type": "Writing the list", "find": "Looking for the button", "click": "Pressing a button"}[a.Do]
		a.Stand, _ = os.ReadFile("test/stand.png")
		a.moves(a.Do)
		s, err := a.do(ctx)
		if err != nil {
			t.Fatalf("%+v: %v", a, err)
		}
		t.Logf("%s %s %s -> %s %s %s", a.Do, a.At, a.Text, s.Text, s.Hold, s.What)
		return s
	}
	app, all, box := "Notepad", "ctrl+a", regexp.MustCompile(`(e\d+) (edit|document)`)
	if runtime.GOOS == "darwin" {
		app, all, box = "TextEdit", "cmd+a", regexp.MustCompile(`(e\d+) textarea`)
	}
	step(Act{Do: "open", At: app})
	if runtime.GOOS == "darwin" {
		step(Act{Do: "key", Text: "cmd+n"})
	}
	time.Sleep(time.Second)
	m := box.FindStringSubmatch(step(Act{Do: "find", At: app}).Text)
	if m == nil {
		t.Fatal("no text box")
	}
	step(Act{Do: "set", At: m[1], Text: "one"})
	if s := step(Act{Do: "read", At: m[1]}); !strings.Contains(s.Text, "one") {
		t.Fatal("set didn't stick: " + s.Text)
	}
	pic := step(Act{Do: "see"})
	os.WriteFile("out/screen-see.jpg", pic.Pic, 0644)
	c, err := jpeg.DecodeConfig(bytes.NewReader(pic.Pic))
	if err != nil || c.Width < 600 {
		t.Fatal(c, err)
	}
	step(Act{Do: "key", Text: all})
	step(Act{Do: "type", Text: "Hello from Guv, café 👋"})
	if s := step(Act{Do: "read", At: m[1]}); !strings.Contains(s.Text, "Hello from Guv, café 👋") || strings.Contains(s.Text, "one") {
		t.Fatal("typing didn't stick: " + s.Text)
	}
	pic = step(Act{Do: "see", At: app})
	// Watching along shows that app and nothing else, also while a step is going on.
	if pic.PID == 0 {
		t.Fatal("nobody could watch that")
	}
	typing := make(chan bool)
	go func() { Act{Do: "type", Text: strings.Repeat("and more ", 25)}.do(ctx); close(typing) }()
	time.Sleep(300 * time.Millisecond)
	for i := range 6 {
		t0 := time.Now()
		p, err := Act{Do: "peek", PID: pic.PID}.do(ctx)
		busy := false
		select {
		case <-typing:
		default:
			busy = true
		}
		c, _ := jpeg.DecodeConfig(bytes.NewReader(p.Pic))
		t.Logf("peek %d: %v, %d KB, %dx%d, pointer %.2f %.2f, still typing: %v", i, time.Since(t0).Round(time.Millisecond), len(p.Pic)>>10, c.Width, c.Height, p.PX, p.PY, busy)
		if err != nil || c.Width < 200 || c.Width > 1001 {
			t.Fatal("no live picture: ", err, c)
		}
		os.WriteFile("out/screen-live.jpg", p.Pic, 0644)
		time.Sleep(200 * time.Millisecond)
	}
	<-typing
	if p, err := (Act{Do: "peek", PID: os.Getpid()}).do(ctx); err != nil || len(p.Pic) > 0 {
		t.Fatal("a program without a window gave a picture", err)
	}
	os.WriteFile("out/screen-app.jpg", pic.Pic, 0644)
	c, _ = jpeg.DecodeConfig(bytes.NewReader(pic.Pic))
	step(Act{Do: "move", X: c.Width / 3, Y: c.Height / 2})
	if p, _ := (Act{Do: "peek", PID: pic.PID}).do(ctx); math.Abs(p.PX-1./3) > .03 || math.Abs(p.PY-.5) > .03 {
		t.Fatal("the pointer ended somewhere else: ", p.PX, p.PY)
	}
	// not in the middle: GitHub's Mac has a box from the system there
	const dead = "nothing in that window changed"
	step(Act{Do: "click", X: c.Width / 8, Y: c.Height / 2})
	if s := step(Act{Do: "type", Text: "x"}); strings.Contains(s.Text, dead) {
		t.Fatal("it typed, and that shows: " + s.Text)
	}
	if s := step(Act{Do: "right", X: c.Width / 8, Y: c.Height / 2}); strings.Contains(s.Text, dead) {
		t.Fatal("a menu opened: " + s.Text)
	}
	step(Act{Do: "key", Text: "esc"})
	told := false
	for i := 0; i < 4 && !told; i++ { // the system's own popups like to get in between
		step(Act{Do: "focus", At: app})
		time.Sleep(time.Second)
		step(Act{Do: "click", X: c.Width / 8, Y: c.Height / 2})
		told = strings.Contains(step(Act{Do: "click", X: c.Width / 8, Y: c.Height / 2}).Text, dead) // the cursor is there already
	}
	if !told {
		t.Error("nothing happened, and nobody said so")
	}
	step(Act{Do: "double", X: c.Width / 8, Y: c.Height / 2})
	step(Act{Do: "scroll", Text: "down", X: c.Width / 2, Y: c.Height / 2})
	time.Sleep(time.Second)
	step(Act{Do: "key", Text: all})
	step(Act{Do: "key", Text: "backspace"})
	if s := step(Act{Do: "read", At: m[1]}); strings.Contains(s.Text, "Guv") {
		t.Fatal("keys didn't work: " + s.Text)
	}
	// Esc twice from the bot is nothing, Esc twice from someone else stops it.
	esc := make(chan string, 1)
	go func() {
		s, err := Act{Do: "esc"}.do(ctx)
		if err != nil {
			s.Text = err.Error()
		}
		esc <- s.Text
	}()
	time.Sleep(2 * time.Second)
	step(Act{Do: "key", Text: "esc, esc"})
	select {
	case s := <-esc:
		t.Fatal("it stopped for the bot's own Esc: " + s)
	case <-time.After(2 * time.Second):
	}
	user := exec.Command("osascript", "-e", `tell application "System Events"`, "-e", "key code 53", "-e", "delay 0.15", "-e", "key code 53", "-e", "end tell")
	if runtime.GOOS == "windows" {
		user = exec.Command("powershell", "-NoProfile", "-Command", `$w = New-Object -ComObject WScript.Shell; $w.SendKeys('{ESC}'); Start-Sleep -m 150; $w.SendKeys('{ESC}')`)
	}
	if out, err := user.CombinedOutput(); err != nil {
		t.Fatal("couldn't press Esc as the user: ", err, string(out))
	}
	select {
	case s := <-esc:
		if s != "esc" {
			t.Fatal("not Esc: " + s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Esc twice did nothing")
	}
}

// Only for a look at it: every move at a few places, while something else takes pictures.
func TestStandLook(t *testing.T) {
	if os.Getenv("HENCH_SHOT") == "" {
		t.Skip("only when someone wants to see it")
	}
	ctx := context.Background()
	strip, _ := os.ReadFile("test/stand.png")
	go func() {
		Act{Do: "open", At: map[string]string{"darwin": "TextEdit", "windows": "Notepad"}[runtime.GOOS]}.do(ctx)
	}()
	time.Sleep(6 * time.Second)
	pic, _ := Act{Do: "see"}.do(ctx)
	c, _ := jpeg.DecodeConfig(bytes.NewReader(pic.Pic))
	for i, x := range []struct {
		do, say string
		x, y    int
		light   bool
	}{{"move", "Looking for the button", c.Width / 6, c.Height / 5, false}, {"move", "Writing the shopping list", c.Width / 2, c.Height / 2, false}, {"move", "Pressing Save", c.Width / 4, c.Height * 2 / 3, true}, {"move", "Right in the corner", c.Width - 30, c.Height - 40, false}} {
		a := Act{Do: x.do, X: x.x, Y: x.y, Sign: Sign{Who: "Guv", Say: x.say, Stand: strip, Light: x.light}}
		a.moves([]string{"find", "type", "press", "bye"}[i])
		if i == 3 {
			a.moves("read")
		}
		if _, err := a.do(ctx); err != nil {
			t.Fatal(err)
		}
		time.Sleep([]time.Duration{900, 900, 250, 900}[i] * time.Millisecond)
		os.WriteFile(os.Getenv("HENCH_SHOT")+string(rune('1'+i)), nil, 0644)
		time.Sleep(4 * time.Second)
	}
}
