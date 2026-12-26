package main

import (
	"os"
	"strings"
	"testing"
)

func TestAndroidPublicMatchesADB(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(home + "/.android/adbkey")
	if err != nil {
		t.Skip(err)
	}
	raw, err := os.ReadFile(home + "/.android/adbkey.pub")
	if err != nil {
		t.Skip(err)
	}
	want := strings.Fields(string(raw))[0]
	got := strings.Fields(string(androidPublicString(&key.PublicKey, "x")))[0]
	if got != want {
		t.Fatalf("public key mismatch\n got %s\nwant %s", got[:40], want[:40])
	}
}
