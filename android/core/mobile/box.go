// SPDX-License-Identifier: GPL-3.0-only
package mobile

// Dypster: VLESS и Hysteria2 через sing-box. Ссылка ключа превращается в
// конфиг sing-box; TUN создаёт Android (тот же VpnService), ядро получает fd.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const (
	boxTunAddress = "172.19.0.1/30"
	boxTunDNS     = "172.19.0.2"
	boxTunMTU     = 1500
)

func isBoxLink(raw string) bool {
	l := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(l, "vless://") || strings.HasPrefix(l, "hysteria2://") || strings.HasPrefix(l, "hy2://")
}

// importBoxLink разбирает vless:// или hysteria2:// в профиль. Сама ссылка
// хранится в профиле (поле box), конфиг sing-box строится при подключении.
func importBoxLink(raw string) (profile, error) {
	var p profile
	out, err := boxOutbound(raw)
	if err != nil {
		return p, err
	}
	u, _ := url.Parse(strings.TrimSpace(raw))
	p.Box = strings.TrimSpace(raw)
	p.Mode = out["type"].(string)
	p.Host = out["server"].(string)
	p.Port = out["server_port"].(int)
	p.Workers = 1
	p.Name = strings.TrimSpace(u.Fragment)
	if p.Name == "" {
		p.Name = map[string]string{"vless": "VLESS", "hysteria2": "Hysteria2"}[p.Mode]
	}
	return p, nil
}

func badBox(msg string) error { return errors.New(msg) }

// boxOutbound строит outbound sing-box из ссылки. Секреты в ошибки не попадают.
func boxOutbound(raw string) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User == nil {
		return nil, badBox("Некорректная ссылка ключа")
	}
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 || port > 65535 || host == "" {
		return nil, badBox("В ссылке нет адреса или порта сервера")
	}
	q := u.Query()
	secret := u.User.Username()
	if pw, ok := u.User.Password(); ok && pw != "" { // hysteria2://user:pass@ (редко)
		secret += ":" + pw
	}
	if secret == "" {
		return nil, badBox("В ссылке нет ключа доступа")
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
				return nil, badBox("Неизвестный тип obfs в ссылке Hysteria2")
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
					return nil, badBox("В ссылке REALITY нет публичного ключа (pbk)")
				}
				tls["reality"] = map[string]any{"enabled": true, "public_key": q.Get("pbk"), "short_id": q.Get("sid")}
			}
			out["tls"] = tls
		default:
			return nil, badBox("Тип защиты «" + sec + "» не поддерживается")
		}
		path := q.Get("path")
		switch t := strings.ToLower(q.Get("type")); t {
		case "", "tcp", "raw":
			if h := q.Get("headerType"); h != "" && h != "none" {
				return nil, badBox("TCP с маскировкой заголовка не поддерживается")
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
			return nil, badBox("Транспорт «" + t + "» пока не поддерживается")
		}
		return out, nil
	}
	return nil, badBox("Поддерживаются ссылки vless:// и hysteria2://")
}

// boxConfig — полный конфиг sing-box: TUN от Android, DNS через прокси,
// частные адреса напрямую, всё остальное — в ключ.
func boxConfig(link string) (string, error) {
	out, err := boxOutbound(link)
	if err != nil {
		return "", err
	}
	cfg := map[string]any{
		"log": map[string]any{"level": "warn"},
		"dns": map[string]any{
			"servers": []any{
				map[string]any{"type": "https", "tag": "remote", "server": "1.1.1.1", "detour": "proxy"},
				map[string]any{"type": "local", "tag": "local"},
			},
			"final":    "remote",
			"strategy": "ipv4_only",
		},
		"inbounds": []any{map[string]any{
			"type": "tun", "tag": "tun-in", "address": []string{boxTunAddress}, "mtu": boxTunMTU,
			"auto_route": true, "stack": "gvisor",
		}},
		"outbounds": []any{out, map[string]any{"type": "direct", "tag": "direct"}},
		"route": map[string]any{
			"rules": []any{
				map[string]any{"action": "sniff"},
				map[string]any{"protocol": "dns", "action": "hijack-dns"},
				map[string]any{"ip_is_private": true, "outbound": "direct"},
			},
			"final":                   "proxy",
			"default_domain_resolver": "local",
		},
	}
	data, err := json.Marshal(cfg)
	return string(data), err
}

func boxProvision() string {
	data, _ := json.Marshal(map[string]any{"address": boxTunAddress, "mtu": boxTunMTU, "dns": boxTunDNS})
	return string(data)
}

// runBox: для sing-box подготовка не нужна — сразу отдаём параметры TUN,
// ядро стартует в Attach, когда Android выдаст fd.
func (s *Session) runBox() {
	defer close(s.done)
	defer func() {
		sessions.Lock()
		if sessions.active == s {
			sessions.active = nil
		}
		sessions.Unlock()
	}()
	s.log(fmt.Sprintf("[APP] Starting mode=%s peer=%s", s.cfg.Mode, net.JoinHostPort(s.cfg.Host, fmt.Sprint(s.cfg.Port))))
	s.mu.Lock()
	s.provision = boxProvision()
	s.mu.Unlock()
	<-s.ctx.Done()
	s.mu.Lock()
	b := s.box
	s.box = nil
	s.mu.Unlock()
	if b != nil {
		b.close()
	}
}

func (s *Session) attachBox(fd int) error {
	s.mu.Lock()
	if s.ctx.Err() != nil || s.box != nil {
		s.mu.Unlock()
		return errors.New("Туннель не готов")
	}
	s.mu.Unlock()
	conf, err := boxConfig(s.cfg.Box)
	if err != nil {
		return err
	}
	b, err := startBox(context.Background(), conf, fd, s.log)
	if err != nil {
		msg := s.redact(err.Error())
		s.fail(errors.New("Не удалось запустить " + s.cfg.Mode + ": " + msg))
		return errors.New(msg)
	}
	s.mu.Lock()
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		b.close()
		return errors.New("Подключение отменено")
	}
	s.box = b
	s.mu.Unlock()
	s.log("[APP] " + s.cfg.Mode + " started")
	return nil
}
