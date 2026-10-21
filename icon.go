package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

// iconPNG draws the app icon: a blue rounded square with two interlocked white rings (a "link").
func iconPNG(size int) []byte {
	const ss = 3 // supersampling for smooth edges
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	bg := color.NRGBA{0x25, 0x63, 0xeb, 0xff}
	s := float64(size)
	inRound := func(x, y float64) bool {
		r := s * 0.22
		cx := math.Min(math.Max(x, r), s-r)
		cy := math.Min(math.Max(y, r), s-r)
		return math.Hypot(x-cx, y-cy) <= r
	}
	ring := func(x, y, cx, cy float64) bool {
		d := math.Hypot(x-cx, y-cy)
		return d <= s*0.2 && d >= s*0.115
	}
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var bgN, fgN int
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(px) + (float64(sx)+0.5)/ss
					y := float64(py) + (float64(sy)+0.5)/ss
					if !inRound(x, y) {
						continue
					}
					bgN++
					if ring(x, y, s*0.4, s*0.5) || ring(x, y, s*0.6, s*0.5) {
						fgN++
					}
				}
			}
			n := float64(ss * ss)
			if bgN == 0 {
				continue
			}
			t := float64(fgN) / float64(bgN)
			c := color.NRGBA{
				uint8(float64(bg.R)*(1-t) + 255*t),
				uint8(float64(bg.G)*(1-t) + 255*t),
				uint8(float64(bg.B)*(1-t) + 255*t),
				uint8(255 * float64(bgN) / n),
			}
			img.SetNRGBA(px, py, c)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// iconICO wraps a PNG in a single-image .ico container (supported by Windows Vista+).
func iconICO() []byte {
	p := iconPNG(64)
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []uint16{0, 1, 1})
	b.Write([]byte{64, 64, 0, 0})
	binary.Write(&b, binary.LittleEndian, []uint16{1, 32})
	binary.Write(&b, binary.LittleEndian, uint32(len(p)))
	binary.Write(&b, binary.LittleEndian, uint32(22))
	b.Write(p)
	return b.Bytes()
}
