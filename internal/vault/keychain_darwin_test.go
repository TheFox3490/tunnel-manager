//go:build darwin && cgo

package vault

import (
	"bytes"
	"crypto/rand"
	"os"
	"testing"
)

func TestDisposableKeychainItem(t *testing.T) {
	if os.Getenv("TM_TEST_VAULT") != "1" {
		t.Skip("requires macOS Keychain")
	}
	id := "data-test-" + rand.Text()
	for range 2 {
		pass := []byte(rand.Text())
		if err := Save(id, pass); err != nil {
			t.Fatal(err)
		}
		defer Forget(id)
		if exists, err := Has(id); err != nil || !exists {
			t.Fatal("missing saved item", err)
		}
		got, err := Read(id)
		if err != nil || !bytes.Equal(got, pass) {
			t.Fatal("read mismatch", err)
		}
	}
	if err := Forget(id); err != nil {
		t.Fatal(err)
	}
	if exists, err := Has(id); err != nil || exists {
		t.Fatal("unexpected saved item", err)
	}
	if _, err := Read(id); err == nil {
		t.Fatal("item still present")
	}
}
