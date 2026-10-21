package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pOpenClipboard    = user32.NewProc("OpenClipboard")
	pCloseClipboard   = user32.NewProc("CloseClipboard")
	pEmptyClipboard   = user32.NewProc("EmptyClipboard")
	pGetClipboardData = user32.NewProc("GetClipboardData")
	pSetClipboardData = user32.NewProc("SetClipboardData")
	pClipSeq          = user32.NewProc("GetClipboardSequenceNumber")
	pRegisterHotKey   = user32.NewProc("RegisterHotKey")
	pGetMessage       = user32.NewProc("GetMessageW")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
)

const cfUnicodeText = 13

func hidden(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func clipSeq() uint32 {
	r, _, _ := pClipSeq.Call()
	return uint32(r)
}

func clipGet() string {
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	return windows.UTF16PtrToString((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))))
}

func clipSet(s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	size := uintptr(len(u) * 2)
	h, _, _ := pGlobalAlloc.Call(0x0002, size) // GMEM_MOVEABLE
	if h == 0 {
		return
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return
	}
	copy(unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), len(u)), u)
	pGlobalUnlock.Call(h)
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return
	}
	pEmptyClipboard.Call()
	pSetClipboardData.Call(cfUnicodeText, h) // clipboard owns h on success
	pCloseClipboard.Call()
}

func openURL(u string) {
	hidden(exec.Command("rundll32", "url.dll,FileProtocolHandler", u)).Start()
}

func openFolder(dir string) {
	exec.Command("explorer.exe", dir).Start()
}

// openApp shows the UI in a chromeless Edge window when available, else the default browser.
func openApp(u string) {
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
	} {
		if _, err := os.Stat(p); err == nil {
			exec.Command(p, "--app="+u, "--window-size=900,700").Start()
			return
		}
	}
	openURL(u)
}

// ---- autostart (HKCU Run) ----

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func autostartEnabled() bool {
	return hidden(exec.Command("reg", "query", runKey, "/v", "Instalink")).Run() == nil
}

func setAutostart(on bool) {
	if on {
		exe, _ := os.Executable()
		hidden(exec.Command("reg", "add", runKey, "/v", "Instalink", "/t", "REG_SZ", "/d", `"`+exe+`"`, "/f")).Run()
	} else {
		hidden(exec.Command("reg", "delete", runKey, "/v", "Instalink", "/f")).Run()
	}
}

// ---- global hotkeys ----

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

// registerHotkeys registers Ctrl+Alt+<key> combos and runs a message loop; each key maps to a callback.
func registerHotkeys(keys map[rune]func()) {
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

// attachConsole lets a GUI-subsystem build print to the terminal it was started from (command-line mode).
func attachConsole() {
	if r, _, _ := kernel32.NewProc("AttachConsole").Call(^uintptr(0)); r == 0 {
		return
	}
	if _, err := os.Stdout.Stat(); err != nil { // not redirected: use the console
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout, os.Stderr = f, f
		}
	}
}
