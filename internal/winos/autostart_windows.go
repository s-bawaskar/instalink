package winos

import (
	"os"
	"os/exec"
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func AutostartEnabled() bool {
	return Hide(exec.Command("reg", "query", runKey, "/v", "Instalink")).Run() == nil
}

func SetAutostart(on bool) {
	if on {
		exe, _ := os.Executable()
		Hide(exec.Command("reg", "add", runKey, "/v", "Instalink", "/t", "REG_SZ", "/d", `"`+exe+`"`, "/f")).Run()
	} else {
		Hide(exec.Command("reg", "delete", runKey, "/v", "Instalink", "/f")).Run()
	}
}
