package main

import (
	"context"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"os"
	"path/filepath"
	"tunnel-manager/internal/config"
	"tunnel-manager/internal/instance"
	"tunnel-manager/internal/tunnel"
)

func launchRequest(p config.Paths) instance.Request {
	r := instance.Request{Explicit: p.Explicit}
	if r.Explicit == "" {
		if _, err := os.Lstat(p.Portable); !os.IsNotExist(err) {
			r.Portable = p.Portable
		}
	}
	return r
}

func (f *application) repeatLaunch(r instance.Request) {
	f.show()
	if f.prompting || f.switching || f.afterStop != nil {
		return
	}
	path := r.Explicit
	if path == "" {
		path = r.Portable
	}
	if path == "" || path == f.source.Path {
		f.recheck()
		return
	}
	if !filepath.IsAbs(path) {
		return
	}
	f.switching = true
	message := wrapped(path)
	if f.phase != idle {
		message.SetText("Текущее подключение будет закрыто.\n" + path)
	}
	d := dialog.NewCustomConfirm("Открыть другой комплект?", "Переключить", "Отмена", container.NewVScroll(message), func(ok bool) {
		f.switching = false
		if !ok || f.prompting {
			return
		}
		paths := f.paths
		paths.Explicit = r.Explicit
		if r.Portable != "" {
			paths.Portable = r.Portable
		}
		if _, err := paths.Load(example); err != nil {
			dialog.ShowError(err, f.window)
			return
		}
		apply := func() {
			f.paths = paths
			f.trace = nil
			f.reload()
		}
		if f.run != nil {
			f.afterStop = apply
			if f.phase != stopping {
				f.toggleConnection()
			}
			return
		}
		if f.phase != idle {
			f.toggleConnection()
		}
		apply()
	}, f.window)
	d.Resize(fyne.NewSize(410, 210))
	d.Show()
}

func (f *application) recheck() {
	if f.run == nil || f.phase != online || f.rechecking {
		return
	}
	f.rechecking = true
	run, p, since := f.run, f.profile, f.since
	go func() {
		ok := tunnel.Recheck(context.Background(), p)
		fyne.Do(func() {
			f.rechecking = false
			if f.run != run || f.phase != online || f.since != since {
				return
			}
			if !ok {
				f.message("Сайт не прошёл повторную проверку. Проверьте подключение.")
				return
			}
			f.openVerified(true)
		})
	}()
}
