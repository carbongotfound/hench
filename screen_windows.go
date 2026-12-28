//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The screen on Windows: UI Automation for controls, SendInput for the rest. No cgo, so COM calls go through their tables by
// number. The numbers come from Microsoft's own metadata (the "windows" crate).

var (
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	oleaut32 = windows.NewLazySystemDLL("oleaut32.dll")

	pGetForeground = user32.NewProc("GetForegroundWindow")
	pWindowAt      = user32.NewProc("WindowFromPoint")
	pAncestor      = user32.NewProc("GetAncestor")
	pEnumWindows   = user32.NewProc("EnumWindows")
	pVisible       = user32.NewProc("IsWindowVisible")
	pText          = user32.NewProc("GetWindowTextW")
	pWindowPID     = user32.NewProc("GetWindowThreadProcessId")
	pAttach        = user32.NewProc("AttachThreadInput")
	pTop           = user32.NewProc("BringWindowToTop")
	pMonitorOf     = user32.NewProc("MonitorFromWindow")
	pMonitorAt     = user32.NewProc("MonitorFromPoint")
	pMonitorDpi    = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	pSysInfo       = user32.NewProc("SystemParametersInfoW")
	pMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	pSendInput     = user32.NewProc("SendInput")
	pKeyDown       = user32.NewProc("GetAsyncKeyState")
	pSetCursor     = user32.NewProc("SetCursorPos")
	pMetric        = user32.NewProc("GetSystemMetrics")
	pLastInput     = user32.NewProc("GetLastInputInfo")
	pMapKey        = user32.NewProc("MapVirtualKeyW")
	pAware         = user32.NewProc("SetThreadDpiAwarenessContext")
	pGetDC         = user32.NewProc("GetDC")
	pReleaseDC     = user32.NewProc("ReleaseDC")
	pLayered       = user32.NewProc("UpdateLayeredWindow")
	pPrint         = user32.NewProc("PrintWindow")
	pHung          = user32.NewProc("IsHungAppWindow")
	pWindowRect    = user32.NewProc("GetWindowRect")
	pCursorPos     = user32.NewProc("GetCursorPos")
	pAffinity      = user32.NewProc("SetWindowDisplayAffinity")
	pPeek          = user32.NewProc("PeekMessageW")
	pDrawText      = user32.NewProc("DrawTextW")
	pDwmGet        = dwmapi.NewProc("DwmGetWindowAttribute")
	pTicks         = kernel32.NewProc("GetTickCount")
	pMemDC         = gdi32.NewProc("CreateCompatibleDC")
	pDIB           = gdi32.NewProc("CreateDIBSection")
	pSelect        = gdi32.NewProc("SelectObject")
	pDeleteObj     = gdi32.NewProc("DeleteObject")
	pDeleteDC      = gdi32.NewProc("DeleteDC")
	pStretchMode   = gdi32.NewProc("SetStretchBltMode")
	pStretch       = gdi32.NewProc("StretchBlt")
	pAddFont       = gdi32.NewProc("AddFontMemResourceEx")
	pFont          = gdi32.NewProc("CreateFontW")
	pTextColor     = gdi32.NewProc("SetTextColor")
	pBkMode        = gdi32.NewProc("SetBkMode")
	pCreate        = ole32.NewProc("CoCreateInstance")
	pSysAlloc      = oleaut32.NewProc("SysAllocStringLen")
	pSysFree       = oleaut32.NewProc("SysFreeString")
	pVariantClear  = oleaut32.NewProc("VariantClear")
)

// ---- COM ----

type com unsafe.Pointer

// call runs method i of an object. Pointers in a stay put until it returns.
//
//go:uintptrescapes
func call(o com, i int, a ...uintptr) error {
	if o == nil {
		return errors.New("nothing there")
	}
	table := *(**[96]uintptr)(unsafe.Pointer(o))
	if r, _, _ := syscall.SyscallN(table[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...); int32(r) < 0 {
		return syscall.Errno(uint32(r))
	}
	return nil
}

func drop(o com) {
	if o != nil {
		call(o, 2)
	}
}

// text takes over a string COM handed out.
func bstr(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	defer pSysFree.Call(uintptr(p))
	return windows.UTF16PtrToString((*uint16)(p))
}

func strOf(o com, i int) string {
	var p unsafe.Pointer
	if call(o, i, uintptr(unsafe.Pointer(&p))) != nil {
		return ""
	}
	return bstr(p)
}

func intOf(o com, i int) int32 {
	var v int32
	call(o, i, uintptr(unsafe.Pointer(&v)))
	return v
}

func rectOf(o com, i int) (r rect) { call(o, i, uintptr(unsafe.Pointer(&r))); return }

type variant struct {
	kind uint16
	_    [3]uint16
	val  uintptr
	_    uintptr
}

func cached(o com, prop int) (s string, n int32) {
	var v variant
	if call(o, 12, uintptr(prop), uintptr(unsafe.Pointer(&v))) != nil {
		return
	}
	switch v.kind {
	case 8:
		s = windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&v.val)))
	case 3:
		n = int32(v.val)
	case 11:
		if int16(v.val) != 0 {
			n = 1
		}
	}
	pVariantClear.Call(uintptr(unsafe.Pointer(&v)))
	return
}

var (
	clsAutomation = windows.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidAutomation = windows.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}

	// what a control can do: its number and interface
	canInvoke = pattern{10000, windows.GUID{Data1: 0xfb377fbe, Data2: 0x8ea6, Data3: 0x46d5, Data4: [8]byte{0x9c, 0x73, 0x64, 0x99, 0x64, 0x2d, 0x30, 0x59}}}
	canSet    = pattern{10002, windows.GUID{Data1: 0xa94cd8b1, Data2: 0x0844, Data3: 0x4cd6, Data4: [8]byte{0x9d, 0x2d, 0x64, 0x05, 0x37, 0xab, 0x39, 0xe9}}}
	canExpand = pattern{10005, windows.GUID{Data1: 0x619be086, Data2: 0x1f4e, Data3: 0x4ee4, Data4: [8]byte{0xba, 0xfa, 0x21, 0x01, 0x28, 0x73, 0x87, 0x30}}}
	canSelect = pattern{10010, windows.GUID{Data1: 0xa8efa66a, Data2: 0x0fda, Data3: 0x421a, Data4: [8]byte{0x91, 0x94, 0x38, 0x02, 0x1f, 0x35, 0x78, 0xea}}}
	canRead   = pattern{10014, windows.GUID{Data1: 0x32eba289, Data2: 0x3583, Data3: 0x42c9, Data4: [8]byte{0x9c, 0x59, 0x3b, 0x6d, 0x9a, 0x1e, 0x9b, 0x6a}}}
	canToggle = pattern{10015, windows.GUID{Data1: 0x94cf8058, Data2: 0x9b8d, Data3: 0x4ab9, Data4: [8]byte{0x8b, 0xfd, 0x4c, 0xd0, 0xa3, 0x3c, 0x8c, 0x70}}}
)

type pattern struct {
	id  uintptr
	iid windows.GUID
}

func (p pattern) of(el com) com {
	var o com
	call(el, 14, p.id, uintptr(unsafe.Pointer(&p.iid)), uintptr(unsafe.Pointer(&o)))
	return o
}

var kinds = []string{"button", "calendar", "checkbox", "combobox", "edit", "link", "image", "listitem", "list", "menu", "menubar", "menuitem", "progressbar", "radio", "scrollbar", "slider", "spinner", "statusbar", "tabs", "tab", "text", "toolbar", "tooltip", "tree", "treeitem", "custom", "group", "thumb", "grid", "row", "document", "splitbutton", "window", "pane", "header", "headeritem", "table", "titlebar", "separator", "zoom", "appbar"}

func kindOf(n int32) string {
	if i := int(n) - 50000; i >= 0 && i < len(kinds) {
		return kinds[i]
	}
	return "control"
}

// ---- one thread does it all ----

type hands struct {
	auto, view, cache com
	ids               map[string]com
	next              int
	busy              uint32 // an app whose button opened a dialog and hasn't come back
	// where the last picture was taken, and how many screen pixels one of its pixels is
	left, top int32
	scale     float64
}

var screenJobs = sync.OnceValue(func() chan func(*hands) {
	ch := make(chan func(*hands))
	go func() {
		runtime.LockOSThread()
		windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
		pAware.Call(^uintptr(3)) // real pixels on every screen
		h := &hands{ids: map[string]com{}}
		for f := range ch {
			f(h)
		}
	}()
	return ch
})

// allowed: only macOS has switches for this.
func allowed(context.Context, Act) (Seen, error) { return Seen{Hands: true, Eyes: true}, nil }

func screenDo(ctx context.Context, a Act) (Seen, error) {
	type res struct {
		s   Seen
		err error
	}
	out := make(chan res, 1)
	select {
	case screenJobs() <- func(h *hands) {
		if ctx.Err() != nil {
			return
		}
		s, err := h.do(ctx, a)
		if err == nil {
			if a.Do != "what" {
				s.PID = h.usedApp(a)
			}
		}
		out <- res{s, err}
	}:
	case <-ctx.Done():
		return Seen{}, ctx.Err()
	}
	select {
	case r := <-out:
		return r.s, r.err
	case <-ctx.Done():
		return Seen{}, ctx.Err()
	}
}

func (h *hands) start() error {
	if h.auto != nil {
		return nil
	}
	var o com
	if r, _, _ := pCreate.Call(uintptr(unsafe.Pointer(&clsAutomation)), 0, 1, uintptr(unsafe.Pointer(&iidAutomation)), uintptr(unsafe.Pointer(&o))); int32(r) < 0 || o == nil {
		return errors.New("Windows didn't let me read the screen's controls")
	}
	if err := call(o, 18, uintptr(unsafe.Pointer(&h.view))); err != nil {
		return err
	}
	if err := call(o, 20, uintptr(unsafe.Pointer(&h.cache))); err != nil {
		return err
	}
	for _, p := range []uintptr{30001, 30003, 30005, 30008, 30010, 30019, 30022, 30028, 30031, 30036, 30041, 30043, 30045, 30079, 30086} {
		call(h.cache, 3, p)
	}
	h.auto = o
	return nil
}

func (h *hands) do(ctx context.Context, a Act) (Seen, error) {
	if a.At == "" && slices.Contains([]string{"open", "focus", "close"}, a.Do) {
		a.At = a.Text
	}
	say := func(err error) (Seen, error) {
		if err != nil {
			return Seen{}, err
		}
		time.Sleep(250 * time.Millisecond)
		w := front()
		return Seen{Text: "ok. In front: " + w.String()}, nil
	}
	switch a.Do {
	case "idle":
		v := struct{ size, tick uint32 }{size: 8}
		pLastInput.Call(uintptr(unsafe.Pointer(&v)))
		t, _, _ := pTicks.Call()
		return Seen{Idle: int(uint32(t) - v.tick)}, nil
	case "what":
		return h.what(a)
	case "bye":
		onStand(func(f *figure) {
			if f.on {
				f.Sign, f.tick, f.seen = a.Sign, 0, time.Now()
			}
		})
		return Seen{}, nil
	case "see":
		showSign(a)
		return h.see(a)
	case "find":
		showSign(a)
		return h.find(a)
	case "open":
		return say(h.open(ctx, a.At))
	case "focus", "close":
		w, err := windowNamed(a.At)
		if err == nil && a.Do == "close" {
			pPost.Call(w.h, 0x10, 0, 0)
		} else if err == nil {
			w.focus()
		}
		return say(err)
	case "press", "set", "read", "hold":
		el, err := h.control(a.At)
		if err != nil {
			return Seen{}, err
		}
		if a.Do == "hold" { // gives a box the keyboard, for fill
			showSign(a)
			h.windowOf(el, wnd{}).focus()
			time.Sleep(200 * time.Millisecond)
			return say(call(el, 3))
		}
		if a.Do == "read" {
			return Seen{Text: read(el)}, nil
		}
		showSign(a)
		if a.Do == "set" {
			return say(h.set(ctx, el, a.Text))
		}
		return say(h.press(el))
	case "type":
		if a.Text == "" {
			return Seen{}, errors.New("text is empty")
		}
		showSign(a)
		return say(typeText(ctx, a.Text))
	case "key":
		cs, err := chords(a.Text)
		if err != nil {
			return Seen{}, err
		}
		showSign(a)
		for _, c := range cs {
			if err := press(ctx, c, a.Secs); err != nil {
				return Seen{}, err
			}
			time.Sleep(40 * time.Millisecond)
		}
		return say(nil)
	case "scroll":
		if a.X != 0 || a.Y != 0 {
			x, y, err := h.at(a.X, a.Y)
			if err != nil {
				return Seen{}, err
			}
			glide(ctx, a.Who, x, y)
		}
		showSign(a)
		n, flag := int32(-360), uint32(0x800)
		switch strings.ToLower(a.Text) {
		case "up":
			n = 360
		case "left":
			flag = 0x1000
		case "right":
			n, flag = 360, 0x1000
		}
		mouse(flag, uint32(n), 0, 0)
		return say(nil)
	}
	if a.Do == "move" && a.At != "" { // to a control, before it's pressed or filled in
		el, err := h.control(a.At)
		if err != nil {
			return Seen{}, err
		}
		showSign(a)
		r := rectOf(el, 43)
		x, y := (r.left+r.right)/2, (r.top+r.bottom)/2
		if m, _, _ := pMonitorAt.Call(uintptr(uint32(x))|uintptr(uint32(y))<<32, 0); r.right > r.left && m != 0 {
			glide(ctx, a.Who, x, y)
		}
		return Seen{}, nil
	}
	x, y, err := h.at(a.X, a.Y)
	if err != nil {
		return Seen{}, err
	}
	showSign(a)
	glide(ctx, a.Who, x, y)
	time.Sleep(40 * time.Millisecond)
	tap := func(down, up uint32) {
		mouse(down, 0, 0, 0)
		time.Sleep(40 * time.Millisecond)
		mouse(up, 0, 0, 0)
		time.Sleep(50 * time.Millisecond)
	}
	switch a.Do {
	case "move":
	case "click":
		tap(2, 4)
	case "double":
		tap(2, 4)
		tap(2, 4)
	case "right":
		tap(8, 0x10)
	case "drag":
		tx, ty, err := h.at(a.ToX, a.ToY)
		if err != nil {
			return Seen{}, err
		}
		down, up := uint32(2), uint32(4)
		if strings.EqualFold(a.Text, "right") {
			down, up = 8, 0x10
		}
		mouse(down, 0, 0, 0)
		time.Sleep(60 * time.Millisecond)
		for i := 1; i <= 30 && ctx.Err() == nil; i++ { // straight, it may be a line that's drawn, but it slows down where it lets go
			t := 1 - math.Pow(1-float64(i)/30, 2)
			moveTo(x+int32(math.Round(float64(tx-x)*t)), y+int32(math.Round(float64(ty-y)*t)))
			time.Sleep(12 * time.Millisecond)
		}
		time.Sleep(60 * time.Millisecond)
		mouse(up, 0, 0, 0)
	default:
		return Seen{}, errors.New("this Hench can't do that yet: " + a.Do)
	}
	return say(nil)
}

// ---- windows ----

type wnd struct {
	h          uintptr
	title, app string
	pid        uint32
	admin      bool
}

func (w wnd) String() string {
	s := w.title
	if s == "" {
		s = w.app
	} else if !strings.Contains(strings.ToLower(s), strings.ToLower(w.app)) {
		s += " (" + w.app + ")"
	}
	if s == "" {
		s = "the desktop"
	}
	return clip(s, 90)
}

func windowOf(h uintptr) wnd {
	w := wnd{h: h}
	if h == 0 {
		return w
	}
	var buf [512]uint16
	n, _, _ := pText.Call(h, uintptr(unsafe.Pointer(&buf)), 512)
	w.title = windows.UTF16ToString(buf[:n])
	pWindowPID.Call(h, uintptr(unsafe.Pointer(&w.pid)))
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, w.pid)
	if err != nil {
		w.admin = true
		return w
	}
	defer windows.CloseHandle(p)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &size) == nil {
		w.app = strings.TrimSuffix(filepath.Base(windows.UTF16ToString(buf[:size])), ".exe")
	}
	var t windows.Token
	if windows.OpenProcessToken(p, windows.TOKEN_QUERY, &t) != nil {
		w.admin = !windows.GetCurrentProcessToken().IsElevated()
	} else {
		w.admin = t.IsElevated() && !windows.GetCurrentProcessToken().IsElevated()
		t.Close()
	}
	return w
}

func front() wnd {
	h, _, _ := pGetForeground.Call()
	return windowOf(h)
}

func (w wnd) own() bool {
	return w.pid == uint32(os.Getpid()) || strings.HasPrefix(strings.ToLower(w.app), "hench")
}

var found struct {
	sync.Mutex
	hs []uintptr
	cb uintptr
}

// openWindows lists what a person would call windows, front to back.
func openWindows() (ws []wnd) {
	found.Lock()
	defer found.Unlock()
	if found.cb == 0 {
		found.cb = windows.NewCallback(func(h, _ uintptr) uintptr { found.hs = append(found.hs, h); return 1 })
	}
	found.hs = nil
	pEnumWindows.Call(found.cb, 0)
	for _, h := range found.hs {
		if v, _, _ := pVisible.Call(h); v == 0 {
			continue
		}
		var hidden uint32
		pDwmGet.Call(h, 14, uintptr(unsafe.Pointer(&hidden)), 4)
		var buf [4]uint16
		n, _, _ := pText.Call(h, uintptr(unsafe.Pointer(&buf)), 4)
		if hidden != 0 || n == 0 {
			continue
		}
		if w := windowOf(h); w.title != "Program Manager" {
			ws = append(ws, w)
		}
	}
	return ws
}

func windowNamed(name string) (wnd, error) {
	q := strings.ToLower(strings.TrimSpace(name))
	if q == "" {
		return front(), nil
	}
	var some *wnd
	ws := openWindows()
	for i, w := range ws {
		if strings.EqualFold(w.app, q) || strings.EqualFold(w.title, q) {
			return w, nil
		}
		if some == nil && (strings.Contains(strings.ToLower(w.title), q) || strings.Contains(strings.ToLower(w.app), q)) {
			some = &ws[i]
		}
	}
	if some != nil {
		return *some, nil
	}
	return wnd{}, errors.New("no open window called " + name)
}

func (w wnd) focus() {
	if ic, _, _ := pIsIconic.Call(w.h); ic != 0 {
		pShowWindow.Call(w.h, 9)
	}
	f, _, _ := pGetForeground.Call()
	other, _, _ := pWindowPID.Call(f, 0)
	me := uintptr(windows.GetCurrentThreadId())
	if other != 0 && other != me {
		pAttach.Call(me, other, 1)
		defer pAttach.Call(me, other, 0)
	}
	pTop.Call(w.h)
	pForeground.Call(w.h)
}

func (h *hands) open(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("which app?")
	}
	if strings.HasPrefix(name, "https://") || strings.HasPrefix(name, "http://") {
		return shellOpen(name)
	}
	if strings.ContainsAny(name, "\"'`$;|&<>\n") {
		return errors.New("that isn't the name of an app")
	}
	if w, err := windowNamed(name); err == nil {
		w.focus()
		return nil
	}
	before := map[uintptr]bool{}
	for _, w := range openWindows() {
		before[w.h] = true
	}
	c := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", `$n=$env:HENCH_APP; $a=Get-StartApps | Where-Object {$_.Name -like "*$n*"} | Sort-Object {$_.Name -ne $n},{$_.Name.Length} | Select-Object -First 1; if ($a) {Start-Process "shell:AppsFolder\$($a.AppID)"} else {Start-Process -FilePath $n -ErrorAction Stop}`)
	quiet(c)
	c.Env = append(os.Environ(), "HENCH_APP="+name)
	if c.Run() != nil {
		return errors.New("there's no app called " + name + " on this computer")
	}
	for range 40 {
		time.Sleep(200 * time.Millisecond)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		for _, w := range openWindows() {
			if !before[w.h] {
				time.Sleep(400 * time.Millisecond)
				w.focus()
				return nil
			}
		}
	}
	return errors.New("it started, but no window showed up yet")
}

// ---- controls ----

func (h *hands) root(at string) (wnd, com, error) {
	w, err := windowNamed(at)
	if err != nil {
		return w, nil, err
	}
	if err := h.start(); err != nil {
		return w, nil, err
	}
	if h.busy != 0 && h.busy == w.pid {
		return w, nil, errors.New("that app is showing a box that blocks this. Use see, then key or click")
	}
	var el com
	if call(h.auto, 6, w.h, uintptr(unsafe.Pointer(&el))) != nil || el == nil {
		return w, nil, errors.New("that window doesn't show its controls. Use see, then click")
	}
	return w, el, nil
}

type hit struct {
	control
	el   com
	rank int
}

func (h *hands) scan(root com, q string) (hits []hit) {
	var list com
	if call(root, 8, 7, uintptr(unsafe.Pointer(h.view)), uintptr(unsafe.Pointer(h.cache)), uintptr(unsafe.Pointer(&list))) != nil || list == nil {
		return nil
	}
	defer drop(list)
	q = strings.ToLower(strings.TrimSpace(q))
	last := ""
	for i := range min(intOf(list, 3), 4000) {
		var el com
		if call(list, 4, uintptr(i), uintptr(unsafe.Pointer(&el))) != nil || el == nil {
			continue
		}
		keep := false
		role, name := kindOf(intOf(el, 53)), strings.TrimSpace(strOf(el, 55))
		r := rectOf(el, 75)
		if intOf(el, 70) == 0 && r.right > r.left && r.bottom > r.top {
			v, _ := cached(el, 30045)
			if intOf(el, 67) != 0 {
				v = ""
			}
			does := false
			for _, p := range []int{30028, 30031, 30036, 30041, 30043} {
				if _, n := cached(el, p); n != 0 {
					does = true
				}
			}
			entry := slices.Contains([]string{"edit", "document", "combobox", "checkbox", "radio", "slider", "spinner"}, role)
			noise := slices.Contains([]string{"pane", "window", "titlebar", "scrollbar", "thumb", "separator"}, role)
			if q == "" {
				keep = role != "titlebar" && (name != "" && (does || !noise) || does && v != "" || entry) && !(role == "text" && name == last)
			} else {
				keep = strings.Contains(strings.ToLower(name), q) || strings.Contains(strings.ToLower(v), q) || role == q
			}
			if keep {
				c := hit{control: control{Role: role, Name: name, Value: v}, el: el}
				if _, n := cached(el, 30041); n != 0 {
					_, on := cached(el, 30086)
					c.State += map[int32]string{0: " off", 1: " on"}[on]
				}
				if _, n := cached(el, 30079); n != 0 {
					c.State += " selected"
				}
				if intOf(el, 60) == 0 {
					c.State += " disabled"
				}
				if intOf(el, 58) != 0 {
					c.State += " focused"
				}
				if !strings.EqualFold(name, q) {
					c.rank = 2
				}
				if !does {
					c.rank++
				}
				hits = append(hits, c)
				last = name
			}
		}
		if !keep {
			drop(el)
		}
	}
	if q != "" {
		slices.SortStableFunc(hits, func(a, b hit) int { return a.rank - b.rank })
	}
	return hits
}

func (h *hands) find(a Act) (Seen, error) {
	w, root, err := h.root(a.At)
	if err != nil {
		return Seen{}, err
	}
	defer drop(root)
	hits := h.scan(root, a.Text)
	if len(h.ids) > 2000 {
		for _, el := range h.ids {
			drop(el)
		}
		clear(h.ids)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "In %s:\n", w)
	for i, c := range hits {
		if i == 80 {
			fmt.Fprintf(&sb, "and %d more, search with text\n", len(hits)-i)
		}
		if i >= 80 {
			drop(c.el)
			continue
		}
		h.next++
		c.ID = fmt.Sprintf("e%d", h.next)
		h.ids[c.ID] = c.el
		sb.WriteString(c.String() + "\n")
	}
	if len(hits) == 0 {
		sb.WriteString("no controls" + map[bool]string{true: " like that", false: ""}[a.Text != ""] + ". Use see for what isn't a control\n")
	}
	var other []string
	for _, o := range openWindows() {
		if o.h != w.h && len(other) < 12 {
			other = append(other, o.String())
		}
	}
	if len(other) > 0 && a.Text == "" {
		sb.WriteString("Also open: " + strings.Join(other, "; "))
	}
	return Seen{Text: strings.TrimSpace(sb.String())}, nil
}

// control finds one by the id find gave it, or by its name in the front window.
// shownWindows is every window there is right now but the bot's own, also the ones without a title, like menus.
func shownWindows() string {
	found.Lock()
	defer found.Unlock()
	found.hs = nil
	pEnumWindows.Call(found.cb, 0)
	var s strings.Builder
	for _, h := range found.hs {
		var pid uint32
		pWindowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if v, _, _ := pVisible.Call(h); v != 0 && pid != uint32(os.Getpid()) {
			fmt.Fprintf(&s, "%x ", h)
		}
	}
	return s.String()
}

func (h *hands) control(id string) (com, error) {
	if el := h.ids[strings.ToLower(id)]; el != nil {
		var pid int32
		if call(el, 20, uintptr(unsafe.Pointer(&pid))) != nil {
			return nil, errors.New(id + " is gone. Use find again")
		}
		return el, nil
	}
	if id == "" {
		return nil, errors.New("at is missing: the id of a control, from find")
	}
	if len(id) < 7 && id[0] == 'e' && strings.Trim(id[1:], "0123456789") == "" {
		return nil, errors.New("there's no " + id + ". Use find first")
	}
	_, root, err := h.root("")
	if err != nil {
		return nil, err
	}
	defer drop(root)
	var el com
	for _, c := range h.scan(root, id) {
		if el == nil && (strings.EqualFold(c.Name, id) || c.rank < 3) {
			el = c.el
			h.next++
			h.ids[fmt.Sprintf("e%d", h.next)] = el
		} else {
			drop(c.el)
		}
	}
	if el == nil {
		return nil, errors.New("no control called " + id)
	}
	return el, nil
}

// what says which control and window a step is about, before it happens.
func (h *hands) what(a Act) (Seen, error) {
	if err := h.start(); err != nil {
		return Seen{}, err
	}
	var el com
	w := front()
	switch a.Text {
	case "press", "set":
		e, err := h.control(a.At)
		if err != nil {
			return Seen{}, err
		}
		el = e
		call(el, 1) // so the drop below leaves the id alone
		w = h.windowOf(el, w)
	case "close":
		w, _ = windowNamed(a.At)
	case "type", "key":
		if h.busy == 0 || h.busy != w.pid {
			call(h.auto, 8, uintptr(unsafe.Pointer(&el)))
		}
	default:
		x, y, err := h.at(a.X, a.Y)
		if err != nil {
			return Seen{}, err
		}
		p := uintptr(uint32(x)) | uintptr(uint32(y))<<32
		under, _, _ := pWindowAt.Call(p)
		top, _, _ := pAncestor.Call(under, 2)
		w = windowOf(top)
		if h.busy == 0 || h.busy != w.pid {
			call(h.auto, 7, p, uintptr(unsafe.Pointer(&el)))
		}
	}
	defer drop(el)
	s := Seen{App: w.app, Window: w.title, Own: w.own()}
	if el != nil {
		s.Role, s.Name, s.Secret = kindOf(intOf(el, 21)), strOf(el, 23), intOf(el, 35) != 0
	}
	if !s.Own {
		s.PID = int(w.pid)
	}
	if el != nil && webBrowsers.MatchString(w.app) && (a.Text == "set" || a.Text == "type") {
		s.Site = h.pages(el)
	}
	if w.admin {
		return s, errors.New("that app runs as administrator, so Windows doesn't let anything click in it. Close it and open it normally")
	}
	return s, nil
}

// pages walks up from a control through every page it's in and gives their addresses, which the browser fills in and a page can't.
// The whole way up, or nothing.
func (h *hands) pages(el com) (urls []string) {
	var walk com
	if call(h.auto, 16, uintptr(unsafe.Pointer(&walk))) != nil {
		return nil
	}
	defer drop(walk)
	call(el, 1)
	for range 500 {
		if kindOf(intOf(el, 21)) == "document" {
			u := ""
			if p := canSet.of(el); p != nil {
				u = strOf(p, 4)
				drop(p)
			}
			urls = append(urls, u) // an empty one counts too: then it isn't certain
		}
		var up com
		err := call(walk, 3, uintptr(unsafe.Pointer(el)), uintptr(unsafe.Pointer(&up)))
		drop(el)
		if err != nil {
			return nil
		}
		if up == nil {
			return urls
		}
		el = up
	}
	drop(el)
	return nil
}

// windowOf walks up from a control to the window it's in.
func (h *hands) windowOf(el com, other wnd) wnd {
	var walk com
	if call(h.auto, 14, uintptr(unsafe.Pointer(&walk))) != nil {
		return other
	}
	defer drop(walk)
	call(el, 1)
	for range 60 {
		var n uintptr
		call(el, 36, uintptr(unsafe.Pointer(&n)))
		if n != 0 {
			drop(el)
			top, _, _ := pAncestor.Call(n, 2)
			return windowOf(top)
		}
		var up com
		err := call(walk, 3, uintptr(unsafe.Pointer(el)), uintptr(unsafe.Pointer(&up)))
		drop(el)
		if err != nil || up == nil {
			return other
		}
		el = up
	}
	drop(el)
	return other
}

func (h *hands) press(el com) error {
	call(el, 3)
	if p := canInvoke.of(el); p != nil {
		// A button that opens a dialog doesn't return until it's closed, so don't wait for that.
		done, pid := make(chan error, 1), uint32(intOf(el, 20))
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
			defer windows.CoUninitialize()
			err := call(p, 3)
			drop(p)
			done <- err
		}()
		select {
		case err := <-done:
			return err
		case <-time.After(1500 * time.Millisecond):
			h.busy = pid
			go func() {
				<-done
				screenJobs() <- func(h *hands) {
					if h.busy == pid {
						h.busy = 0
					}
				}
			}()
			return nil
		}
	}
	if p := canToggle.of(el); p != nil {
		defer drop(p)
		return call(p, 3)
	}
	if p := canSelect.of(el); p != nil {
		defer drop(p)
		return call(p, 3)
	}
	if p := canExpand.of(el); p != nil {
		defer drop(p)
		if intOf(p, 5) == 1 {
			return call(p, 4)
		}
		return call(p, 3)
	}
	r := rectOf(el, 43)
	if r.right <= r.left {
		return errors.New("that control isn't on the screen")
	}
	moveTo((r.left+r.right)/2, (r.top+r.bottom)/2)
	mouse(2, 0, 0, 0)
	time.Sleep(40 * time.Millisecond)
	mouse(4, 0, 0, 0)
	return nil
}

func (h *hands) set(ctx context.Context, el com, s string) error {
	if p := canSet.of(el); p != nil {
		u := utf16.Encode([]rune(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")))
		u = append(u, 0)
		b, _, _ := pSysAlloc.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
		err := call(p, 3, b)
		pSysFree.Call(b)
		drop(p)
		if err == nil {
			return nil
		}
	}
	if err := call(el, 3); err != nil {
		return errors.New("that control can't be filled in. Click it, then type")
	}
	time.Sleep(60 * time.Millisecond)
	if err := press(ctx, []string{"ctrl", "a"}, 0); err != nil {
		return err
	}
	return typeText(ctx, s)
}

func read(el com) string {
	if intOf(el, 35) != 0 {
		return "a password box"
	}
	s := kindOf(intOf(el, 21)) + " " + strOf(el, 23)
	if p := canRead.of(el); p != nil {
		var r com
		if call(p, 7, uintptr(unsafe.Pointer(&r))) == nil && r != nil {
			var t unsafe.Pointer
			if call(r, 12, 6000, uintptr(unsafe.Pointer(&t))) == nil {
				s += "\n" + bstr(t)
			}
			drop(r)
		}
		drop(p)
	} else if p := canSet.of(el); p != nil {
		s += "\n" + strOf(p, 4)
		drop(p)
	}
	return strings.TrimSpace(s)
}

// ---- a picture ----

const pictureSide = 1280

type bitmapHead struct {
	size          uint32
	w, h          int32
	planes, bits  uint16
	comp, img     uint32
	px, py        int32
	used, matters uint32
}

// canvas is a picture GDI can draw on and Go can read.
func canvas(w, h int32) (dc uintptr, px []byte, free func()) {
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	dc, _, _ = pMemDC.Call(screen)
	head := bitmapHead{size: 40, w: w, h: -h, planes: 1, bits: 32}
	var at unsafe.Pointer
	bmp, _, _ := pDIB.Call(screen, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&at)), 0, 0)
	if dc == 0 || bmp == 0 || at == nil {
		return 0, nil, func() {}
	}
	old, _, _ := pSelect.Call(dc, bmp)
	return dc, unsafe.Slice((*byte)(at), int(w)*int(h)*4), func() { pSelect.Call(dc, old); pDeleteObj.Call(bmp); pDeleteDC.Call(dc) }
}

func (h *hands) see(a Act) (Seen, error) {
	w, err := windowNamed(a.At)
	if err != nil {
		return Seen{}, err
	}
	m, _, _ := pMonitorOf.Call(w.h, 1)
	info := struct {
		size       uint32
		full, work rect
		flags      uint32
	}{size: 40}
	pMonitorInfo.Call(m, uintptr(unsafe.Pointer(&info)))
	r := info.full
	if a.At != "" {
		w.focus()
		time.Sleep(200 * time.Millisecond)
		var f rect
		if n, _, _ := pDwmGet.Call(w.h, 9, uintptr(unsafe.Pointer(&f)), 16); n == 0 && f.right-f.left > 40 && f.bottom-f.top > 40 {
			r = rect{max(f.left, r.left), max(f.top, r.top), min(f.right, r.right), min(f.bottom, r.bottom)}
		}
	}
	bw, bh := r.right-r.left, r.bottom-r.top
	if bw < 1 || bh < 1 {
		return Seen{}, errors.New("there's nothing to take a picture of")
	}
	hideSign()
	k := max(1, float64(max(bw, bh))/pictureSide)
	pw, ph := int32(math.Round(float64(bw)/k)), int32(math.Round(float64(bh)/k))
	dc, px, free := canvas(pw, ph)
	defer free()
	if dc == 0 {
		return Seen{}, errors.New("Windows gave no picture")
	}
	screen, _, _ := pGetDC.Call(0)
	pStretchMode.Call(dc, 4)
	ok, _, _ := pStretch.Call(dc, 0, 0, uintptr(pw), uintptr(ph), screen, uintptr(r.left), uintptr(r.top), uintptr(bw), uintptr(bh), 0x40CC0020)
	pReleaseDC.Call(0, screen)
	if ok == 0 {
		return Seen{}, errors.New("Windows gave no picture. The screen may be locked")
	}
	pic, err := encode(px, pw, ph, 72)
	if err != nil {
		return Seen{}, err
	}
	h.left, h.top, h.scale = r.left, r.top, float64(bw)/float64(pw)
	return Seen{Text: fmt.Sprintf("Picture %dx%d. In front: %s", pw, ph, front()), Pic: pic}, nil
}

func encode(px []byte, w, h int32, quality int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i < len(px); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = px[i+2], px[i+1], px[i], 255
	}
	var out bytes.Buffer
	err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality})
	return out.Bytes(), err
}

// usedApp is the app a step was in, so someone can watch it. Not always the one in front: controls can be pressed behind it.
func (h *hands) usedApp(a Act) int {
	w := front()
	switch a.Do {
	case "idle", "bye":
		return 0
	case "find", "see":
		w, _ = windowNamed(a.At)
	case "press", "set", "read":
		if el := h.ids[strings.ToLower(a.At)]; el != nil {
			w = h.windowOf(el, w)
		}
	}
	if w.own() || w.title == "Program Manager" {
		return 0
	}
	return int(w.pid)
}

// peek is for someone watching along: only the window of the app the bot is in, never the screen around it.
func peek(ctx context.Context, a Act) (Seen, error) {
	type res struct {
		s   Seen
		err error
	}
	out := make(chan res, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread goes with this, and so does what the next line did to it
		pAware.Call(^uintptr(3))
		s, err := peekAt(a.PID, max(a.X, 1000))
		out <- res{s, err}
	}()
	select {
	case r := <-out:
		return r.s, r.err
	case <-ctx.Done():
		return Seen{}, ctx.Err()
	}
}

func peekAt(pid, side int) (Seen, error) {
	ws := openWindows()
	wins := shownWindows()
	for _, w := range ws {
		hung, _, _ := pHung.Call(w.h)
		small, _, _ := pIsIconic.Call(w.h)
		if int(w.pid) != pid || w.own() || hung != 0 || small != 0 {
			continue
		}
		var all, f rect // Windows counts an invisible edge to the window, f is what one sees
		pWindowRect.Call(w.h, uintptr(unsafe.Pointer(&all)))
		if n, _, _ := pDwmGet.Call(w.h, 9, uintptr(unsafe.Pointer(&f)), 16); n != 0 {
			f = all
		}
		aw, ah, bw, bh := all.right-all.left, all.bottom-all.top, f.right-f.left, f.bottom-f.top
		if bw < 40 || bh < 40 || aw < bw || ah < bh {
			continue
		}
		full, _, freeFull := canvas(aw, ah)
		defer freeFull()
		k := max(1, float64(max(bw, bh))/float64(side))
		pw, ph := int32(math.Round(float64(bw)/k)), int32(math.Round(float64(bh)/k))
		dc, px, free := canvas(pw, ph)
		defer free()
		if full == 0 || dc == 0 {
			return Seen{}, errors.New("Windows gave no picture")
		}
		if ok, _, _ := pPrint.Call(w.h, full, 2); ok == 0 {
			return Seen{}, errors.New("Windows gave no picture")
		}
		pStretchMode.Call(dc, 4)
		pStretch.Call(dc, 0, 0, uintptr(pw), uintptr(ph), full, uintptr(f.left-all.left), uintptr(f.top-all.top), uintptr(bw), uintptr(bh), 0xCC0020)
		pic, err := encode(px, pw, ph, 60)
		var p [2]int32
		pCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		return Seen{Pic: pic, Wins: wins, PX: float64(p[0]-f.left) / float64(bw), PY: float64(p[1]-f.top) / float64(bh)}, err
	}
	return Seen{}, nil
}

// at turns a spot in the last picture into one on the screen.
func (h *hands) at(x, y int) (int32, int32, error) {
	if h.scale == 0 {
		return 0, 0, errors.New("x and y are places in a picture, so use see first")
	}
	return h.left + int32(math.Round(float64(x)*h.scale)), h.top + int32(math.Round(float64(y)*h.scale)), nil
}

// ---- mouse and keyboard ----

type input struct {
	kind uint32
	_    uint32
	a, b uint32 // mouse: x, y. key: code and scan, flags
	c, d uint32 // mouse: wheel, flags. key: time
	e    uint32
	_    uint32
	_    uintptr
}

func send(in ...input) error {
	if n, _, _ := pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0])); int(n) != len(in) {
		return errors.New("Windows blocked that. The app may run as administrator, or the screen is locked")
	}
	return nil
}

func mouse(flags, wheel uint32, x, y int32) {
	send(input{kind: 0, a: uint32(x), b: uint32(y), c: wheel, d: flags})
}

func moveTo(x, y int32) {
	m := func(i uintptr) int32 { v, _, _ := pMetric.Call(i); return int32(v) }
	left, top, w, h := m(76), m(77), m(78), m(79)
	if w > 1 && h > 1 { // games only notice a real move
		mouse(0xC001, 0, int32(int64(x-left)*65535/int64(w-1)), int32(int64(y-top)*65535/int64(h-1)))
	}
	pSetCursor.Call(uintptr(x), uintptr(y))
}

func glide(ctx context.Context, who string, x, y int32) {
	var p [2]int32
	pCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	secs, at := trip(who, p[0], p[1], x, y)
	n := int(secs * 100)
	for i := 1; i < n && ctx.Err() == nil; i++ {
		moveTo(at(float64(i) / float64(n)))
		time.Sleep(10 * time.Millisecond)
	}
	moveTo(x, y)
}

func typeText(ctx context.Context, s string) error {
	wait := pace(utf8.RuneCountInString(s))
	for _, c := range strings.ReplaceAll(s, "\r\n", "\n") {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if c == '\n' || c == '\t' {
			if err := press(ctx, []string{map[rune]string{'\n': "enter", '\t': "tab"}[c]}, 0); err != nil {
				return err
			}
			continue
		}
		var in []input
		for _, u := range utf16.Encode([]rune{c}) {
			in = append(in, input{kind: 1, a: uint32(u) << 16, b: 4}, input{kind: 1, a: uint32(u) << 16, b: 6})
		}
		if err := send(in...); err != nil {
			return err
		}
		time.Sleep(wait)
	}
	return nil
}

var vks = map[string]uint32{"ctrl": 0x11, "shift": 0x10, "alt": 0x12, "cmd": 0x5B, "enter": 0x0D, "tab": 9, "escape": 0x1B, "space": 0x20, "backspace": 8, "delete": 0x2E, "insert": 0x2D, "home": 0x24, "end": 0x23, "pageup": 0x21, "pagedown": 0x22,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28, "capslock": 0x14, "printscreen": 0x2C, ";": 0xBA, "=": 0xBB, "comma": 0xBC, "-": 0xBD, ".": 0xBE, "/": 0xBF, "`": 0xC0, "[": 0xDB, "\\": 0xDC, "]": 0xDD, "'": 0xDE}

func vkOf(k string) uint32 {
	if v := vks[k]; v != 0 {
		return v
	}
	if len(k) == 1 && (k[0] >= 'a' && k[0] <= 'z' || k[0] >= '0' && k[0] <= '9') {
		return uint32(strings.ToUpper(k)[0])
	}
	var n uint32
	if _, err := fmt.Sscanf(k, "f%d", &n); err == nil && n >= 1 && n <= 24 {
		return 0x6F + n
	}
	return 0
}

// press holds keys down together, for secs if asked. Games want the scan code too.
var botEsc atomic.Int64 // until when an Esc is the bot's own, in milliseconds

// escaped waits until someone there presses Esc twice. It only ever looks at that one key: a keyboard hook would see all of them.
func escaped(ctx context.Context) (Seen, error) {
	const quick = 600 * time.Millisecond
	var last time.Time
	was := true // held down since before doesn't count
	for t := time.NewTicker(15 * time.Millisecond); ; {
		select {
		case <-ctx.Done():
			t.Stop()
			return Seen{}, ctx.Err()
		case <-t.C:
		}
		v, _, _ := pKeyDown.Call(0x1B)
		down := v&0x8001 != 0 // down now, or tapped since the last look
		if down && !was && time.Now().UnixMilli() > botEsc.Load()+300 {
			if time.Since(last) < quick {
				t.Stop()
				return Seen{Text: "esc"}, nil
			}
			last = time.Now()
		}
		was = down
	}
}

func press(ctx context.Context, ks []string, secs float64) error {
	var down []input
	for _, k := range ks {
		v := vkOf(k)
		if v == 0 {
			return errors.New("there's no key called " + k)
		}
		scan, _, _ := pMapKey.Call(uintptr(v), 0)
		flags := uint32(0)
		if v >= 0x21 && v <= 0x2E || v == 0x5B {
			flags = 1
		}
		if v == 0x1B {
			botEsc.Store(time.Now().Add(time.Duration(min(max(secs, 0), 20) * float64(time.Second))).UnixMilli())
		}
		down = append(down, input{kind: 1, a: v | uint32(scan)<<16, b: flags})
	}
	for i, k := range down {
		if err := send(k); err != nil {
			return err
		}
		defer func() { k := down[i]; k.b |= 2; send(k) }() // always let go, in the opposite order
	}
	hold := time.Duration(min(max(secs, .03), 20) * float64(time.Second))
	select {
	case <-time.After(hold):
	case <-ctx.Done():
	}
	return nil
}

// ---- the bot next to the pointer ----

// It follows the mouse on its own bit of hill, whoever moves it. Clicks go through it and pictures leave it out.
var stand = struct {
	sync.Once
	ch  chan func(*figure)
	bad bool // this Windows can't leave it out of pictures, so it steps aside
}{ch: make(chan func(*figure), 16)}

type figure struct {
	Sign
	h         uintptr
	raw       []byte
	strip     *image.NRGBA
	name, txt uintptr // fonts, made for dpi
	dpi       uint32
	x, y      float64 // the spot it stands by, on its way to the mouse at tx, ty
	tx, ty    float64
	tick      int
	last      int // the cell on show
	on        bool
	seen      time.Time // the last step
	calm      bool      // the user doesn't want things to move
}

func onStand(f func(*figure)) {
	stand.Do(func() { go standThread() })
	select {
	case stand.ch <- f:
	default: // never hold up the work for this
	}
}

func hideSign() {
	if stand.Do(func() { go standThread() }); !stand.bad {
		return
	}
	done := make(chan bool, 1)
	onStand(func(f *figure) { pShowWindow.Call(f.h, 0); f.on = false; done <- true })
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

func showSign(a Act) {
	if a.Who == "" {
		return
	}
	onStand(func(f *figure) {
		if !bytes.Equal(a.Stand, f.raw) {
			f.raw, f.strip = a.Stand, nil
			if m, err := png.Decode(bytes.NewReader(a.Stand)); err == nil && m.Bounds().Dx() == cellW*cellCount && m.Bounds().Dy() == cellH {
				f.strip = image.NewNRGBA(m.Bounds())
				draw.Draw(f.strip, m.Bounds(), m, image.Point{}, draw.Src)
			}
		}
		f.Sign, f.tick, f.seen = a.Sign, 0, time.Now()
		f.follow()
		var moves int32
		pSysInfo.Call(0x1042, 0, uintptr(unsafe.Pointer(&moves)), 0)
		if f.calm = moves == 0; !f.on || f.calm {
			f.x, f.y = f.tx, f.ty
		}
		f.on = true
		f.draw()
	})
}

// follow looks where the mouse is now.
func (f *figure) follow() {
	var p point
	if ok, _, _ := pCursor.Call(uintptr(unsafe.Pointer(&p))); ok != 0 { // it fails on the lock screen
		f.tx, f.ty = float64(p.x), float64(p.y)
	}
}

func standThread() {
	runtime.LockOSThread()
	pAware.Call(^uintptr(3))
	for _, n := range []string{"ui/name.ttf", "ui/sans.ttf"} {
		if b, err := ui.ReadFile(n); err == nil {
			var many uint32
			pAddFont.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, uintptr(unsafe.Pointer(&many)))
		}
	}
	inst, _, _ := pModule.Call(0)
	name, _ := windows.UTF16PtrFromString("HenchStand")
	c := wndClass{proc: windows.NewCallback(func(h, m, w, l uintptr) uintptr { r, _, _ := pDefProc.Call(h, m, w, l); return r }), instance: inst, name: name}
	c.size = uint32(unsafe.Sizeof(c))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&c)))
	f := &figure{}
	f.h, _, _ = pCreateWindow.Call(0x80000|0x20|0x8|0x80|0x08000000, uintptr(unsafe.Pointer(name)), 0, 0x80000000, 0, 0, 1, 1, 0, 0, inst, 0)
	if os.Getenv("HENCH_SHOT") == "" { // the test wants to see it
		ok, _, _ := pAffinity.Call(f.h, 0x11) // stays out of pictures, on Windows 10 2004 and up
		stand.bad = ok == 0
	}
	last := time.Now()
	for {
		wait := 100 * time.Millisecond
		if f.on {
			wait = 16 * time.Millisecond
		}
		select {
		case do := <-stand.ch:
			do(f)
		case <-time.After(wait):
		}
		if f.on {
			gone := 25 * time.Second // it thinks between steps, and stays for that
			if f.Who != "" && f.From == 26 {
				gone = 2 * time.Second
			}
			if time.Since(f.seen) > gone {
				f.on = false
				pShowWindow.Call(f.h, 0)
			} else {
				f.follow()
				d := math.Hypot(f.tx-f.x, f.ty-f.y)
				if step := math.Max(14, d*.22); d > step && !f.calm {
					f.x, f.y = f.x+(f.tx-f.x)/d*step, f.y+(f.ty-f.y)/d*step
				} else {
					f.x, f.y = f.tx, f.ty
				}
				beat := time.Since(last) > 105*time.Millisecond && !f.calm
				if beat {
					f.tick++
					last = time.Now()
				}
				if c := f.cell(); c != f.last || d > 0 {
					f.last = c
					f.draw()
				}
			}
		}
		var m winMsg
		for {
			if r, _, _ := pPeek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
				break
			}
			pDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

// cell is the picture of the strip to show now.
func (f *figure) cell() int {
	switch {
	case f.x != f.tx || f.y != f.ty:
		return 24 + f.tick/2%2 // walking
	case f.Once && f.tick > f.To-f.From, f.To < f.From, f.From == 2:
		return 2 + f.tick/9%2
	}
	return f.From + f.tick%(f.To-f.From+1)
}

func (f *figure) draw() {
	at := point{int32(f.tx), int32(f.ty)}
	m, _, _ := pMonitorAt.Call(uintptr(uint32(at.x))|uintptr(uint32(at.y))<<32, 2)
	info := struct {
		size       uint32
		full, work rect
		flags      uint32
	}{size: 40}
	pMonitorInfo.Call(m, uintptr(unsafe.Pointer(&info)))
	var dpi, same uint32
	if pMonitorDpi.Find() != nil {
		dpi = 96
	} else if pMonitorDpi.Call(m, 0, uintptr(unsafe.Pointer(&dpi)), uintptr(unsafe.Pointer(&same))); dpi == 0 {
		dpi = 96
	}
	u := float64(dpi) / 96
	px := func(v float64) int32 { return int32(math.Round(v * u)) }
	if f.dpi != dpi {
		pDeleteObj.Call(f.name)
		pDeleteObj.Call(f.txt)
		f.dpi = dpi
		f.name, _, _ = pFont.Call(uintptr(-px(12)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 4, 0, u16("HenchName"))
		f.txt, _, _ = pFont.Call(uintptr(-px(12)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 4, 0, u16("HenchRead"))
	}
	k := int32(math.Round(standK * u))
	who, say := inked(clip(oneLine(f.Who), 24), f.name), inked(clip(oneLine(f.Say), 48), f.txt)
	bodyW, bodyH := int32(cellW)*k, int32(cellH)*k
	if f.strip == nil {
		bodyW, bodyH = 0, px(28)
	}
	boxW, boxH := who.w+px(18), px(24)
	if say.w > 0 {
		boxW += px(6) + say.w
	}
	// the bot and its box go right of and below the pointer, or to the other side where the screen ends
	w, h := bodyW+px(4)+boxW, bodyH
	left := at.x+px(14)+w > info.full.right
	above := at.y+px(16)+h > info.full.bottom
	bx, by := px(14), px(16)
	if left {
		bx = -px(4) - w
	}
	if above {
		by = -px(4) - h
	}
	ox, oy := bx, by // the window's corner, seen from the mouse
	full := point{w, h}
	dc, pix, free := canvas(full.x, full.y)
	defer free()
	if dc == 0 {
		return
	}
	p := paper{pix, full.x, full.y}
	bx, by = 0, 0
	body, box := bx, bx+bodyW+px(4)
	if left {
		body, box = bx+boxW+px(4), bx
	}
	if f.strip != nil {
		p.stamp(f.strip, f.cell(), 0, cellW, body, by, k)
	}
	tile, ring, ink := [3]byte{0x26, 0x28, 0x2c}, [3]byte{0x3d, 0x40, 0x47}, [3]byte{0xf1, 0xf1, 0xef}
	if f.Light {
		tile, ring, ink = [3]byte{255, 255, 255}, [3]byte{0xd9, 0xdc, 0xe0}, [3]byte{0x1c, 0x1e, 0x22}
	}
	soft := ink
	for i := range soft {
		soft[i] = byte((int(ink[i])*3 + int(tile[i])) / 4)
	}
	top := by + max(0, bodyH-px(10)-boxH)/2 + px(4)
	p.round(box, top, boxW, boxH, px(9), ring)
	p.round(box+1, top+1, boxW-2, boxH-2, px(9)-1, tile)
	p.write(who, box+px(9), top+(boxH-who.h)/2, ink)
	p.write(say, box+px(15)+who.w, top+(boxH-say.h)/2, soft)
	if f.strip != nil {
		for x := px(9); x+k <= boxW-px(9); x += cellW * k {
			p.stamp(f.strip, 1, cellH-4, min(cellW, (boxW-px(9)-x)/k), box+x, top-3*k+1, k)
		}
	}
	hop := 0.0
	if f.x != f.tx || f.y != f.ty {
		hop = float64(f.tick%2) * 2 * u
	}
	to, zero, blend := point{int32(f.x) + ox, int32(f.y-hop) + oy}, point{}, uint32(0x01ff0000)
	pLayered.Call(f.h, 0, uintptr(unsafe.Pointer(&to)), uintptr(unsafe.Pointer(&full)), dc, uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	pShowWindow.Call(f.h, 4)
	pSetPos.Call(f.h, ^uintptr(0), 0, 0, 0, 0, 0x13) // on top of everything
}

// lettering is written text: how much of each pixel the ink covers.
type lettering struct {
	a    []byte
	w, h int32
}

func inked(s string, font uintptr) lettering {
	if s == "" {
		return lettering{}
	}
	text, _ := windows.UTF16FromString(s)
	dc, _, free := canvas(1, 1)
	old, _, _ := pSelect.Call(dc, font)
	var r rect
	pDrawText.Call(dc, uintptr(unsafe.Pointer(&text[0])), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0xC20) // measure, one line, & is just &
	pSelect.Call(dc, old)
	free()
	l := lettering{w: r.right + 1, h: r.bottom}
	dc, pix, free := canvas(l.w, l.h)
	defer free()
	if dc == 0 {
		return lettering{}
	}
	old, _, _ = pSelect.Call(dc, font)
	pTextColor.Call(dc, 0xffffff)
	pBkMode.Call(dc, 1)
	pDrawText.Call(dc, uintptr(unsafe.Pointer(&text[0])), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x820)
	pSelect.Call(dc, old)
	l.a = make([]byte, len(pix)/4)
	for i := range l.a {
		l.a[i] = pix[i*4+1]
	}
	return l
}

// paper is a see-through picture, blue first and already multiplied, the way Windows wants it.
type paper struct {
	pix  []byte
	w, h int32
}

func (p paper) dot(x, y int32, c [3]byte, a float64) {
	if x < 0 || y < 0 || x >= p.w || y >= p.h || a <= 0 {
		return
	}
	o := (int(y)*int(p.w) + int(x)) * 4
	for i, v := range [4]float64{float64(c[2]), float64(c[1]), float64(c[0]), 255} {
		p.pix[o+i] = byte(v*a + float64(p.pix[o+i])*(1-a) + .5)
	}
}

func (p paper) round(x, y, w, h, r int32, c [3]byte) {
	r = min(r, w/2, h/2)
	for j := range h {
		for i := range w {
			dx := math.Max(0, math.Max(float64(r-i)-.5, float64(i+r-w)+.5))
			dy := math.Max(0, math.Max(float64(r-j)-.5, float64(j+r-h)+.5))
			p.dot(x+i, y+j, c, math.Min(1, math.Max(0, float64(r)-math.Hypot(dx, dy)+.5)))
		}
	}
}

func (p paper) write(l lettering, x, y int32, c [3]byte) {
	for i, a := range l.a {
		p.dot(x+int32(i)%l.w, y+int32(i)/l.w, c, float64(a)/255)
	}
}

// stamp puts a cell of the strip down, k times as big. top leaves off its upper rows.
func (p paper) stamp(m *image.NRGBA, cell int, top, wide, x, y, k int32) {
	for j := range (cellH - top) * k {
		for i := range wide * k {
			if c := m.NRGBAAt(cell*cellW+int(i/k), int(top+j/k)); c.A > 0 {
				p.dot(x+i, y+j, [3]byte{c.R, c.G, c.B}, 1)
			}
		}
	}
}
