package main

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"tunnel-manager/internal/tunnel"
)

func TestWindowsShareSession(t *testing.T) {
	a := demoDesktop{test.NewApp()}
	defer a.Quit()
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Demo"))
	f.paths.Portable = t.TempDir() + "/config.json"
	f.paths.User = t.TempDir() + "/config.json"
	f.build(a)
	f.render()
	f.configure()
	f.diagnostics()
	settings, report := f.settingsWindow, f.reportWindow
	f.configure()
	f.diagnostics()
	if settings != f.settingsWindow || report != f.reportWindow {
		t.Fatal("duplicate window")
	}
	f.trayAction.Action()
	if settings != f.settingsWindow || !settings.lock.Visible() || !strings.Contains(report.preview.Text, "connecting") {
		t.Fatal("inconsistent on connect")
	}
	for _, control := range settings.controls {
		if !control.Disabled() {
			t.Fatal("unlocked during connect")
		}
	}
	f.hide()
	f.show()
	f.trayAction.Action()
	if settings.lock.Visible() || !strings.Contains(report.preview.Text, "idle") {
		t.Fatal("stale after disconnect")
	}
	for _, control := range settings.controls {
		if control.Disabled() {
			t.Fatal("still disabled")
		}
	}
	f.save(f.paths.User, example, false)
	f.trace = tunnel.NewTrace(true)
	f.trace.OnChange = f.refreshReport
	f.trace.BrowserFailed()
	if !strings.Contains(report.preview.Text, "BROWSER_FAILED") {
		t.Fatal("report missed update")
	}
	f.prompting = true
	f.render()
	if !settings.lock.Visible() {
		t.Fatal("editing allowed in prompt")
	}
	f.prompting = false
	f.render()
	settings.Close()
	if f.settingsWindow != nil || f.reportWindow != report {
		t.Fatal("settings closed other windows")
	}
	report.Close()
	if f.reportWindow != nil {
		t.Fatal("report retained")
	}
	f.trace.BrowserFailed()
	if f.reportWindow != nil {
		t.Fatal("reopened on event")
	}
}

func TestNoticeReplaced(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	var n notice
	n.row()
	defer n.clear()
	n.success("old", time.Hour)
	id := n.generation
	n.success("new", time.Hour)
	n.dismiss(id)
	if !strings.Contains(n.text.Text, "new") {
		t.Fatal("previous timer cleared new status")
	}
	n.dismiss(n.generation)
	if n.text.Text != "" {
		t.Fatal("did not fade")
	}
}
