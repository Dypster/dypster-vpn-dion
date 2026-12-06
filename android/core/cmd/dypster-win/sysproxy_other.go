//go:build !windows

package main

func enableSystemProxy(string) func() { return func() {} }

func disableSystemProxy(string) {}
