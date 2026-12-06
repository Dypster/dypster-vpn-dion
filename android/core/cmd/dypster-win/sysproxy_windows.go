//go:build windows

package main

import (
	"log"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const inetKey = `Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings`

var (
	wininet           = windows.NewLazySystemDLL("wininet.dll")
	internetSetOption = wininet.NewProc("InternetSetOptionW")
)

func refreshProxy() {
	internetSetOption.Call(0, 39, 0, 0) // INTERNET_OPTION_SETTINGS_CHANGED
	internetSetOption.Call(0, 37, 0, 0) // INTERNET_OPTION_REFRESH
}

// enableSystemProxy включает прокси Windows на время работы и возвращает функцию отката.
func enableSystemProxy(addr string) func() {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		log.Printf("Не удалось включить системный прокси: %v", err)
		return func() {}
	}
	oldEnable, _, _ := k.GetIntegerValue("ProxyEnable")
	oldServer, _, errS := k.GetStringValue("ProxyServer")
	if errS == nil && oldServer == addr {
		// остался от прошлого запуска, который не успел убрать за собой
		oldEnable, errS = 0, registry.ErrNotExist
	}
	oldOverride, _, errO := k.GetStringValue("ProxyOverride")
	k.SetDWordValue("ProxyEnable", 1)
	k.SetStringValue("ProxyServer", addr)
	k.SetStringValue("ProxyOverride", "<local>;localhost;127.*;10.*;192.168.*")
	k.Close()
	refreshProxy()
	return func() {
		k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
		if err != nil {
			return
		}
		defer k.Close()
		k.SetDWordValue("ProxyEnable", uint32(oldEnable))
		if errS == nil {
			k.SetStringValue("ProxyServer", oldServer)
		} else {
			k.DeleteValue("ProxyServer")
		}
		if errO == nil {
			k.SetStringValue("ProxyOverride", oldOverride)
		}
		refreshProxy()
		log.Print("Системный прокси Windows выключен")
	}
}

// disableSystemProxy — аварийное выключение (dypster-vpn.exe off).
func disableSystemProxy(addr string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if v, _, e := k.GetStringValue("ProxyServer"); e == nil && v == addr {
		k.SetDWordValue("ProxyEnable", 0)
		k.DeleteValue("ProxyServer")
		refreshProxy()
	}
}
