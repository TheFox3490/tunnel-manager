package main

import (
	"encoding/json"
	"runtime"
	"time"

	"tunnel-manager/internal/tunnel"
)

const appVersion = "0.7.0"

func (f *application) report() (string, string) {
	state := [...]string{"idle", "connecting", "checking", "online", "stopping", "recovering"}[f.phase]
	mode := "system"
	if f.device.Name != "" {
		mode = "interface"
	}
	var data *tunnel.Snapshot
	hint := "Попыток подключения ещё не было."
	switch {
	case f.problem != nil:
		state = "CONFIG_INVALID"
		mode = "unknown"
		hint = "Исправьте файл и перечитайте настройки."
	case f.source.Path == "":
		mode = "demo"
		hint = "Деморежим. Сетевых запросов нет."
	case f.trace != nil:
		snap := f.trace.Snapshot()
		data = &snap
		hint = advice(snap)
	}
	report := struct {
		Version   string           `json:"tunnel_manager"`
		OS        string           `json:"os"`
		VersionOS string           `json:"os_version,omitempty"`
		Arch      string           `json:"arch"`
		Go        string           `json:"go"`
		Time      time.Time        `json:"captured_utc"`
		State     string           `json:"state"`
		Network   string           `json:"network"`
		Session   *tunnel.Snapshot `json:"last_session,omitempty"`
	}{appVersion, runtime.GOOS, osVersion(), runtime.GOARCH, runtime.Version(), time.Now().UTC(), state, mode, data}
	b, _ := json.MarshalIndent(report, "", "  ")
	if data != nil && mode != data.Network {
		if data.Network == "system" {
			hint = "Последний сеанс через системную сеть · " + hint
		} else {
			hint = "Последний сеанс через адаптер · " + hint
		}
		return string(b), hint
	}
	if mode == "interface" {
		hint = "Выбранный адаптер · " + hint
	}
	if mode == "system" {
		hint = "Как в системе · " + hint
	}
	return string(b), hint
}

func advice(s tunnel.Snapshot) string {
	for i := len(s.Events) - 1; i >= 0; i-- {
		e := s.Events[i]
		switch e.Code {
		case "READY":
			return "Сайт прошёл проверку."
		case "CANCELLED":
			return "Сеанс остановлен. Последние события сохранены в отчёте."
		case "KEY_REJECTED":
			return tunnel.ErrRejected.Error()
		case "HOST_KEY_MISMATCH":
			return tunnel.ErrPin.Error()
		case "KEY_INVALID":
			return tunnel.ErrKey.Error()
		case "CONFIG_INVALID":
			return tunnel.ErrConfig.Error()
		case "PORT_BUSY":
			return tunnel.ErrPort.Error()
		case "BROWSER_FAILED":
			return "Откройте адрес стенда вручную."
		case "SSH_LOST":
			return "SSH отключился. Проверьте доступность сети."
		case "ADAPTER_UNAVAILABLE":
			return "Обновите список адаптеров и проверьте выбор."
		case "DNS_FAILED", "DNS_TIMEOUT", "DNS_NOT_FOUND":
			return "DNS не определил адрес SSH. Проверьте имя и сеть."
		}
		if e.Code == "OK" || e.Code == "START" {
			return "Подключение выполняется. Обновите отчёт через несколько секунд."
		}
		switch e.Stage {
		case "session", "retry":
			continue
		case "tcp":
			return "TCP · Проверьте маршрут и доступность порта SSH."
		case "server_greeting", "ssh_handshake":
			if e.Code == "EOF" || e.Code == "UNEXPECTED_EOF" {
				return handshakeAdvice(s.Events[:i], e.Attempt)
			}
			return "SSH · Проверьте, что на порту отвечает сервер SSH."
		case "http", "direct_tcpip":
			return "Проверьте доступность сервиса с SSH-сервера и параметры проверки сайта."
		}
	}
	return "Подробности последнего подключения"
}

// Only use evidence from this attempt. Earlier retries can have a different route.
func handshakeAdvice(events []tunnel.Event, attempt int) string {
	for i := len(events) - 1; i >= 0 && events[i].Attempt == attempt; i-- {
		e := events[i]
		switch e.Stage {
		case "server_greeting", "host_key":
			return "Соединение закрылось после приветствия SSH. Повторите подключение или передайте диагностику администратору."
		case "tcp":
			if e.Code != "OK" {
				continue
			}
			if e.Socket != nil && e.Socket.Interface == "tunnel" {
				return "Соединение закрылось до приветствия SSH. Обнаружен туннельный интерфейс. В поле «Сеть SSH» попробуйте выбрать Wi-Fi или Ethernet."
			}
			return "Соединение закрылось до приветствия SSH. Проверьте сеть и доступность SSH-сервера."
		}
	}
	return "Соединение закрылось во время согласования SSH. Проверьте сеть и доступность сервера."
}
