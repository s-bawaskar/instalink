// Command instalink is the Windows tray app that syncs links, files, notes and conversions with a phone.
//
//	instalink                      start (or bring up) the tray app
//	instalink "file" ...           open files in the Convert tab (Explorer right-click / Send to)
//	instalink --send "file" ...    send files to the phone
//	instalink convert|compress|formats ...   command line, see "instalink help"
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"

	"instalink/internal/app"
	"instalink/internal/cli"
	"instalink/internal/winos"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "convert", "compress", "formats", "help", "--help", "-h":
			os.Exit(cli.Run(os.Args[1:]))
		}
	}
	port := flag.Int("port", 8765, "port to listen on")
	send := flag.Bool("send", false, "send the given files to the phone instead of opening them in Convert")
	flag.Parse()
	files := flag.Args() // from Explorer's right-click / Send to
	mode := "convert"
	if *send {
		mode = "send"
	}

	dir := app.DataDir()
	os.MkdirAll(dir, 0o755)
	if lf, err := os.OpenFile(filepath.Join(dir, "instalink.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		log.SetOutput(lf)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil { // already running: hand over the files, or just bring up the window
		if len(files) > 0 && app.PostExt(*port, mode, files) {
			return
		}
		winos.OpenApp(fmt.Sprintf("http://localhost:%d/", *port))
		return
	}

	sv := app.New(dir, *port)
	sv.Serve(ln)
	if len(files) > 0 {
		go sv.Ext(mode, files)
	}
	sv.RunDesktop() // tray + hotkeys; blocks until Quit
}
