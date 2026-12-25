// Package config выбирает источник профилей независимо от рабочей папки процесса.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Paths struct{ Portable, User, Explicit string }

func Locate() (Paths, error) {
	exe, err := os.Executable()
	if err != nil {
		return Paths{}, err
	}
	root, err := os.UserConfigDir()
	p := Paths{Portable: filepath.Join(appDir(exe), "config.json")}
	if err == nil {
		p.User = filepath.Join(root, "Tunnel Manager", "config.json")
	}
	return p, nil
}

func appDir(exe string) string {
	dir := filepath.Dir(exe)
	contents := filepath.Dir(dir)
	bundle := filepath.Dir(contents)
	if filepath.Base(dir) == "MacOS" && filepath.Base(contents) == "Contents" && strings.EqualFold(filepath.Ext(bundle), ".app") {
		return filepath.Dir(bundle)
	}
	return dir
}

type File struct {
	SchemaVersion  int
	DefaultProfile string
	Profiles       []Profile
}

type Profile struct {
	Fields   []Field `json:"fields,omitempty"`
	ID, Name string
	SSH      struct {
		Host, User, HostKeySHA256, IdentityFile string
		HostKeyAlgorithm                        string `json:"hostKeyAlgorithm,omitempty"`
		Port                                    int
	}
	Forward struct {
		ListenPort, TargetPort int
		TargetHost             string
	}
	Web struct {
		URL, Login, PasswordRef string
		Health                  struct {
			Path, BodyContains string
			Status             int
		}
	}
	Network                                                  struct{ Mode string }
	AutoConnect, OpenOnConnect, CopyOnConnect, AutoReconnect *bool
}

type Source struct {
	File
	Path string // пустой путь означает встроенный пример
}

func (p Paths) Load(example []byte) (Source, error) {
	paths := []string{p.Portable, p.User}
	if p.Explicit != "" {
		paths = []string{p.Explicit}
	}
	for _, path := range paths {
		src := Source{Path: path}
		if path == "" {
			return src, errors.New("Не удалось определить папку настроек пользователя")
		}
		info, err := os.Lstat(path)
		if p.Explicit == "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return src, err
		}
		if !info.Mode().IsRegular() {
			return src, errors.New("Нужен обычный файл config.json")
		}
		f, err := os.Open(path)
		if err != nil {
			return src, err
		}
		defer f.Close()
		src.File, _, err = Read(f)
		return src, err
	}
	file, _, err := Read(bytes.NewReader(example))
	return Source{File: file}, err
}

// Read проверяет структуру профиля. Проверки SSH выполняются перед подключением.
func Read(r io.Reader) (File, []byte, error) {
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return File{}, nil, err
	}
	if len(data) > limit {
		return File{}, nil, errors.New("Размер config.json превышает 1 МиБ")
	}
	var cfg File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); !json.Valid(data) || err != nil {
		if errors.Is(err, errSecretValue) {
			return File{}, nil, errSecretValue
		}
		return File{}, nil, errors.New("Проверьте синтаксис JSON, названия и типы полей")
	}
	if cfg.SchemaVersion != 1 && cfg.SchemaVersion != 2 {
		return File{}, nil, errors.New("Поддерживаются schemaVersion 1 и 2")
	}
	seen := map[string]bool{}
	for i, p := range cfg.Profiles {
		if strings.TrimSpace(p.ID) == "" || seen[p.ID] || strings.TrimSpace(p.Name) == "" {
			return File{}, nil, fmt.Errorf("Профиль %d должен иметь уникальный id и название", i+1)
		}
		seen[p.ID] = true
		if err := p.validateFields(cfg.SchemaVersion); err != nil {
			return File{}, nil, fmt.Errorf("Профиль %d. %w", i+1, err)
		}
		if !p.ValidWebURL() {
			return File{}, nil, fmt.Errorf("Проверьте локальный web.url и listenPort профиля %d", i+1)
		}
		key := p.SSH.IdentityFile
		if !filepath.IsLocal(key) || key == "." || strings.ContainsAny(key, "/\\:") {
			return File{}, nil, fmt.Errorf("В identityFile профиля %d укажите только имя файла", i+1)
		}
	}
	if !seen[cfg.DefaultProfile] {
		return File{}, nil, errors.New("defaultProfile должен указывать на существующий профиль")
	}
	return cfg, data, nil
}

func (p Profile) ValidWebURL() bool {
	u, err := url.Parse(p.Web.URL)
	if err != nil {
		return false
	}
	port := p.Forward.ListenPort
	h := strings.ToLower(u.Hostname())
	return (u.Scheme == "http" || u.Scheme == "https") && u.User == nil &&
		(h == "localhost" || h == "127.0.0.1" || strings.HasSuffix(h, ".localhost")) &&
		port > 0 && port <= 65535 && u.Port() == strconv.Itoa(port)
}

// Существующий файл заменяется только после подтверждения в интерфейсе.
func Save(path string, data []byte, replace bool) error {
	if _, _, err := Read(bytes.NewReader(data)); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if !replace {
		return os.Link(f.Name(), path)
	}
	return os.Rename(f.Name(), path)
}
