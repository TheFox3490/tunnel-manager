package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"runtime"

	"tunnel-manager/internal/adapter"
	"tunnel-manager/internal/config"
	"tunnel-manager/internal/instance"
	"tunnel-manager/internal/tunnel"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/dialog"
)

//go:embed icon.png
var icon []byte

// Состояние сеанса общее. Каждая форма владеет только своими виджетами.
type application struct {
	mainWindow
	switching, rechecking bool
	afterStop             func()
	dataWindow            *dataForm
	clip                  secretClipboard
	messageDialog         *dialog.CustomDialog
	settingsWindow        *settingsForm
	reportWindow          *diagnosticsForm
	session
	cancelPrompt             func()
	trace                    *tunnel.Trace
	selectedID, selectedPath string
	prefs                    fyne.Preferences
	device                   adapter.Device
	run                      *connection
	prompting                bool
	paths                    config.Paths
	source                   config.Source
	problem                  error
	profile                  config.Profile
}

func newApplication(w fyne.Window) *application {
	return &application{mainWindow: mainWindow{window: w}}
}

func (f *application) editable() bool { return f.phase == idle && !f.prompting }

func (f *application) render() {
	f.mainWindow.refreshMain(f)
	if w := f.settingsWindow; w != nil {
		w.setEditable(f.editable())
	}
	f.refreshReport()
}

func main() {
	paths, problem := config.Locate()
	if len(os.Args) == 3 && os.Args[1] == "--config" {
		paths.Explicit, problem = filepath.Abs(os.Args[2])
		if problem != nil {
			paths = config.Paths{}
		}
	}
	dir, err := os.UserCacheDir()
	runtimeName := "TunnelManager.runtime"
	// The disposable local fixture owns its bundle and must outlive its child process.
	if os.Getenv("TUNNEL_MANAGER_MANUAL") == "1" && paths.Portable != "" {
		runtimeName = "tm-local-" + filepath.Base(filepath.Dir(filepath.Dir(paths.Portable)))
	}
	var server *instance.Server
	if err == nil {
		server, err = instance.Start(filepath.Join(dir, runtimeName), launchRequest(paths))
	}
	if err != nil {
		a := app.NewWithID("local.tunnelmanager.demo")
		w := a.NewWindow("Tunnel Manager")
		w.SetContent(wrapped("Не удалось связаться с экземпляром Tunnel Manager. Проверьте доступ к папке кэша и повторите запуск."))
		w.Resize(fyne.NewSize(400, 130))
		w.ShowAndRun()
		return
	}
	if server == nil {
		return
	}
	defer server.Close()
	a := app.NewWithID("local.tunnelmanager.demo")
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Tunnel Manager"))
	f.window.SetMaster()
	f.paths, f.problem = paths, problem
	f.build(a)
	a.Lifecycle().SetOnStarted(func() {
		fyne.Do(func() {
			if runtime.GOOS == "darwin" {
				installDock(f.show)
			}
		})
		go func() {
			for req := range server.Requests {
				fyne.Do(func() { f.repeatLaunch(req) })
			}
		}()
	})
	f.render()
	f.window.ShowAndRun()
	f.clip.onClear = nil
	f.clip.clear()
	if f.run != nil {
		f.run.cancel()
		<-f.run.done
	}
}
