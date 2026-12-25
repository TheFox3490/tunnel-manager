package config

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestFieldVersions(t *testing.T) {
	for _, path := range []string{"../../examples/demo.example.json", "../../examples/demo.v2.example.json"} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		cfg, _, err := Read(strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		p := cfg.Profiles[0]
		count := map[string]int{}
		for _, f := range p.DataFields() {
			count[f.ID]++
		}
		if count["login"] != 1 || count[p.Web.PasswordRef] != 1 || p.Login() != "example-user" {
			t.Fatal(count)
		}
		if cfg.SchemaVersion != 2 {
			continue
		}
		for _, bad := range []string{
			strings.Replace(string(b), `"schemaVersion": 2`, `"schemaVersion": 1`, 1),
			strings.Replace(string(b), `"api-token"`, `"login"`, 1),
			strings.Replace(string(b), `"passwordRef": "sample-web"`, `"passwordRef": "missing"`, 1),
			strings.Replace(string(b), `"passwordRef": "sample-web"`, `"passwordRef": "login"`, 1),
			strings.Replace(string(b), `"type": "secret"`, `"type":"secret","value":"sentinel"`, 1),
			strings.Replace(string(b), `"type": "secret"`, `"type":"secret","value":null`, 1),
			strings.Replace(string(b), `"type": "secret"`, `"type":"secret","value":""`, 1),
		} {
			if _, _, err := Read(strings.NewReader(bad)); err == nil || strings.Contains(err.Error(), "sentinel") {
				t.Fatal("unsafe field input")
			}
		}
	}
	if _, err := json.Marshal(Field{Type: "secret", Value: "sentinel"}); err == nil {
		t.Fatal("secret exported")
	}
}
