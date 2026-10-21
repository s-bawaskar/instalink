package convert

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// jpegWithOrientation returns a 4x2 JPEG with an EXIF orientation tag injected.
func jpegWithOrientation(t *testing.T, o uint16) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for x := 0; x < 4; x++ {
		for y := 0; y < 2; y++ {
			img.Set(x, y, color.NRGBA{200, 50, 50, 255})
		}
	}
	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, img, nil); err != nil {
		t.Fatal(err)
	}
	// TIFF (little endian), one IFD0 entry: tag 0x0112, type SHORT, count 1, value o
	var tiff bytes.Buffer
	tiff.WriteString("II")
	binary.Write(&tiff, binary.LittleEndian, uint16(42))
	binary.Write(&tiff, binary.LittleEndian, uint32(8))
	binary.Write(&tiff, binary.LittleEndian, uint16(1))
	binary.Write(&tiff, binary.LittleEndian, []uint16{0x0112, 3})
	binary.Write(&tiff, binary.LittleEndian, uint32(1))
	binary.Write(&tiff, binary.LittleEndian, []uint16{o, 0})
	binary.Write(&tiff, binary.LittleEndian, uint32(0))
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := []byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	seg = append(seg, payload...)
	b := jb.Bytes()
	return append(append(append([]byte{}, b[:2]...), seg...), b[2:]...)
}

func TestOrientation(t *testing.T) {
	for _, o := range []uint16{1, 3, 6, 8} {
		raw := jpegWithOrientation(t, o)
		if got := jpegOrientation(raw); got != int(o) {
			t.Fatalf("orientation %d read as %d", o, got)
		}
		img, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		b := orient(img, int(o)).Bounds()
		wantW, wantH := 4, 2
		if o >= 5 {
			wantW, wantH = 2, 4
		}
		if b.Dx() != wantW || b.Dy() != wantH {
			t.Fatalf("orientation %d: got %dx%d want %dx%d", o, b.Dx(), b.Dy(), wantW, wantH)
		}
	}
}

func TestFitNeverUpscales(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	if b := fit(img, 400).Bounds(); b.Dx() != 100 {
		t.Fatalf("upscaled to %v", b)
	}
	if b := fit(img, 50).Bounds(); b.Dx() != 50 || b.Dy() != 25 {
		t.Fatalf("got %v", b)
	}
}

func TestConvertExtras(t *testing.T) {
	dir := t.TempDir()
	// csv -> json -> csv
	os.WriteFile(filepath.Join(dir, "a.csv"), []byte("name,age\nann,3\nbob,4\n"), 0o644)
	j, err := textConvert(filepath.Join(dir, "a.csv"), "a", "json", dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := textConvert(j, "a2", "csv", dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(c); !strings.Contains(string(b), "ann,3") && !strings.Contains(string(b), "3,ann") {
		t.Fatalf("roundtrip: %s", b)
	}
	// md -> html
	os.WriteFile(filepath.Join(dir, "n.md"), []byte("# Hi\n"), 0o644)
	h, err := textConvert(filepath.Join(dir, "n.md"), "n", "html", dir)
	if b, _ := os.ReadFile(h); err != nil || !strings.Contains(string(b), "<h1>Hi</h1>") {
		t.Fatalf("md: %v %s", err, b)
	}
	// zip -> unzip
	z := filepath.Join(dir, "x.zip")
	if err := zipFiles([]string{filepath.Join(dir, "a.csv"), filepath.Join(dir, "n.md")}, z); err != nil {
		t.Fatal(err)
	}
	out, err := unzipTo(z, filepath.Join(dir, "x"))
	if err != nil || len(out) != 2 {
		t.Fatalf("unzip: %v %v", err, out)
	}
	// image -> every format, and -> pdf
	f, _ := os.Create(filepath.Join(dir, "i.png"))
	im := image.NewRGBA(image.Rect(0, 0, 20, 10))
	png.Encode(f, im)
	f.Close()
	for _, op := range []string{"img-jpg", "img-webp", "img-bmp", "img-tiff"} {
		if o, err := imageTool(op, filepath.Join(dir, "i.png"), "i", "", dir); err != nil {
			t.Fatalf("%s: %v", op, err)
		} else if fi, _ := os.Stat(o); fi == nil || fi.Size() == 0 {
			t.Fatalf("%s empty", op)
		}
	}
	if _, err := imageToPDF(filepath.Join(dir, "i.png"), "i", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := imageToPDF(filepath.Join(dir, "i.bmp"), "ib", dir); err != nil {
		t.Fatal(err)
	}
}

func TestAdvancedImageAndPresets(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "big.png")
	f, _ := os.Create(src)
	png.Encode(f, image.NewRGBA(image.Rect(0, 0, 400, 200)))
	f.Close()

	// crop the right half, then cap the longest side
	outs, err := Run(dir, "img-adv", []string{src}, "fmt=jpg&crop=0.5,0,0.5,1&max=100&q=60&tag=half", dir)
	if err != nil || len(outs) != 1 || !strings.Contains(outs[0], "-half.jpg") {
		t.Fatalf("img-adv: %v %v", err, outs)
	}
	fh, _ := os.Open(outs[0])
	cfg, _, _ := image.DecodeConfig(fh)
	fh.Close()
	if cfg.Width != 100 || cfg.Height != 100 { // 200x200 crop -> max 100
		t.Fatalf("got %dx%d, want 100x100", cfg.Width, cfg.Height)
	}
	// bad crop input is ignored, not fatal
	if _, err := Run(dir, "img-adv", []string{src}, "crop=2,0,1,1", dir); err != nil {
		t.Fatal(err)
	}

	ops := PresetOps(src, true, []Preset{{Name: "Mine", Kind: "image", Fmt: "png", Max: 50}})
	var mine *Op
	for i := range ops {
		if ops[i].Label == "Mine" {
			mine = &ops[i]
		}
	}
	if mine == nil || len(ops) != 5 { // 4 built-in image presets + 1 user
		t.Fatalf("presets: %+v", ops)
	}
	o2, err := Run(dir, mine.Op, []string{src}, mine.Arg, dir)
	if err != nil || !strings.HasSuffix(o2[0], "-mine.png") {
		t.Fatalf("user preset: %v %v", err, o2)
	}
	if len(PresetOps(filepath.Join(dir, "a.pdf"), true, nil)) != 0 {
		t.Fatal("pdf should have no presets")
	}
}

func TestPDFTools(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	a, b := filepath.Join("testdata", "a.pdf"), filepath.Join("testdata", "b.pdf")
	pages := func(p string) int {
		n, err := api.PageCountFile(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	m, err := Run(dir, "pdf-merge", []string{a, b}, "", out)
	if err != nil || pages(m[0]) != 5 {
		t.Fatalf("merge: %v", err)
	}
	s, err := Run(dir, "pdf-split", []string{a}, "2-3", out)
	if err != nil || pages(s[0]) != 2 {
		t.Fatalf("split: %v", err)
	}
	c, err := Run(dir, "pdf-compress", []string{a}, "", out)
	if err != nil || pages(c[0]) != 3 {
		t.Fatalf("compress: %v", err)
	}
}

func TestOpsPerFileType(t *testing.T) {
	has := func(ops []Op, op, arg string) bool {
		for _, o := range ops {
			if o.Op == op && o.Arg == arg {
				return true
			}
		}
		return false
	}
	img := OpsFor("a.png", true)
	if !has(img, "conv", "jpg") || has(img, "conv", "png") || !has(img, "conv", "zip") {
		t.Fatalf("png ops wrong: %+v", img)
	}
	if !has(OpsFor("a.heic", true), "conv", "png") || !has(OpsFor("a.zip", true), "unzip", "") {
		t.Fatal("heic/zip ops wrong")
	}
	if ops := OpsFor("a.mp4", false); len(ops) == 0 || ops[0].Needs != "ffmpeg" {
		t.Fatalf("video ops should need ffmpeg: %+v", ops)
	}
}
