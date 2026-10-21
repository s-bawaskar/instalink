package convert

import (
	"net/url"
	"strconv"
	"strings"
)

// Preset is a saved quality/size recipe for images or video.
type Preset struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`              // image | video
	Fmt     string `json:"fmt,omitempty"`     // image: jpg | png | webp
	Max     int    `json:"max,omitempty"`     // image: longest side in px; video: max height
	Quality int    `json:"quality,omitempty"` // image: JPEG quality 1–100; video: CRF (lower = better)
}

var BuiltinPresets = []Preset{
	{Name: "Chat / WhatsApp (1600px, small)", Kind: "image", Fmt: "jpg", Max: 1600, Quality: 72},
	{Name: "Instagram (1080px)", Kind: "image", Fmt: "jpg", Max: 1080, Quality: 85},
	{Name: "Thumbnail (400px)", Kind: "image", Fmt: "jpg", Max: 400, Quality: 80},
	{Name: "Best quality JPG", Kind: "image", Fmt: "jpg", Quality: 95},
	{Name: "Video for chat (480p)", Kind: "video", Fmt: "mp4", Max: 480, Quality: 30},
	{Name: "Small video (360p)", Kind: "video", Fmt: "mp4", Max: 360, Quality: 32},
}

func presetTag(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
		if b.Len() >= 14 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

func (p Preset) ToOp(haveFFmpeg bool) Op {
	v := url.Values{}
	v.Set("tag", presetTag(p.Name))
	if p.Kind == "video" {
		v.Set("h", strconv.Itoa(p.Max))
		v.Set("crf", strconv.Itoa(p.Quality))
		o := Op{Op: "video-adv", Label: p.Name, Arg: v.Encode(), Kind: "preset"}
		if !haveFFmpeg {
			o.Needs = "ffmpeg"
		}
		return o
	}
	v.Set("fmt", p.Fmt)
	if p.Max > 0 {
		v.Set("max", strconv.Itoa(p.Max))
	}
	if p.Quality > 0 {
		v.Set("q", strconv.Itoa(p.Quality))
	}
	return Op{Op: "img-adv", Label: p.Name, Arg: v.Encode(), Kind: "preset"}
}

// PresetOps lists the built-in and user presets that apply to a file.
func PresetOps(path string, haveFFmpeg bool, user []Preset) []Op {
	e := ExtOf(path)
	kind := ""
	switch {
	case IsImageExt(e):
		kind = "image"
	case IsVideoExt(e):
		kind = "video"
	default:
		return nil
	}
	var ops []Op
	for _, p := range append(append([]Preset{}, BuiltinPresets...), user...) {
		if p.Kind == kind {
			ops = append(ops, p.ToOp(haveFFmpeg))
		}
	}
	return ops
}
