package main

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type diagnosticsForm struct {
	fyne.Window
	heading, preview *widget.Label
	scroll           *container.Scroll
	notice           notice
}

func (f *application) diagnostics() {
	if f.reportWindow == nil {
		w := &diagnosticsForm{Window: fyne.CurrentApp().NewWindow("Диагностика")}
		f.reportWindow = w
		w.SetOnClosed(func() {
			w.notice.clear()
			if f.reportWindow == w {
				f.reportWindow = nil
			}
		})
		macShortcuts(w.Window, w.Close)
		w.build(f)
	}
	f.refreshReport()
	f.reportWindow.Show()
	f.reportWindow.RequestFocus()
}

func (f *application) refreshReport() {
	if w := f.reportWindow; w != nil {
		text, hint := f.report()
		pos := w.scroll.Offset
		w.heading.SetText(hint)
		w.preview.SetText(text)
		w.scroll.ScrollToOffset(pos)
	}
}

func (w *diagnosticsForm) build(f *application) {
	w.heading = widget.NewLabel("")
	w.heading.Wrapping = fyne.TextWrapWord
	w.preview = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	w.preview.Selectable = true
	w.scroll = container.NewScroll(w.preview)
	copyButton := widget.NewButtonWithIcon("Скопировать диагностику", theme.ContentCopyIcon(), func() {
		text := w.preview.Text
		clipboard := fyne.CurrentApp().Clipboard()
		clipboard.SetContent(text)
		if clipboard.Content() == text {
			w.notice.success("Отчёт скопирован", 3*time.Second)
		} else {
			w.notice.clear()
			w.notice.text.Color = theme.ErrorColor()
			w.notice.text.Text = "Не удалось скопировать отчёт"
			w.notice.text.Refresh()
		}
	})
	copyButton.Importance = widget.HighImportance
	actions := container.NewHBox(widget.NewButtonWithIcon("Обновить", theme.ViewRefreshIcon(), f.refreshReport), copyButton)
	footer := container.NewVBox(w.notice.row(), container.NewCenter(actions))
	w.SetContent(container.NewPadded(container.NewBorder(w.heading, footer, nil, nil, w.scroll)))
	w.Resize(fyne.NewSize(600, 550))
}
