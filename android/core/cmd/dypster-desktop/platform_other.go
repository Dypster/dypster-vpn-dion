//go:build !windows

package main

func isAdmin() bool                      { return true }
func relaunchElevated(args string) error { return nil }
func setAutostart(on bool) error         { return nil }
func singleInstance() bool               { return true }
