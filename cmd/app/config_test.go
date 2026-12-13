package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultSettings(t *testing.T) {
	s := defaultSettings()
	if s.Server.Listen != "127.0.0.1:8443" || s.Server.TLSCert != "certs/lab.pem" || s.Server.TLSKey != "certs/lab-key.pem" {
		t.Errorf("server defaults: %+v", s.Server)
	}
	if s.Lab.DefaultLatencyMS != 0 || s.Lab.Compression != "gzip" || s.Lab.Seed != 1 {
		t.Errorf("lab defaults: %+v", s.Lab)
	}
	if s.Inspect.BodyLimitBytes != 65536 || s.Inspect.Entries != 500 {
		t.Errorf("inspect defaults: %+v", s.Inspect)
	}
}

func TestLoadSettingsOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[lab]\ndefault_latency_ms = 200\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	want := defaultSettings()
	want.Lab.DefaultLatencyMS = 200
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*settings)
		wantErr string
	}{
		{"defaults", func(*settings) {}, ""},
		{"latency", func(s *settings) { s.Lab.DefaultLatencyMS = 75 }, "default_latency_ms"},
		{"compression", func(s *settings) { s.Lab.Compression = "br" }, "compression"},
		{"body limit", func(s *settings) { s.Inspect.BodyLimitBytes = 100 }, "body_limit_bytes"},
		{"entries", func(s *settings) { s.Inspect.Entries = 5 }, "entries"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := defaultSettings()
			tt.mutate(&s)
			err := s.validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestGenConfigListsEveryKey(t *testing.T) {
	out, err := renderDocumentedConfig(defaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`listen = "127.0.0.1:8443"`, `tls_cert = "certs/lab.pem"`, `tls_key = "certs/lab-key.pem"`,
		`default_latency_ms = 0`, `compression = "gzip"`, `seed = 1`,
		`body_limit_bytes = 65536`, `entries = 500`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
}

func TestLoadSettingsFile(t *testing.T) {
	tests := []struct {
		name    string
		toml    string
		wantErr []string // substrings of the error; none for success
	}{
		{"known keys", "[server]\nlisten = \"127.0.0.1:9443\"\n[inspect]\nentries = 50\n", nil},
		{"unknown key", "[lab]\ndefault_latency = 200\n", []string{"unknown", "lab.default_latency"}},
		{"unknown section", "[labs]\nseed = 2\n", []string{"labs.seed"}},
		{"two unknown keys", "[inspect]\nbody_limit = 1024\nentry = 5\n", []string{"inspect.body_limit", "inspect.entry"}},
		{"invalid value", "[lab]\ncompression = \"br\"\n", []string{"compression"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(tt.toml), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := loadSettings(path)
			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("no error, want one naming %q", tt.wantErr)
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
		})
	}
}
