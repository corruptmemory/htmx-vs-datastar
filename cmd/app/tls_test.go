package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writePair writes a self-signed certificate and its key to dir as lab.pem and lab-key.pem.
func writePair(t *testing.T, dir string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(filepath.Join(dir, "lab.pem"), certPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lab-key.pem"), keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadCertificate(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		setup         func(t *testing.T, dir string)
		wantGenerated bool
		wantErr       string
	}{
		{"both missing", func(*testing.T, string) {}, true, ""},
		{"both present", writePair, false, ""},
		{"only certificate", func(t *testing.T, dir string) {
			writePair(t, dir)
			if err := os.Remove(filepath.Join(dir, "lab-key.pem")); err != nil {
				t.Fatal(err)
			}
		}, false, "lab-key.pem"},
		{"garbage certificate", func(t *testing.T, dir string) {
			writePair(t, dir)
			if err := os.WriteFile(filepath.Join(dir, "lab.pem"), []byte("garbage"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, false, "lab.pem"},
		{"unreadable certificate", func(t *testing.T, dir string) {
			if os.Geteuid() == 0 {
				t.Skip("root reads files regardless of mode")
			}
			writePair(t, dir)
			if err := os.Chmod(filepath.Join(dir, "lab.pem"), 0o000); err != nil {
				t.Fatal(err)
			}
		}, false, "lab.pem"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.setup(t, dir)
			cert, generated, err := loadCertificate(filepath.Join(dir, "lab.pem"), filepath.Join(dir, "lab-key.pem"), now)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want one containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if generated != tt.wantGenerated {
				t.Fatalf("generated = %v, want %v", generated, tt.wantGenerated)
			}
			if !generated {
				return
			}
			leaf, err := x509.ParseCertificate(cert.Certificate[0])
			if err != nil {
				t.Fatal(err)
			}
			hasName := false
			for _, n := range leaf.DNSNames {
				hasName = hasName || n == "localhost"
			}
			if !hasName {
				t.Errorf("DNSNames %v lack localhost", leaf.DNSNames)
			}
			for _, want := range []string{"127.0.0.1", "::1"} {
				found := false
				for _, ip := range leaf.IPAddresses {
					found = found || ip.Equal(net.ParseIP(want))
				}
				if !found {
					t.Errorf("IPAddresses %v lack %s", leaf.IPAddresses, want)
				}
			}
			if want := now.Add(30 * 24 * time.Hour); !leaf.NotAfter.Equal(want) {
				t.Errorf("NotAfter = %v, want %v", leaf.NotAfter, want)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("generating wrote %d files to disk", len(entries))
			}
		})
	}
}

func TestServeHTTP2(t *testing.T) {
	cert, _, err := loadCertificate("missing.pem", "missing-key.pem", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("pong")) })
	srv := newServer("127.0.0.1:0", mux, cert)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.ServeTLS(ln, "", "") }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			t.Errorf("shutdown: %v", err)
		}
		if err := <-done; err != http.ErrServerClosed {
			t.Errorf("serve returned %v", err)
		}
	}()

	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{RootCAs: pool},
		ForceAttemptHTTP2: true,
	}}
	resp, err := client.Get("https://" + ln.Addr().String() + "/ping")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ProtoMajor != 2 {
		t.Errorf("status %d, proto %s; want 200 over HTTP/2", resp.StatusCode, resp.Proto)
	}
}
