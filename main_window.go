package main

import (
	"fmt"
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const traySVG = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="#000" d="M1 21V13a11 11 0 0 1 22 0v8h-3v-8a8 8 0 0 0-16 0v8zM6 21v-8a6 6 0 0 1 12 0v8h-3v-8a3 3 0 0 0-6 0v8z"/></svg>`

type mainWindow struct {
	network                             *widget.Select
	refresh                             *widget.Button
	badge, note                         *widget.Label
	heading                             *fyne.Container
	details                             *widget.Label
	settings                            *widget.Button
	picker                              *widget.Select
	window                              fyne.Window
	status, elapsed                     *widget.Label
	dot                                 *canvas.Circle
	data                                *widget.Button
	action, preview                     *widget.Button
	menu                                *fyne.Menu
	trayStatus, trayAction, trayPreview *fyne.MenuItem
	timer                               *time.Timer
}

func (f *application) build(a fyne.App) {
	f.status = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	f.elapsed = widget.NewLabelWithStyle("", fyne.TextAlignTrailing, fyne.TextStyle{Monospace: true})
	f.dot = canvas.NewCircle(theme.DisabledColor())
	row := container.NewHBox(container.NewCenter(container.NewGridWrap(fyne.NewSize(10, 10), f.dot)), f.status, layout.NewSpacer(), f.elapsed)
	f.action = widget.NewButton("", f.toggleConnection)
	f.preview = widget.NewButtonWithIcon("Открыть стенд", theme.ComputerIcon(), f.openSite)

	logo := canvas.NewImageFromResource(a.Icon())
	logo.SetMinSize(fyne.NewSize(48, 48))
	logo.FillMode = canvas.ImageFillContain
	f.heading = container.NewStack()
	title := widget.NewLabelWithStyle("Tunnel Manager", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.SizeName = theme.SizeNameHeadingText
	f.heading.Add(title)
	f.badge = widget.NewLabel("ДЕМО")
	header := container.NewBorder(nil, nil, container.NewCenter(logo), container.NewCenter(f.badge), f.heading)
	details := widget.NewLabel("")
	f.details = details
	details.Wrapping = fyne.TextWrapBreak
	details.Importance = widget.MediumImportance
	box := canvas.NewRectangle(theme.InputBackgroundColor())
	box.CornerRadius = 12
	panel := container.NewStack(box, container.New(layout.NewCustomPaddedLayout(10, 10, 14, 14), container.NewVBox(row, details)))
	actions := container.NewGridWithColumns(2, f.action, f.preview)
	note := widget.NewLabel("")
	f.note = note
	f.prefs = a.Preferences()
	body := container.New(layout.NewCustomPaddedVBoxLayout(12), header, panel, f.networkRow(), actions, note)

	f.settings = widget.NewButtonWithIcon("Настройки", theme.SettingsIcon(), f.configure)
	f.settings.Importance = widget.LowImportance
	diagnostics := widget.NewButtonWithIcon("Диагностика", theme.InfoIcon(), f.diagnostics)
	diagnostics.Importance = widget.LowImportance
	f.data = widget.NewButtonWithIcon("Данные стенда", theme.StorageIcon(), f.showData)
	f.data.Importance = widget.LowImportance
	footer := container.NewHBox(f.settings, layout.NewSpacer(), f.data, layout.NewSpacer(), diagnostics)
	if d, ok := a.(desktop.App); ok {
		f.trayStatus = fyne.NewMenuItem("", nil)
		f.trayStatus.Disabled = true
		f.trayAction = fyne.NewMenuItem("", f.toggleConnection)
		f.trayPreview = fyne.NewMenuItem("Открыть стенд", f.openSite)
		quit := fyne.NewMenuItem("Выход", a.Quit)
		quit.IsQuit = true
		f.menu = fyne.NewMenu("Tunnel Manager", f.trayStatus, fyne.NewMenuItem("Показать окно", f.show), fyne.NewMenuItemSeparator(), f.trayAction, f.trayPreview, fyne.NewMenuItemSeparator(), quit)
		d.SetSystemTrayMenu(f.menu)
		d.SetSystemTrayIcon(theme.NewThemedResource(fyne.NewStaticResource("tunnel.svg", []byte(traySVG))))
		if runtime.GOOS == "darwin" {
			f.window.SetCloseIntercept(f.hide)
			macShortcuts(f.window, f.hide)
		} else {
			hide := widget.NewButtonWithIcon("Скрыть", theme.VisibilityOffIcon(), f.hide)
			hide.Importance = widget.LowImportance
			footer.Add(hide)
		}
	}
	body.Add(footer)
	f.load()
	f.window.SetContent(container.New(layout.NewCustomPaddedLayout(14, 12, 18, 18), body))
	f.window.Resize(fyne.NewSize(466, body.MinSize().Height+34))
}

func macShortcuts(w fyne.Window, closeWindow func()) {
	if runtime.GOOS != "darwin" {
		return
	}
	w.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyW, Modifier: fyne.KeyModifierSuper}, func(fyne.Shortcut) { closeWindow() })
	w.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyQ, Modifier: fyne.KeyModifierSuper}, func(fyne.Shortcut) { fyne.CurrentApp().Quit() })
}

func (f *application) hide() {
	f.closeData()
	if f.cancelPrompt != nil {
		f.cancelPrompt()
	}
	if f.settingsWindow != nil {
		f.settingsWindow.Hide()
	}
	if f.reportWindow != nil {
		f.reportWindow.Hide()
	}
	f.window.Hide()
}

func (f *application) show() {
	f.window.Show()
	f.window.RequestFocus()
}

func (f *application) openSite() {
	if f.phase != online && f.phase != recovering {
		return
	}
	if f.phase == recovering && f.run != nil {
		select {
		case f.run.retry <- struct{}{}:
		default:
		}
		return
	}
	if f.run != nil {
		f.launchBrowser()
		return
	}
	f.show()
	dialog.ShowInformation(f.profile.Name, "Здесь открылся бы браузер.\n\n"+f.profile.Web.URL, f.window)
}

func (f *application) toggleConnection() {
	if f.problem != nil {
		return
	}

	if f.messageDialog != nil {
		f.messageDialog.Hide()
	}
	if f.source.Path != "" && f.phase == idle {
		if !f.prompting {
			f.prompt()
		}
		return
	}
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	f.clip.clear()
	if f.run != nil {
		f.run.cancel()
		f.phase = stopping
	} else {
		f.toggle()
	}
	f.render()
}

// Замыкание таймера выполняется в фоне. Состояние меняем только в очереди Fyne.
func (f *application) schedule(delay time.Duration) {
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		fyne.Do(func() {
			// Отмена могла произойти, пока событие ожидало в очереди.
			if f.timer != timer {
				return
			}
			if f.phase == online {
				f.updateClock()
				f.schedule(time.Second)
				return
			}
			f.advance(time.Now())
			f.render()
		})
	})
	f.timer = timer
}

func (f *application) updateClock() {
	n := int(time.Since(f.since).Seconds())
	f.elapsed.SetText(fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60))
}

// Окно и меню всегда отражают одно и то же состояние.
func (m *mainWindow) refreshMain(f *application) {
	label := labels[f.phase]
	if f.problem != nil {
		m.data.Disable()
	} else {
		m.data.Enable()
	}
	if f.editable() {
		m.network.Enable()
		m.refresh.Enable()
		if m.picker != nil {
			m.picker.Enable()
		}
	} else {
		m.network.Disable()
		m.refresh.Disable()
		if m.picker != nil {
			m.picker.Disable()
		}
	}
	if f.problem != nil {
		m.network.Disable()
		m.refresh.Disable()
		label = "Ошибка конфигурации"
		m.action.Disable()
	} else {
		m.action.Enable()
	}
	m.status.SetText(label)
	m.elapsed.SetText("—")
	m.preview.Disable()
	m.preview.SetText("Открыть стенд")
	m.action.Importance = widget.MediumImportance
	switch f.phase {
	case idle:
		m.dot.FillColor = theme.DisabledColor()
		m.action.Importance = widget.HighImportance
		m.action.SetText("Подключиться")
	case connecting, checking:
		m.dot.FillColor = theme.WarningColor()
		m.action.SetText("Отменить")
		if f.run == nil {
			f.schedule(1500 * time.Millisecond)
		}
	case recovering:
		m.dot.FillColor = theme.WarningColor()
		m.action.SetText("Отключить")
		m.preview.SetText("Повторить сейчас")
		m.preview.Enable()
	case stopping:
		m.action.Disable()
		m.action.SetText("Отключение…")
	case online:
		m.dot.FillColor = theme.SuccessColor()
		m.action.SetText("Отключить")
		m.preview.Enable()
		f.updateClock()
		f.schedule(time.Second)
	}
	m.dot.Refresh()
	if m.menu != nil {
		m.trayStatus.Label = f.profile.Name + " · " + label
		m.trayAction.Disabled = m.action.Disabled() || f.prompting
		m.trayAction.Label = m.action.Text
		m.trayPreview.Disabled = m.preview.Disabled()
		m.trayPreview.Label = m.preview.Text
		m.menu.Refresh()
	}
}
