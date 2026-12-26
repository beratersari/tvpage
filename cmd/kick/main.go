package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const defaultCmd = "if ! pidof tvpage >/dev/null 2>&1; then setsid /data/local/tmp/tvpage >/dev/null 2>&1 </dev/null & sleep 1; fi; if pidof tvpage >/dev/null 2>&1; then echo ok > /data/local/tmp/odam2-boot.status; echo odam2-boot-ok; else echo fail > /data/local/tmp/odam2-boot.status; echo odam2-boot-fail; fi"

func main() {
	signal.Ignore(syscall.SIGHUP)
	host := flag.String("host", "127.0.0.1:5555", "adbd")
	dir := flag.String("dir", "", "anahtar klasoru")
	keyPath := flag.String("key", "", "hazir ozel anahtar")
	command := flag.String("cmd", "", "calistirilacak kabuk komutu")
	wait := flag.Duration("wait", 8*time.Minute, "baglanti suresi")
	flag.Parse()
	log.SetFlags(log.LstdFlags)

	var (
		key *rsa.PrivateKey
		pub []byte
		err error
	)
	if *keyPath != "" {
		key, err = loadKey(*keyPath)
		if err != nil {
			log.Fatal(err)
		}
		pub, err = os.ReadFile(*keyPath + ".pub")
		if err != nil {
			log.Fatal(err)
		}
		if len(pub) == 0 || pub[len(pub)-1] != 0 {
			pub = append(pub, 0)
		}
	} else {
		if *dir == "" {
			log.Fatal("dir veya key gerekli")
		}
		key, pub, err = loadOrCreate(*dir)
		if err != nil {
			log.Fatal(err)
		}
	}
	usedDefault := *command == ""
	if usedDefault {
		*command = defaultCmd
	}
	out, err := dialShell(*host, key, pub, *command, *wait)
	if err != nil {
		log.Fatal(err)
	}
	if usedDefault && !strings.Contains(out, "odam2-boot-ok") {
		log.Fatalf("sayfa yok: %s", strings.TrimSpace(out))
	}
	fmt.Print(out)
}

func loadOrCreate(dir string) (*rsa.PrivateKey, []byte, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, nil, err
	}
	path := filepath.Join(dir, "adbkey")
	if raw, err := os.ReadFile(path); err == nil {
		block, _ := pem.Decode(raw)
		if block == nil {
			return nil, nil, fmt.Errorf("anahtar okunamadi")
		}
		k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, nil, err
		}
		rk, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, nil, fmt.Errorf("anahtar rsa degil")
		}
		return rk, androidPublicString(&rk.PublicKey, "tvpage@odam2"), nil
	}
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(rk)
	if err != nil {
		return nil, nil, err
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(path, pemBytes, 0600); err != nil {
		return nil, nil, err
	}
	return rk, androidPublicString(&rk.PublicKey, "tvpage@odam2"), nil
}
