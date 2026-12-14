//go:build !windows

package main

func enableSystemProxy(addr string) func() { return func() {} }
func disableSystemProxy(addr string)        {}
