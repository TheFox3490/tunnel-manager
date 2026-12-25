//go:build darwin && cgo && !ios

package main

/*
void installReopenHandler(void);
*/
import "C"

import "fyne.io/fyne/v2"

var reopenWindow func()

func installDock(show func()) {
	reopenWindow = show
	C.installReopenHandler()
}

//export tunnelReopen
func tunnelReopen() {
	fyne.Do(reopenWindow)
}
