package main

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

// Строка остаётся на месте, даже когда текст уже исчез.
type notice struct {
	text       *canvas.Text
	timer      *time.Timer
	fade       *fyne.Animation
	generation uint64
}

func (n *notice) row() fyne.CanvasObject {
	n.text = canvas.NewText("", theme.SuccessColor())
	n.text.Alignment = fyne.TextAlignCenter
	return container.NewPadded(n.text)
}

func (n *notice) clear() {
	n.generation++
	if n.timer != nil {
		n.timer.Stop()
		n.timer = nil
	}
	if n.fade != nil {
		n.fade.Stop()
		n.fade = nil
	}
	if n.text != nil {
		n.text.Text = ""
		n.text.Refresh()
	}
}

func (n *notice) success(msg string, d time.Duration) {
	n.clear()
	n.text.Text = "✓ " + msg
	n.text.Color = theme.SuccessColor()
	n.text.Refresh()
	id := n.generation
	n.timer = time.AfterFunc(d, func() { fyne.Do(func() { n.dismiss(id) }) })
}

func (n *notice) dismiss(id uint64) {
	if id != n.generation {
		return
	}
	n.fade = canvas.NewColorRGBAAnimation(theme.SuccessColor(), color.Transparent, 300*time.Millisecond, func(c color.Color) {
		if id != n.generation {
			return
		}
		n.text.Color = c
		if _, _, _, a := c.RGBA(); a == 0 {
			n.text.Text = ""
			n.fade = nil
		}
		n.text.Refresh()
	})
	n.fade.Start()
}
