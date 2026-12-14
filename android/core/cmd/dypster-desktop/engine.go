// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/bufio"
	sjson "github.com/sagernet/sing/common/json"
	N "github.com/sagernet/sing/common/network"

	"github.com/prodject/vbridge/androidcore/boxlink"
)

const (
	proxyAddr = "127.0.0.1:1080" // SOCKS5 + HTTP (mixed)
	dnsDirect = "77.88.8.8"      // для DION и адресов серверов — напрямую
)

type Phase string

const (
	PhaseOff        Phase = "off"
	PhaseConnecting Phase = "connecting"
	PhaseOn         Phase = "on"
	PhaseError      Phase = "error"
)

type State struct {
	Phase    Phase  `json:"phase"`
	Message  string `json:"message"`
	Since    int64  `json:"since"`
	Up       int64  `json:"up"`
	Down     int64  `json:"down"`
	Exit     string `json:"exit"`
	KeyID    string `json:"key_id"`
	Mode     string `json:"mode"`
	Announce string `json:"announce"`
	Expires  int64  `json:"expires"`
}

type Engine struct {
	mu      sync.Mutex
	state   State
	cancel  context.CancelFunc
	done    chan struct{}
	up      atomic.Int64
	down    atomic.Int64
	logs    []string
	onPhase func(Phase)
}

func (e *Engine) logf(s string) {
	e.mu.Lock()
	e.logs = append(e.logs, time.Now().Format("15:04:05 ")+s)
	if len(e.logs) > 300 {
		e.logs = e.logs[len(e.logs)-300:]
	}
	e.mu.Unlock()
}

func (e *Engine) Logs() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.logs...)
}

func (e *Engine) State() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.state
	s.Up, s.Down = e.up.Load(), e.down.Load()
	return s
}

func (e *Engine) set(f func(*State)) {
	e.mu.Lock()
	old := e.state.Phase
	f(&e.state)
	p, cb := e.state.Phase, e.onPhase
	e.mu.Unlock()
	if p != old && cb != nil {
		cb(p)
	}
}

// Start подключает ключ; повторные попытки молча, пока не вызван Stop.
func (e *Engine) Start(k Key, mode string) {
	e.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	e.mu.Lock()
	e.cancel, e.done = cancel, done
	e.mu.Unlock()
	e.up.Store(0)
	e.down.Store(0)
	e.set(func(s *State) {
		*s = State{Phase: PhaseConnecting, Message: "Подключаемся…", KeyID: k.ID, Mode: mode, Expires: k.Expires, Announce: s.Announce}
	})
	go func() {
		defer close(done)
		delay := 3 * time.Second
		for attempt := 0; ctx.Err() == nil; attempt++ {
			err := e.runOnce(ctx, k, mode)
			if ctx.Err() != nil {
				break
			}
			msg := "Связь прервалась, переподключаемся…"
			if err != nil {
				e.logf("Ошибка: " + err.Error())
				if attempt >= 2 {
					msg = "Подключение временно недоступно. Ожидайте, скоро починим."
				}
			}
			e.set(func(s *State) { s.Phase, s.Message, s.Exit = PhaseConnecting, msg, "" })
			select {
			case <-ctx.Done():
			case <-time.After(delay):
			}
			if delay < 30*time.Second {
				delay *= 2
			}
		}
		e.set(func(s *State) { s.Phase, s.Message, s.Exit, s.Since = PhaseOff, "Отключено", "", 0 })
	}()
}

func (e *Engine) Stop() {
	e.mu.Lock()
	cancel, done := e.cancel, e.done
	e.cancel, e.done = nil, nil
	e.mu.Unlock()
	if cancel != nil {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
	}
}

func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cancel != nil
}

// runOnce — одно подключение до разрыва или отмены.
func (e *Engine) runOnce(ctx context.Context, k Key, mode string) error {
	var out map[string]any
	var tunnel *csqttTunnel
	remoteDNS := "1.1.1.1"
	if k.Kind == "csqtt" {
		c, err := parseCSQTT(k.Link)
		if err != nil {
			return err
		}
		e.set(func(s *State) { s.Message = "Получаем доступ к серверу…" })
		tunnel, err = startCSQTT(ctx, c, e.logf)
		if err != nil {
			return err
		}
		defer tunnel.Close()
		activeTunnel.Store(tunnel)
		defer activeTunnel.CompareAndSwap(tunnel, nil)
		out = map[string]any{"type": typeCSQTT, "tag": "proxy"}
		remoteDNS = tunnel.dns.String()
	} else {
		var err error
		if out, err = boxlink.Outbound(k.Link); err != nil {
			return err
		}
	}
	conf, err := buildConfig(out, mode, remoteDNS)
	if err != nil {
		return err
	}
	b, err := e.startBox(ctx, conf)
	if err != nil {
		return fmt.Errorf("sing-box: %w", err)
	}
	defer b.Close()
	restore := func() {}
	if mode != "tun" {
		restore = enableSystemProxy(proxyAddr)
	}
	defer restore()
	e.set(func(s *State) { s.Phase, s.Message, s.Since = PhaseOn, "Соединение защищено", time.Now().Unix() })
	e.logf("Подключено: " + k.Name + " (" + k.Kind + ", " + map[string]string{"tun": "весь компьютер", "proxy": "прокси"}[mode] + ")")
	go e.fetchExit(ctx)
	if tunnel != nil {
		select {
		case <-ctx.Done():
			return nil
		case <-tunnel.Done():
			return errors.New("связь с сервером потеряна")
		}
	}
	<-ctx.Done()
	return nil
}

func (e *Engine) fetchExit(ctx context.Context) {
	pu, _ := url.Parse("http://" + proxyAddr)
	cl := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	for i := 0; i < 3 && ctx.Err() == nil; i++ {
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.ipify.org", nil)
		if resp, err := cl.Do(req); err == nil {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
			resp.Body.Close()
			if ip := net.ParseIP(strings.TrimSpace(string(b))); ip != nil {
				e.set(func(s *State) { s.Exit = ip.String() })
				return
			}
		}
		time.Sleep(3 * time.Second)
	}
}

func buildConfig(out map[string]any, mode, remoteDNS string) (string, error) {
	exe, _ := os.Executable()
	inbounds := []any{map[string]any{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": 1080}}
	rules := []any{
		map[string]any{"action": "sniff"},
		map[string]any{"protocol": "dns", "action": "hijack-dns"},
		map[string]any{"ip_is_private": true, "outbound": "direct"},
	}
	route := map[string]any{"final": "proxy", "default_domain_resolver": "direct-dns", "auto_detect_interface": true}
	if mode == "tun" {
		inbounds = append(inbounds, map[string]any{"type": "tun", "tag": "tun-in", "interface_name": "Dypster VPN",
			"address": []string{"172.19.0.1/30"}, "mtu": 1500, "auto_route": true, "strict_route": true, "stack": "gvisor"})
		// свои соединения (DION, TURN, сервер) — мимо туннеля
		rules = append([]any{map[string]any{"inbound": []string{"tun-in"}, "process_path": []string{exe}, "outbound": "direct"}}, rules...)
		route["find_process"] = true
	}
	route["rules"] = rules
	cfg := map[string]any{
		"log": map[string]any{"level": "warn"},
		"dns": map[string]any{
			"servers": []any{
				map[string]any{"type": "udp", "tag": "remote", "server": remoteDNS, "detour": "proxy"},
				map[string]any{"type": "udp", "tag": "direct-dns", "server": dnsDirect},
			},
			"rules":    []any{map[string]any{"domain_suffix": []string{"dion.vc", "dion.ru", "ipify.org"}, "server": "direct-dns"}},
			"final":    "remote",
			"strategy": "ipv4_only",
		},
		"inbounds":  inbounds,
		"outbounds": []any{out, map[string]any{"type": "direct", "tag": "direct"}},
		"route":     route,
	}
	if out["type"] == typeCSQTT {
		// у сетевого стека CSQTT свой DNS; ipify через туннель, чтобы показать IP выхода
		cfg["dns"].(map[string]any)["rules"] = []any{map[string]any{"domain_suffix": []string{"dion.vc", "dion.ru"}, "server": "direct-dns"}}
	}
	data, err := json.Marshal(cfg)
	return string(data), err
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

type logWriter struct{ e *Engine }

func (w logWriter) WriteMessage(level log.Level, message string) {
	if level <= log.LevelWarn {
		w.e.logf("[sing-box] " + ansi.ReplaceAllString(message, ""))
	}
}

func (e *Engine) startBox(parent context.Context, conf string) (*box.Box, error) {
	reg := include.OutboundRegistry()
	registerCSQTT(reg)
	ctx := box.Context(parent, include.InboundRegistry(), reg, include.EndpointRegistry(),
		include.DNSTransportRegistry(), include.ServiceRegistry(), include.CertificateProviderRegistry())
	opts, err := sjson.UnmarshalExtendedContext[option.Options](ctx, []byte(conf))
	if err != nil {
		return nil, err
	}
	if wd := filepath.Join(dataDir(), "box"); os.MkdirAll(wd, 0o700) == nil {
		_ = wd
	}
	b, err := box.New(box.Options{Context: ctx, Options: opts, PlatformLogWriter: logWriter{e}})
	if err != nil {
		return nil, err
	}
	b.Router().AppendTracker(&counter{e})
	if err = b.Start(); err != nil {
		b.Close()
		return nil, err
	}
	return b, nil
}

type counter struct{ e *Engine }

func (c *counter) RoutedConnection(ctx context.Context, conn net.Conn, m adapter.InboundContext, r adapter.Rule, o adapter.Outbound) net.Conn {
	if o != nil && o.Tag() != "proxy" {
		return conn
	}
	return bufio.NewCounterConn(conn, []N.CountFunc{func(n int64) { c.e.up.Add(n) }}, []N.CountFunc{func(n int64) { c.e.down.Add(n) }})
}

func (c *counter) RoutedPacketConnection(ctx context.Context, conn N.PacketConn, m adapter.InboundContext, r adapter.Rule, o adapter.Outbound) N.PacketConn {
	if o != nil && o.Tag() != "proxy" {
		return conn
	}
	return bufio.NewCounterPacketConn(conn, []N.CountFunc{func(n int64) { c.e.up.Add(n) }}, []N.CountFunc{func(n int64) { c.e.down.Add(n) }})
}

func (c *counter) RoutedFlow(ctx context.Context, m adapter.InboundContext, r adapter.Rule, o adapter.Outbound) tun.FlowTracker {
	return nil
}

func urlUnescape(s string) (string, error) { return url.PathUnescape(s) }
