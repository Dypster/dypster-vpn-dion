// SPDX-License-Identifier: GPL-3.0-only

// Dypster VPN для Windows: окно (WebView2), ключи csqtt:// (DION), vless://, hysteria2://,
// режимы «прокси» и «весь компьютер» (TUN, sing-box). Основано на VBridge (GPL-3.0).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const appVersion = "2.0"

func main() {
	args := strings.Join(os.Args[1:], " ")
	if strings.Contains(args, "off") && !strings.Contains(args, "--") {
		disableSystemProxy(proxyAddr)
		fmt.Println("Системный прокси Dypster выключен.")
		return
	}
	if !singleInstance() {
		focusExisting()
		return
	}
	// прошлый запуск мог упасть с включённым системным прокси
	disableSystemProxy(proxyAddr)

	st := openStore()
	app := &App{store: st, engine: &Engine{}}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go app.helloLoop(ctx)

	st.Lock()
	k, ok := st.selectedKey()
	set := st.Settings
	st.Unlock()
	auto := strings.Contains(args, "--autostart")
	if ok && (strings.Contains(args, "--connect") || (auto && set.AutoConnect)) && (set.Mode != "tun" || isAdmin()) {
		app.engine.Start(k, set.Mode)
	}

	if strings.Contains(args, "--headless") { // для проверки без окна
		if u, err := app.serve(); err == nil {
			fmt.Println("API:", u)
		}
		go func() {
			for ctx.Err() == nil {
				s := app.engine.State()
				fmt.Printf("%s %s exit=%s up=%d down=%d\n", s.Phase, s.Message, s.Exit, s.Up, s.Down)
				time.Sleep(5 * time.Second)
			}
		}()
		<-ctx.Done()
		app.engine.Stop()
		return
	}

	url, err := app.serve()
	if err != nil {
		fatal("Не удалось запустить окно: " + err.Error())
	}
	app.quit = func() { cancel(); closeWindow() }
	runWindow(url, auto, app)
	app.engine.Stop()
}
