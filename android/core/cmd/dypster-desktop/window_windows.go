//go:build windows

package main

import (
	"os/exec"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	findWindow       = user32.NewProc("FindWindowW")
	showWindow       = user32.NewProc("ShowWindow")
	setForeground    = user32.NewProc("SetForegroundWindow")
	messageBox       = user32.NewProc("MessageBoxW")
	postMessage      = user32.NewProc("PostMessageW")
	sendMessage      = user32.NewProc("SendMessageW")
	loadImage        = user32.NewProc("LoadImageW")
	getModuleHandle  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	mainWindow       uintptr
)

const windowTitle = "Dypster VPN"

func runWindow(url string, minimized bool, app *App) {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  dataDir() + `\webview`,
		WindowOptions: webview2.WindowOptions{Title: windowTitle, Width: 430, Height: 780, Center: true},
	})
	if w == nil {
		fatal("Не найден компонент Microsoft Edge WebView2. Установите его с сайта Microsoft и запустите Dypster VPN снова.")
	}
	defer w.Destroy()
	mainWindow = uintptr(w.Window())
	setIcon(mainWindow)
	w.SetSize(430, 780, webview2.HintMin)
	app.minimize = func() { showWindow.Call(mainWindow, 6) } // SW_MINIMIZE
	if minimized {
		showWindow.Call(mainWindow, 6)
	}
	w.Navigate(url)
	w.Run()
}

func setIcon(hwnd uintptr) {
	h, _, _ := getModuleHandle.Call(0)
	// иконка №1 из ресурсов exe (winres)
	big, _, _ := loadImage.Call(h, 1, 1, 48, 48, 0)
	small, _, _ := loadImage.Call(h, 1, 1, 16, 16, 0)
	if big != 0 {
		sendMessage.Call(hwnd, 0x0080, 1, big) // WM_SETICON ICON_BIG
	}
	if small != 0 {
		sendMessage.Call(hwnd, 0x0080, 0, small)
	}
}

func closeWindow() {
	if mainWindow != 0 {
		postMessage.Call(mainWindow, 0x0010, 0, 0) // WM_CLOSE
	}
}

func focusExisting() {
	t, _ := windows.UTF16PtrFromString(windowTitle)
	if h, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(t))); h != 0 {
		showWindow.Call(h, 9) // SW_RESTORE
		setForeground.Call(h)
	}
}

func fatal(msg string) {
	m, _ := windows.UTF16PtrFromString(msg)
	t, _ := windows.UTF16PtrFromString(windowTitle)
	messageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
	panic(msg)
}

func openURL(u string) { _ = hidden(exec.Command("rundll32", "url.dll,FileProtocolHandler", u)).Start() }
