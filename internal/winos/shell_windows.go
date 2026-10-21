package winos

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

// ShellEnabled reports whether the Explorer right-click entries are installed.
func ShellEnabled() bool {
	return Hide(exec.Command("reg", "query", shellConvert)).Run() == nil
}

// SetShell adds or removes the Explorer right-click entries and the "Send to" shortcuts (per-user, no admin).
func SetShell(on bool) {
	if !on {
		Hide(exec.Command("reg", "delete", shellConvert, "/f")).Run()
		Hide(exec.Command("reg", "delete", shellSend, "/f")).Run()
		os.Remove(filepath.Join(sendToDir(), "Instalink - convert.lnk"))
		os.Remove(filepath.Join(sendToDir(), "Instalink - send to phone.lnk"))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	add := func(key, label, cmd string) {
		Hide(exec.Command("reg", "add", key, "/ve", "/d", label, "/f")).Run()
		Hide(exec.Command("reg", "add", key, "/v", "Icon", "/d", exe, "/f")).Run()
		Hide(exec.Command("reg", "add", key+`\command`, "/ve", "/d", cmd, "/f")).Run()
	}
	add(shellConvert, "Convert with Instalink", `"`+exe+`" "%1"`)
	add(shellSend, "Send to phone (Instalink)", `"`+exe+`" --send "%1"`)

	lnk := func(name, args string) {
		ps := `$s=(New-Object -ComObject WScript.Shell).CreateShortcut('` + filepath.Join(sendToDir(), name) + `');` +
			`$s.TargetPath='` + exe + `';$s.Arguments='` + args + `';$s.IconLocation='` + exe + `';$s.Save()`
		Hide(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)).Run()
	}
	lnk("Instalink - convert.lnk", "")
	lnk("Instalink - send to phone.lnk", "--send")
}
