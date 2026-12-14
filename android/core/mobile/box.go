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
	"strings"

	"github.com/prodject/vbridge/androidcore/boxlink"
)

const (
	boxTunAddress = "172.19.0.1/30"
	boxTunDNS     = "172.19.0.2"
	boxTunMTU     = 1500
)

func isBoxLink(raw string) bool { return boxlink.IsLink(raw) }

func boxOutbound(raw string) (map[string]any, error) { return boxlink.Outbound(raw) }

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
