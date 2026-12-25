package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocations(t *testing.T) {
	base := filepath.Join(t.TempDir(), "Мои стенды")
	for _, name := range []string{"TunnelManager.exe", "TunnelManager", "Демо.app/Contents/MacOS/TunnelManager"} {
		if got := appDir(filepath.Join(base, name)); got != base {
			t.Fatal(got)
		}
	}
}

func TestSources(t *testing.T) {
	data, err := os.ReadFile("../../examples/demo.example.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	paths := Paths{Portable: filepath.Join(dir, "Мои стенды", "config.json"), User: filepath.Join(dir, "Application Support", "Tunnel Manager", "config.json")}
	check := func(want string, invalid bool) {
		t.Helper()
		got, err := paths.Load(data)
		if got.Path != want || (err != nil) != invalid {
			t.Fatalf("path %q, err %v", got.Path, err)
		}
	}
	check("", false)
	for _, path := range []string{paths.User, paths.Portable} {
		if err := Save(path, data, false); err != nil {
			t.Fatal(err)
		}
		check(path, false)
		if err := Save(path, data, false); !os.IsExist(err) {
			t.Fatal("overwritten", err)
		}
		if err := Save(path, []byte("{}"), true); err == nil {
			t.Fatal("invalid import accepted")
		}
		check(path, false)
	}
	if err := os.WriteFile(paths.Portable, []byte("!"), 0600); err != nil {
		t.Fatal(err)
	}
	check(paths.Portable, true)
	if err := os.Remove(paths.Portable); err != nil {
		t.Fatal(err)
	}
	check(paths.User, false)
	if err := Save(paths.User, []byte(strings.Replace(string(data), "Demo Workspace", "Новый", 1)), true); err != nil {
		t.Fatal(err)
	}
	got, err := paths.Load(data)
	if err != nil || got.Profiles[0].Name != "Новый" {
		t.Fatal(err)
	}
}

func TestExplicit(t *testing.T) {
	data, err := os.ReadFile("../../examples/demo.example.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	p := Paths{Portable: filepath.Join(dir, "config.json"), Explicit: filepath.Join(dir, "selected.json")}
	if err = Save(p.Portable, data, false); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Load(data); err == nil {
		t.Fatal("missing explicit file silently ignored")
	}
	if err = Save(p.Explicit, data, false); err != nil {
		t.Fatal(err)
	}
	if src, err := p.Load(data); err != nil || src.Path != p.Explicit {
		t.Fatal("explicit path not used", err)
	}
}
