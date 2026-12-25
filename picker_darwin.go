//go:build darwin && cgo && !ios

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework UniformTypeIdentifiers
#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <stdlib.h>
#include <string.h>

static char *chooseConfig(void) {
    @autoreleasepool {
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        panel.title = @"Выберите конфигурацию Tunnel Manager";
        panel.prompt = @"Выбрать";
        panel.canChooseDirectories = NO;
        panel.allowsMultipleSelection = NO;
        if (@available(macOS 11.0, *)) {
            panel.allowedContentTypes = @[UTTypeJSON];
        }
        if ([panel runModal] != NSModalResponseOK) return NULL;
        return strdup(panel.URL.fileSystemRepresentation);
    }
}
*/
import "C"

import (
	"io"
	"os"
	"unsafe"

	"fyne.io/fyne/v2"
)

// Вызывается из обработчика Fyne на главном потоке macOS.
func chooseJSON(_ fyne.Window, done func(io.ReadCloser, error)) {
	path := C.chooseConfig()
	if path == nil {
		return
	}
	defer C.free(unsafe.Pointer(path))
	file, err := os.Open(C.GoString(path))
	done(file, err)
}
