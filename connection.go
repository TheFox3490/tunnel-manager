package main

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"time"

	"tunnel-manager/internal/adapter"
	"tunnel-manager/internal/tunnel"
	"tunnel-manager/internal/vault"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type connection struct {
	retry  chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

func (f *application) message(text string) {
	f.showMessage("Tunnel Manager", text)
}

func (f *application) showMessage(title, text string) {
	f.show()
	if f.messageDialog != nil {
		f.messageDialog.Hide()
	}
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomWithoutButtons(title, container.NewVScroll(label), f.window)
	d.SetButtons([]fyne.CanvasObject{
		widget.NewButton("Диагностика", func() { d.Hide(); f.diagnostics() }),
		widget.NewButton("Закрыть", d.Hide),
	})
	f.messageDialog = d
	d.SetOnClosed(func() {
		if f.messageDialog == d {
			f.messageDialog = nil
		}
	})
	d.Resize(fyne.NewSize(410, 190))
	d.Show()
}

func (f *application) prompt() {
	p := f.profile
	fail := func(err error) {
		f.trace = tunnel.NewTrace(f.device.Name != "")
		f.trace.Finish(err)
		f.refreshReport()
		f.message(err.Error())
	}
	if !f.device.Available() {
		fail(adapter.ErrUnavailable)
		return
	}
	if err := tunnel.ValidateRoute(p, f.device.Name); err != nil {
		fail(err)
		return
	}
	plain, err := tunnel.InspectKey(filepath.Dir(f.source.Path), p.SSH.IdentityFile)
	if err != nil {
		fail(err)
		return
	}
	f.show()
	f.prompting = true
	f.render()
	f.confirmSSH(plain)
}

// Подтверждение временно занимает ту же область, что и главная форма.
func (f *application) confirmSSH(plain tunnel.PlainKey) {
	p := f.profile
	title := widget.NewLabelWithStyle(p.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.SizeName = theme.SizeNameHeadingText
	title.Wrapping = fyne.TextWrapBreak
	wrap := func(s string) *widget.Label {
		l := widget.NewLabel(s)
		l.Wrapping = fyne.TextWrapBreak
		return l
	}
	// Плотные строки оставляют место для длинного отпечатка и предупреждения.
	compact := func(item fyne.CanvasObject) fyne.CanvasObject {
		return container.New(layout.NewCustomPaddedLayout(-2, -2, 0, 0), item)
	}
	rows := container.New(layout.NewFormLayout(),
		widget.NewLabel("SSH"), wrap(fmt.Sprintf("%s@%s:%d", p.SSH.User, p.SSH.Host, p.SSH.Port)),
		widget.NewLabel("Сервис"), wrap(fmt.Sprintf("%s:%d", p.Forward.TargetHost, p.Forward.TargetPort)),
		widget.NewLabel("Браузер"), wrap(p.Web.URL),
		widget.NewLabel("Ключ"), wrap(p.SSH.IdentityFile))
	for i, item := range rows.Objects {
		rows.Objects[i] = compact(item)
	}
	fingerprint := wrap("Отпечаток · " + p.SSH.HostKeySHA256)
	fingerprint.SizeName = theme.SizeNameCaptionText
	details := container.New(layout.NewCustomPaddedVBoxLayout(0), title, rows, fingerprint)
	if f.source.SchemaVersion == 1 || p.Web.PasswordRef != "" {
		data := widget.NewButton("Пароль сайта и данные стенда", f.showData)
		data.Importance = widget.LowImportance
		details.Add(data)
	}

	pass := widget.NewPasswordEntry()
	pass.SetPlaceHolder("Фраза SSH-ключа")
	saved := !plain.Present() && vault.Supported && f.prefs.Bool("saved."+f.account())
	save := widget.NewCheck("Сохранить фразу в Связке ключей", nil)
	if saved {
		pass.SetPlaceHolder("Пусто — взять из Связки ключей")
		save.SetText("Обновить фразу в Связке ключей")
	}
	if !vault.Supported {
		save.Hide()
	}
	var credentials fyne.CanvasObject = container.NewVBox(pass, save)
	if plain.Present() {
		warning := widget.NewLabel("Ключ без парольной фразы. Любой, у кого есть копия файла, может войти.")
		warning.Wrapping = fyne.TextWrapWord
		warning.Resize(fyne.NewSize(f.window.Canvas().Size().Width-92, 56))
		credentials = container.NewBorder(nil, nil, container.NewCenter(widget.NewIcon(theme.WarningIcon())), nil, warning)
	}
	c := f.window.Canvas()
	previous, previousKey := f.window.Content(), c.OnTypedKey()
	finish := func(ok bool) {
		if !f.prompting {
			return
		}
		secret := []byte(pass.Text)
		pass.SetText("")
		f.prompting = false
		f.cancelPrompt = nil
		c.Unfocus()
		c.SetOnTypedKey(previousKey)
		f.window.SetContent(previous)
		f.render()
		if !ok {
			clear(secret)
			return
		}
		if !plain.Present() && len(secret) == 0 && !saved {
			f.message("Введите фразу для расшифровки SSH-ключа.")
			return
		}
		f.startSSH(secret, !plain.Present() && save.Checked && len(secret) > 0, plain)
	}
	f.cancelPrompt = func() { finish(false) }
	cancel := widget.NewButton("Отмена", f.cancelPrompt)
	confirm := widget.NewButton("Подключить", func() { finish(true) })
	confirm.Importance = widget.HighImportance
	actions := container.NewGridWithColumns(2, cancel, confirm)
	footer := container.New(layout.NewCustomPaddedVBoxLayout(8), credentials, actions)
	content := container.NewBorder(nil, footer, nil, nil, container.NewVScroll(details))
	f.window.SetContent(container.New(layout.NewCustomPaddedLayout(4, 12, 18, 18), content))
	c.SetOnTypedKey(func(e *fyne.KeyEvent) {
		if e.Name == fyne.KeyEscape {
			finish(false)
			return
		}
		if previousKey != nil {
			previousKey(e)
		}
	})
	if !plain.Present() {
		c.Focus(pass)
	}
}

func (f *application) startSSH(pass []byte, remember bool, plain tunnel.PlainKey) {
	ctx, cancel := context.WithCancel(context.Background())
	run := &connection{cancel: cancel, done: make(chan struct{}), retry: make(chan struct{}, 1)}
	f.run = run
	f.phase = connecting
	p, dir := f.profile, filepath.Dir(f.source.Path)
	open, retry := f.localFlag("open", p.OpenOnConnect), f.localFlag("retry", p.AutoReconnect)
	p.AutoReconnect = &retry
	trace := tunnel.NewTrace(f.device.Name != "")
	f.trace = trace
	// Несколько событий SSH за один кадр требуют только одной перерисовки.
	var pending atomic.Bool
	trace.OnChange = func() {
		if pending.Swap(true) {
			return
		}
		fyne.Do(func() {
			pending.Store(false)
			if f.trace == trace {
				f.refreshReport()
			}
		})
	}
	f.render()
	account, dev := f.account(), f.device
	note := f.note.Text
	update := func(fn func()) {
		fyne.Do(func() {
			if f.run == run && ctx.Err() == nil {
				fn()
			}
		})
	}
	opts := tunnel.Options{Trace: trace, ApprovedPlainKey: plain, Device: dev, RetryNow: run.retry, Waiting: func(n, left int, reason error) {
		update(func() {
			if f.phase != recovering {
				if f.timer != nil {
					f.timer.Stop()
					f.timer = nil
				}
				f.clip.clear()
				f.phase = recovering
				f.render()
			}
			why := "SSH недоступен"
			if reason == tunnel.ErrSite {
				why = "Сайт недоступен"
			}
			f.note.SetText(fmt.Sprintf("%s · Попытка %d через %d с", why, n, left))
		})
	}}
	go func() {
		var err error
		if len(pass) == 0 && !plain.Present() {
			pass, err = vault.Read(account)
		}
		var copyForSave []byte
		if remember {
			copyForSave = append([]byte(nil), pass...)
		}
		opened := false
		if err == nil && ctx.Err() == nil {
			err = tunnel.Maintain(ctx, dir, p, pass, opts, func(stage tunnel.Stage) {
				if stage == tunnel.Checking && len(copyForSave) > 0 && ctx.Err() == nil {
					saveErr := vault.Save(account, copyForSave)
					clear(copyForSave)
					copyForSave = nil
					fyne.Do(func() {
						if saveErr != nil {
							if f.account() != account {
								return
							}
							f.message(saveErr.Error())
							return
						}
						f.prefs.SetBool("saved."+account, true)
						if f.account() == account {
							f.refreshSettings("")
						}
					})
				}
				update(func() {
					f.note.SetText(note)
					switch stage {
					case tunnel.Reconnecting:
						f.phase = connecting
					case tunnel.Checking:
						f.phase = checking
					case tunnel.Ready:
						f.phase = online
						f.since = time.Now()
					}
					f.render()
					if stage == tunnel.Ready && !opened {
						opened = true
						f.openVerified(open)
					}
				})
			})
		}
		clear(copyForSave)
		clear(pass)
		trace.Finish(err)
		close(run.done)
		fyne.Do(func() {
			if f.run != run {
				return
			}
			cancelled := ctx.Err() != nil
			cancel()
			if f.timer != nil {
				f.timer.Stop()
				f.timer = nil
			}
			f.clip.clear()
			f.run = nil
			f.session = session{}
			f.note.SetText(note)
			f.render()
			if next := f.afterStop; next != nil {
				f.afterStop = nil
				next()
				return
			}
			if !cancelled && err != nil {
				if err == tunnel.ErrSSH {
					f.showMessage("Не удалось подключиться по SSH", advice(trace.Snapshot()))
				} else if err == tunnel.ErrPort {
					f.message(fmt.Sprintf("PORT_BUSY · Порт 127.0.0.1:%d занят или недоступен. Проверьте, не использует ли его другая программа.", p.Forward.ListenPort))
				} else {
					f.message(err.Error())
				}
			}
		})
	}()
}

func (f *application) launchBrowser() {
	u, err := url.Parse(f.profile.Web.URL)
	if err != nil || fyne.CurrentApp().OpenURL(u) != nil {
		f.trace.BrowserFailed()
		f.message("BROWSER_FAILED · Откройте адрес из окна вручную.")
	}
}
