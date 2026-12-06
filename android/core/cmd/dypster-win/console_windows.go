//go:build windows

package main

import "golang.org/x/sys/windows"

// Консоль Windows по умолчанию в cp866 — переключаем на UTF-8, чтобы русский текст читался.
func init() {
	windows.SetConsoleOutputCP(65001)
	windows.SetConsoleCP(65001)
}
