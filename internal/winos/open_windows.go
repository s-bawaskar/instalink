package winos

import (
	"os"
	"os/exec"
	"path/filepath"
)

func OpenURL(u string) {
	Hide(exec.Command("rundll32", "url.dll,FileProtocolHandler", u)).Start()
}

func OpenFolder(dir string) {
	exec.Command("explorer.exe", dir).Start()
}

// OpenApp shows the UI in a chromeless Edge window when available, else the default browser.
func OpenApp(u string) {
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
	} {
		if _, err := os.Stat(p); err == nil {
			exec.Command(p, "--app="+u, "--window-size=900,700").Start()
			return
		}
	}
	OpenURL(u)
}

// AttachConsole lets a GUI-subsystem build print to the terminal it was started from (command-line mode).
func AttachConsole() {
	if r, _, _ := kernel32.NewProc("AttachConsole").Call(^uintptr(0)); r == 0 {
		return
	}
	if _, err := os.Stdout.Stat(); err != nil { // not redirected: use the console
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout, os.Stderr = f, f
		}
	}
}
