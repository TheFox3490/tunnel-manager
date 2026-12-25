package main

import (
	"os/exec"
	"runtime"
	"time"

	"tunnel-manager/internal/vault"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func (f *application) configure() {
	if f.prompting {
		return
	}
	if f.settingsWindow == nil {
		w := &settingsForm{Window: fyne.CurrentApp().NewWindow("Настройки")}
		w.noticeRow = w.notice.row()
		f.settingsWindow = w
		w.SetOnClosed(func() {
			w.notice.clear()
			if f.settingsWindow == w {
				f.settingsWindow = nil
			}
		})
		macShortcuts(w.Window, w.Close)
		f.refreshSettings("")
		w.Resize(fyne.NewSize(490, 466))
	}
	f.settingsWindow.Show()
	f.settingsWindow.RequestFocus()
}

func (f *application) sourceName() string {
	switch {
	case f.paths.Explicit != "":
		return "Выбранный файл"
	case f.source.Path == "" && f.problem != nil:
		return "Путь недоступен"
	case f.source.Path == "":
		return "Встроенный пример"
	case f.source.Path == f.paths.Portable:
		return "Рядом с приложением"
	default:
		return "Папка пользователя"
	}
}

func (f *application) localFlag(name string, value *bool) bool {
	return f.prefs.BoolWithFallback(name+"."+f.account(), value == nil || *value)
}

func (f *application) refreshSettings(msg string) {
	w := f.settingsWindow
	if w == nil {
		return
	}
	w.rebuild(f, msg)
}

type settingsForm struct {
	fyne.Window
	notice    notice
	noticeRow fyne.CanvasObject
	lock      *widget.Label
	controls  []fyne.Disableable
}

func (w *settingsForm) setEditable(enabled bool) {
	for _, c := range w.controls {
		if enabled {
			c.Enable()
		} else {
			c.Disable()
		}
	}
	if enabled {
		w.lock.Hide()
	} else {
		w.notice.clear()
		w.lock.Show()
	}
}

func (w *settingsForm) rebuild(f *application, msg string) {
	w.notice.clear()
	w.controls = nil
	w.lock = widget.NewLabel("Для изменения настроек отключитесь от стенда")
	w.lock.Alignment = fyne.TextAlignCenter
	title := func(text string) *widget.Label {
		l := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		l.Wrapping = fyne.TextWrapBreak
		return l
	}
	body := container.NewVBox(title("Источник профилей · " + f.sourceName()))
	if path := f.source.Path; path != "" {
		info := widget.NewLabel(path)
		info.Wrapping = fyne.TextWrapBreak
		info.Selectable = true
		body.Add(info)
		if runtime.GOOS == "darwin" {
			body.Add(widget.NewButtonWithIcon("Показать в Finder", theme.FolderOpenIcon(), func() {
				if err := exec.Command("open", "-R", path).Run(); err != nil {
					dialog.ShowInformation("Finder", "Не удалось показать файл. Проверьте путь.", w.Window)
				}
			}))
		}
	}
	firstControl := len(body.Objects)
	if f.paths.Portable != "" || f.paths.Explicit != "" {
		body.Add(widget.NewButtonWithIcon("Перечитать настройки", theme.ViewRefreshIcon(), f.reload))
	}
	if f.problem != nil {
		status := widget.NewLabel(f.problem.Error())
		status.Wrapping = fyne.TextWrapBreak
		status.Importance = widget.DangerImportance
		body.Add(status)
	} else if msg != "" {
		w.notice.success(msg, 5*time.Second)
	}
	account := f.account()
	current := func() bool { return f.settingsWindow == w && f.account() == account }
	if f.problem == nil && f.source.Path != "" {
		body.Add(widget.NewSeparator())
		body.Add(title("На этом компьютере · " + f.profile.Name))
		add := func(label, name string, value *bool) {
			c := widget.NewCheck(label, nil)
			c.SetChecked(f.localFlag(name, value))
			c.OnChanged = func(v bool) {
				if current() && f.editable() {
					w.notice.clear()
					f.prefs.SetBool(name+"."+account, v)
				}
			}
			body.Add(c)
		}
		add("Открывать стенд после подключения", "open", f.profile.OpenOnConnect)
		add("Повторять подключение при сбое или обрыве", "retry", f.profile.AutoReconnect)
		body.Add(widget.NewButton("Вернуть оба значения из файла", func() {
			if !current() || !f.editable() {
				return
			}
			f.prefs.RemoveValue("open." + account)
			f.prefs.RemoveValue("retry." + account)
			f.refreshSettings("Используются значения из файла")
		}))
	}
	if vault.Supported && f.prefs.Bool("saved."+account) {
		body.Add(widget.NewButton("Забыть фразу SSH-ключа", func() {
			dialog.ShowConfirm("Удалить фразу из Связки ключей?", "При новом входе потребуется фраза SSH.", func(ok bool) {
				if !ok || !current() || !f.editable() {
					return
				}
				go func() {
					err := vault.Forget(account)
					fyne.Do(func() {
						if err != nil {
							if current() {
								dialog.ShowError(err, w.Window)
							}
							return
						}
						f.prefs.RemoveValue("saved." + account)
						if current() {
							f.refreshSettings("Фраза удалена из Связки ключей")
						}
					})
				}()
			}, w.Window)
		}))
	}
	if f.paths.Portable != "" {
		if f.paths.Explicit == "" && f.paths.User != "" && f.source.Path != f.paths.Portable {
			body.Add(widget.NewButton("Импортировать JSON в папку пользователя", func() { f.importUser() }))
		}
		if f.source.Path == "" && f.problem == nil {
			body.Add(widget.NewButton("Сохранить пример рядом с приложением", func() { f.save(f.paths.Portable, example, false) }))
			if f.paths.User != "" {
				body.Add(widget.NewButton("Сохранить пример в папке пользователя", func() { f.save(f.paths.User, example, false) }))
			}
		}
	}
	for _, item := range body.Objects[firstControl:] {
		if c, ok := item.(fyne.Disableable); ok {
			w.controls = append(w.controls, c)
		}
	}
	w.setEditable(f.editable())
	footer := container.NewStack(w.noticeRow, w.lock)
	w.SetContent(container.NewPadded(container.NewBorder(nil, footer, nil, nil, container.NewVScroll(body))))
}
