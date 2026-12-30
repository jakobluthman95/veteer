package jira

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

const (
	keychainService = "Veteer Jira"
	// oldKeychainService is from when Veteer was called Dogumentor.
	oldKeychainService = "Dogumentor Jira"
	// chunk is how much of the login goes in one keychain item: macOS takes
	// about 4 KB at a time, and Atlassian's tokens can be longer.
	chunk = 2000
)

// login is what's kept in the system keychain. The access token isn't: it's
// short-lived, and a new one is fetched when the app starts.
type login struct {
	ClientID     string           `json:"clientId"`
	ClientSecret string           `json:"clientSecret,omitempty"`
	TokenURL     string           `json:"tokenUrl"`
	AuthStyle    oauth2.AuthStyle `json:"authStyle"`
	RefreshToken string           `json:"refreshToken"`
	// Write is set when the user let Veteer change tickets.
	Write bool `json:"write,omitempty"`
}

func saveLogin(l login) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	n := (len(b) + chunk - 1) / chunk
	for i := range n {
		if err := keyring.Set(keychainService, "part-"+strconv.Itoa(i), string(b[i*chunk:min((i+1)*chunk, len(b))])); err != nil {
			return fmt.Errorf("saving the Jira login in the system keychain: %w", err)
		}
	}
	if err := keyring.Set(keychainService, "parts", strconv.Itoa(n)); err != nil {
		return fmt.Errorf("saving the Jira login in the system keychain: %w", err)
	}
	return nil
}

// loadLogin reads the login, or gives ErrSignedOut when there is none.
func loadLogin() (login, error) {
	l, err := loadLoginFrom(keychainService)
	if !errors.Is(err, ErrSignedOut) {
		return l, err
	}
	old, oldErr := loadLoginFrom(oldKeychainService)
	if oldErr != nil {
		return l, err
	}
	if saveLogin(old) == nil {
		_ = deleteLoginFrom(oldKeychainService)
	}
	return old, nil
}

func loadLoginFrom(service string) (login, error) {
	var l login
	count, err := keyring.Get(service, "parts")
	if errors.Is(err, keyring.ErrNotFound) {
		return l, ErrSignedOut
	}
	if err != nil {
		return l, fmt.Errorf("reading the Jira login from the system keychain: %w", err)
	}
	n, _ := strconv.Atoi(count)
	var b []byte
	for i := range n {
		part, err := keyring.Get(service, "part-"+strconv.Itoa(i))
		if errors.Is(err, keyring.ErrNotFound) {
			return l, ErrSignedOut
		}
		if err != nil {
			return l, fmt.Errorf("reading the Jira login from the system keychain: %w", err)
		}
		b = append(b, part...)
	}
	if json.Unmarshal(b, &l) != nil || l.RefreshToken == "" {
		return login{}, ErrSignedOut
	}
	return l, nil
}

func deleteLogin() error {
	return errors.Join(deleteLoginFrom(keychainService), deleteLoginFrom(oldKeychainService))
}

func deleteLoginFrom(service string) error {
	count, err := keyring.Get(service, "parts")
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(count)
	for i := range n {
		if err := keyring.Delete(service, "part-"+strconv.Itoa(i)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return err
		}
	}
	return keyring.Delete(service, "parts")
}
