//go:build !windows

package main

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The Mac side. Linux only gets what the tests need.

var mac = runtime.GOOS == "darwin"

// ---- secrets, under one key that sits in the Mac's keychain ----

var boxKey = sync.OnceValue(func() []byte {
	fresh := make([]byte, 32)
	rand.Read(fresh)
	if !mac {
		p := filepath.Join(S.dir, "key")
		if b, err := os.ReadFile(p); err == nil && len(b) == 32 {
			return b
		}
		if os.WriteFile(p, fresh, 0600) != nil {
			return nil
		}
		return fresh
	}
	get := func() ([]byte, error) {
		out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", "Hench", "-a", "hench", "-w").Output()
		if err != nil {
			return nil, err
		}
		return hex.DecodeString(strings.TrimSpace(string(out)))
	}
	b, err := get()
	if err == nil && len(b) == 32 {
		return b
	}
	var code *exec.ExitError
	if !errors.As(err, &code) || code.ExitCode() != 44 { // 44 is "not found". Anything else, like a locked keychain, must not make a second key
		return nil
	}
	c := exec.Command("/usr/bin/security", "-i") // through stdin, so the key never shows in the list of running programs
	c.Stdin = strings.NewReader("add-generic-password -s Hench -a hench -w " + hex.EncodeToString(fresh) + "\n")
	c.Run()
	if b, err = get(); err != nil || len(b) != 32 {
		return nil
	}
	return b
})

func box() cipher.AEAD {
	k := boxKey()
	if k == nil {
		return nil
	}
	b, _ := aes.NewCipher(k)
	g, _ := cipher.NewGCM(b)
	return g
}

func seal(s string) string {
	g := box()
	if s == "" || g == nil {
		return ""
	}
	n := make([]byte, g.NonceSize())
	rand.Read(n)
	return "k:" + base64.StdEncoding.EncodeToString(g.Seal(n, n, []byte(s), nil))
}

func unseal(s string) string {
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, "k:"))
	if err != nil || len(b) < 12 {
		return ""
	}
	g := box()
	if g == nil {
		return ""
	}
	out, err := g.Open(nil, b[:12], b[12:], nil)
	if err != nil {
		return ""
	}
	return string(out)
}

// ---- programs ----

func quiet(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func killTree(c *exec.Cmd) error {
	if c.Process == nil {
		return nil
	}
	return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
}
func rawArgs(*exec.Cmd, string) {}

// alone lets a program outlive this one.
func alone(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func opener(args ...string) error {
	if !mac {
		if p := os.Getenv("HENCH_OPENED"); p != "" { // for tests
			return os.WriteFile(p, []byte(strings.Join(args, " ")), 0600)
		}
		return nil
	}
	return exec.Command("/usr/bin/open", args...).Run()
}
func shellOpen(s string) error { return opener(s) }
func reveal(p string) error    { return opener("-R", p) }

// borrowPath takes the PATH from the user's own shell. Apps on a Mac start with a bare one, and then claude can't find node.
func borrowPath() {
	if !mac {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
	}
	c := exec.CommandContext(ctx, sh, "-ilc", `printf '\nHENCHPATH=%s\n' "$PATH"`)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // an interactive shell would otherwise fight over a terminal
	c.WaitDelay = time.Second
	out, _ := c.Output()
	if _, p, ok := strings.Cut(string(out), "\nHENCHPATH="); ok {
		if p, _, _ = strings.Cut(p, "\n"); strings.Contains(p, "/") && !strings.Contains(p, " /") {
			os.Setenv("PATH", p)
		}
	}
}

// detach leaves the real work to a second process, so clicking the app again starts it again and that shows the window.
func detach() bool {
	if !mac || slices.Contains(os.Args, "--serve") {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	c := exec.Command(exe, append([]string{"--serve"}, os.Args[1:]...)...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start() == nil
}

// keepAwake stops the Mac from sleeping while it's plugged in, because a sleeping host answers nobody. The screen may still turn off.
func keepAwake() {
	if mac {
		exec.Command("/usr/bin/caffeinate", "-s", "-w", fmt.Sprint(os.Getpid())).Start()
	}
}

const agent = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>app.hench</string>
<key>ProgramArguments</key><array><string>%s</string><string>--serve</string><string>--hidden</string></array>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
<key>ProcessType</key><string>Interactive</string>
</dict></plist>
`

func noteVersion() {}

// intoDock puts Hench in the Dock, once: it keeps running with its window closed, and then there's nothing else to click. Whoever
// drags it out again doesn't get it back.
func intoDock(app string) {
	S.Lock()
	done := S.Cfg.Docked
	S.Unlock()
	if !mac || done || filepath.Dir(app) != "/Applications" {
		return
	}
	has, err := exec.Command("/usr/bin/defaults", "read", "com.apple.dock", "persistent-apps").Output()
	if err != nil {
		return
	}
	if !strings.Contains(string(has), filepath.Base(app)) {
		tile := "<dict><key>tile-data</key><dict><key>file-data</key><dict><key>_CFURLString</key><string>" + app + "</string><key>_CFURLStringType</key><integer>0</integer></dict></dict></dict>"
		if exec.Command("/usr/bin/defaults", "write", "com.apple.dock", "persistent-apps", "-array-add", tile).Run() != nil {
			return
		}
		exec.Command("/usr/bin/killall", "Dock").Run() // it only reads that when it starts
	}
	S.Lock()
	S.Cfg.Docked = true
	S.save("config")
	S.Unlock()
}

func setAutostart(on bool) error {
	if !mac {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	p := filepath.Join(home, "Library", "LaunchAgents", "app.hench.plist")
	if !on {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.Contains(exe, "/AppTranslocation/") {
		return errors.New("move Hench into Applications first, then open it from there")
	}
	os.MkdirAll(filepath.Dir(p), 0755)
	return os.WriteFile(p, []byte(fmt.Sprintf(agent, strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(exe))), 0644)
}

// ---- this computer ----

func computerName() string {
	if mac {
		if b, err := exec.Command("/usr/sbin/scutil", "--get", "ComputerName").Output(); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			return strings.TrimSpace(string(b))
		}
	}
	n, _ := os.Hostname()
	return strings.TrimSuffix(n, ".local")
}

func computerKind() string {
	if mac {
		b, _ := exec.Command("/usr/sbin/system_profiler", "SPHardwareDataType").Output()
		_, m, _ := strings.Cut(string(b), "Model Name: ")
		m, _, _ = strings.Cut(m, "\n")
		switch {
		case strings.Contains(m, "mini"), strings.Contains(m, "Studio"):
			return "mini"
		case strings.Contains(m, "Book"):
			return "laptop"
		}
	}
	return "desktop"
}

func toast(title, text, _ string) {
	if !mac {
		fmt.Println("toast:", title, "|", text)
		return
	}
	exec.Command("/usr/bin/osascript", "-e", "on run a", "-e", "display notification (item 2 of a) with title (item 1 of a)", "-e", "end run", title, text).Run()
}

func fatal(s string) {
	fmt.Println(s)
	if mac {
		exec.Command("/usr/bin/osascript", "-e", "on run a", "-e", `display alert "Hench" message (item 1 of a)`, "-e", "end run", s).Run()
	}
}

// voiceExe is the program behind dictation, next to this one in the Mac app.
func voiceExe() (string, error) {
	exe, _ := os.Executable()
	if exe = filepath.Join(filepath.Dir(exe), "HenchVoice"); missing(exe) {
		return "", errors.New("this build of Hench has no dictation in it")
	}
	return exe, nil
}

// ---- the window ----
//
// mac/window.swift is a program of its own next to this one. A build without it uses a browser window without the browser around it.

var browsers = []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium"}

var win struct {
	sync.Mutex
	cmd *exec.Cmd
}

func showWindow(chat string) {
	if !mac {
		return
	}
	exe, _ := os.Executable()
	own := filepath.Join(filepath.Dir(exe), "HenchWindow")
	if _, err := os.Stat(own); err == nil {
		win.Lock()
		defer win.Unlock()
		if win.cmd != nil {
			goTo(chat)
			win.cmd.Process.Signal(syscall.SIGUSR1) // to the front. Not with open: that may reach HenchScreen, which asks for the window again
			return
		}
		c := exec.Command(own, appURL(chat))
		if c.Start() == nil {
			win.cmd = c
			go func() {
				c.Wait()
				win.Lock()
				win.cmd = nil
				win.Unlock()
			}()
			return
		}
	}
	for _, b := range browsers {
		if _, err := os.Stat("/Applications/" + b + ".app"); err != nil {
			continue
		}
		if hub.windows("")+int(awayWindows.Load()) > 0 { // one is open already
			goTo(chat)
			opener("-a", b)
			return
		}
		if opener("-na", b, "--args", "--app="+appURL(chat), "--window-size=1360,860") == nil {
			return
		}
	}
	opener(appURL(chat))
}

func window(string) {}

func closeDesktop() {
	win.Lock()
	defer win.Unlock()
	if win.cmd != nil {
		win.cmd.Process.Kill()
	}
}

func desktop(hidden bool) {
	fmt.Println("ready", appURL(""))
	if !hidden {
		showWindow("")
	}
	select {}
}

// ---- the screen ----

// On a Mac, HenchScreen does the work (mac/screen.swift). It stays open for a while, because it remembers the controls it found.
type helper struct {
	sync.Mutex
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
	quit *time.Timer
}

// A second one looks while the first one works, or watching would stand still during a long bit of typing.
var hand, eye helper

func (h *helper) drop() {
	if h.cmd != nil {
		c := h.cmd
		c.Process.Signal(syscall.SIGTERM) // it lets go of any key it holds first
		kill := time.AfterFunc(time.Second, func() { c.Process.Kill() })
		c.Wait()
		kill.Stop()
		h.cmd = nil
	}
}

func screenDo(ctx context.Context, a Act) (Seen, error) { return hand.do(ctx, a, 10*time.Minute) }

// escaped waits until someone there presses Esc twice. In a program of its own, the other two are busy.
func escaped(ctx context.Context) (Seen, error) {
	out, err := exec.CommandContext(ctx, screenHelper(), "--esc").Output()
	if ctx.Err() != nil {
		return Seen{}, ctx.Err()
	}
	return Seen{Text: strings.TrimSpace(string(out))}, err
}

func peek(ctx context.Context, a Act) (Seen, error) { return eye.do(ctx, a, time.Minute) }

// do hands one line to the helper and starts it when needed. It goes when it had nothing to do for that long.
func (h *helper) do(ctx context.Context, a Act, stay time.Duration) (Seen, error) {
	h.Lock()
	defer h.Unlock()
	if a.Do == "bye" && h.cmd == nil {
		return Seen{}, nil
	}
	if a.Do == "key" {
		cs, err := chords(a.Text)
		if err != nil {
			return Seen{}, err
		}
		var keys []string
		for _, c := range cs {
			keys = append(keys, strings.Join(c, "+"))
		}
		a.Text = strings.Join(keys, ",")
	}
	if h.cmd == nil {
		c := exec.Command(screenHelper())
		in, _ := c.StdinPipe()
		out, _ := c.StdoutPipe()
		if err := c.Start(); err != nil {
			return Seen{}, errors.New("this copy of Hench can't use the screen")
		}
		h.cmd, h.in, h.out = c, in, bufio.NewReader(out)
	}
	if h.quit != nil {
		h.quit.Stop()
	}
	h.quit = time.AfterFunc(stay, func() { h.Lock(); h.drop(); h.Unlock() })
	b, _ := json.Marshal(a)
	type res struct {
		line []byte
		err  error
	}
	got := make(chan res, 1)
	go func(in io.Writer, out *bufio.Reader) {
		_, err := in.Write(append(b, '\n'))
		var line []byte
		if err == nil {
			line, err = out.ReadBytes('\n')
		}
		got <- res{line, err}
	}(h.in, h.out)
	var s Seen
	select {
	case r := <-got:
		if r.err != nil || json.Unmarshal(r.line, &s) != nil {
			h.drop()
			return Seen{}, errors.New("the screen helper stopped. Try again")
		}
	case <-time.After(90 * time.Second):
		h.drop()
		return Seen{}, errors.New("the screen didn't answer")
	case <-ctx.Done(): // stop means stop, also halfway through typing
		h.drop()
		return Seen{}, ctx.Err()
	}
	if s.Need != "" {
		h.drop() // a program that was told no keeps hearing no, a new one doesn't
	}
	if s.Err != "" {
		return Seen{}, errors.New(s.Err)
	}
	return s, nil
}

func screenHelper() string {
	if own := os.Getenv("HENCH_SCREEN"); own != "" { // for tests
		return own
	}
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "HenchScreen")
}

// allowed asks macOS what Hench may do, or opens its switch for that. Each time in a new program, because a running one never
// hears that the screen was allowed.
func allowed(ctx context.Context, a Act) (Seen, error) {
	args := []string{"--allowed"}
	if a.Do == "allow" {
		if a.Text != "hands" && a.Text != "eyes" {
			return Seen{}, errors.New("there's no such switch")
		}
		args = []string{"--allow", a.Text}
	}
	ctx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	out, err := exec.CommandContext(ctx, screenHelper(), args...).Output()
	var s Seen
	if err != nil || json.Unmarshal(out, &s) != nil {
		return Seen{}, errors.New("this copy of Hench can't use the screen")
	}
	return s, nil
}
