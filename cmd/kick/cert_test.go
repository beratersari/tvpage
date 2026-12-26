package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"strings"
	"testing"
)

func TestAdbCertShape(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := adbCertificate(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	if cert.Subject.CommonName != "Adb" {
		t.Fatalf("cn %q", cert.Subject.CommonName)
	}
	if len(cert.Subject.Organization) != 1 || cert.Subject.Organization[0] != "Android" {
		t.Fatalf("org %v", cert.Subject.Organization)
	}
	if !cert.IsCA || !cert.BasicConstraintsValid {
		t.Fatal("expected CA")
	}
	need := x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature
	if cert.KeyUsage&need != need {
		t.Fatalf("key usage %b", cert.KeyUsage)
	}
	if len(cert.SubjectKeyId) == 0 {
		t.Fatal("missing subject key id")
	}
	if cert.PublicKey.(*rsa.PublicKey).N.Cmp(key.N) != 0 {
		t.Fatal("public key mismatch")
	}
}

func TestDefaultCommand(t *testing.T) {
	if !strings.Contains(defaultCmd, "pidof tvpage") || !strings.Contains(defaultCmd, "setsid /data/local/tmp/tvpage") {
		t.Fatalf("command %s", defaultCmd)
	}
	if !strings.Contains(defaultCmd, "odam2-boot-ok") {
		t.Fatal("missing success token")
	}
	if strings.Contains(defaultCmd, "rm ") || strings.Contains(defaultCmd, "adbkey") {
		t.Fatal("command does too much")
	}
}
