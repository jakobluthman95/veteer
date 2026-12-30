package jira

import (
	"errors"
	"strconv"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLoginFromDogumentorIsMoved(t *testing.T) {
	keyring.MockInit()
	for i, part := range []string{`{"clientId":"c","refresh`, `Token":"r"}`} {
		_ = keyring.Set(oldKeychainService, "part-"+strconv.Itoa(i), part)
	}
	_ = keyring.Set(oldKeychainService, "parts", "2")
	for range 2 {
		if l, err := loadLogin(); err != nil || l.ClientID != "c" || l.RefreshToken != "r" {
			t.Fatalf("login = %+v, %v", l, err)
		}
	}
	if _, err := keyring.Get(oldKeychainService, "parts"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("the old login should be gone")
	}
	if err := deleteLogin(); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLogin(); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
}
