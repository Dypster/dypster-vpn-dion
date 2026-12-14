//go:build !windows

package main

import "syscall"

func rememberPhysical()                                          {}
func bindControl(network, address string, c syscall.RawConn) error { return nil }
