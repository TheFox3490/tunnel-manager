package main

import (
	_ "embed"
	"errors"
	"io"
	"os"

	"tunnel-manager/internal/config"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

//go:embed examples/demo.example.json
var example []byte

func (f *application) load() {
	f.closeData()
	f.clip.clear()
	if f.paths.Explicit != "" || f.paths.Portable != "" || f.problem == nil {
		f.source, f.problem = f.paths.Load(example)
	}
	f.badge.SetText("SSH")
	f.note.SetText("Ключ берётся из папки с файлом config.json.")
	if f.source.Path == "" && f.problem == nil {
		f.badge.SetText("ДЕМО")
		f.note.SetText("Имитация подключения. Сеть и ключи не используются.")
	}
	f.heading.RemoveAll()
	f.picker = nil
	if f.problem != nil {
		f.profile = config.Profile{Name: "Tunnel Manager"}
		f.heading.Add(widget.NewLabel("Tunnel Manager"))
		f.details.SetText(f.problem.Error())
		f.network.OnChanged = nil
		f.network.ClearSelected()
		f.network.SetOptions(nil)
		return
	}
	preferred := f.source.DefaultProfile
	if f.selectedPath == f.source.Path {
		for _, p := range f.source.Profiles {
			if p.ID == f.selectedID {
				preferred = p.ID
				break
			}
		}
	}
	f.selectedPath, f.selectedID = f.source.Path, preferred
	options := []string{}
	for _, p := range f.source.Profiles {
		options = append(options, p.Name+" ("+p.ID+")")
		if p.ID == preferred {
			f.profile = p
		}
	}
	f.listAdapters()
	f.details.SetText(f.profile.Web.URL)
	if len(options) == 1 {
		title := widget.NewLabelWithStyle(f.profile.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		title.SizeName = theme.SizeNameHeadingText
		title.Truncation = fyne.TextTruncateEllipsis
		f.heading.Add(title)
		return
	}
	f.picker = widget.NewSelect(options, func(value string) {
		if !f.editable() {
			return
		}
		for i, name := range options {
			if name == value {
				if f.selectedID == f.source.Profiles[i].ID {
					return
				}
				f.closeData()
				f.clip.clear()
				f.profile = f.source.Profiles[i]
				f.selectedID = f.profile.ID
				f.trace = nil
				f.refreshSettings("")
				f.listAdapters()
				f.details.SetText(f.profile.Web.URL)
				f.render()
				return
			}
		}
	})
	f.picker.SetSelected(f.profile.Name + " (" + f.profile.ID + ")")
	f.heading.Add(f.picker)
}

func (f *application) reload() {
	if !f.editable() {
		return
	}
	old, path, account := f.selectedID, f.selectedPath, f.account()
	f.load()
	if account != f.account() || f.problem != nil {
		f.trace = nil
	}
	f.render()
	msg := "Настройки обновлены"
	if f.problem != nil {
		msg = f.problem.Error()
	} else if old != f.profile.ID || path != f.source.Path {
		msg = "Профиль изменён. Проверьте выбор"
		f.trace = nil
	}
	f.refreshSettings(msg)
}

func (f *application) settingsParent() fyne.Window {
	if f.settingsWindow != nil {
		return f.settingsWindow.Window
	}
	return f.window
}

func (f *application) save(path string, data []byte, replace bool) {
	if !f.editable() {
		dialog.ShowInformation("Настройки", "Сначала отключитесь от стенда.", f.settingsParent())
		return
	}
	if err := config.Save(path, data, replace); err != nil {
		dialog.ShowError(err, f.settingsParent())
		return
	}
	f.reload()
}

func (f *application) importUser() {
	owner, account := f.settingsWindow, f.account()
	valid := func() bool { return f.settingsWindow == owner && f.editable() && f.account() == account }
	chooseJSON(f.settingsParent(), func(file io.ReadCloser, err error) {
		if err != nil {
			if !valid() {
				return
			}
			dialog.ShowError(err, f.settingsParent())
			return
		}
		if file == nil {
			return
		}
		defer file.Close()
		if !valid() {
			return
		}
		_, data, err := config.Read(file)
		if err != nil {

			dialog.ShowError(err, f.settingsParent())
			return
		}
		path := f.paths.User
		if _, err = os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			f.save(path, data, false)
			return
		}
		if err != nil {

			dialog.ShowError(err, f.settingsParent())
			return
		}
		dialog.ShowConfirm("Заменить пользовательский config.json?", "Текущие профили будут заменены.\nКлючи не копируются.", func(ok bool) {
			if ok && valid() {
				f.save(path, data, true)
			}
		}, f.settingsParent())
	})
}
