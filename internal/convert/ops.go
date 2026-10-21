// Package convert is the conversion engine: images, PDF, audio/video (FFmpeg), archives and text.
// It knows nothing about the server or the store, so the tray app, the command line and the
// auto-convert folders all run exactly the same code (see Run).
package convert

import (
	"path/filepath"
	"strings"
)

// Op is one conversion offered for a file.
type Op struct {
	Op     string `json:"op"`
	Label  string `json:"label"`
	Arg    string `json:"arg,omitempty"`    // default argument
	Prompt string `json:"prompt,omitempty"` // ask the user for the argument
	Needs  string `json:"needs,omitempty"`  // "ffmpeg" when the engine is missing
	Kind   string `json:"kind,omitempty"`   // "fmt" = target-format tile
}

// ExtOf is the lower-case extension of p without the dot ("photo.JPG" -> "jpg").
func ExtOf(p string) string { return strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".") }

// InList reports whether s is one of l.
func InList(s string, l ...string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// IsImageExt reports whether e (see ExtOf) is an image format this package can read.
func IsImageExt(e string) bool {
	return InList(e, "jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "bmp", "tif", "tiff")
}

// IsVideoExt reports whether e (see ExtOf) is a video container FFmpeg handles here.
func IsVideoExt(e string) bool { return InList(e, "mp4", "mov", "mkv", "avi", "webm", "m4v") }

// OpsFor lists the conversions that make sense for a file.
func OpsFor(path string, haveFFmpeg bool) []Op {
	e := ExtOf(path)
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
	case InList(e, "jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "bmp", "tif", "tiff"):
		tiles(false, "jpg", "png", "webp", "bmp", "tiff", "pdf")
		ops = append(ops,
			Op{Op: "img-resize", Label: "Resize…", Arg: "1600", Prompt: "Longest side in pixels"},
			Op{Op: "img-compress", Label: "Compress (smaller file)"})
	case e == "pdf":
		ops = append(ops,
			Op{Op: "pdf-compress", Label: "Compress PDF"},
			Op{Op: "pdf-split", Label: "Extract pages…", Arg: "1", Prompt: "Pages, e.g. 1-3,5"})
	case InList(e, "mp4", "mov", "mkv", "avi", "webm", "m4v"):
		tiles(true, "mp4", "webm", "mp3")
		ops = append(ops, ff(Op{Op: "video-compress", Label: "Compress video (720p)"}))
	case InList(e, "mp3", "wav", "m4a", "flac", "ogg", "aac"):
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
