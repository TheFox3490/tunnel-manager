package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"os"
	"path/filepath"
	"testing"
	"tunnel-manager/internal/instance"
)

func TestSwitchConfirmation(t *testing.T) {
	a := demoDesktop{test.NewApp()}
	defer a.Quit()
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Demo"))
	f.paths.Portable = t.TempDir() + "/config.json"
	f.paths.User = t.TempDir() + "/config.json"
	f.build(a)
	f.render()
	path := filepath.Join(t.TempDir(), "other.json")
	if err := os.WriteFile(path, example, 0600); err != nil {
		t.Fatal(err)
	}
	for _, ok := range []bool{false, true} {
		f.repeatLaunch(instance.Request{Explicit: path})
		if !f.switching || f.source.Path != "" {
			t.Fatal("switched without confirmation")
		}
		var buttons []*widget.Button
		var visit func(fyne.CanvasObject)
		visit = func(o fyne.CanvasObject) {
			switch c := o.(type) {
			case *fyne.Container:
				for _, child := range c.Objects {
					visit(child)
				}
			case *widget.Button:
				buttons = append(buttons, c)
			case fyne.Widget:
				for _, child := range test.WidgetRenderer(c).Objects() {
					visit(child)
				}
			}
		}
		visit(f.window.Canvas().Overlays().Top())
		if len(buttons) != 2 {
			t.Fatal("confirmation buttons")
		}
		if ok {
			buttons[1].OnTapped()
		} else {
			buttons[0].OnTapped()
		}
		if f.switching || (f.source.Path == path) != ok {
			t.Fatal("switch", ok, f.source.Path)
		}
	}
	f.repeatLaunch(instance.Request{Explicit: path})
	if f.switching || f.run != nil {
		t.Fatal("duplicate launch")
	}
}
