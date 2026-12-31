package main

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The page takes over the title bar's room; the side borders stay so the window can still be resized.
func TestFrame(t *testing.T) {
	runtime.LockOSThread() // a window only listens to the thread that made it, on another one this waits forever
	defer runtime.UnlockOSThread()
	cls, _ := windows.UTF16PtrFromString("STATIC")
	h, _, err := pCreateWindow.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(cls)), 0x10CF0000, 50, 50, 600, 400, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	size := func() (win, client rect) {
		user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&win)))
		user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&client)))
		return
	}
	w1, c1 := size()
	frame(h, "ready")
	w2, c2 := size()
	t.Log("client before", c1, "after", c2, "window", w2)
	if w1 != w2 || c2.right != c1.right || c2.bottom < c1.bottom+18 || c2.bottom >= w2.bottom-w2.top {
		t.Fatal("the title bar is still there, or the borders are gone")
	}
	frame(h, "ready") // a reload asks again
	pShowWindow.Call(h, 3)
	if _, c := size(); c.right <= c2.right {
		t.Fatal("didn't maximize", c)
	}
	// all of the screen, and back to exactly how it was
	for _, show := range []uintptr{3, 9} {
		pShowWindow.Call(h, show)
		w3, c3 := size()
		frame(h, "full")
		w4, c4 := size()
		sx, _, _ := user32.NewProc("GetSystemMetrics").Call(0)
		sy, _, _ := user32.NewProc("GetSystemMetrics").Call(1)
		t.Log("before", w3, c3, "full", w4, c4, "screen", sx, sy)
		if w4 != (rect{0, 0, int32(sx), int32(sy)}) || c4 != w4 {
			t.Fatal("not the whole screen")
		}
		frame(h, "full") // twice is once
		frame(h, "back")
		if w5, c5 := size(); w5 != w3 || c5 != c3 {
			t.Fatal("not back where it was: ", w5, c5)
		}
	}
}
