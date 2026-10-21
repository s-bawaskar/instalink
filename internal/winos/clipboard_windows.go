package winos

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const cfUnicodeText = 13

func ClipSeq() uint32 {
	r, _, _ := pClipSeq.Call()
	return uint32(r)
}

func ClipGet() string {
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

func ClipSet(s string) {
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
