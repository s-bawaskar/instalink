package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	_ "github.com/gen2brain/heic" // HEIC/HEIF decoder (iPhone photos), pure Go via WASM
	"github.com/HugoSmits86/nativewebp"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

type Op struct {
	Op     string `json:"op"`
	Label  string `json:"label"`
	Arg    string `json:"arg,omitempty"`    // default argument
	Prompt string `json:"prompt,omitempty"` // ask the user for the argument
	Needs  string `json:"needs,omitempty"`  // "ffmpeg" when the engine is missing
	Kind   string `json:"kind,omitempty"`   // "fmt" = target-format tile
}

func init() { api.DisableConfigDir() }

func extOf(p string) string { return strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".") }

func inList(s string, l ...string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// opsFor lists the conversions that make sense for a file.
func opsFor(path string, haveFFmpeg bool) []Op {
	e := extOf(path)
	var ops []Op
	ff := func(o Op) Op {
		if !haveFFmpeg {
			o.Needs = "ffmpeg"
		}
		return o
	}
	tiles := func(needsFF bool, targets ...string) {
		for _, t := range targets {
			if t == e || (t == "jpg" && e == "jpeg") || (t == "tiff" && e == "tif") {
				continue
			}
			o := Op{Op: "conv", Label: strings.ToUpper(t), Arg: t, Kind: "fmt"}
			if needsFF {
				o = ff(o)
			}
			ops = append(ops, o)
		}
	}
	switch {
	case inList(e, "jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "bmp", "tif", "tiff"):
		tiles(false, "jpg", "png", "webp", "bmp", "tiff", "pdf")
		ops = append(ops,
			Op{Op: "img-resize", Label: "Resize…", Arg: "1600", Prompt: "Longest side in pixels"},
			Op{Op: "img-compress", Label: "Compress (smaller file)"})
	case e == "pdf":
		ops = append(ops,
			Op{Op: "pdf-compress", Label: "Compress PDF"},
			Op{Op: "pdf-split", Label: "Extract pages…", Arg: "1", Prompt: "Pages, e.g. 1-3,5"})
	case inList(e, "mp4", "mov", "mkv", "avi", "webm", "m4v"):
		tiles(true, "mp4", "webm", "mp3")
		ops = append(ops, ff(Op{Op: "video-compress", Label: "Compress video (720p)"}))
	case inList(e, "mp3", "wav", "m4a", "flac", "ogg", "aac"):
		tiles(true, "mp3", "wav", "ogg", "m4a")
	case e == "zip":
		ops = append(ops, Op{Op: "unzip", Label: "Unzip"})
	case e == "md" || e == "markdown":
		tiles(false, "html")
	case e == "csv":
		tiles(false, "json")
	case e == "json":
		tiles(false, "csv")
	}
	if e != "zip" {
		tiles(false, "zip")
	}
	return ops
}

func (sv *Server) runTool(op string, ids []string, arg, from string) (Item, error) {
	st := sv.st
	st.mu.Lock()
	var in []string
	for _, id := range ids {
		if p := st.Paths[id]; p != "" {
			in = append(in, p)
		}
	}
	outDir := st.Settings.FilesDir
	st.mu.Unlock()
	if len(in) == 0 {
		return Item{}, errors.New("file not found")
	}
	first := in[0]
	stem := strings.TrimSuffix(filepath.Base(first), filepath.Ext(first))

	var out string
	var err error
	if op == "conv" {
		op = convOp(extOf(first), arg)
	}
	switch op {
	case "img-jpg", "img-png", "img-webp", "img-bmp", "img-tiff", "img-resize", "img-compress":
		out, err = imageTool(op, first, stem, arg, outDir)
	case "img-pdf":
		out, err = imageToPDF(first, stem, outDir)
	case "zip":
		name := stem
		if len(in) > 1 {
			name = "instalink-files"
		}
		out = uniquePath(outDir, name+".zip")
		err = zipFiles(in, out)
	case "unzip":
		paths, e := unzipTo(first, filepath.Join(outDir, stem))
		if e != nil {
			return Item{}, e
		}
		var last Item
		for _, p := range paths {
			if fi, e := os.Stat(p); e == nil {
				last = sv.addFile(p, fi.Size(), from)
			}
		}
		return last, nil
	case "text-conv":
		out, err = textConvert(first, stem, arg, outDir)
	case "av-conv":
		out = uniquePath(outDir, stem+"."+arg)
		args := []string{"-i", first}
		switch arg {
		case "mp4":
			args = append(args, "-c:v", "libx264", "-crf", "23", "-preset", "veryfast", "-c:a", "aac", "-movflags", "+faststart")
		case "webm":
			args = append(args, "-c:v", "libvpx-vp9", "-crf", "32", "-b:v", "0", "-c:a", "libopus")
		case "mp3":
			args = append(args, "-vn", "-codec:a", "libmp3lame", "-q:a", "2")
		case "ogg":
			args = append(args, "-vn", "-codec:a", "libvorbis", "-q:a", "5")
		case "m4a":
			args = append(args, "-vn", "-codec:a", "aac", "-b:a", "192k")
		case "wav":
			args = append(args, "-vn")
		}
		err = runFFmpeg(st.dir, append(args, out)...)
	case "pdf-merge":
		if len(in) < 2 {
			return Item{}, errors.New("select at least two PDFs")
		}
		out = uniquePath(outDir, stem+"-merged.pdf")
		err = api.MergeCreateFile(context.Background(), in, out, false, nil)
	case "pdf-compress":
		out = uniquePath(outDir, stem+"-small.pdf")
		err = api.OptimizeFile(context.Background(), first, out, nil, nil)
	case "pdf-split":
		out = uniquePath(outDir, stem+"-pages.pdf")
		var pages []string
		for _, p := range strings.Split(arg, ",") {
			if p = strings.TrimSpace(p); p != "" {
				pages = append(pages, p)
			}
		}
		if len(pages) == 0 {
			return Item{}, errors.New("no pages given")
		}
		err = api.CollectFile(context.Background(), first, out, pages, nil)
	case "video-compress":
		out = uniquePath(outDir, stem+"-720p.mp4")
		err = runFFmpeg(st.dir, "-i", first, "-vf", "scale='min(1280,iw)':-2", "-c:v", "libx264",
			"-crf", "28", "-preset", "veryfast", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", out)
	case "audio-mp3":
		out = uniquePath(outDir, stem+".mp3")
		err = runFFmpeg(st.dir, "-i", first, "-vn", "-codec:a", "libmp3lame", "-q:a", "2", out)
	default:
		return Item{}, errors.New("unknown tool")
	}
	if err != nil {
		if out != "" {
			os.Remove(out)
		}
		return Item{}, err
	}
	fi, err := os.Stat(out)
	if err != nil {
		return Item{}, err
	}
	it := sv.addFile(out, fi.Size(), from)
	sv.markConv(it.ID)
	return it, nil
}

func (sv *Server) markConv(id string) {
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	for i := range sv.st.Items {
		if sv.st.Items[i].ID == id {
			sv.st.Items[i].Conv = true
			sv.st.save()
			return
		}
	}
}

// convOp maps (input extension, target format) to a concrete tool.
func convOp(_, target string) string {
	switch target {
	case "zip":
		return "zip"
	case "pdf":
		return "img-pdf"
	case "jpg", "png", "webp", "bmp", "tiff":
		return "img-" + target
	case "json", "csv", "html":
		return "text-conv"
	}
	return "av-conv"
}

// ---------- images ----------

func imageTool(op, in, stem, arg, outDir string) (string, error) {
	raw, err := os.ReadFile(in)
	if err != nil {
		return "", err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("can't read image: %w", err)
	}
	if inList(extOf(in), "jpg", "jpeg") {
		img = orient(img, jpegOrientation(raw))
	}

	format := "jpg"
	switch {
	case op == "img-resize" && extOf(in) == "png":
		format = "png"
	case strings.HasPrefix(op, "img-") && inList(op[4:], "png", "webp", "bmp", "tiff"):
		format = op[4:]
	}
	quality := 88
	switch op {
	case "img-resize":
		n, _ := strconv.Atoi(arg)
		if n < 16 || n > 20000 {
			return "", errors.New("bad size")
		}
		img = fit(img, n)
	case "img-compress":
		img = fit(img, 2400)
		quality = 70
	}

	ext, suffix := "."+format, ""
	switch op {
	case "img-resize":
		suffix = "-" + arg
	case "img-compress":
		suffix = "-small"
	}
	out := uniquePath(outDir, stem+suffix+ext)
	f, err := os.Create(out)
	if err != nil {
		return "", err
	}
	defer f.Close()
	switch format {
	case "png":
		err = png.Encode(f, img)
	case "webp":
		err = nativewebp.Encode(f, img, nil) // lossless
	case "bmp":
		err = bmp.Encode(f, flatten(img))
	case "tiff":
		err = tiff.Encode(f, img, &tiff.Options{Compression: tiff.Deflate})
	default:
		err = jpeg.Encode(f, flatten(img), &jpeg.Options{Quality: quality})
	}
	return out, err
}

// fit scales down so the longest side is at most max (never up).
func fit(img image.Image, max int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		return img
	}
	nw, nh := max, h*max/w
	if h > w {
		nw, nh = w*max/h, max
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
	return dst
}

// flatten puts transparent images on white, since JPEG has no alpha.
func flatten(img image.Image) image.Image {
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Over)
	return dst
}

// jpegOrientation reads the EXIF orientation tag (1–8); 1 means upright / unknown.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return 1
		}
		m, l := b[i+1], int(b[i+2])<<8|int(b[i+3])
		if m == 0xE1 && i+10 <= len(b) && string(b[i+4:i+10]) == "Exif\x00\x00" {
			end := i + 2 + l
			if end > len(b) {
				end = len(b)
			}
			t := b[i+10 : end]
			if len(t) < 8 {
				return 1
			}
			var bo binary.ByteOrder = binary.LittleEndian
			if t[0] == 'M' {
				bo = binary.BigEndian
			}
			off := int(bo.Uint32(t[4:]))
			if off+2 > len(t) {
				return 1
			}
			for k, n := 0, int(bo.Uint16(t[off:])); k < n; k++ {
				e := off + 2 + k*12
				if e+12 > len(t) {
					break
				}
				if bo.Uint16(t[e:]) == 0x0112 {
					if o := int(bo.Uint16(t[e+8:])); o >= 1 && o <= 8 {
						return o
					}
				}
			}
			return 1
		}
		if m == 0xDA {
			return 1
		}
		i += 2 + l
	}
	return 1
}

// orient applies an EXIF orientation so photos taken on a phone aren't sideways.
func orient(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	src := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	W, H := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := W, H
	if o >= 5 {
		dw, dh = H, W
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = W-1-x, y
			case 3:
				sx, sy = W-1-x, H-1-y
			case 4:
				sx, sy = x, H-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, H-1-x
			case 7:
				sx, sy = W-1-y, H-1-x
			case 8:
				sx, sy = W-1-y, x
			}
			copy(dst.Pix[y*dst.Stride+x*4:y*dst.Stride+x*4+4], src.Pix[sy*src.Stride+sx*4:sy*src.Stride+sx*4+4])
		}
	}
	return dst
}

// ---------- FFmpeg (optional, downloaded on demand) ----------

func ffmpegPath(dataDir string) string {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	p := filepath.Join(dataDir, "tools", "ffmpeg.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func runFFmpeg(dataDir string, args ...string) error {
	ff := ffmpegPath(dataDir)
	if ff == "" {
		return errors.New("FFmpeg is not installed — install it from the Devices tab")
	}
	var buf bytes.Buffer
	c := hidden(exec.Command(ff, append([]string{"-y", "-hide_banner", "-loglevel", "error"}, args...)...))
	c.Stderr = &buf
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(buf.String())
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return fmt.Errorf("ffmpeg failed: %s", msg)
	}
	return nil
}

const ffmpegURL = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"

func (sv *Server) installFFmpeg() error {
	resp, err := http.Get(ffmpegURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	tmp, err := os.CreateTemp("", "ffmpeg-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()

	zr, err := zip.OpenReader(tmp.Name())
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, "/bin/ffmpeg.exe") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		dir := filepath.Join(sv.st.dir, "tools")
		os.MkdirAll(dir, 0o755)
		out, err := os.Create(filepath.Join(dir, "ffmpeg.exe"))
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, rc)
		return err
	}
	return errors.New("ffmpeg.exe not found in download")
}
