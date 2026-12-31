package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestSiteFor(t *testing.T) {
	for _, x := range []struct {
		app, want string
		site      []string
	}{
		{"Google Chrome", "x.com", []string{"https://x.com/i/flow/login"}},
		{"msedge", "github.com", []string{"https://www.github.com:443/login"}},
		{"Safari", "x.com", []string{"https://x.com/frame", "https://www.x.com/"}},
		{"chrome", "localhost:3000", []string{"http://localhost:3000/login"}},
		// a page that looks like x.com isn't x.com
		{"chrome", "", []string{"https://x.com.login-help.net/"}[:0]},
		{"chrome", "x.com.login-help.net", []string{"https://x.com.login-help.net/"}},
		{"chrome", "xn--x-7sb.com", []string{"https://xn--x-7sb.com/"}},
		{"chrome", "", []string{"https://x.com@evil.net/"}},
		{"chrome", "", []string{"https://x.com/", "https://evil.net/"}}, // drawn or framed inside another page
		{"chrome", "", []string{"https://x.com/", ""}},                  // one it can't tell
		{"chrome", "", []string{""}},
		{"chrome", "", []string{"http://x.com/"}},
		{"chrome", "", []string{"file:///tmp/x.com.html"}},
		{"chrome", "", []string{"data:text/html,x"}},
		{"Notes", "", []string{"https://x.com/"}}, // only a browser's word counts
		{"My Safari Helper", "", []string{"https://x.com/"}},
	} {
		got, err := siteFor(Seen{App: x.app, Site: x.site})
		if got != x.want || (err == nil) != (x.want != "") {
			t.Errorf("%s %v: %q %v, want %q", x.app, x.site, got, err, x.want)
		}
	}
	for s, want := range map[string]bool{"nbk.com": true, "online.kfh.com": true, "paypal.com": true, "mybank.co.uk": true, "x.com": false, "github.com": false, "purchase.dev": false, "notwise.org": false, "kibbles.net": false} {
		if money.MatchString(s) != want {
			t.Errorf("%s: %v", s, !want)
		}
	}
}

// In real browsers: the right boxes get filled in, and a password box from another website inside the page doesn't.
func TestRealScreenLogin(t *testing.T) {
	if os.Getenv("HENCH_REAL") == "" {
		t.Skip("needs a real screen")
	}
	var mu sync.Mutex
	got, last := map[string]string{}, map[string]int{}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	const js = `<script>let n=0;addEventListener('input',e=>fetch('/got?n='+(++n)+'&k='+e.target.id+'&v='+encodeURIComponent(e.target.value)))</script>`
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/got":
			mu.Lock()
			if n, _ := strconv.Atoi(r.FormValue("n")); n > last[r.FormValue("k")] { // one per letter, and they can overtake each other
				got[r.FormValue("k")], last[r.FormValue("k")] = r.FormValue("v"), n
			}
			mu.Unlock()
		case "/frame":
			fmt.Fprint(w, `<!doctype html><title>Frame</title><input id=framed type=password aria-label="Framed secret">`+js)
		default:
			fmt.Fprintf(w, `<!doctype html><html lang=en><title>Hench login</title><h1>Sign in</h1><p><input id=mail type=text aria-label="Your email" value="old text"><p><input id=pass type=password aria-label="Your secret"><p><iframe width=400 height=80 src="http://localhost:%d/frame"></iframe>`+js, port)
		}
	}))
	page, site := fmt.Sprintf("http://127.0.0.1:%d/", port), fmt.Sprintf("127.0.0.1:%d", port)
	type br struct {
		app string
		cmd []string
	}
	tmp, _ := os.MkdirTemp("", "hench-login")
	chrome := func(n string) []string {
		return []string{"--no-first-run", "--no-default-browser-check", "--user-data-dir=" + filepath.Join(tmp, n), page}
	}
	os.WriteFile(filepath.Join(tmp, "user.js"), []byte("user_pref(\"browser.preonboarding.enabled\", false);\nuser_pref(\"browser.aboutwelcome.enabled\", false);\nuser_pref(\"termsofuse.bypassNotification\", true);\nuser_pref(\"datareporting.policy.dataSubmissionPolicyBypassNotification\", true);\nuser_pref(\"browser.shell.checkDefaultBrowser\", false);\n"), 0600) // no welcome in front of the page
	var all []br
	if runtime.GOOS == "darwin" {
		all = []br{{"Safari", []string{"open", "-a", "Safari", page}},
			{"Google Chrome", append([]string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "--use-mock-keychain"}, chrome("c")...)},
			{"Firefox", []string{"/Applications/Firefox.app/Contents/MacOS/firefox", "-profile", tmp, "-no-remote", page}}}
	} else {
		pf, pf86 := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")
		all = []br{{"msedge", append([]string{pf86 + `\Microsoft\Edge\Application\msedge.exe`}, chrome("e")...)},
			{"chrome", append([]string{pf + `\Google\Chrome\Application\chrome.exe`}, chrome("c")...)},
			{"firefox", []string{pf + `\Mozilla Firefox\firefox.exe`, "-profile", tmp, "-no-remote", page}}}
	}
	for _, x := range all {
		t.Run(x.app, func(t *testing.T) {
			ctx, stop := context.WithTimeout(context.Background(), 110*time.Second)
			defer stop()
			mu.Lock()
			clear(got)
			clear(last)
			mu.Unlock()
			c := exec.Command(x.cmd[0], x.cmd[1:]...)
			if err := c.Start(); err != nil {
				t.Skip("not on this computer: ", err)
			}
			if x.app != "Safari" { // or the next one gets its keys
				defer c.Process.Kill()
			}
			box, last := map[string]string{}, ""
			for i := 0; i < 60 && (box["Your email"] == "" || box["Your secret"] == "" || i < 20 && len(box) < 3); i++ { // the first page of a new browser can take long
				time.Sleep(time.Second)
				s, err := Act{Do: "find", At: x.app}.do(ctx)
				last = fmt.Sprint(s.Text, err)
				for _, m := range regexp.MustCompile(`(?m)^(e\d+) .*(Your email|Your secret|Framed secret)`).FindAllStringSubmatch(s.Text, -1) {
					box[m[2]] = m[1]
				}
			}
			if box["Your email"] == "" || box["Your secret"] == "" {
				if runtime.GOOS == "darwin" {
					ps, _ := exec.Command("sh", "-c", "ps -axo pid,ppid,etime,command | grep -i 'chrome\\|firefox' | grep -v 'Helper\\|grep' | cut -c1-200").Output()
					last += "\n" + string(ps)
				}
				t.Fatal("no boxes: " + last)
			}
			for n, id := range box {
				w, err := Act{Do: "what", At: id, Text: "set"}.do(ctx)
				t.Logf("%s: app %q role %q secret %v site %q %v", n, w.App, w.Role, w.Secret, w.Site, err)
			}
			fill := func(b, what, v, page string) (err error) {
				for range 3 { // the system's own popups like to get in between
					var s Seen
					s, err = Act{Do: "fill", At: box[b], Text: v, Fill: what, Page: page}.do(ctx)
					time.Sleep(700 * time.Millisecond)
					if t.Log(b, "<-", what, s.Text, s.Need, err); err == nil && s.Need == "" || page != site || v == "nope" {
						return
					}
					time.Sleep(time.Second)
				}
				return
			}
			has := func(id, want string) {
				t.Helper()
				time.Sleep(300 * time.Millisecond) // the last letter may still be on its way
				mu.Lock()
				defer mu.Unlock()
				if got[id] != want {
					t.Errorf("%s has %q, want %q", id, got[id], want)
				}
			}
			if err := fill("Your secret", "password", "nope", "x.com"); err == nil {
				t.Error("it filled in a password for another website")
			}
			if err := fill("Your email", "password", "nope", site); err == nil {
				t.Error("it put a password in a plain box")
			}
			if box["Framed secret"] != "" {
				for _, s := range []string{site, fmt.Sprintf("localhost:%d", port)} {
					err := fill("Framed secret", "password", "nope", s)
					if t.Log("framed:", err); err == nil {
						t.Error("it filled in a box from a website inside another one")
					}
				}
			}
			has("mail", "")
			has("pass", "")
			has("framed", "")
			if err := fill("Your email", "email", "sam@mail.com", site); err != nil {
				t.Error(err)
			}
			if err := fill("Your secret", "password", "hunter2-Secret!é", site); err != nil {
				t.Error(err)
			}
			if t.Failed() {
				w, err := Act{Do: "what", Text: "type"}.do(ctx)
				r, _ := Act{Do: "read", At: box["Your email"]}.do(ctx)
				t.Log("the keyboard is at", w, err, "and the email box has", r.Text)
			}
			has("mail", "sam@mail.com")
			has("pass", "hunter2-Secret!é")
		})
	}
}
