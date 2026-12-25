package main

import (
	"crypto/ed25519"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"golang.org/x/crypto/ssh"
	"tunnel-manager/internal/tunnel"
)

func TestConfirmSSH(t *testing.T) {
	a := demoDesktop{test.NewApp()}
	defer a.Quit()
	a.Settings().SetTheme(theme.LightTheme())
	a.SetIcon(fyne.NewStaticResource("icon.png", icon))
	f := newApplication(a.NewWindow("Demo"))
	dir := t.TempDir()
	f.paths.Portable = filepath.Join(dir, "config.json")
	f.paths.User = filepath.Join(dir, "user.json")
	f.build(a)
	f.render()
	f.window.Show()
	defer f.window.Close()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "id_ed25519"), pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	plain, err := tunnel.InspectKey(dir, "id_ed25519")
	if err != nil {
		t.Fatal(err)
	}
	f.profile.SSH.IdentityFile = "id_ed25519"
	f.profile.SSH.HostKeySHA256 = "SHA256:" + "RDUu0hZr3QmWVa1Ek3f3lR5Xb3Y1qH4rFtXMcHSfrFQ"
	f.profile.SSH.Host = "192.0.2.100"
	f.profile.SSH.User = "example"
	original := f.window.Content()
	for _, k := range []tunnel.PlainKey{plain, {}} {
		f.prompting = true
		f.render()
		f.confirmSSH(k)
		if f.window.Content() == original || !f.trayAction.Disabled {
			t.Fatal("confirmation not active")
		}
		if k.Present() {
			f.window.Canvas().OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
		} else {
			f.hide()
			f.show()
		}
		if f.window.Content() != original || f.prompting || f.run != nil || f.trayAction.Disabled {
			t.Fatal("failed to restore form")
		}
	}
}
