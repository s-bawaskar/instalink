package app

import (
	"fmt"
	"os"

	"instalink/internal/winos"

	"fyne.io/systray"
)

var settingsChangedCh = make(chan struct{}, 1)

// settingsChanged tells the tray to refresh its checkboxes.
func settingsChanged() {
	select {
	case settingsChangedCh <- struct{}{}:
	default:
	}
}

func (sv *Server) appURL(hash string) string {
	return fmt.Sprintf("http://localhost:%d/%s", sv.port, hash)
}

func (sv *Server) sendClipboardToPhone() {
	if t := winos.ClipGet(); t != "" {
		sv.addText(t, "laptop")
	}
}

// RunDesktop owns the main thread: tray icon, menu and global hotkeys. It returns when the user quits.
func (sv *Server) RunDesktop() {
	winos.RegisterHotkeys(map[rune]func(){
		'N': func() { winos.OpenApp(sv.appURL("#quicknote")) }, // Ctrl+Alt+N
		'C': sv.sendClipboardToPhone,                           // Ctrl+Alt+C
	})

	systray.Run(func() {
		systray.SetIcon(iconICO())
		systray.SetTitle("Instalink")
		systray.SetTooltip("Instalink — phone ↔ PC")

		mOpen := systray.AddMenuItem("Open Instalink", "")
		mNote := systray.AddMenuItem("Quick note  (Ctrl+Alt+N)", "")
		mClip := systray.AddMenuItem("Send clipboard to phone  (Ctrl+Alt+C)", "")
		systray.AddSeparator()
		mRecv := systray.AddMenuItem("Open received files", "")
		mWatch := systray.AddMenuItem("Open send folder", "Drop files here to send them to your phone")
		systray.AddSeparator()
		mAuto := systray.AddMenuItemCheckbox("Start with Windows", "", winos.AutostartEnabled())
		mOpenLinks := systray.AddMenuItemCheckbox("Open links from phone automatically", "", false)
		mSync := systray.AddMenuItemCheckbox("Send copied text to phone", "", false)
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit", "")

		refresh := func() {
			sv.st.mu.Lock()
			s := sv.st.Settings
			sv.st.mu.Unlock()
			setCheck(mOpenLinks, s.AutoOpen)
			setCheck(mSync, s.ClipSync)
			setCheck(mAuto, winos.AutostartEnabled())
		}
		toggle := func(f func(*Settings)) {
			sv.st.mu.Lock()
			f(&sv.st.Settings)
			sv.st.save()
			sv.st.mu.Unlock()
			refresh()
		}
		refresh()

		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					winos.OpenApp(sv.appURL(""))
				case <-mNote.ClickedCh:
					winos.OpenApp(sv.appURL("#quicknote"))
				case <-mClip.ClickedCh:
					sv.sendClipboardToPhone()
				case <-mRecv.ClickedCh:
					sv.st.mu.Lock()
					d := sv.st.Settings.FilesDir
					sv.st.mu.Unlock()
					os.MkdirAll(d, 0o755)
					winos.OpenFolder(d)
				case <-mWatch.ClickedCh:
					sv.st.mu.Lock()
					d := sv.st.Settings.WatchDir
					sv.st.mu.Unlock()
					os.MkdirAll(d, 0o755)
					winos.OpenFolder(d)
				case <-mAuto.ClickedCh:
					winos.SetAutostart(!winos.AutostartEnabled())
					refresh()
				case <-mOpenLinks.ClickedCh:
					toggle(func(s *Settings) { s.AutoOpen = !s.AutoOpen })
				case <-mSync.ClickedCh:
					toggle(func(s *Settings) { s.ClipSync = !s.ClipSync })
				case <-settingsChangedCh:
					refresh()
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, func() {})
}

func setCheck(m *systray.MenuItem, on bool) {
	if on {
		m.Check()
	} else {
		m.Uncheck()
	}
}
