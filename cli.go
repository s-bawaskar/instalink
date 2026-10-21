package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const cliHelp = `Instalink command line

  instalink convert <files...> <format>             instalink convert photo.heic jpg
  instalink convert <files...> --preset "<name>"    instalink convert a.png --preset chat
  instalink compress <files...>                     images, PDF and video
  instalink formats <file>                          what a file can be converted to

Options
  --out <dir>       write results here (default: next to each input file)
  --max <px>        longest side for image output      (with a format)
  --quality <1-100> JPEG quality for image output      (with a format)
  --send            also add the results to the running app's inbox (sends to your phone)

Formats: jpg png webp bmp tiff pdf zip mp3 wav ogg m4a mp4 webm html json csv
Run with no arguments to open the app.`

// runCLI handles "instalink convert|compress|formats ..." without starting the app.
func runCLI(args []string) int {
	attachConsole()
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(cliHelp)
		return 0
	}
	cmd := args[0]

	appdata, _ := os.UserConfigDir()
	st := &Store{dir: filepath.Join(appdata, "Instalink")}
	st.load() // read-only: gives us the user's presets
	sv := &Server{st: st}

	var files []string
	var out, preset, target string
	var send bool
	adv := url.Values{}
	for i := 1; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch a {
		case "--out", "-o":
			out = next()
		case "--preset", "-p":
			preset = next()
		case "--max":
			adv.Set("max", next())
		case "--quality", "-q":
			adv.Set("q", next())
		case "--send":
			send = true
		default:
			files = append(files, a)
		}
	}
	// "convert a.heic b.png jpg": a final argument that isn't an existing file is the target format.
	if cmd == "convert" && preset == "" && len(files) > 1 {
		if _, err := os.Stat(files[len(files)-1]); err != nil {
			target = strings.ToLower(strings.TrimPrefix(files[len(files)-1], "."))
			files = files[:len(files)-1]
		}
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "no files given — see: instalink help")
		return 2
	}
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || fi.IsDir() {
			fmt.Fprintf(os.Stderr, "not a file: %s\n", f)
			return 2
		}
	}

	if cmd == "formats" {
		for _, o := range sv.allOps(files[0]) {
			kind := "tool"
			if o.Kind == "fmt" {
				kind = "format"
			} else if o.Kind == "preset" {
				kind = "preset"
			}
			note := ""
			if o.Needs != "" {
				note = "  (needs FFmpeg — install from the app's Devices tab)"
			}
			fmt.Printf("%-8s %s%s\n", kind, strings.ToLower(o.Label), note)
		}
		return 0
	}

	fail := 0
	var results []string
	run := func(op, arg string, in []string) {
		dir := out
		if dir == "" {
			dir = filepath.Dir(in[0])
		}
		outs, err := convertCore(st.dir, op, in, arg, dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", filepath.Base(in[0]), err)
			fail++
			return
		}
		for _, o := range outs {
			fmt.Println(o)
			results = append(results, o)
		}
	}

	switch {
	case cmd == "compress":
		for _, f := range files {
			switch e := extOf(f); {
			case isImageExt(e):
				run("img-compress", "", []string{f})
			case e == "pdf":
				run("pdf-compress", "", []string{f})
			case isVideoExt(e):
				run("video-compress", "", []string{f})
			default:
				fmt.Fprintf(os.Stderr, "%s: can't compress this file type\n", filepath.Base(f))
				fail++
			}
		}
	case cmd == "convert" && preset != "":
		for _, f := range files {
			var hit *Op
			ops := presetOps(f, ffmpegPath(st.dir) != "", st.Settings.Presets)
			sort.SliceStable(ops, func(i, j int) bool { return ops[i].Label < ops[j].Label })
			for i := range ops {
				if strings.Contains(strings.ToLower(ops[i].Label), strings.ToLower(preset)) {
					hit = &ops[i]
					break
				}
			}
			if hit == nil {
				fmt.Fprintf(os.Stderr, "%s: no preset matching %q for this file type (try: instalink formats %q)\n", filepath.Base(f), preset, f)
				fail++
				continue
			}
			run(hit.Op, hit.Arg, []string{f})
		}
	case cmd == "convert" && target != "":
		if target == "zip" {
			run("zip", "", files) // one archive of everything
			break
		}
		for _, f := range files {
			op, arg := "conv", target
			if len(adv) > 0 && inList(target, "jpg", "png", "webp", "bmp", "tiff") && isImageExt(extOf(f)) {
				adv.Set("fmt", target)
				op, arg = "img-adv", adv.Encode()
			}
			if !supports(sv.allOps(f), op, arg, target) {
				fmt.Fprintf(os.Stderr, "%s: can't convert .%s to %s (try: instalink formats %q)\n", filepath.Base(f), extOf(f), target, f)
				fail++
				continue
			}
			run(op, arg, []string{f})
		}
	default:
		fmt.Fprintln(os.Stderr, "tell me what to do — e.g. instalink convert photo.heic jpg")
		return 2
	}

	if send && len(results) > 0 {
		if postExt(8765, "send", results) {
			fmt.Printf("sent %d file(s) to your phone\n", len(results))
		} else {
			fmt.Fprintln(os.Stderr, "Instalink isn't running, so nothing was sent to the phone")
		}
	}
	if fail > 0 {
		return 1
	}
	return 0
}

func supports(ops []Op, op, arg, target string) bool {
	for _, o := range ops {
		if o.Op == op && o.Arg == arg {
			return true
		}
		if op == "img-adv" && o.Op == "conv" && o.Arg == target {
			return true
		}
	}
	return false
}
