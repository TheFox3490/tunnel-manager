package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"os"
	"strings"
	"testing"
	"time"
)

type demoDesktop struct{ fyne.App }

func (demoDesktop) SetSystemTrayMenu(*fyne.Menu)    {}
func (demoDesktop) SetSystemTrayIcon(fyne.Resource) {}
func (demoDesktop) SetSystemTrayWindow(fyne.Window) {}

func TestWindowAndTray(t *testing.T) {
	a := demoDesktop{test.NewApp()}
	defer a.Quit()
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Demo"))
	f.paths.Portable = t.TempDir() + "/config.json"
	f.paths.User = t.TempDir() + "/config.json"
	f.build(a)
	f.render()
	f.action.OnTapped()
	if f.trayAction.Label != "Отменить" {
		t.Fatal("missing cancel")
	}
	f.trayAction.Action()
	if f.phase != idle || f.timer != nil {
		t.Fatal("cancel failed")
	}
	f.trayAction.Action()
	f.timer.Stop()
	f.advance(time.Now())
	f.advance(time.Now())
	f.render()
	f.hide()
	f.show()
	if f.phase != online {
		t.Fatal("hide interrupted tunnel")
	}
	if f.preview.Disabled() || f.trayPreview.Disabled || f.action.Text != "Отключить" {
		t.Fatal("online controls")
	}
	f.trayAction.Action()
	if !f.preview.Disabled() || !f.trayPreview.Disabled || f.phase != idle {
		t.Fatal("disconnect failed")
	}
}

func TestReloadProfiles(t *testing.T) {
	a := demoDesktop{test.NewApp()}
	defer a.Quit()
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Demo"))
	f.paths.Portable = t.TempDir() + "/config.json"
	f.paths.User = t.TempDir() + "/config.json"
	f.build(a)
	second := `{"name":"Новый","id":"second","forward":{"listenPort":4444},"ssh":{"identityFile":"a.key"},"web":{"url":"http://localhost:4444/"}}`
	data := strings.Replace(string(example), "]", ","+second+"]", 1)
	data = strings.Replace(data, "sample", "second", 1)
	f.save(f.paths.User, []byte(data), false)
	if f.profile.ID != "second" || f.details.Text != "http://localhost:4444/" {
		t.Fatal("wrong default")
	}
	f.configure()
	w := f.settingsWindow
	defer w.Close()
	f.picker.SetSelectedIndex(0)
	f.reload()
	if f.settingsWindow != w || f.settings.Text != "Настройки" {
		t.Fatal("settings replaced")
	}
	if f.profile.ID != "sample" || !strings.Contains(f.trayStatus.Label, f.profile.Name) {
		t.Fatal("wrong selection")
	}
	if err := os.WriteFile(f.paths.Portable, []byte("!"), 0600); err != nil {
		t.Fatal(err)
	}
	f.reload()
	if !f.action.Disabled() || !f.trayAction.Disabled {
		t.Fatal("bad config allowed")
	}
	f.save(f.paths.Portable, example, true)
	if f.action.Disabled() || f.picker != nil || f.source.Path != f.paths.Portable {
		t.Fatal("recovery failed")
	}
}

func TestAdapterSelection(t *testing.T) {
	a := demoDesktop{test.NewApp()}
	defer a.Quit()
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Demo"))
	f.paths.Portable = t.TempDir() + "/config.json"
	f.paths.User = t.TempDir() + "/config.json"
	f.build(a)
	f.render()
	if f.network.Selected != "Как в системе" {
		t.Fatal("missing default")
	}
	key := f.account()
	f.prefs.SetString("adapter."+key, "not-present")
	f.listAdapters()
	if f.device.Name != "not-present" || f.device.Available() {
		t.Fatal("silent fallback")
	}
	f.network.SetSelected("Как в системе")
	if f.device.Name != "" || f.prefs.String("adapter."+key) != "" {
		t.Fatal("selection not cleared")
	}
	f.profile.Network.Mode = "interface"
	f.listAdapters()
	if f.network.Selected != "" {
		t.Fatal("interface must be explicit")
	}
	f.profile.SSH.User += "2"
	if f.account() == key {
		t.Fatal("shared keychain account")
	}
}
