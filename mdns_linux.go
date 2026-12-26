//go:build linux

package main

import (
	"context"
	"log"
	"net"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func serveMDNS() {
	var announced string
	for {
		ip, err := lanIPv4()
		if err != nil || ip == nil {
			log.Printf("mdns adres yok")
			time.Sleep(15 * time.Second)
			continue
		}
		if ip.String() != announced {
			log.Printf("mdns odam2.local -> %s", ip)
			announced = ip.String()
		}
		if err := serveMDNSOnce(ip); err != nil {
			log.Printf("mdns hatasi: %v", err)
			time.Sleep(15 * time.Second)
		}
	}
}

func serveMDNSOnce(ip net.IP) error {
	lc := net.ListenConfig{Control: func(network, address string, c syscall.RawConn) error {
		var opErr error
		err := c.Control(func(fd uintptr) {
			if e := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); e != nil {
				opErr = e
				return
			}
			// Linux SO_REUSEPORT. The TV's mdnsd already holds 5353 with reuse set.
			_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, 15, 1)
			_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, 0)
			_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, 255)
			var mreq [8]byte
			copy(mreq[:4], []byte{224, 0, 0, 251})
			copy(mreq[4:], ip.To4())
			_, _, errno := syscall.Syscall6(syscall.SYS_SETSOCKOPT,
				fd, uintptr(syscall.IPPROTO_IP), syscall.IP_ADD_MEMBERSHIP,
				uintptr(unsafe.Pointer(&mreq[0])), 8, 0)
			if errno != 0 {
				opErr = errno
			}
		})
		if err != nil {
			return err
		}
		return opErr
	}}
	pc, err := lc.ListenPacket(context.Background(), "udp4", "0.0.0.0:5353")
	if err != nil {
		return err
	}
	defer pc.Close()

	maddr := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	if ann := mdnsAnnounce(ip); ann != nil {
		_, _ = pc.WriteTo(ann, maddr)
	}
	buf := make([]byte, 1500)
	var window time.Time
	var sent int
	for {
		_ = pc.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				next, nerr := lanIPv4()
				if nerr != nil || next == nil || !next.Equal(ip) {
					return nil
				}
				continue
			}
			return err
		}
		if udp, ok := addr.(*net.UDPAddr); ok && udp.IP.Equal(ip) {
			continue
		}
		resp := mdnsResponse(append([]byte(nil), buf[:n]...), ip)
		if resp == nil {
			continue
		}
		now := time.Now()
		if now.Sub(window) > time.Second {
			window = now
			sent = 0
		}
		sent++
		if sent > 30 {
			continue
		}
		_, _ = pc.WriteTo(resp, addr)
		_, _ = pc.WriteTo(resp, maddr)
	}
}

func lanIPv4() (net.IP, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/system/bin/ip", "-4", "-o", "addr", "show", "scope", "global").Output()
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		for i, f := range fields {
			if f == "inet" && i+1 < len(fields) {
				addr := fields[i+1]
				if slash := strings.IndexByte(addr, '/'); slash >= 0 {
					addr = addr[:slash]
				}
				ip := net.ParseIP(addr).To4()
				if ip != nil && !ip.IsLoopback() {
					return ip, nil
				}
			}
		}
	}
	return nil, nil
}
