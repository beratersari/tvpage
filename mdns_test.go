package main

import (
	"net"
	"testing"
)

func TestMdnsAnswersQuery(t *testing.T) {
	q := []byte{0x12, 0x34, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 5, 'o', 'd', 'a', 'm', '2', 5, 'l', 'o', 'c', 'a', 'l', 0, 0, 1, 0, 1}
	ip := net.IPv4(192, 168, 0, 10)
	got := mdnsResponse(q, ip)
	if got == nil {
		t.Fatal("no answer")
	}
	if got[0] != 0x12 || got[1] != 0x34 {
		t.Fatalf("id = %x %x", got[0], got[1])
	}
	if got[2]&0x80 == 0 {
		t.Fatal("answer is not a response")
	}
	if !containsIP(got, []byte{192, 168, 0, 10}) {
		t.Fatalf("missing address: %x", got)
	}
	if mdnsResponse(got, ip) != nil {
		t.Fatal("answered its own response")
	}
	ann := mdnsAnnounce(ip)
	if ann == nil || ann[2]&0x80 == 0 {
		t.Fatal("announce")
	}
	if mdnsResponse(ann, ip) != nil {
		t.Fatal("answered its own announcement")
	}
}

func TestMdnsIgnoresOtherNames(t *testing.T) {
	q := []byte{0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 3, 't', 'v', 5, 'l', 'o', 'c', 'a', 'l', 0, 0, 1, 0, 1}
	if mdnsResponse(q, net.IPv4(192, 168, 0, 10)) != nil {
		t.Fatal("answered a different name")
	}
	aaaa := []byte{0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 5, 'O', 'D', 'A', 'M', '2', 5, 'L', 'O', 'C', 'A', 'L', 0, 0, 28, 0, 1}
	if mdnsResponse(aaaa, net.IPv4(192, 168, 0, 10)) != nil {
		t.Fatal("answered AAAA")
	}
}

func containsIP(b, ip []byte) bool {
	for i := 0; i+len(ip) <= len(b); i++ {
		ok := true
		for j := range ip {
			if b[i+j] != ip[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
