package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"time"
)

const (
	cmdCNXN = 0x4e584e43
	cmdAUTH = 0x48545541
	cmdOPEN = 0x4e45504f
	cmdOKAY = 0x59414b4f
	cmdCLSE = 0x45534c43
	cmdWRTE = 0x45545257
	cmdSTLS = 0x534c5453
)

func loadKey(path string) (*rsa.PrivateKey, error) {
	raw, err := osRead(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("anahtar pem değil")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		pk, err2 := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err2 != nil {
			return nil, err
		}
		return pk, nil
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("anahtar rsa değil")
	}
	return rk, nil
}

func osRead(path string) ([]byte, error) {
	return ioReadFile(path)
}

func dialShell(host string, key *rsa.PrivateKey, pub []byte, command string, wait time.Duration) (string, error) {
	hostOnly, _, err := net.SplitHostPort(host)
	if err != nil {
		return "", err
	}
	conn, err := net.DialTimeout("tcp", host, 8*time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(wait))
	log.Printf("tcp %s", host)
	rw, err := authenticate(conn, hostOnly, key, pub)
	if err != nil {
		return "", err
	}
	return shell(rw, command)
}

func authenticate(conn net.Conn, host string, key *rsa.PrivateKey, pub []byte) (io.ReadWriter, error) {
	var rw io.ReadWriter = conn
	if err := send(rw, cmdCNXN, 0x01000000, 256*1024, []byte("host::\x00")); err != nil {
		return nil, err
	}
	sentPub := false
	for {
		cmd, arg0, _, data, err := recv(rw)
		if err != nil {
			return nil, err
		}
		log.Printf("paket %s arg0=%d n=%d", cmdName(cmd), arg0, len(data))
		switch cmd {
		case cmdCNXN:
			return rw, nil
		case cmdSTLS:
			ip := net.ParseIP(host)
			if ip == nil || !ip.IsLoopback() {
				return nil, errors.New("tls yalnizca televizyonun kendisinde")
			}
			if err := send(rw, cmdSTLS, 0x01000000, 0, nil); err != nil {
				return nil, err
			}
			tc, err := tlsClient(conn, key)
			if err != nil {
				return nil, err
			}
			rw = tc
		case cmdAUTH:
			// adbd checks the signature with RSA_verify(NID_sha1, token, 20).
			// The 20-byte token is the digest itself; it is not hashed again.
			if arg0 != 1 {
				return nil, fmt.Errorf("beklenmeyen auth %d", arg0)
			}
			if len(data) != sha1.Size {
				return nil, fmt.Errorf("jeton boyu %d", len(data))
			}
			sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA1, data)
			if err != nil {
				return nil, err
			}
			if err := send(rw, cmdAUTH, 2, 0, sig); err != nil {
				return nil, err
			}
			next, _, _, _, err := recv(rw)
			if err != nil {
				return nil, err
			}
			if next == cmdCNXN {
				return rw, nil
			}
			if next != cmdAUTH || sentPub {
				return nil, fmt.Errorf("imza reddedildi %x", next)
			}
			if err := send(rw, cmdAUTH, 3, 0, pub); err != nil {
				return nil, err
			}
			sentPub = true
		default:
			return nil, fmt.Errorf("beklenmeyen paket %x", cmd)
		}
	}
}

// tlsClient speaks the post-STLS handshake. adbd's certificate is self-signed
// and is not in a public CA set; this is only used after the caller has
// checked that the TCP peer is loopback. The CN check rejects other shapes.
func tlsClient(conn net.Conn, key *rsa.PrivateKey) (*tls.Conn, error) {
	addr, ok := conn.RemoteAddr().(*net.TCPAddr)
	if !ok || addr.IP == nil || !addr.IP.IsLoopback() {
		return nil, errors.New("tls yalnizca yerelde")
	}
	der, err := adbCertificate(key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true,
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return &cert, nil
		},
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || cs.PeerCertificates[0].Subject.CommonName != "Adb" {
				return errors.New("adb sunucu sertifikasi degil")
			}
			return nil
		},
	}
	tc := tls.Client(conn, cfg)
	if err := tc.Handshake(); err != nil {
		return nil, err
	}
	return tc, nil
}

func shell(conn io.ReadWriter, command string) (string, error) {
	if err := send(conn, cmdOPEN, 1, 0, []byte("shell:"+command+"\x00")); err != nil {
		return "", err
	}
	var out []byte
	for {
		cmd, arg0, arg1, data, err := recv(conn)
		if err != nil {
			return string(out), err
		}
		log.Printf("kabuk %s n=%d", cmdName(cmd), len(data))
		switch cmd {
		case cmdOKAY:
		case cmdWRTE:
			out = append(out, data...)
			if err := send(conn, cmdOKAY, arg1, arg0, nil); err != nil {
				return string(out), err
			}
		case cmdCLSE:
			return string(out), nil
		default:
			return string(out), fmt.Errorf("kabuk paketi %x", cmd)
		}
	}
}

func cmdName(cmd uint32) string {
	b := []byte{byte(cmd), byte(cmd >> 8), byte(cmd >> 16), byte(cmd >> 24)}
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return fmt.Sprintf("%08x", cmd)
		}
	}
	return string(b)
}

func send(w io.Writer, cmd, arg0, arg1 uint32, data []byte) error {
	var sum uint32
	for _, b := range data {
		sum += uint32(b)
	}
	hdr := make([]byte, 24)
	binary.LittleEndian.PutUint32(hdr[0:], cmd)
	binary.LittleEndian.PutUint32(hdr[4:], arg0)
	binary.LittleEndian.PutUint32(hdr[8:], arg1)
	binary.LittleEndian.PutUint32(hdr[12:], uint32(len(data)))
	binary.LittleEndian.PutUint32(hdr[16:], sum)
	binary.LittleEndian.PutUint32(hdr[20:], cmd^0xffffffff)
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func recv(r io.Reader) (cmd, arg0, arg1 uint32, data []byte, err error) {
	hdr := make([]byte, 24)
	if _, err = io.ReadFull(r, hdr); err != nil {
		return
	}
	cmd = binary.LittleEndian.Uint32(hdr[0:])
	arg0 = binary.LittleEndian.Uint32(hdr[4:])
	arg1 = binary.LittleEndian.Uint32(hdr[8:])
	n := binary.LittleEndian.Uint32(hdr[12:])
	magic := binary.LittleEndian.Uint32(hdr[20:])
	if magic != cmd^0xffffffff {
		err = fmt.Errorf("paket bozuk")
		return
	}
	if n > 1<<20 {
		err = fmt.Errorf("paket buyuk")
		return
	}
	data = make([]byte, n)
	_, err = io.ReadFull(r, data)
	return
}
