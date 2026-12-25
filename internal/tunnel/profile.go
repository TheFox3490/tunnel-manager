package tunnel

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"
	"tunnel-manager/internal/config"
)

var (
	ErrConfig = errors.New("CONFIG_INVALID · Проверьте адреса, порты и настройки проверки сайта.")
	ErrKey    = errors.New("KEY_INVALID · Проверьте файл ключа OpenSSH Ed25519 рядом с конфигурацией и его парольную фразу.")
	ErrPin    = errors.New("HOST_KEY_MISMATCH · Ключ сервера отличается. Сверьте отпечаток с администратором.")
)

func validHost(h string) bool {
	if net.ParseIP(h) != nil {
		return true
	}
	if len(h) > 253 {
		return false
	}
	for _, part := range strings.Split(h, ".") {
		if part == "" || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func Validate(p config.Profile) error { return ValidateRoute(p, "") }
func ValidateRoute(p config.Profile, device string) error {
	s, f, h := p.SSH, p.Forward, p.Web.Health
	if p.Network.Mode != "" && p.Network.Mode != "system" && p.Network.Mode != "interface" {
		return ErrConfig
	}
	if p.Network.Mode == "interface" && device == "" {
		return errors.New("Выберите сетевой адаптер для этого профиля.")
	}
	if s.HostKeyAlgorithm != "" && s.HostKeyAlgorithm != ssh.KeyAlgoED25519 {
		return ErrConfig
	}
	pin, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(s.HostKeySHA256, "SHA256:"))
	if err != nil || len(pin) != 32 || s.HostKeySHA256 != "SHA256:"+base64.RawStdEncoding.EncodeToString(pin) {
		return errors.New("CONFIG_INVALID · Нужен проверенный отпечаток SSH-сервера в формате SHA256. Замените заглушку из примера.")
	}
	if !validHost(s.Host) || !validHost(f.TargetHost) || s.User == "" || strings.IndexFunc(s.User, unicode.IsSpace) >= 0 ||
		!filepath.IsLocal(s.IdentityFile) || s.IdentityFile == "." || strings.ContainsAny(s.IdentityFile, "/\\:") {
		return ErrConfig
	}
	for _, v := range []string{s.User, s.IdentityFile, p.Name, p.Web.URL} {
		if strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) >= 0 {
			return ErrConfig
		}
	}
	for _, port := range []int{s.Port, f.ListenPort, f.TargetPort} {
		if port < 1 || port > 65535 {
			return ErrConfig
		}
	}
	u, err := url.Parse(p.Web.URL)
	if err != nil || !p.ValidWebURL() || !validHost(u.Hostname()) || strings.ContainsAny(p.Web.URL, "\\ \t") {
		return ErrConfig
	}
	if _, err = url.ParseRequestURI(h.Path); err != nil || !strings.HasPrefix(h.Path, "/") || strings.HasPrefix(h.Path, "//") || strings.ContainsAny(h.Path, "\\#") || h.Status < 100 || h.Status > 599 {
		return ErrConfig
	}
	return nil
}

func address(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }

func readIdentity(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, ErrKey
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrKey
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, ErrKey
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrKey
	}
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(data) > 65536 {
		clear(data)
		return nil, ErrKey
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "OPENSSH PRIVATE KEY" {
		clear(data)
		return nil, ErrKey
	}
	clear(block.Bytes)
	if runtime.GOOS != "windows" && opened.Mode().Perm()&0077 != 0 {
		clear(data)
		return nil, errors.New("KEY_PERMISSIONS · Закройте доступ к ключу для группы и остальных пользователей (chmod 600).")
	}
	return data, nil
}

// PlainKey привязывает подтверждение к конкретному содержимому файла.
// Нулевое значение сохраняет требование шифрования.
type PlainKey struct{ digest [32]byte }

func (k PlainKey) Present() bool { return k != PlainKey{} }

func InspectKey(dir, name string) (PlainKey, error) {
	data, err := readIdentity(dir, name)
	if err != nil {
		return PlainKey{}, err
	}
	defer clear(data)
	key, err := ssh.ParsePrivateKey(data)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		return PlainKey{}, nil
	}
	if err != nil || key.PublicKey().Type() != ssh.KeyAlgoED25519 {
		return PlainKey{}, ErrKey
	}
	return PlainKey{sha256.Sum256(data)}, nil
}

func loadKey(dir, name string, pass []byte, approved PlainKey) (ssh.Signer, error) {
	defer clear(pass)
	data, err := readIdentity(dir, name)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	var signer ssh.Signer
	if approved.Present() {
		if len(pass) != 0 || approved.digest != sha256.Sum256(data) {
			return nil, ErrKey
		}
		signer, err = ssh.ParsePrivateKey(data)
	} else {
		if len(pass) == 0 {
			return nil, ErrKey
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, pass)
	}
	if err != nil || signer.PublicKey().Type() != ssh.KeyAlgoED25519 {
		return nil, ErrKey
	}
	return signer, nil
}
