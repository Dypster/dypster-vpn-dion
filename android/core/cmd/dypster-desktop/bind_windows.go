//go:build windows

package main

// Сокеты CSQTT/DION/TURN привязываются к физическому адаптеру (IP_UNICAST_IF), чтобы
// в режиме «весь компьютер» они не уходили в собственный туннель.

import (
	"encoding/binary"
	"net"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/windows"
)

var physIf atomic.Uint32

// rememberPhysical запоминает адаптер маршрута по умолчанию (вызывать до включения туннеля).
func rememberPhysical() {
	var idx uint32
	sa := &windows.SockaddrInet4{Addr: [4]byte{1, 1, 1, 1}}
	if err := windows.GetBestInterfaceEx(sa, &idx); err == nil {
		physIf.Store(idx)
	}
}

func bindControl(network, address string, c syscall.RawConn) error {
	idx := physIf.Load()
	if idx == 0 {
		return nil
	}
	var be [4]byte
	binary.BigEndian.PutUint32(be[:], idx)
	return c.Control(func(fd uintptr) {
		_ = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, 31 /* IP_UNICAST_IF */, int(binary.LittleEndian.Uint32(be[:])))
		_ = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, 31 /* IPV6_UNICAST_IF */, int(idx))
	})
}

var _ = net.IPv4len
