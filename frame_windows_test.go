package main

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The page takes over the title bar's room; the side borders stay so the window can still be resized.
func TestFrame(t *testing.T) {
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
}
