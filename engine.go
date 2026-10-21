package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// convertCore runs one conversion with no dependency on the server or store, so the app, the
// command line and the folder rules all share it. It returns the files it created.
func convertCore(dataDir, op string, in []string, arg, outDir string) ([]string, error) {
	if len(in) == 0 {
		return nil, errors.New("no input")
	}
	first := in[0]
	stem := strings.TrimSuffix(filepath.Base(first), filepath.Ext(first))
	if op == "conv" {
		op = convOp(extOf(first), arg)
	}

	var out string
	var err error
	switch op {
	case "img-jpg", "img-png", "img-webp", "img-bmp", "img-tiff", "img-resize", "img-compress", "img-adv":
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
		return unzipTo(first, filepath.Join(outDir, stem))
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
		err = runFFmpeg(dataDir, append(args, out)...)
	case "video-adv": // arg: h=<max height>&crf=<18-40>&tag=<name>
		v, _ := url.ParseQuery(arg)
		h, _ := strconv.Atoi(v.Get("h"))
		crf := v.Get("crf")
		if h < 100 {
			h = 720
		}
		if c, _ := strconv.Atoi(crf); c < 15 || c > 45 {
			crf = "28"
		}
		suffix := "-" + strconv.Itoa(h) + "p"
		if t := v.Get("tag"); t != "" {
			suffix = "-" + t
		}
		out = uniquePath(outDir, stem+suffix+".mp4")
		err = runFFmpeg(dataDir, "-i", first, "-vf", "scale=-2:'min("+strconv.Itoa(h)+",ih)'", "-c:v", "libx264",
			"-crf", crf, "-preset", "veryfast", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", out)
	case "pdf-merge":
		if len(in) < 2 {
			return nil, errors.New("select at least two PDFs")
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
			return nil, errors.New("no pages given")
		}
		err = api.CollectFile(context.Background(), first, out, pages, nil)
	case "video-compress":
		out = uniquePath(outDir, stem+"-720p.mp4")
		err = runFFmpeg(dataDir, "-i", first, "-vf", "scale='min(1280,iw)':-2", "-c:v", "libx264",
			"-crf", "28", "-preset", "veryfast", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", out)
	case "audio-mp3":
		out = uniquePath(outDir, stem+".mp3")
		err = runFFmpeg(dataDir, "-i", first, "-vn", "-codec:a", "libmp3lame", "-q:a", "2", out)
	default:
		return nil, errors.New("unknown tool")
	}
	if err != nil {
		if out != "" {
			os.Remove(out)
		}
		return nil, err
	}
	if _, err := os.Stat(out); err != nil {
		return nil, err
	}
	return []string{out}, nil
}
