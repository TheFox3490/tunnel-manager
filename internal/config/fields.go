package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

var errSecretValue = errors.New("Уберите value у secret. Введите секрет в приложении")

type Field struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Value string `json:"value,omitempty"`
}

// Use RawMessage to distinguish an absent value from an explicit null or "".
func (f *Field) UnmarshalJSON(b []byte) error {
	var raw struct {
		ID, Label, Type string
		Value           json.RawMessage
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	bad := errors.New("Проверьте id, label, type и value поля")
	if d.Decode(&raw) != nil || !validName(raw.ID) || !validName(raw.Label) {
		return bad
	}
	*f = Field{ID: raw.ID, Label: raw.Label, Type: raw.Type}
	switch raw.Type {
	case "text":
		if len(raw.Value) == 0 || raw.Value[0] != '"' || json.Unmarshal(raw.Value, &f.Value) != nil {
			return bad
		}
	case "secret":
		if raw.Value != nil {
			return errSecretValue
		}
	default:
		return bad
	}
	return nil
}

func validName(s string) bool {
	return strings.TrimSpace(s) != "" && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) < 0
}

func (p Profile) validateFields(version int) error {
	if version == 2 && p.Web.PasswordRef != "" && !validName(p.Web.PasswordRef) {
		return errors.New("Проверьте web.passwordRef")
	}
	if version == 1 && p.Fields != nil {
		return errors.New("Для fields укажите schemaVersion 2")
	}
	seen := map[string]bool{}
	for _, f := range p.Fields {
		if seen[f.ID] {
			return errors.New("Повторяется id поля")
		}
		seen[f.ID] = true
		if f.ID == "login" && (f.Type != "text" || p.Web.Login != "" && f.Value != p.Web.Login) {
			return errors.New("Поле login должно совпадать с web.login")
		}
		if f.ID == p.Web.PasswordRef && f.Type != "secret" {
			return errors.New("web.passwordRef должен указывать на secret")
		}
	}
	if version == 2 && p.Web.PasswordRef != "" && !seen[p.Web.PasswordRef] {
		return errors.New("Поле из web.passwordRef отсутствует в fields")
	}
	return nil
}

func (p Profile) Login() string {
	for _, f := range p.Fields {
		if f.ID == "login" {
			return f.Value
		}
	}
	return p.Web.Login
}

// Legacy references are opaque identifiers. Never use them as a Keychain account.
func (p Profile) DataFields() []Field {
	var login, password bool
	for _, f := range p.Fields {
		login = login || f.ID == "login"
		password = password || f.ID == p.Web.PasswordRef
	}
	var fields []Field
	if !login && p.Web.Login != "" {
		fields = append(fields, Field{ID: "login", Label: "Логин", Type: "text", Value: p.Web.Login})
	}
	fields = append(fields, p.Fields...)
	if !password && p.Web.PasswordRef != "" {
		fields = append(fields, Field{ID: p.Web.PasswordRef, Label: "Пароль сайта", Type: "secret"})
	}
	return fields
}

// Text fields round-trip even when the value is empty.
func (f Field) MarshalJSON() ([]byte, error) {
	type plain Field
	if f.Type == "secret" {
		if f.Value != "" {
			return nil, errors.New("Нельзя записать секрет в JSON")
		}
		return json.Marshal(plain(f))
	}
	return json.Marshal(struct {
		plain
		Value string `json:"value"`
	}{plain(f), f.Value})
}
