//go:build !windows

package main

import "encoding/base64"

// Не Windows — только для тестов на сервере.
func seal(plain string) (string, error) { return base64.StdEncoding.EncodeToString([]byte(plain)), nil }
func unseal(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	return string(b), err
}
