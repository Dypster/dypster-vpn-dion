// Dypster VPN для Windows (тестовая версия): CSQTT 2.5 через TURN-серверы DION.
// Поднимает локальный SOCKS5 (127.0.0.1:1080) и HTTP-прокси (127.0.0.1:1081).
// Основано на VBridge (GPL-3.0) — github.com/prodject/VBridge.
package main

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/amnezia-vpn/amneziawg-apple/pkg/csqtt25"
	"github.com/amnezia-vpn/amneziawg-apple/pkg/proxy"
	"github.com/pion/logging"
	"github.com/pion/turn/v5"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

type Config struct {
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Password string   `json:"password"`
	Rooms    []string `json:"rooms"`
	Workers  int      `json:"workers"`
	Socks    string   `json:"socks"`
	HTTP     string   `json:"http"`
}

func parseLink(raw string) (Config, error) {
	var c Config
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(raw), "csqtt://") {
		return c, errors.New("нужна ссылка вида csqtt://…")
	}
	body, name, _ := strings.Cut(raw[8:], "#")
	_ = name
	body, err := url.PathUnescape(body)
	if err != nil {
		return c, err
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
	for _, h := range strings.Split(f.Get("hashes"), "+") {
		if strings.Contains(h, "dion") {
			c.Rooms = append(c.Rooms, h)
		}
	}
	return c, nil
}

func loadConfig() Config {
	exe, _ := os.Executable()
	path := filepath.Join(filepath.Dir(exe), "dypster.json")
	var c Config
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	switch {
	case strings.HasPrefix(strings.ToLower(arg), "csqtt://"):
		var err error
		if c, err = parseLink(arg); err != nil {
			die("Ссылка: %v", err)
		}
		saveConfig(path, c)
	case arg != "":
		path = arg
		fallthrough
	default:
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Println("Вставьте ссылку-ключ csqtt://… (её присылает бот) и нажмите Enter:")
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			if c, err = parseLink(line); err != nil {
				die("Ссылка: %v", err)
			}
			saveConfig(path, c)
		} else if err := json.Unmarshal(data, &c); err != nil {
			die("Ошибка в %s: %v", path, err)
		}
	}
	if c.Workers <= 0 {
		c.Workers = 4
	}
	if c.Socks == "" {
		c.Socks = "127.0.0.1:1080"
	}
	if c.HTTP == "" {
		c.HTTP = "127.0.0.1:1081"
	}
	if c.Host == "" || c.Port == 0 || c.Password == "" || len(c.Rooms) == 0 {
		die("В ключе нет сервера, пароля или ссылки на встречу DION")
	}
	return c
}

func saveConfig(path string, c Config) {
	data, _ := json.MarshalIndent(c, "", " ")
	if err := os.WriteFile(path, data, 0o600); err == nil {
		log.Printf("Ключ сохранён в %s — в следующий раз просто запустите программу", path)
	}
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

func main() {
	log.SetFlags(log.Ltime)
	if len(os.Args) > 1 && strings.EqualFold(os.Args[1], "off") {
		disableSystemProxy("127.0.0.1:1081")
		fmt.Println("Системный прокси Dypster выключен.")
		return
	}
	cfg := loadConfig()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	peer, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		die("Не удалось определить адрес сервера: %v", err)
	}
	log.Printf("Dypster VPN: сервер %s, встреч DION в списке: %d", peer, len(cfg.Rooms))
	dion := proxy.NewDIONSession(ctx, strings.Join(cfg.Rooms, "\n"), func() { log.Print("DION: встреча обновлена") },
		func(err error) { log.Printf("DION: ошибка: %v", err); cancel() })
	defer dion.Close()

	dial := func(ctx context.Context, id int) (net.PacketConn, net.Addr, func(), error) {
		cred, err := dion.Credentials(ctx)
		if err != nil {
			return nil, nil, nil, err
		}
		var control net.PacketConn
		if cred.UseUDP(false) {
			control, err = net.ListenPacket("udp4", ":0")
		} else {
			var conn net.Conn
			conn, err = (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, "tcp", cred.Address)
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
			client.Close(); control.Close()
			return nil, nil, nil, err
		}
		allocated, err := client.Allocate()
		if err != nil {
			client.Close(); control.Close()
			return nil, nil, nil, fmt.Errorf("TURN: %w", err)
		}
		relay := &relayConn{PacketConn: allocated, control: control, client: client}
		if err = client.CreatePermission(peer); err != nil {
			relay.Close()
			return nil, nil, nil, err
		}
		log.Printf("поток %d: TURN DION %s выделен", id, cred.Address)
		return relay, peer, func() { relay.Close() }, nil
	}

	down := make(chan []byte, 1024)
	boot, bootCancel := context.WithTimeout(ctx, 90*time.Second)
	engine, err := csqtt25.Dial(boot, csqtt25.ClientConfig{
		Password: cfg.Password, Workers: cfg.Workers, Mode: csqtt25.ModeUnified, Keys: csqtt25.KeysAuto,
		Dial: dial, Deliver: func(pkt []byte) {
			select {
			case down <- pkt:
			default:
			}
		},
		WriteBound: csqtt25.DefaultWriteBound, WakeWindow: 10 * time.Second,
		Logf: func(format string, args ...any) {
			if strings.Contains(format, "configuration:") || strings.Contains(format, "agrees to") {
				log.Printf(format, args...)
			}
		},
	})
	bootCancel()
	if err != nil {
		die("Не удалось подключиться к серверу: %v", err)
	}
	defer engine.Close()
	conf := engine.Config()
	log.Printf("Сервер готов: адрес в туннеле %s, DNS %v", conf.TunnelIP, conf.DNS)

	local, err := netip.ParseAddr(strings.Split(conf.TunnelIP, "/")[0])
	if err != nil {
		die("Сервер выдал странный адрес: %q", conf.TunnelIP)
	}
	var dns []netip.Addr
	for _, d := range strings.FieldsFunc(conf.DNS, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if a, err := netip.ParseAddr(strings.TrimSpace(d)); err == nil {
			dns = append(dns, a)
		}
	}
	if len(dns) == 0 {
		dns = []netip.Addr{netip.MustParseAddr("1.1.1.1")}
	}
	tdev, tnet, err := netstack.CreateNetTUN([]netip.Addr{local}, dns, 1400)
	if err != nil {
		die("netstack: %v", err)
	}
	// up: сетевой стек → сервер
	go func() {
		bufs := [][]byte{make([]byte, 2048)}
		sizes := []int{0}
		for {
			n, err := tdev.Read(bufs, sizes, 0)
			if err != nil {
				return
			}
			for i := 0; i < n; i++ {
				pkt := append([]byte(nil), bufs[i][:sizes[i]]...)
				_ = engine.Send(pkt)
			}
		}
	}()
	// down: сервер → сетевой стек
	go func() {
		for pkt := range down {
			_, _ = tdev.Write([][]byte{pkt}, 0)
		}
	}()

	go serveSOCKS(cfg.Socks, tnet)
	go serveHTTP(cfg.HTTP, tnet)
	restore := enableSystemProxy(cfg.HTTP)
	defer restore()
	log.Printf("ГОТОВО. Системный прокси Windows включён (%s), SOCKS5: %s. Закройте окно или Ctrl+C — выход", cfg.HTTP, cfg.Socks)
	select {
	case <-ctx.Done():
	case <-engine.Done():
		if err := engine.Err(); err != nil {
			log.Printf("Соединение с сервером потеряно: %v", err)
		}
	}
}

// ---- SOCKS5 (CONNECT, без авторизации) ----

func serveSOCKS(addr string, tnet *netstack.Net) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("SOCKS5 не запущен (порт занят?): %v", err)
		return
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go handleSOCKS(c, tnet)
	}
}

func handleSOCKS(c net.Conn, tnet *netstack.Net) {
	defer c.Close()
	r := bufio.NewReader(c)
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(r, hdr); err != nil || hdr[0] != 5 {
		return
	}
	if _, err := io.ReadFull(r, make([]byte, hdr[1])); err != nil {
		return
	}
	c.Write([]byte{5, 0})
	req := make([]byte, 4)
	if _, err := io.ReadFull(r, req); err != nil || req[1] != 1 {
		c.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	var host string
	switch req[3] {
	case 1:
		b := make([]byte, 4)
		io.ReadFull(r, b)
		host = net.IP(b).String()
	case 3:
		l, _ := r.ReadByte()
		b := make([]byte, l)
		io.ReadFull(r, b)
		host = string(b)
	case 4:
		b := make([]byte, 16)
		io.ReadFull(r, b)
		host = net.IP(b).String()
	default:
		return
	}
	pb := make([]byte, 2)
	io.ReadFull(r, pb)
	target := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(pb))))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	up, err := tnet.DialContext(ctx, "tcp", target)
	cancel()
	if err != nil {
		c.Write([]byte{5, 4, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer up.Close()
	c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	pipe(c, r, up)
}

func pipe(c net.Conn, r io.Reader, up net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { io.Copy(up, r); closeWrite(up); wg.Done() }()
	go func() { io.Copy(c, up); closeWrite(c); wg.Done() }()
	wg.Wait()
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		cw.CloseWrite()
	}
}

// ---- HTTP-прокси (CONNECT + обычные запросы) для системного прокси Windows ----

func serveHTTP(addr string, tnet *netstack.Net) {
	tr := &http.Transport{DialContext: tnet.DialContext, ForceAttemptHTTP2: false}
	h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodConnect {
			ctx, cancel := context.WithTimeout(req.Context(), 20*time.Second)
			up, err := tnet.DialContext(ctx, "tcp", req.Host)
			cancel()
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			hj, ok := w.(http.Hijacker)
			if !ok {
				up.Close()
				return
			}
			c, buf, err := hj.Hijack()
			if err != nil {
				up.Close()
				return
			}
			c.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
			pipe(c, buf, up)
			up.Close()
			c.Close()
			return
		}
		if req.URL.Scheme == "" {
			http.Error(w, "proxy only", http.StatusBadRequest)
			return
		}
		req.RequestURI = ""
		resp, err := tr.RoundTrip(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	})
	if err := http.ListenAndServe(addr, h); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("HTTP-прокси: %v", err)
	}
}

// die печатает ошибку и ждёт Enter, чтобы окно не закрылось сразу при запуске двойным кликом.
func die(format string, args ...any) {
	log.Printf(format, args...)
	fmt.Println("\nНажмите Enter, чтобы закрыть окно.")
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(1)
}
