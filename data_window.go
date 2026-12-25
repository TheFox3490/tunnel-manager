package main

import (
	"time"

	"tunnel-manager/internal/config"
	"tunnel-manager/internal/vault"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type dataForm struct {
	fyne.Window
	notice   notice
	entry    *widget.Entry
	revealed *widget.Label
	auto     *widget.Check
	busy     bool
	checks   []func()
}

func (f *application) closeData() {
	if w := f.dataWindow; w != nil {
		f.dataWindow = nil
		w.wipe()
		w.Close()
	}
}

func (w *dataForm) wipe() {
	w.notice.clear()
	if w.entry != nil {
		w.entry.SetText("")
		w.entry = nil
	}
	if w.revealed != nil {
		w.revealed.SetText("")
		w.revealed = nil
	}
}

func (f *application) showData() {
	if f.problem != nil {
		return
	}
	if f.dataWindow == nil {
		w := &dataForm{Window: fyne.CurrentApp().NewWindow("Данные стенда")}
		f.dataWindow = w
		w.SetOnClosed(func() {
			w.wipe()
			if f.dataWindow == w {
				f.dataWindow = nil
			}
		})
		macShortcuts(w.Window, w.Close)
		w.build(f)
		go func() {
			for _, check := range w.checks {
				check()
			}
		}()
		w.Resize(fyne.NewSize(520, 568))
	}
	f.dataWindow.Show()
	f.dataWindow.RequestFocus()
}

func wrapped(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapBreak
	return l
}

func (w *dataForm) build(f *application) {
	title := wrapped(f.profile.Name)
	title.TextStyle.Bold = true
	title.SizeName = theme.SizeNameHeadingText
	body := container.NewVBox()
	fields := f.profile.DataFields()
	if f.source.SchemaVersion == 1 && f.profile.Web.PasswordRef == "" {
		// Empty ID is reserved for the local legacy slot and cannot occur in fields.
		fields = append(fields, config.Field{Label: "Пароль сайта", Type: "secret"})
	}
	if len(fields) == 0 {
		body.Add(wrapped("В этом профиле нет дополнительных полей."))
	}
	for _, field := range fields {
		if len(body.Objects) > 0 {
			body.Add(widget.NewSeparator())
		}
		name := wrapped(field.Label)
		name.TextStyle.Bold = true
		if field.Type == "text" {
			value := wrapped(field.Value)
			copyText := widget.NewButtonWithIcon("Копировать", theme.ContentCopyIcon(), func() {
				cb := fyne.CurrentApp().Clipboard()
				cb.SetContent(field.Value)
				if cb.Content() == field.Value {
					w.notice.success("Текст скопирован", 3*time.Second)
				} else {
					w.error("Буфер обмена недоступен")
				}
			})
			body.Add(container.NewBorder(nil, nil, nil, widget.NewLabel("Текст"), name))
			body.Add(container.NewBorder(nil, nil, nil, copyText, value))
			continue
		}
		web := field.ID == f.profile.Web.PasswordRef
		kind := "Секрет"
		if web {
			kind = "Пароль сайта"
		}
		body.Add(container.NewBorder(nil, nil, nil, widget.NewLabel(kind), name))
		body.Add(w.secretRow(f, field, web))
	}
	if f.source.Path == "" {
		body.Add(wrapped("В деморежиме сохранение секретов отключено."))
	}
	w.SetContent(container.NewPadded(container.NewBorder(title, w.notice.row(), nil, nil, container.NewVScroll(body))))
}

func (w *dataForm) error(msg string) {
	w.notice.clear()
	w.notice.text.Text = msg
	w.notice.text.Color = theme.ErrorColor()
	w.notice.text.Refresh()
}

func (w *dataForm) secretRow(f *application, field config.Field, web bool) fyne.CanvasObject {
	if !vault.Supported {
		return wrapped("Хранилище недоступно")
	}
	if f.source.Path == "" {
		return wrapped("Не задан")
	}
	id := f.fieldAccount(field.ID)
	status := wrapped("Проверяем наличие записи…")
	row := container.NewVBox(status)
	actions := container.NewVBox()
	row.Add(actions)
	if web {
		w.auto = widget.NewCheck("Копировать пароль после проверки сайта", nil)
		w.auto.SetChecked(f.prefs.Bool("autocopy." + id))
		w.auto.OnChanged = func(enabled bool) {
			if f.dataWindow == w {
				f.prefs.SetBool("autocopy."+id, enabled)
			}
		}
		w.auto.Disable()
		row.Add(w.auto)
		row.Add(wrapped("Буфер очистится через 60 с или при отключении.\nНовые записи останутся в буфере."))
	}
	var update func(bool, error)
	current := func() bool { return f.dataWindow == w }
	work := func(op func() ([]byte, error), done func([]byte, error)) {
		if !current() {
			return
		}
		if w.busy {
			w.error("Дождитесь завершения операции")
			return
		}
		w.busy = true
		go func() {
			value, err := op()
			fyne.Do(func() {
				defer clear(value)
				w.busy = false
				if current() {
					done(value, err)
				}
			})
		}()
	}
	save := func() {
		if w.busy {
			w.error("Дождитесь завершения операции")
			return
		}
		entry := widget.NewPasswordEntry()
		entry.SetPlaceHolder("Введите новое значение")
		w.entry = entry
		d := dialog.NewForm("Сохранить в Связке ключей", "Сохранить", "Отмена", []*widget.FormItem{widget.NewFormItem("Значение", entry)}, func(ok bool) {
			secret := []byte(entry.Text)
			entry.SetText("")
			w.entry = nil
			if !ok || !current() || w.busy {
				clear(secret)
				return
			}
			if len(secret) == 0 {
				w.error("Введите непустое значение")
				return
			}
			work(func() ([]byte, error) { defer clear(secret); return nil, vault.Save(id, secret) }, func(_ []byte, err error) {
				if err != nil {
					w.error("Не удалось сохранить секрет")
					return
				}
				update(true, nil)
				w.notice.success("Сохранено в Связке ключей", 5*time.Second)
			})
		}, w.Window)
		d.Resize(fyne.NewSize(410, 180))
		d.Show()
		w.Canvas().Focus(entry)
	}
	read := func(show bool) {
		generation := f.clip.generation
		work(func() ([]byte, error) { return vault.Read(id) }, func(value []byte, err error) {
			if err != nil {
				update(false, err)
				return
			}
			if show {
				l := wrapped(string(value))
				w.revealed = l
				d := dialog.NewCustom("Секрет", "Скрыть", container.NewVScroll(l), w.Window)
				d.SetOnClosed(func() { l.SetText(""); w.revealed = nil })
				d.Resize(fyne.NewSize(410, 185))
				d.Show()
			} else if generation != f.clip.generation {
				return
			} else if f.clip.copy(value) {
				w.notice.success("Скопировано на 60 секунд", 3*time.Second)
			} else {
				w.error("Буфер обмена недоступен")
			}
		})
	}
	forget := func() {
		dialog.ShowConfirm("Удалить секрет?", "Значение будет удалено из Связки ключей.", func(ok bool) {
			if ok {
				work(func() ([]byte, error) { return nil, vault.Forget(id) }, func(_ []byte, err error) {
					if err != nil {
						w.error("Не удалось удалить секрет")
						return
					}
					f.clip.clear()
					if web {
						w.auto.SetChecked(false)
						f.prefs.RemoveValue("autocopy." + id)
					}
					update(false, nil)
					w.notice.success("Секрет удалён", 5*time.Second)
				})
			}
		}, w.Window)
	}
	update = func(saved bool, err error) {
		actions.RemoveAll()
		if web {
			w.auto.Disable()
		}
		if err != nil {
			status.SetText("Хранилище недоступно")
			return
		}
		if !saved {
			if web {
				w.auto.SetChecked(false)
			}
			status.SetText("Не задан")
			actions.Add(widget.NewButton("Задать", save))
			return
		}
		if web {
			w.auto.Enable()
		}
		status.SetText("Сохранён · ••••••••")
		actions.Add(container.NewGridWithColumns(4, widget.NewButton("Показать", func() { read(true) }), widget.NewButton("Копировать", func() { read(false) }), widget.NewButton("Заменить", save), widget.NewButton("Удалить", forget)))
	}
	w.checks = append(w.checks, func() {
		saved, err := vault.Has(id)
		fyne.Do(func() {
			if current() {
				update(saved, err)
			}
		})
	})
	return row
}

// Only the first successful check of a manual session or a verified relaunch calls this.
func (f *application) openVerified(open bool) {
	ref := f.profile.Web.PasswordRef
	id := f.fieldAccount(ref)
	if (ref == "" && f.source.SchemaVersion != 1) || !vault.Supported || !f.prefs.Bool("autocopy."+id) {
		if open {
			f.launchBrowser()
		}
		return
	}
	run, since := f.run, f.since
	generation := f.clip.generation
	go func() {
		value, err := vault.Read(id)
		fyne.Do(func() {
			defer clear(value)
			if f.phase != online || f.run != run || f.since != since {
				return
			}
			if generation == f.clip.generation && f.prefs.Bool("autocopy."+id) {
				if err == nil && f.clip.copy(value) {
					previous := f.note.Text
					const copied = "Пароль скопирован на 60 с. Вставьте его на сайте."
					f.note.SetText(copied)
					f.clip.onClear = func() {
						if f.note.Text == copied && f.run == run {
							f.note.SetText(previous)
						}
					}
				} else {
					f.note.SetText("Не удалось скопировать пароль. Введите его на сайте.")
				}
			}
			if open {
				f.launchBrowser()
			}
		})
	}()
}
