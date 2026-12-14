// SPDX-License-Identifier: GPL-3.0-only
package main

// Локальный HTTP-сервер для окна (WebView2). Только 127.0.0.1 и случайный токен.

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed ui
var uiFiles embed.FS

type App struct {
	store    *Store
	engine   *Engine
	token    string
	hello    *helloInfo
	quit     func()
	minimize func()
}

func (a *App) serve() (string, error) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	a.token = hex.EncodeToString(b)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	mux := http.NewServeMux()
	sub, _ := fs.Sub(uiFiles, "ui")
	static := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			if r.URL.Query().Get("t") != a.token {
				http.Error(w, "forbidden", 403)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "t", Value: a.token, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/"})
		}
		w.Header().Set("Cache-Control", "no-store")
		static.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/", a.api)
	go (&http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}).Serve(ln)
	return "http://" + ln.Addr().String() + "/?t=" + a.token, nil
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("t"); err != nil || c.Value != a.token {
		http.Error(w, "forbidden", 403)
		return
	}
	if r.Method == "POST" && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "bad request", 400)
		return
	}
	var in map[string]any
	if r.Method == "POST" {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&in)
	}
	str := func(k string) string { s, _ := in[k].(string); return strings.TrimSpace(s) }
	st := a.store
	switch strings.TrimPrefix(r.URL.Path, "/api/") {
	case "state":
		s := a.engine.State()
		if s.Phase == "" {
			s.Phase, s.Message = PhaseOff, "Отключено"
		}
		if h := a.hello; h != nil {
			s.Announce = h.Announce
			if h.Expires > 0 {
				s.Expires = h.Expires
			}
		}
		st.Lock()
		k, ok := st.selectedKey()
		set := st.Settings
		st.Unlock()
		out := map[string]any{"state": s, "admin": isAdmin(), "version": appVersion, "settings": set, "has_key": ok}
		if ok {
			out["key"] = map[string]any{"id": k.ID, "name": k.Name, "kind": k.Kind, "expires": k.Expires}
			if s.Expires == 0 {
				s.Expires = k.Expires
				out["state"] = s
			}
		}
		if h := a.hello; h != nil && h.WinVersion != "" && h.WinVersion != appVersion && strings.HasPrefix(h.WinURL, "https://") {
			out["update"] = map[string]string{"version": h.WinVersion, "url": h.WinURL}
		}
		reply(w, out)
	case "connect":
		st.Lock()
		k, ok := st.selectedKey()
		mode := st.Settings.Mode
		st.Unlock()
		if !ok {
			reply(w, map[string]any{"error": "Сначала добавьте ключ"})
			return
		}
		if mode == "tun" && !isAdmin() {
			reply(w, map[string]any{"need_admin": true})
			return
		}
		a.engine.Start(k, mode)
		reply(w, map[string]any{"ok": true})
	case "disconnect":
		go a.engine.Stop()
		reply(w, map[string]any{"ok": true})
	case "elevate":
		a.engine.Stop()
		if err := relaunchElevated("--connect"); err != nil {
			reply(w, map[string]any{"error": "Windows не дал права администратора"})
			return
		}
		reply(w, map[string]any{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); a.quit() }()
	case "keys":
		st.Lock()
		list := make([]map[string]any, 0, len(st.Keys))
		sel, _ := st.selectedKey()
		for _, k := range st.Keys {
			list = append(list, map[string]any{"id": k.ID, "name": k.Name, "kind": k.Kind, "host": k.Host, "expires": k.Expires, "selected": k.ID == sel.ID})
		}
		st.Unlock()
		reply(w, list)
	case "keys/add":
		k, err := parseKey(str("link"))
		if err != nil {
			reply(w, map[string]any{"error": err.Error()})
			return
		}
		st.Lock()
		found := false
		for i := range st.Keys {
			if st.Keys[i].ID == k.ID {
				found = true
				st.Keys[i] = k
			}
		}
		if !found {
			st.Keys = append(st.Keys, k)
		}
		st.Selected = k.ID
		err = st.save()
		st.Unlock()
		if err != nil {
			reply(w, map[string]any{"error": "Не удалось сохранить ключ"})
			return
		}
		reply(w, map[string]any{"ok": true, "name": k.Name})
	case "keys/select", "keys/delete", "keys/rename":
		id := str("id")
		st.Lock()
		for i := range st.Keys {
			if st.Keys[i].ID != id {
				continue
			}
			switch {
			case strings.HasSuffix(r.URL.Path, "select"):
				st.Selected = id
			case strings.HasSuffix(r.URL.Path, "rename") && str("name") != "":
				st.Keys[i].Name = string([]rune(str("name"))[:min(40, len([]rune(str("name"))))])
			case strings.HasSuffix(r.URL.Path, "delete"):
				st.Keys = append(st.Keys[:i], st.Keys[i+1:]...)
				if st.Selected == id {
					st.Selected = ""
				}
			}
			break
		}
		_ = st.save()
		st.Unlock()
		reply(w, map[string]any{"ok": true})
	case "settings":
		st.Lock()
		if v := str("mode"); v == "proxy" || v == "tun" {
			st.Settings.Mode = v
		}
		if v := str("theme"); v == "auto" || v == "dark" || v == "light" {
			st.Settings.Theme = v
		}
		if v, ok := in["autoconnect"].(bool); ok {
			st.Settings.AutoConnect = v
		}
		if v, ok := in["device_name"].(string); ok {
			st.Settings.DeviceName = string([]rune(strings.TrimSpace(v))[:min(40, len([]rune(strings.TrimSpace(v))))])
		}
		var autoErr error
		if v, ok := in["autostart"].(bool); ok {
			if autoErr = setAutostart(v); autoErr == nil {
				st.Settings.Autostart = v
			}
		}
		_ = st.save()
		set := st.Settings
		st.Unlock()
		out := map[string]any{"ok": true, "settings": set}
		if autoErr != nil {
			out["error"] = "Не удалось настроить автозапуск"
		}
		reply(w, out)
	case "logs":
		reply(w, a.engine.Logs())
	case "minimize":
		if a.minimize != nil {
			a.minimize()
		}
		reply(w, map[string]any{"ok": true})
	case "open":
		if u := str("url"); strings.HasPrefix(u, "https://") {
			openURL(u)
		}
		reply(w, map[string]any{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

// helloLoop — раз в минуту отметка на сервере (для ключей Dypster).
func (a *App) helloLoop(ctx context.Context) {
	for {
		if h, err := sendHello(ctx, a.store); err == nil {
			a.hello = h
			if h != nil && h.Limit && a.engine.Running() {
				a.engine.logf("Превышен лимит устройств на ключе")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(60 * time.Second):
		}
	}
}

var _ = os.Getpid
