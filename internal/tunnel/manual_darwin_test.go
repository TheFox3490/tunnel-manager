package tunnel

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tunnel-manager/internal/config"
)

// Явный ручной запуск. Стенд и временный комплект живут до выхода из приложения.
func TestLocalApp(t *testing.T) {
	if os.Getenv("TUNNEL_MANAGER_MANUAL") != "1" {
		t.Skip("запускается через Local SSH.command")
	}
	dir, p, _, _, _ := fixture(t, "127.0.0.1")
	data, err := json.Marshal(config.File{SchemaVersion: 1, DefaultProfile: p.ID, Profiles: []config.Profile{p}})
	if err != nil {
		t.Fatal(err)
	}
	if err = config.Save(filepath.Join(dir, "config.json"), data, false); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(dir, "Tunnel Manager.app")
	if err = os.CopyFS(bundle, os.DirFS("../../dist/Tunnel Manager.app")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(bundle, "Contents/MacOS/TunnelManager"))
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
