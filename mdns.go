package main

import (
	"encoding/binary"
	"net"
	"strings"
)

const mdnsName = "odam2.local."

// mdnsResponse answers an mDNS query for odam2.local with an A record.
// Responses and announcements return nil so a reply is never treated as a new query.
func mdnsResponse(query []byte, ip net.IP) []byte {
	ip4 := ip.To4()
	if ip4 == nil || len(query) < 12 || query[2]&0x80 != 0 {
		return nil
	}
	if !asksForOdam2(query) {
		return nil
	}
	return mdnsA(query[0], query[1], 1, ip4)
}

func mdnsAnnounce(ip net.IP) []byte {
	ip4 := ip.To4()
	if ip4 == nil {
		return nil
	}
	return mdnsA(0, 0, 0, ip4)
}

func asksForOdam2(query []byte) bool {
	count := int(binary.BigEndian.Uint16(query[4:6]))
	off := 12
	for i := 0; i < count; i++ {
		name, next, ok := readDNSName(query, off)
		if !ok || next+4 > len(query) {
			return false
		}
		typ := binary.BigEndian.Uint16(query[next : next+2])
		if name == mdnsName && (typ == 1 || typ == 255) {
			return true
		}
		off = next + 4
	}
	return false
}

func readDNSName(msg []byte, off int) (string, int, bool) {
	if off < 0 || off >= len(msg) {
		return "", 0, false
	}
	labels := make([]byte, 0, 64)
	pos := off
	end := off
	jumped := false
	for steps := 0; steps < 16; steps++ {
		if pos >= len(msg) {
			return "", 0, false
		}
		n := int(msg[pos])
		if n == 0 {
			if !jumped {
				end = pos + 1
			}
			if len(labels) == 0 {
				return ".", end, true
			}
			labels = append(labels, '.')
			return string(labels), end, true
		}
		if n&0xC0 == 0xC0 {
			if pos+1 >= len(msg) {
				return "", 0, false
			}
			ptr := int(n&0x3F)<<8 | int(msg[pos+1])
			if ptr >= len(msg) || ptr == pos {
				return "", 0, false
			}
			if !jumped {
				end = pos + 2
			}
			jumped = true
			pos = ptr
			continue
		}
		if n&0xC0 != 0 || pos+1+n > len(msg) {
			return "", 0, false
		}
		if len(labels) > 0 {
			labels = append(labels, '.')
		}
		labels = append(labels, strings.ToLower(string(msg[pos+1:pos+1+n]))...)
		pos += 1 + n
		if !jumped {
			end = pos
		}
	}
	return "", 0, false
}

func mdnsA(id0, id1 byte, questions byte, ip net.IP) []byte {
	name := []byte{5, 'o', 'd', 'a', 'm', '2', 5, 'l', 'o', 'c', 'a', 'l', 0}
	b := make([]byte, 0, 48)
	b = append(b, id0, id1, 0x84, 0x00, 0, questions, 0, 1, 0, 0, 0, 0)
	if questions == 1 {
		b = append(b, name...)
		b = append(b, 0, 1, 0, 1) // A, IN
		b = append(b, 0xC0, 0x0C)
	} else {
		b = append(b, name...)
	}
	b = append(b,
		0, 1, // A
		0x80, 1, // cache-flush, IN
		0, 0, 0, 120,
		0, 4,
	)
	b = append(b, ip.To4()...)
	return b
}
