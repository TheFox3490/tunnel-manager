package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"tunnel-manager/internal/adapter"
	"tunnel-manager/internal/tunnel"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestReportPreview(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	f := &application{trace: tunnel.NewTrace(true)}
	const sensitive = "private-sentinel"
	f.source.Path = sensitive
	f.profile.SSH.User = sensitive
	f.profile.Web.URL = sensitive
	f.device.Label = sensitive
	f.trace.Finish(errors.New(sensitive))
	f.diagnostics()
	defer f.reportWindow.Close()
	var button *widget.Button
	var preview string
	var visit func(fyne.CanvasObject)
	visit = func(o fyne.CanvasObject) {
		switch c := o.(type) {
		case *fyne.Container:
			for _, item := range c.Objects {
				visit(item)
			}
		case *container.Scroll:
			visit(c.Content)
		case *widget.Label:
			if strings.HasPrefix(c.Text, "{") {
				preview = c.Text
			}
		case *widget.Button:
			if c.Text == "Скопировать диагностику" {
				button = c
			}
		}
	}
	visit(f.reportWindow.Content())
	if button == nil || !json.Valid([]byte(preview)) || strings.Contains(preview, sensitive) || !strings.Contains(preview, "FAILED") {
		t.Fatal("invalid preview")
	}
	f.trace.BrowserFailed()
	button.OnTapped()
	if a.Clipboard().Content() != preview {
		t.Fatal("clipboard differs from preview")
	}
	f.problem = errors.New(sensitive)
	text, _ := f.report()
	if strings.Contains(text, sensitive) || !strings.Contains(text, "CONFIG_INVALID") {
		t.Fatal("unsafe config report")
	}
}

func TestHandshakeAdvice(t *testing.T) {
	events := []tunnel.Event{
		{Attempt: 1, Stage: "server_greeting", Code: "OK"},
		{Attempt: 2, Stage: "tcp", Code: "OK", Socket: &adapter.Socket{Interface: "tunnel"}},
		{Attempt: 2, Stage: "ssh_handshake", Code: "START"},
		{Attempt: 2, Stage: "ssh_handshake", Code: "EOF"},
		{Attempt: 2, Stage: "session", Code: "SSH_FAILED"},
	}
	s := tunnel.Snapshot{Events: events}
	if hint := advice(s); !strings.Contains(hint, "до приветствия") || !strings.Contains(hint, "Wi-Fi") {
		t.Fatal(hint)
	}
	events[1].Socket.Interface = "wifi"
	if hint := advice(s); strings.Contains(hint, "Wi-Fi") {
		t.Fatal(hint)
	}
	events[2].Stage = "server_greeting"
	events[2].Code = "OK"
	if hint := advice(s); !strings.Contains(hint, "после приветствия") {
		t.Fatal(hint)
	}
}

func TestMessageActions(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	f := newApplication(a.NewWindow("Demo"))
	f.window.SetContent(widget.NewLabel("Demo"))
	f.window.Resize(fyne.NewSize(466, 370))
	f.showMessage("Не удалось подключиться по SSH", "Соединение закрылось до приветствия SSH. Обнаружен туннельный интерфейс. В поле «Сеть SSH» попробуйте выбрать Wi-Fi или Ethernet.")
	pop := f.window.Canvas().Overlays().Top()
	var buttons []*widget.Button
	var visit func(fyne.CanvasObject)
	visit = func(o fyne.CanvasObject) {
		switch c := o.(type) {
		case *fyne.Container:
			for _, child := range c.Objects {
				visit(child)
			}
		case *widget.Button:
			buttons = append(buttons, c)
		case fyne.Widget:
			for _, child := range test.WidgetRenderer(c).Objects() {
				visit(child)
			}
		}
	}
	visit(pop)
	if len(buttons) != 2 || buttons[0].Size() != buttons[1].Size() || buttons[0].Position().Y != buttons[1].Position().Y || buttons[0].Size().Width == 0 {
		t.Fatal("unequal actions")
	}
	buttons[0].OnTapped()
	if f.messageDialog != nil || f.reportWindow == nil || f.window.Canvas().Overlays().Top() != nil {
		t.Fatal("dialog still visible")
	}
	f.reportWindow.Close()
}
