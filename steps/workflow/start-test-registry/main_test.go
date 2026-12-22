package main

import (
	"crypto/tls"
	"crypto/x509"
	"testing"
)

func TestFixtureTrust(t *testing.T) {
	cert, key, err := certificate()
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	for _, host := range []string{"test-registry", "localhost", "127.0.0.1", "::1", "other.invalid"} {
		_, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: host})
		if (err == nil) != (host != "other.invalid") {
			t.Errorf("%s: %v", host, err)
		}
	}
}
