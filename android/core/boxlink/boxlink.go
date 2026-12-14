// SPDX-License-Identifier: GPL-3.0-only

// Package boxlink превращает ссылки vless:// и hysteria2:// в outbound sing-box.
// Общий для Android и Windows. Секреты в тексты ошибок не попадают.
package boxlink

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// IsLink — ссылка VLESS или Hysteria2.
func IsLink(raw string) bool {
	l := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(l, "vless://") || strings.HasPrefix(l, "hysteria2://") || strings.HasPrefix(l, "hy2://")
}

func bad(msg string) error { return errors.New(msg) }

// Outbound строит outbound sing-box из ссылки. Секреты в ошибки не попадают.
func Outbound(raw string) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User == nil {
		return nil, bad("Некорректная ссылка ключа")
	}
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 || port > 65535 || host == "" {
		return nil, bad("В ссылке нет адреса или порта сервера")
	}
	q := u.Query()
	secret := u.User.Username()
	if pw, ok := u.User.Password(); ok && pw != "" { // hysteria2://user:pass@ (редко)
		secret += ":" + pw
	}
	if secret == "" {
		return nil, bad("В ссылке нет ключа доступа")
	}
	sni := q.Get("sni")
	if sni == "" {
		sni = q.Get("peer")
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "hysteria2", "hy2":
		tls := map[string]any{"enabled": true, "alpn": []string{"h3"}}
		if sni != "" {
			tls["server_name"] = sni
		} else if net.ParseIP(host) == nil {
			tls["server_name"] = host
		}
		if v := q.Get("insecure"); v == "1" || strings.EqualFold(v, "true") {
			tls["insecure"] = true
		}
		out := map[string]any{"type": "hysteria2", "tag": "proxy", "server": host, "server_port": port, "password": secret, "tls": tls}
		if o := q.Get("obfs"); o != "" {
			if o != "salamander" {
				return nil, bad("Неизвестный тип obfs в ссылке Hysteria2")
			}
			out["obfs"] = map[string]any{"type": "salamander", "password": q.Get("obfs-password")}
		}
		return out, nil
	case "vless":
		out := map[string]any{"type": "vless", "tag": "proxy", "server": host, "server_port": port, "uuid": secret, "packet_encoding": "xudp"}
		if f := q.Get("flow"); f != "" {
			out["flow"] = f
		}
		switch sec := strings.ToLower(q.Get("security")); sec {
		case "", "none":
		case "tls", "reality":
			tls := map[string]any{"enabled": true}
			if sni != "" {
				tls["server_name"] = sni
			} else if net.ParseIP(host) == nil {
				tls["server_name"] = host
			}
			if a := q.Get("alpn"); a != "" {
				tls["alpn"] = strings.Split(a, ",")
			}
			if v := q.Get("allowInsecure"); v == "1" || strings.EqualFold(v, "true") {
				tls["insecure"] = true
			}
			fp := q.Get("fp")
			if fp == "" {
				fp = "chrome"
			}
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
			if sec == "reality" {
				if q.Get("pbk") == "" {
					return nil, bad("В ссылке REALITY нет публичного ключа (pbk)")
				}
				tls["reality"] = map[string]any{"enabled": true, "public_key": q.Get("pbk"), "short_id": q.Get("sid")}
			}
			out["tls"] = tls
		default:
			return nil, bad("Тип защиты «" + sec + "» не поддерживается")
		}
		path := q.Get("path")
		switch t := strings.ToLower(q.Get("type")); t {
		case "", "tcp", "raw":
			if h := q.Get("headerType"); h != "" && h != "none" {
				return nil, bad("TCP с маскировкой заголовка не поддерживается")
			}
		case "ws":
			tr := map[string]any{"type": "ws", "path": path}
			if h := q.Get("host"); h != "" {
				tr["headers"] = map[string]any{"Host": h}
			}
			if pu, e := url.Parse(path); e == nil { // ?ed=2048 → early data
				if ed, e := strconv.Atoi(pu.Query().Get("ed")); e == nil && ed > 0 {
					tr["path"] = pu.Path
					tr["max_early_data"] = ed
					tr["early_data_header_name"] = "Sec-WebSocket-Protocol"
				}
			}
			out["transport"] = tr
		case "grpc":
			out["transport"] = map[string]any{"type": "grpc", "service_name": q.Get("serviceName")}
		case "httpupgrade":
			tr := map[string]any{"type": "httpupgrade", "path": path}
			if h := q.Get("host"); h != "" {
				tr["host"] = h
			}
			out["transport"] = tr
		case "http", "h2":
			tr := map[string]any{"type": "http", "path": path}
			if h := q.Get("host"); h != "" {
				tr["host"] = strings.Split(h, ",")
			}
			out["transport"] = tr
		default:
			return nil, bad("Транспорт «" + t + "» пока не поддерживается")
		}
		return out, nil
	}
	return nil, bad("Поддерживаются ссылки vless:// и hysteria2://")
}

