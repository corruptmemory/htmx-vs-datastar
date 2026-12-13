package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"os"
	"time"
)

// generatedCertLifetime is how long a generated self-signed certificate stays valid.
const generatedCertLifetime = 30 * 24 * time.Hour

// loadCertificate loads the PEM certificate and key at certPath and keyPath. When both files
// are absent it returns a self-signed ECDSA P-256 certificate for localhost, 127.0.0.1 and
// ::1, valid for 30 days from now, held in memory only, with generated true. When only one
// file is absent, or either is unreadable or invalid, the error names the offending file.
func loadCertificate(certPath, keyPath string, now time.Time) (cert tls.Certificate, generated bool, err error) {
	certMissing := fileMissing(certPath)
	keyMissing := fileMissing(keyPath)
	if certMissing && keyMissing {
		cert, err = generateCertificate(now)
		return cert, true, err
	}
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return cert, false, fmt.Errorf("read certificate: %w", err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return cert, false, fmt.Errorf("read key: %w", err)
	}
	cert, err = tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return cert, false, fmt.Errorf("load certificate %q with key %q: %w", certPath, keyPath, err)
	}
	return cert, false, nil
}

// fileMissing reports whether path does not exist.
func fileMissing(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// generateCertificate returns a self-signed certificate for the loopback names.
func generateCertificate(now time.Time) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate serial number: %w", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "htmx-vs-datastar lab"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(generatedCertLifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create certificate: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("marshal key: %w", err)
	}
	return tls.X509KeyPair(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
	)
}

// newServer returns an HTTP server for addr that serves h over TLS 1.2 or later with cert.
// It negotiates HTTP/2 through ALPN. It sets a read-header timeout and no write timeout,
// because streaming responses stay open.
func newServer(addr string, h http.Handler, cert tls.Certificate) *http.Server {
	return &http.Server{
		Addr:    addr,
		Handler: h,
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		},
		ReadHeaderTimeout: 10 * time.Second,
	}
}
