package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"tunnel-manager/internal/adapter"
)

func (f *application) account() string {
	// В настройках Fyne остаётся только отпечаток профиля, без фразы.
	p := f.profile
	b, _ := json.Marshal([]any{f.source.Path, p.ID, p.SSH, p.Forward, p.Web})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (f *application) networkRow() fyne.CanvasObject {
	f.network = widget.NewSelect(nil, nil)
	f.network.PlaceHolder = "Выберите адаптер"
	f.refresh = widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), f.listAdapters)
	return container.NewBorder(nil, nil, widget.NewLabel("Сеть SSH"), f.refresh, f.network)
}

func (f *application) listAdapters() {
	// Network choice belongs to the SSH endpoint, independent of web credentials.
	p := f.profile
	data, _ := json.Marshal([]any{"network", f.source.Path, p.ID, p.SSH.Host, p.SSH.Port, p.SSH.HostKeySHA256})
	pref := fmt.Sprintf("adapter.v2.%x", sha256.Sum256(data))
	legacy := "adapter." + f.account()
	name := f.prefs.StringWithFallback(pref, f.prefs.String(legacy))
	if name != "" && f.prefs.String(pref) == "" {
		f.prefs.SetString(pref, name)
	}

	devices, err := adapter.List()
	labels := []string{}
	choices := map[string]adapter.Device{}
	if f.profile.Network.Mode != "interface" {
		labels = append(labels, "Как в системе")
		choices["Как в системе"] = adapter.Device{}
	}
	selected := ""
	for _, dev := range devices {
		labels = append(labels, dev.Label)
		choices[dev.Label] = dev
		if dev.Name == name {
			selected = dev.Label
		}
	}
	if name != "" && selected == "" {
		selected = "Недоступен · " + name
		choices[selected] = adapter.Device{Name: name, Index: -1}
		labels = append(labels, selected)
	} else if name == "" && f.profile.Network.Mode != "interface" {
		selected = "Как в системе"
	}
	f.network.OnChanged = nil
	f.network.SetOptions(labels)
	if selected == "" {
		f.network.ClearSelected()
	} else {
		f.network.SetSelected(selected)
	}
	f.device = choices[selected]
	f.network.OnChanged = func(label string) {
		f.device = choices[label]
		f.prefs.SetString(pref, f.device.Name)
		f.prefs.RemoveValue(legacy)
		f.refreshReport()
	}
	if err != nil {
		f.note.SetText("Не удалось обновить список адаптеров.")
	}
}

// Keep the original account for the SSH passphrase and existing preferences.
// Data fields use a separate namespace and include the effective web identity.
func (f *application) fieldAccount(id string) string {
	purpose := "field"
	if id == f.profile.Web.PasswordRef {
		purpose = "web-password"
	}
	key, _ := json.Marshal([]string{f.account(), f.profile.Login(), purpose, id})
	return fmt.Sprintf("data-%x", sha256.Sum256(key))
}
