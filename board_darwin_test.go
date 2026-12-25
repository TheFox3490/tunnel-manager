//go:build isolatedboard && darwin && cgo

package main

import "testing"

func TestIsolatedPasteboard(t *testing.T) {
	data := []byte("Секрет ✓")
	release := putSecret(data)
	if release == nil || boardState() != 1 {
		t.Fatal("write failed")
	}
	release()
	if boardState() != 0 {
		t.Fatal("not cleared")
	}
	for _, next := range []string{"Секрет ✓", "new"} {
		release = putSecret(data)
		other := putSecret([]byte(next))
		if release == nil || other == nil {
			t.Fatal("write failed")
		}
		release()
		if boardState() == 0 {
			t.Fatal("overwritten user's copy")
		}
		other()
	}
}
