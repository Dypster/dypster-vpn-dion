// SPDX-License-Identifier: GPL-3.0-only
package mobile

// Dypster: минимальная платформа sing-box для Android. Приложение исключено из
// своего VPN, поэтому сокеты ядра и так идут мимо туннеля; TUN даёт VpnService.

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/wlynxg/anet"
	"golang.org/x/sys/unix"
)

type boxInstance struct {
	instance *box.Box
	cancel   context.CancelFunc
	up, down atomic.Int64
}

func (b *boxInstance) close() {
	b.cancel()
	_ = b.instance.Close()
}

type boxLogWriter struct{ logf func(string) }

func (w boxLogWriter) WriteMessage(level log.Level, message string) {
	if level <= log.LevelWarn {
		w.logf("[sing-box] " + message)
	}
}

func startBox(parent context.Context, conf string, fd int, logf func(string)) (*boxInstance, error) {
	ctx := box.Context(parent, include.InboundRegistry(), include.OutboundRegistry(), include.EndpointRegistry(),
		include.DNSTransportRegistry(), include.ServiceRegistry(), include.CertificateProviderRegistry())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(conf))
	if err != nil {
		return nil, fmt.Errorf("конфиг: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	platform := &boxPlatform{fd: fd}
	ctx = service.ContextWith[adapter.PlatformInterface](ctx, platform)
	instance, err := box.New(box.Options{Context: ctx, Options: options, PlatformLogWriter: boxLogWriter{logf}})
	if err != nil {
		cancel()
		return nil, err
	}
	b := &boxInstance{instance: instance, cancel: cancel}
	instance.Router().AppendTracker(&boxCounter{b})
	if err = instance.Start(); err != nil {
		_ = instance.Close()
		cancel()
		return nil, err
	}
	return b, nil
}

func (b *boxInstance) resetNetwork() {
	b.instance.Network().ResetNetwork(context.Background())
}

// boxCounter считает трафик для экрана «скорость».
type boxCounter struct{ b *boxInstance }

func (c *boxCounter) RoutedConnection(ctx context.Context, conn net.Conn, m adapter.InboundContext, r adapter.Rule, o adapter.Outbound) net.Conn {
	return bufio.NewCounterConn(conn, []N.CountFunc{func(n int64) { c.b.up.Add(n) }}, []N.CountFunc{func(n int64) { c.b.down.Add(n) }})
}

func (c *boxCounter) RoutedPacketConnection(ctx context.Context, conn N.PacketConn, m adapter.InboundContext, r adapter.Rule, o adapter.Outbound) N.PacketConn {
	return bufio.NewCounterPacketConn(conn, []N.CountFunc{func(n int64) { c.b.up.Add(n) }}, []N.CountFunc{func(n int64) { c.b.down.Add(n) }})
}

func (c *boxCounter) RoutedFlow(ctx context.Context, m adapter.InboundContext, r adapter.Rule, o adapter.Outbound) tun.FlowTracker {
	return nil
}

// ---- платформа ----

type boxPlatform struct {
	fd      int
	network adapter.NetworkManager
	tunName string
	tunAddr []netip.Addr
}

var _ adapter.PlatformInterface = (*boxPlatform)(nil)

func (p *boxPlatform) Initialize(nm adapter.NetworkManager) error { p.network = nm; return nil }
func (p *boxPlatform) UsePlatformAutoDetectInterfaceControl() bool { return true }
func (p *boxPlatform) AutoDetectInterfaceControl(fd int) error     { return nil }
func (p *boxPlatform) UsePlatformInterface() bool                  { return true }

func (p *boxPlatform) OpenInterface(options *tun.Options, _ option.TunPlatformOptions) (tun.Tun, error) {
	name, err := tunName(p.fd)
	if err != nil {
		return nil, err
	}
	dup, err := syscall.Dup(p.fd)
	if err != nil {
		return nil, err
	}
	options.Name = name
	options.FileDescriptor = dup
	if options.InterfaceMonitor != nil {
		options.InterfaceMonitor.RegisterMyInterface(name)
	}
	p.tunName = name
	for _, prefix := range options.Inet4Address {
		p.tunAddr = append(p.tunAddr, prefix.Addr())
	}
	return tun.New(*options)
}

func (p *boxPlatform) ProcessPlatformOptions(option.TunPlatformOptions) error { return nil }
func (p *boxPlatform) UsePlatformDefaultInterfaceMonitor() bool             { return true }
func (p *boxPlatform) CreateDefaultInterfaceMonitor(l logger.Logger) tun.DefaultInterfaceMonitor {
	return &boxMonitor{p: p}
}
func (p *boxPlatform) UsePlatformNetworkInterfaces() bool { return true }

func (p *boxPlatform) NetworkInterfaces() ([]adapter.NetworkInterface, error) {
	ifaces, err := anet.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []adapter.NetworkInterface
	for i := range ifaces {
		it := ifaces[i]
		ni := adapter.NetworkInterface{Interface: control.Interface{Index: it.Index, MTU: it.MTU, Name: it.Name, Flags: it.Flags}}
		if addrs, e := anet.InterfaceAddrsByInterface(&it); e == nil {
			for _, a := range addrs {
				if pfx, e := netip.ParsePrefix(a.String()); e == nil {
					ni.Addresses = append(ni.Addresses, pfx)
				}
			}
		}
		switch {
		case strings.HasPrefix(it.Name, "wlan"):
			ni.Type = C.InterfaceTypeWIFI
		case strings.HasPrefix(it.Name, "rmnet"), strings.HasPrefix(it.Name, "ccmni"), strings.HasPrefix(it.Name, "seth"):
			ni.Type = C.InterfaceTypeCellular
		default:
			ni.Type = C.InterfaceTypeOther
		}
		out = append(out, ni)
	}
	return out, nil
}

func (p *boxPlatform) UnderNetworkExtension() bool                         { return false }
func (p *boxPlatform) NetworkExtensionIncludeAllNetworks() bool            { return false }
func (p *boxPlatform) ClearDNSCache()                                      {}
func (p *boxPlatform) RequestPermissionForWIFIState() error                { return nil }
func (p *boxPlatform) UsePlatformWIFIMonitor() bool                        { return false }
func (p *boxPlatform) ReadWIFIState(context.Context) adapter.WIFIState     { return adapter.WIFIState{} }
func (p *boxPlatform) UsePlatformConnectionOwnerFinder() bool              { return false }
func (p *boxPlatform) UsePlatformNotification() bool                       { return false }
func (p *boxPlatform) SendNotification(*adapter.Notification) error        { return nil }
func (p *boxPlatform) CancelNotification(string, int32) error              { return nil }
func (p *boxPlatform) MyInterfaceAddress() []netip.Addr                    { return p.tunAddr }
func (p *boxPlatform) UsePlatformNeighborResolver() bool                   { return false }
func (p *boxPlatform) UsePlatformShell() bool                              { return false }
func (p *boxPlatform) CheckPlatformShell() error                           { return nil }
func (p *boxPlatform) LookupSFTPServer() (string, error)                   { return "", os.ErrInvalid }
func (p *boxPlatform) ReadSystemSSHHostKey() ([]byte, error)               { return nil, os.ErrInvalid }
func (p *boxPlatform) TailscaleHostname() string                           { return "" }
func (p *boxPlatform) UsePlatformBridge() bool                             { return false }
func (p *boxPlatform) UsePlatformLocalDNSTransport() bool                  { return false }
func (p *boxPlatform) LookupUser(string) (*adapter.PlatformUser, error)    { return nil, os.ErrInvalid }
func (p *boxPlatform) StartNeighborMonitor(adapter.NeighborUpdateListener) error { return os.ErrInvalid }
func (p *boxPlatform) CloseNeighborMonitor(adapter.NeighborUpdateListener) error { return nil }
func (p *boxPlatform) FindConnectionOwner(*adapter.FindConnectionOwnerRequest) (*adapter.ConnectionOwner, error) {
	return nil, os.ErrInvalid
}
func (p *boxPlatform) OpenShellSession(*adapter.PlatformUser, string, []string, string, int32, int32) (adapter.ShellSession, error) {
	return nil, os.ErrInvalid
}
func (p *boxPlatform) CreateBridge(adapter.BridgeOptions) (adapter.BridgeSession, error) {
	return nil, os.ErrInvalid
}
func (p *boxPlatform) LocalDNSTransport() dns.TransportConstructorFunc[option.LocalDNSServerOptions] {
	return nil
}

// boxMonitor: «основной интерфейс» — первый поднятый не-туннельный интерфейс
// с адресом IPv4. Android всё равно сам маршрутизирует сокеты приложения.
type boxMonitor struct {
	p         *boxPlatform
	mu        sync.Mutex
	callbacks list.List[tun.DefaultInterfaceUpdateCallback]
	mine      []string
	current   *control.Interface
}

func (m *boxMonitor) Start() error { m.refresh(); return nil }
func (m *boxMonitor) Close() error { return nil }

func (m *boxMonitor) refresh() {
	if m.p.network != nil {
		_ = m.p.network.UpdateInterfaces()
	}
	ifaces, _ := m.p.NetworkInterfaces()
	var pick *control.Interface
	for i := range ifaces {
		it := ifaces[i].Interface
		if it.Flags&net.FlagUp == 0 || it.Flags&net.FlagLoopback != 0 || it.Name == m.p.tunName || strings.HasPrefix(it.Name, "tun") || strings.HasPrefix(it.Name, "dummy") {
			continue
		}
		has4 := false
		for _, a := range it.Addresses {
			if a.Addr().Is4() {
				has4 = true
			}
		}
		if has4 {
			pick = &it
			if ifaces[i].Type == C.InterfaceTypeWIFI {
				break
			}
		}
	}
	m.mu.Lock()
	m.current = pick
	callbacks := m.callbacks.Array()
	m.mu.Unlock()
	for _, cb := range callbacks {
		cb(pick, 0)
	}
}

func (m *boxMonitor) DefaultInterface() *control.Interface {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current
}
func (m *boxMonitor) OverrideAndroidVPN() bool { return false }
func (m *boxMonitor) AndroidVPNEnabled() bool  { return false }
func (m *boxMonitor) RegisterCallback(cb tun.DefaultInterfaceUpdateCallback) *list.Element[tun.DefaultInterfaceUpdateCallback] {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.callbacks.PushBack(cb)
}
func (m *boxMonitor) UnregisterCallback(e *list.Element[tun.DefaultInterfaceUpdateCallback]) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks.Remove(e)
}
func (m *boxMonitor) RegisterMyInterface(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mine = append(m.mine, name)
}
func (m *boxMonitor) MyInterfaces() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mine
}

func tunName(fd int) (string, error) {
	var ifr [unix.IFNAMSIZ + 64]byte
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(unix.TUNGETIFF), uintptr(unsafe.Pointer(&ifr[0])))
	if errno != 0 {
		return "", fmt.Errorf("имя TUN: %w", errno)
	}
	return unix.ByteSliceToString(ifr[:]), nil
}
