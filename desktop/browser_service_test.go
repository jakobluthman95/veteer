package main

import "testing"

func TestWebAddress(t *testing.T) {
	for in, want := range map[string]string{
		"3000":                    "http://localhost:3000",
		"3000/a/1":                "http://localhost:3000/a/1",
		"localhost:3000/a?b=1":    "http://localhost:3000/a?b=1",
		"127.0.0.1:8080":          "http://127.0.0.1:8080",
		"app.localhost:3000":      "http://app.localhost:3000",
		"example.com/x":           "https://example.com/x",
		" http://example.com ":    "http://example.com",
		"file:///etc/hosts":       "",
		"javascript://alert(1)":   "",
		"chrome://settings":       "",
		"localhost.example.com/a": "https://localhost.example.com/a",
	} {
		if got, err := webAddress(in); got != want || (err != nil) != (want == "") {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
}
