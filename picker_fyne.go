//go:build !darwin || !cgo || ios

package main

import (
	"io"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
)

func chooseJSON(parent fyne.Window, done func(io.ReadCloser, error)) {
	picker := dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) { done(file, err) }, parent)
	picker.SetFilter(storage.NewExtensionFileFilter([]string{".json"}))
	picker.Show()
}
