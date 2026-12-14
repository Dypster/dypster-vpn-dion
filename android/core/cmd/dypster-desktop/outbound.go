// SPDX-License-Identifier: GPL-3.0-only
package main

// Выход sing-box «dypster-csqtt»: соединения идут в сетевой стек туннеля CSQTT.

import (
	"context"
	"errors"
	"net"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const typeCSQTT = "dypster-csqtt"

var activeTunnel atomic.Pointer[csqttTunnel]

func registerCSQTT(r *outbound.Registry) {
	outbound.Register[option.StubOptions](r, typeCSQTT, func(ctx context.Context, _ adapter.Router, _ log.ContextLogger, tag string, _ option.StubOptions) (adapter.Outbound, error) {
		return &csqttOutbound{Adapter: outbound.NewAdapter(typeCSQTT, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil)}, nil
	})
}

type csqttOutbound struct{ outbound.Adapter }

var errNoTunnel = errors.New("туннель CSQTT не готов")

func (o *csqttOutbound) DialContext(ctx context.Context, network string, dst M.Socksaddr) (net.Conn, error) {
	t := activeTunnel.Load()
	if t == nil {
		return nil, errNoTunnel
	}
	switch N.NetworkName(network) {
	case N.NetworkUDP:
		return t.tnet.DialContext(ctx, "udp", dst.String())
	default:
		return t.tnet.DialContext(ctx, "tcp", dst.String())
	}
}

func (o *csqttOutbound) ListenPacket(ctx context.Context, dst M.Socksaddr) (net.PacketConn, error) {
	t := activeTunnel.Load()
	if t == nil {
		return nil, errNoTunnel
	}
	return t.tnet.ListenUDP(nil)
}
