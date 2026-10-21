package winos

import (
	"runtime"
	"unsafe"
)

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

// RegisterHotkeys registers Ctrl+Alt+<key> combos and runs a message loop; each key maps to a callback.
func RegisterHotkeys(keys map[rune]func()) {
	go func() {
		runtime.LockOSThread()
		const modCtrlAlt = 0x0002 | 0x0001 | 0x4000 // MOD_CONTROL|MOD_ALT|MOD_NOREPEAT
		cbs := map[uintptr]func(){}
		id := uintptr(1)
		for k, cb := range keys {
			if r, _, _ := pRegisterHotKey.Call(0, id, modCtrlAlt, uintptr(k)); r != 0 {
				cbs[id] = cb
			}
			id++
		}
		var m winMsg
		for {
			r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			if m.message == 0x0312 { // WM_HOTKEY
				if cb := cbs[m.wParam]; cb != nil {
					go cb()
				}
			}
		}
	}()
}
