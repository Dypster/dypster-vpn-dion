//go:build !windows

package main

import (
	"fmt"
	"os"
)

func runWindow(url string, minimized bool, app *App) { fmt.Println("Окно:", url); select {} }
func closeWindow()                                     { os.Exit(0) }
func focusExisting()                                   {}
func fatal(msg string)                                 { fmt.Fprintln(os.Stderr, msg); os.Exit(1) }
func openURL(u string)                                 {}
