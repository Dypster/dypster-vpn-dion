// SPDX-License-Identifier: GPL-3.0-only
package main

// Подключение по ключу Dypster (csqtt://): встреча DION → TURN → CSQTT 2.5 → сетевой стек в памяти.
// Сетевой стек отдаётся sing-box как выход «dypster-csqtt» (TCP и UDP).

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/amnezia-vpn/amneziawg-apple/pkg/csqtt25"
	"github.com/amnezia-vpn/amneziawg-apple/pkg/proxy"
	"github.com/pion/logging"
	"github.com/pion/turn/v5"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

type csqttKey struct {
	Host     string
	Port     int
	Password string
	Rooms    []string
	Workers  int
	Expires  int64
	Name     string
}

func parseCSQTT(raw string) (csqttKey, error) {
	var c csqttKey
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(raw), "csqtt://") {
		return c, errors.New("нужна ссылка вида csqtt://…")
	}
	body, name, _ := strings.Cut(raw[8:], "#")
	c.Name, _ = url.PathUnescape(name)
	body, err := url.PathUnescape(body)
	if err != nil {
		return c, errors.New("ссылка повреждена")
	}
	body = strings.Join(strings.Fields(body), "")
	var blob []byte
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		if blob, err = enc.DecodeString(body); err == nil {
			break
		}
	}
	if err != nil || len(blob) < 28 {
		return c, errors.New("ссылка повреждена")
	}
	key := sha256.Sum256([]byte("csqtt-chiper-key"))
	block, _ := aes.NewCipher(key[:])
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, blob[:12], blob[12:], nil)
	if err != nil || !strings.HasPrefix(string(plain), "connect?") {
		return c, errors.New("ссылка повреждена")
	}
	f, _ := url.ParseQuery(strings.ReplaceAll(string(plain)[8:], "+", "%2B"))
	c.Host = f.Get("host")
	c.Port, _ = strconv.Atoi(f.Get("peer"))
	c.Password = f.Get("password")
	c.Workers, _ = strconv.Atoi(f.Get("workers"))
	c.Expires, _ = strconv.ParseInt(f.Get("exp"), 10, 64)
	for _, h := range strings.Split(f.Get("hashes"), "+") {
		if strings.Contains(h, "dion") {
			c.Rooms = append(c.Rooms, h)
		}
	}
	if c.Workers <= 0 {
		c.Workers = 6
	}
	if c.Host == "" || c.Port == 0 || c.Password == "" || len(c.Rooms) == 0 {
		return c, errors.New("в ключе нет сервера, пароля или встречи DION")
	}
	return c, nil
}

type relayConn struct {
	net.PacketConn
	control net.PacketConn
	client  *turn.Client
}

func (r *relayConn) Close() error {
	err := r.PacketConn.Close()
	r.client.Close()
	r.control.Close()
	return err
}

type csqttTunnel struct {
	tnet   *netstack.Net
	dns    netip.Addr
	engine *csqtt25.Client
	dion   *proxy.DIONSession
	cancel context.CancelFunc
	once   sync.Once
}

func (t *csqttTunnel) Close() {
	t.once.Do(func() {
		t.cancel()
		t.engine.Close()
		t.dion.Close()
	})
}

func (t *csqttTunnel) Done() <-chan struct{} { return t.engine.Done() }

// startCSQTT поднимает туннель; блокирует до готовности (или ошибки, ≤90 с).
func startCSQTT(parent context.Context, k csqttKey, logf func(string)) (*csqttTunnel, error) {
	ctx, cancel := context.WithCancel(parent)
	peer, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(k.Host, strconv.Itoa(k.Port)))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("адрес сервера: %w", err)
	}
	rememberPhysical()
	proxy.SetSocketControlHook(bindControl) // HTTP/DNS DION тоже мимо туннеля
	failed := make(chan error, 1)
	dion := proxy.NewDIONSession(ctx, strings.Join(k.Rooms, "\n"), func() { logf("DION: встреча обновлена") },
		func(err error) {
			select {
			case failed <- err:
			default:
			}
		})
	dial := func(ctx context.Context, id int) (net.PacketConn, net.Addr, func(), error) {
		cred, err := dion.Credentials(ctx)
		if err != nil {
			return nil, nil, nil, err
		}
		var control net.PacketConn
		if cred.UseUDP(false) {
			control, err = (&net.ListenConfig{Control: bindControl}).ListenPacket(ctx, "udp4", ":0")
		} else {
			var conn net.Conn
			conn, err = (&net.Dialer{Timeout: 8 * time.Second, Control: bindControl}).DialContext(ctx, "tcp", cred.Address)
			if err == nil {
				control = turn.NewSTUNConn(conn)
			}
		}
		if err != nil {
			return nil, nil, nil, err
		}
		lf := logging.NewDefaultLoggerFactory()
		lf.DefaultLogLevel = logging.LogLevelError
		client, err := turn.NewClient(&turn.ClientConfig{TURNServerAddr: cred.Address, Conn: control,
			Username: cred.Username, Password: cred.Password, RequestedAddressFamily: turn.RequestedAddressFamilyIPv4, LoggerFactory: lf})
		if err != nil {
			control.Close()
			return nil, nil, nil, err
		}
		if err = client.Listen(); err != nil {
			client.Close()
			control.Close()
			return nil, nil, nil, err
		}
		allocated, err := client.Allocate()
		if err != nil {
			client.Close()
			control.Close()
			return nil, nil, nil, fmt.Errorf("TURN: %w", err)
		}
		relay := &relayConn{PacketConn: allocated, control: control, client: client}
		if err = client.CreatePermission(peer); err != nil {
			relay.Close()
			return nil, nil, nil, err
		}
		return relay, peer, func() { relay.Close() }, nil
	}
	var tdev interface {
		Write([][]byte, int) (int, error)
	}
	var devMu sync.Mutex
	boot, bootCancel := context.WithTimeout(ctx, 90*time.Second)
	defer bootCancel()
	go func() {
		select {
		case err := <-failed:
			logf("DION: " + err.Error())
			bootCancel()
		case <-boot.Done():
		}
	}()
	engine, err := csqtt25.Dial(boot, csqtt25.ClientConfig{
		Password: k.Password, Workers: k.Workers, Mode: csqtt25.ModeUnified, Keys: csqtt25.KeysAuto,
		Dial: dial, Deliver: func(pkt []byte) {
			devMu.Lock()
			d := tdev
			devMu.Unlock()
			if d != nil {
				_, _ = d.Write([][]byte{pkt}, 0)
			}
		},
		WriteBound: csqtt25.DefaultWriteBound, WakeWindow: 10 * time.Second,
		Logf: func(string, ...any) {},
	})
	if err != nil {
		dion.Close()
		cancel()
		return nil, fmt.Errorf("сервер не ответил: %w", err)
	}
	conf := engine.Config()
	local, err := netip.ParseAddr(strings.Split(conf.TunnelIP, "/")[0])
	if err != nil {
		engine.Close()
		dion.Close()
		cancel()
		return nil, errors.New("сервер выдал неверный адрес")
	}
	var dns []netip.Addr
	for _, d := range strings.FieldsFunc(conf.DNS, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if a, e := netip.ParseAddr(strings.TrimSpace(d)); e == nil && a.Is4() {
			dns = append(dns, a)
		}
	}
	if len(dns) == 0 {
		dns = []netip.Addr{netip.MustParseAddr("1.1.1.1")}
	}
	dev, tnet, err := netstack.CreateNetTUN([]netip.Addr{local}, dns, 1400)
	if err != nil {
		engine.Close()
		dion.Close()
		cancel()
		return nil, err
	}
	devMu.Lock()
	tdev = dev
	devMu.Unlock()
	go func() {
		bufs := [][]byte{make([]byte, 2048)}
		sizes := []int{0}
		for {
			n, err := dev.Read(bufs, sizes, 0)
			if err != nil {
				return
			}
			for i := 0; i < n; i++ {
				_ = engine.Send(append([]byte(nil), bufs[i][:sizes[i]]...))
			}
		}
	}()
	t := &csqttTunnel{tnet: tnet, dns: dns[0], engine: engine, dion: dion, cancel: cancel}
	go func() {
		select {
		case <-ctx.Done():
		case <-engine.Done():
		}
		dev.Close()
	}()
	logf(fmt.Sprintf("CSQTT: туннель готов, потоков %d", k.Workers))
	return t, nil
}
