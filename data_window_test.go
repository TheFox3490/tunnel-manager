package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"strings"
	"testing"
	"time"
	"tunnel-manager/internal/config"
)

func TestDataSeparation(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	f := newApplication(a.NewWindow("Demo"))
	f.source.Path = "/demo"
	f.profile.ID = "one"
	f.profile.Web.PasswordRef = "web"
	f.profile.Fields = []config.Field{{ID: "web", Label: "secret-sentinel", Type: "secret"}, {ID: "login", Label: "login", Type: "text", Value: "login-sentinel"}}
	original := f.fieldAccount("web")
	f.profile.Fields[0].Label = "new"
	if original != f.fieldAccount("web") || original == f.account() || original == f.fieldAccount("key") {
		t.Fatal("field identity")
	}
	for _, change := range []func(){func() { f.profile.Web.PasswordRef = "key" }, func() { f.profile.ID = "two" }, func() { f.profile.SSH.HostKeySHA256 = "other" }, func() { f.profile.Forward.TargetHost = "other" }, func() { f.source.Path = "/other" }, func() { f.profile.Fields[1].Value = "other" }} {
		p, path := f.profile, f.source.Path
		change()
		if f.fieldAccount("web") == original {
			t.Fatal("secret shared")
		}
		f.profile, f.source.Path = p, path
	}
	if report, _ := f.report(); strings.Contains(report, "sentinel") {
		t.Fatal("data leaked")
	}
}

func TestDataHide(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Demo"))
	f.paths.Portable = t.TempDir() + "/config.json"
	f.paths.User = t.TempDir() + "/config.json"
	f.build(a)
	f.phase = online
	f.since = time.Now()
	f.showData()
	w := f.dataWindow
	f.showData()
	if w != f.dataWindow {
		t.Fatal("duplicate data form")
	}
	entry, l := widget.NewPasswordEntry(), widget.NewLabel("revealed")
	entry.SetText("editing")
	w.entry, w.revealed = entry, l
	f.hide()
	if f.dataWindow != nil || entry.Text != "" || l.Text != "" {
		t.Fatal("secret remains visible")
	}
}
