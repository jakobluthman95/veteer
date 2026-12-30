//go:build !darwin || purego

package main

import "github.com/jakobluthman95/dogumentor/internal/terminal"

func installedLooks() []terminal.Look { return nil }

func processDir(int) string { return "" }

const (
	copied  = ""
	dragged = ""
)

func clipboardFiles(string) ([]string, []byte) { return nil, nil }
