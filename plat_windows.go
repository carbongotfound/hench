//go:build windows

package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ---- secrets, locked to this Windows account ----

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func seal(s string) string {
	if s == "" {
		return ""
	}
	var out windows.DataBlob
	if windows.CryptProtectData(blob([]byte(s)), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out) != nil {
		return ""
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return "d:" + base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, out.Size))
}

func unseal(s string) string {
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, "d:"))
	if err != nil || len(b) == 0 {
		return ""
	}
	var out windows.DataBlob
	if windows.CryptUnprotectData(blob(b), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out) != nil {
		return ""
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return string(unsafe.Slice(out.Data, out.Size))
}

// ---- processes ----

func quiet(c *exec.Cmd) {
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.HideWindow = true
	c.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}

// alone lets a program outlive this one. Windows already does.
func alone(*exec.Cmd) {}

func rawArgs(c *exec.Cmd, args string) {
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: "cmd.exe " + args}
}

func killTree(c *exec.Cmd) error {
	if c.Process == nil {
		return nil
	}
	k := exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(c.Process.Pid))
	quiet(k)
	if k.Run() != nil {
		return c.Process.Kill()
	}
	return nil
}

func shell(file, args string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var a *uint16
	if args != "" {
		a, _ = windows.UTF16PtrFromString(args)
	}
	return windows.ShellExecute(0, verb, f, a, nil, windows.SW_SHOWNORMAL)
}

func shellOpen(target string) error { return shell(target, "") }
func reveal(path string) error      { return shell("explorer.exe", `/select,"`+filepath.Clean(path)+`"`) }

// noteVersion keeps the number in Windows' list of installed apps right after an update.
func noteVersion() {
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\Hench`, registry.SET_VALUE|registry.QUERY_VALUE); err == nil {
		if was, _, _ := k.GetStringValue("DisplayVersion"); was != version {
			k.SetStringValue("DisplayVersion", version)
			shell32.NewProc("SHChangeNotify").Call(0x08000000, 0, 0, 0) // makes Windows drop the icon it remembers
		}
		k.Close()
	}
}

func setAutostart(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("Hench"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("Hench", `"`+exe+`" --hidden`)
}

// ---- this computer ----

func computerName() string { n, _ := os.Hostname(); return n }

func computerKind() string {
	var power struct {
		ac, battery, percent, flag byte
		life, full                 uint32
	}
	windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&power)))
	if power.battery == 128 || power.battery == 255 { // no battery, or unknown
		return "desktop"
	}
	return "laptop"
}

func detach() bool { return false }
func borrowPath()  {}
func keepAwake()   {}

// ---- tray icon ----

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClass = user32.NewProc("RegisterClassExW")
	pCreateWindow  = user32.NewProc("CreateWindowExW")
	pDefProc       = user32.NewProc("DefWindowProcW")
	pGetMessage    = user32.NewProc("GetMessageW")
	pTranslate     = user32.NewProc("TranslateMessage")
	pDispatch      = user32.NewProc("DispatchMessageW")
	pLoadImage     = user32.NewProc("LoadImageW")
	pPopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenu    = user32.NewProc("AppendMenuW")
	pTrackMenu     = user32.NewProc("TrackPopupMenu")
	pDestroyMenu   = user32.NewProc("DestroyMenu")
	pCursor        = user32.NewProc("GetCursorPos")
	pForeground    = user32.NewProc("SetForegroundWindow")
	pFindWindow    = user32.NewProc("FindWindowW")
	pShowWindow    = user32.NewProc("ShowWindow")
	pIsIconic      = user32.NewProc("IsIconic")
	pRegisterMsg   = user32.NewProc("RegisterWindowMessageW")
	pMessageBox    = user32.NewProc("MessageBoxW")
	pGetPlacement  = user32.NewProc("GetWindowPlacement")
	pSetPlacement  = user32.NewProc("SetWindowPlacement")
	pSetLong       = user32.NewProc("SetWindowLongPtrW")
	pGetLong       = user32.NewProc("GetWindowLongPtrW")
	pCallProc      = user32.NewProc("CallWindowProcW")
	pSetPos        = user32.NewProc("SetWindowPos")
	pPost          = user32.NewProc("PostMessageW")
	pRelease       = user32.NewProc("ReleaseCapture")
	pIsZoomed      = user32.NewProc("IsZoomed")
	pMetrics       = user32.NewProc("GetSystemMetricsForDpi")
	pDpi           = user32.NewProc("GetDpiForWindow")
	pNotify        = shell32.NewProc("Shell_NotifyIconW")
	pModule        = kernel32.NewProc("GetModuleHandleW")
	pDwmSet        = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wmTray     = 0x8001
	iconID     = 1
	nifMsg     = 1
	nifIcon    = 2
	nifTip     = 4
	nifInfo    = 0x10
	clickToast = 0x405
)

type trayData struct {
	size        uint32
	hwnd        uintptr
	id          uint32
	flags       uint32
	msg         uint32
	icon        uintptr
	tip         [128]uint16
	state, mask uint32
	info        [256]uint16
	ver         uint32
	title       [64]uint16
	infoFlags   uint32
	guid        windows.GUID
	balloon     uintptr
}

type wndClass struct {
	size, style        uint32
	proc               uintptr
	clsExtra, wndExtra int32
	instance, icon     uintptr
	cursor, background uintptr
	menu, name         *uint16
	iconSm             uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wp, lp  uintptr
	time    uint32
	x, y    int32
	private uint32
}

var tray struct {
	sync.Mutex
	hwnd, icon uintptr
	chat       string // where a click on the last notification goes
	told       bool
}

func put(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1:len(dst)-1], 0)
	}
	copy(dst, u)
}

func u16(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

func trayIcon(op uintptr, title, text string) {
	d := trayData{hwnd: tray.hwnd, id: 1, flags: nifMsg | nifIcon | nifTip, msg: wmTray, icon: tray.icon}
	d.size = uint32(unsafe.Sizeof(d))
	put(d.tip[:], "Hench")
	if text != "" {
		d.flags |= nifInfo
		put(d.title[:], title)
		put(d.info[:], text)
		if hub.windows("")+int(awayWindows.Load()) > 0 { // the open window makes its own, softer sound
			d.infoFlags = 0x10
		}
	}
	pNotify.Call(op, uintptr(unsafe.Pointer(&d)))
}

func toast(title, text, chat string) {
	tray.Lock()
	defer tray.Unlock()
	if tray.hwnd == 0 {
		return
	}
	tray.chat = chat
	trayIcon(1, title, text)
}

func desktop(hidden bool) {
	runtime.LockOSThread()
	inst, _, _ := pModule.Call(0)
	icon, _, _ := pLoadImage.Call(inst, iconID, 1, 0, 0, 0x40)
	created, _, _ := pRegisterMsg.Call(u16("TaskbarCreated"))
	proc := windows.NewCallback(func(h, m, w, l uintptr) uintptr {
		switch {
		case m == wmTray:
			switch l & 0xffff {
			case 0x202: // left click
				go showWindow("")
			case clickToast:
				tray.Lock()
				c := tray.chat
				tray.Unlock()
				go showWindow(c)
			case 0x205: // right click
				trayMenu(h)
			}
			return 0
		case m == created && created != 0: // Explorer restarted
			tray.Lock()
			trayIcon(0, "", "")
			tray.Unlock()
			return 0
		case m == 0x16 && w != 0: // Windows is shutting down
			S.flush()
			return 0
		}
		r, _, _ := pDefProc.Call(h, m, w, l)
		return r
	})
	name, _ := windows.UTF16PtrFromString("HenchTray")
	c := wndClass{proc: proc, instance: inst, name: name}
	c.size = uint32(unsafe.Sizeof(c))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&c)))
	h, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(name)), u16("Hench tray"), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	tray.Lock()
	tray.hwnd, tray.icon = h, icon
	trayIcon(0, "", "")
	tray.Unlock()
	if !hidden {
		go showWindow("")
	}
	var m winMsg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func trayMenu(h uintptr) {
	menu, _, _ := pPopupMenu.Call()
	pAppendMenu.Call(menu, 0, 1, u16("Open Hench"))
	pAppendMenu.Call(menu, 0, 2, u16("Quit"))
	var p struct{ x, y int32 }
	pCursor.Call(uintptr(unsafe.Pointer(&p)))
	pForeground.Call(h)
	pick, _, _ := pTrackMenu.Call(menu, 0x100|0x2, uintptr(p.x), uintptr(p.y), 0, h, 0)
	pDestroyMenu.Call(menu)
	switch pick {
	case 1:
		go showWindow("")
	case 2:
		go quit()
	}
}

func closeDesktop() {
	tray.Lock()
	trayIcon(2, "", "")
	tray.Unlock()
	win.Lock()
	if win.cmd != nil && win.cmd.Process != nil {
		win.cmd.Process.Kill()
	}
	win.Unlock()
}

func fatal(s string) { pMessageBox.Call(0, u16(s), u16("Hench"), 0x10) }

// ---- the window ----
//
// The window is its own process. Closing it gives all of its memory back while the bots keep working from the tray.

var win struct {
	sync.Mutex
	cmd *exec.Cmd
}

func showWindow(chat string) {
	win.Lock()
	defer win.Unlock()
	if win.cmd != nil {
		go goTo(chat)
		if h, _, _ := pFindWindow.Call(u16("webview"), u16("Hench")); h != 0 {
			if ic, _, _ := pIsIconic.Call(h); ic != 0 {
				pShowWindow.Call(h, 9)
			}
			pForeground.Call(h)
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	c := exec.Command(exe, "--window", appURL(chat))
	c.Env = append(os.Environ(),
		"WEBVIEW2_DEFAULT_BACKGROUND_COLOR=0xFF17181B",
		"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--renderer-process-limit=1 --autoplay-policy=no-user-gesture-required --disk-cache-size=2097152 --disable-background-networking --disable-component-update --disable-sync --js-flags=--max-old-space-size=128 --disable-features=Translate,msEdgeSidebarV2,BackForwardCache,MediaRouter")
	if c.Start() != nil {
		return
	}
	win.cmd = c
	began := time.Now()
	go func() {
		err := c.Wait()
		win.Lock()
		win.cmd = nil
		win.Unlock()
		if err != nil && time.Since(began) < 20*time.Second { // no WebView2 on this PC
			if shell("msedge.exe", "--app="+appURL(chat)) != nil {
				shellOpen(appURL(chat))
			}
			return
		}
		tray.Lock()
		first := !tray.told
		tray.told = true
		tray.Unlock()
		if first {
			toast("Still here", "Your bots keep working. Right-click the tray icon to quit.", "")
		}
	}()
}

type placement struct {
	length, flags, show      uint32
	minX, minY, maxX, maxY   int32
	left, top, right, bottom int32
}

func window(url string) {
	runtime.LockOSThread()
	dir := dataDir()
	w := webview.NewWithOptions(webview.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(dir, "window"),
		WindowOptions: webview.WindowOptions{Title: "Hench", Width: 1180, Height: 800, IconId: iconID, Center: true},
	})
	if w == nil {
		os.Exit(1)
	}
	defer w.Destroy()
	h := uintptr(w.Window())
	dark, bg, ink := uint32(1), uint32(0x000e0e0e), uint32(0x00b0b0b0)
	pDwmSet.Call(h, 20, uintptr(unsafe.Pointer(&dark)), 4)
	pDwmSet.Call(h, 35, uintptr(unsafe.Pointer(&bg)), 4) // title bar in the app's own colour, Windows 11
	pDwmSet.Call(h, 36, uintptr(unsafe.Pointer(&ink)), 4)
	w.SetSize(480, 420, webview.HintMin)
	file := filepath.Join(dir, "window.txt")
	var p placement
	readPlace(file, &p)
	if p.right-p.left > 300 && p.bottom-p.top > 300 {
		p.length = uint32(unsafe.Sizeof(p))
		if p.show == 2 {
			p.show = 1
		}
		pSetPlacement.Call(h, uintptr(unsafe.Pointer(&p)))
	}
	go func() {
		var last placement
		for {
			time.Sleep(2 * time.Second)
			var n placement
			n.length = uint32(unsafe.Sizeof(n))
			if r, _, _ := pGetPlacement.Call(h, uintptr(unsafe.Pointer(&n))); r != 0 && n != last && !whole.Load() {
				last = n
				writePlace(file, n)
			}
		}
	}()
	w.Bind("henchWin", func(do string) { w.Dispatch(func() { frame(h, do) }) })
	w.Navigate(url)
	w.Run()
}

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }

var oldProc uintptr
var (
	whole  atomic.Bool // it covers the whole screen
	before placement   // and this is where it was
)

// frame does what the title bar would. The page draws its own and asks for the real one to go once it has loaded.
func frame(h uintptr, do string) {
	const sysCommand, ncDown = 0x112, 0xA1
	switch do {
	case "ready":
		if oldProc != 0 {
			return
		}
		oldProc, _, _ = pSetLong.Call(h, ^uintptr(3), windows.NewCallback(func(h, msg, wp, lp uintptr) uintptr { // GWLP_WNDPROC is -4
			if msg == 0x83 && wp != 0 && whole.Load() {
				return 0 // all of it is the page
			}
			if msg == 0x83 && wp != 0 { // WM_NCCALCSIZE: keep the thin side borders, give the title bar's room to the page
				r := (*rect)(unsafe.Pointer(lp))
				top := r.top
				res, _, _ := pDefProc.Call(h, msg, wp, lp)
				r.top = top
				if z, _, _ := pIsZoomed.Call(h); z != 0 { // a maximized window hangs over the screen edge by its border
					dpi, _, _ := pDpi.Call(h)
					a, _, _ := pMetrics.Call(33, dpi)
					b, _, _ := pMetrics.Call(92, dpi)
					r.top += int32(a + b)
				}
				return res
			}
			res, _, _ := pCallProc.Call(oldProc, h, msg, wp, lp)
			return res
		}))
		pSetPos.Call(h, 0, 0, 0, 0, 0, 0x27) // same place and size, new frame
	case "drag", "top":
		pRelease.Call()
		hit := uintptr(2) // the title bar
		if do == "top" {
			if z, _, _ := pIsZoomed.Call(h); z != 0 {
				return
			}
			hit = 12 // the top edge
		}
		var p point
		pCursor.Call(uintptr(unsafe.Pointer(&p)))
		pPost.Call(h, ncDown, hit, uintptr(uint32(p.y)<<16|uint32(p.x)&0xffff))
	case "full": // over the taskbar and all, for a video or watching a bot
		var p placement
		p.length = uint32(unsafe.Sizeof(p))
		m, _, _ := pMonitorOf.Call(h, 2)
		info := struct {
			size       uint32
			full, work rect
			flags      uint32
		}{size: 40}
		if r, _, _ := pGetPlacement.Call(h, uintptr(unsafe.Pointer(&p))); whole.Load() || r == 0 || m == 0 {
			return
		}
		pMonitorInfo.Call(m, uintptr(unsafe.Pointer(&info)))
		before = p
		whole.Store(true)
		style, _, _ := pGetLong.Call(h, ^uintptr(15))
		pSetLong.Call(h, ^uintptr(15), style&^0xCF0000) // no borders
		f := info.full
		pSetPos.Call(h, 0, uintptr(f.left), uintptr(f.top), uintptr(f.right-f.left), uintptr(f.bottom-f.top), 0x24)
	case "back":
		if !whole.Load() {
			return
		}
		style, _, _ := pGetLong.Call(h, ^uintptr(15))
		pSetLong.Call(h, ^uintptr(15), style|0xCF0000)
		whole.Store(false)
		pSetPlacement.Call(h, uintptr(unsafe.Pointer(&before)))
		pSetPos.Call(h, 0, 0, 0, 0, 0, 0x27)
	case "min":
		pPost.Call(h, sysCommand, 0xF020, 0)
	case "max":
		if z, _, _ := pIsZoomed.Call(h); z != 0 {
			pPost.Call(h, sysCommand, 0xF120, 0)
		} else {
			pPost.Call(h, sysCommand, 0xF030, 0)
		}
	case "x":
		pPost.Call(h, 0x10, 0, 0)
	}
}

func readPlace(file string, p *placement) {
	b, err := os.ReadFile(file)
	if err == nil {
		fmt.Sscan(string(b), &p.show, &p.left, &p.top, &p.right, &p.bottom)
	}
}

func writePlace(file string, p placement) {
	writeAtomic(file, []byte(fmt.Sprint(p.show, " ", p.left, " ", p.top, " ", p.right, " ", p.bottom)))
}

func intoDock(string) {}
