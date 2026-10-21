package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

const (
	shellConvert = `HKCU\Software\Classes\*\shell\Instalink.Convert`
	shellSend    = `HKCU\Software\Classes\*\shell\Instalink.Send`
)

func sendToDir() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\SendTo`)
}

func shellEnabled() bool {
	return hidden(exec.Command("reg", "query", shellConvert)).Run() == nil
}

// setShell adds or removes the Explorer right-click entries and the "Send to" shortcuts (per-user, no admin).
func setShell(on bool) {
	if !on {
		hidden(exec.Command("reg", "delete", shellConvert, "/f")).Run()
		hidden(exec.Command("reg", "delete", shellSend, "/f")).Run()
		os.Remove(filepath.Join(sendToDir(), "Instalink - convert.lnk"))
		os.Remove(filepath.Join(sendToDir(), "Instalink - send to phone.lnk"))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	add := func(key, label, cmd string) {
		hidden(exec.Command("reg", "add", key, "/ve", "/d", label, "/f")).Run()
		hidden(exec.Command("reg", "add", key, "/v", "Icon", "/d", exe, "/f")).Run()
		hidden(exec.Command("reg", "add", key+`\command`, "/ve", "/d", cmd, "/f")).Run()
	}
	add(shellConvert, "Convert with Instalink", `"`+exe+`" "%1"`)
	add(shellSend, "Send to phone (Instalink)", `"`+exe+`" --send "%1"`)

	lnk := func(name, args string) {
		ps := `$s=(New-Object -ComObject WScript.Shell).CreateShortcut('` + filepath.Join(sendToDir(), name) + `');` +
			`$s.TargetPath='` + exe + `';$s.Arguments='` + args + `';$s.IconLocation='` + exe + `';$s.Save()`
		hidden(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)).Run()
	}
	lnk("Instalink - convert.lnk", "")
	lnk("Instalink - send to phone.lnk", "--send")
}
