package main

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pRegisterClipFormat = user32.NewProc("RegisterClipboardFormatW")
	cfHdrop             = uintptr(15)
	cfDib               = uintptr(8)
)

func gmem(b []byte) (uintptr, error) {
	h, _, _ := pGlobalAlloc.Call(0x0002, uintptr(len(b))) // GMEM_MOVEABLE
	if h == 0 {
		return 0, errors.New("out of memory")
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return 0, errors.New("lock failed")
	}
	copy(unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), len(b)), b)
	pGlobalUnlock.Call(h)
	return h, nil
}

// clipOwnWrite runs a clipboard write and marks it as ours so the clipboard watcher doesn't echo it to the phone.
func clipOwnWrite(fn func() error) error {
	clipMu.Lock()
	defer clipMu.Unlock()
	err := fn()
	clipLastSeq = clipSeq()
	return err
}

// clipFile puts a received file on the clipboard: as a file (paste into Explorer, chats, mail) and,
// for images, also as pixels (paste into Paint, Word, Slack…).
func clipFile(path string, isImage bool) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return err
	}
	// CF_HDROP: DROPFILES header (20 bytes) + wide, double-NUL-terminated list
	u, err := windows.UTF16FromString(abs)
	if err != nil {
		return err
	}
	buf := make([]byte, 20+len(u)*2+2)
	buf[0] = 20 // pFiles
	buf[16] = 1 // fWide
	for i, c := range u {
		buf[20+i*2] = byte(c)
		buf[21+i*2] = byte(c >> 8)
	}
	hDrop, err := gmem(buf)
	if err != nil {
		return err
	}

	var hPNG, hDIB uintptr
	if isImage {
		if raw, err := os.ReadFile(abs); err == nil {
			if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
				var pb bytes.Buffer
				if png.Encode(&pb, img) == nil {
					hPNG, _ = gmem(pb.Bytes())
				}
				if b := img.Bounds(); b.Dx()*b.Dy() <= 40_000_000 {
					hDIB, _ = gmem(dib(img))
				}
			}
		}
	}

	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return errors.New("clipboard busy")
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	pSetClipboardData.Call(cfHdrop, hDrop)
	if hPNG != 0 {
		name, _ := windows.UTF16PtrFromString("PNG")
		if f, _, _ := pRegisterClipFormat.Call(uintptr(unsafe.Pointer(name))); f != 0 {
			pSetClipboardData.Call(f, hPNG)
		}
	}
	if hDIB != 0 {
		pSetClipboardData.Call(cfDib, hDIB)
	}
	return nil
}

// dib encodes an image as a bottom-up 32-bit BI_RGB device-independent bitmap (CF_DIB).
func dib(img image.Image) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	out := make([]byte, 40+w*h*4)
	le32 := func(o int, v uint32) {
		out[o], out[o+1], out[o+2], out[o+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	le32(0, 40)
	le32(4, uint32(w))
	le32(8, uint32(h)) // positive = bottom-up
	out[12] = 1        // planes
	out[14] = 32       // bit count
	le32(20, uint32(w*h*4))
	for y := 0; y < h; y++ {
		src := rgba.Pix[y*rgba.Stride : y*rgba.Stride+w*4]
		dst := out[40+(h-1-y)*w*4:]
		for x := 0; x < w; x++ {
			a := uint32(src[x*4+3])
			// premultiply onto white so transparent areas don't turn black in apps that ignore alpha
			r := (uint32(src[x*4])*a + 255*(255-a)) / 255
			g := (uint32(src[x*4+1])*a + 255*(255-a)) / 255
			bl := (uint32(src[x*4+2])*a + 255*(255-a)) / 255
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = byte(bl), byte(g), byte(r), 255
		}
	}
	return out
}
