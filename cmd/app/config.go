package main

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// settings is the whole configuration: one struct per TOML section. Its defaults are the
// production defaults.
type settings struct {
	Server  serverSettings  `toml:"server" doc:"HTTP server settings."`
	Lab     labSettings     `toml:"lab" doc:"Lab behaviour shared by every example."`
	Inspect inspectSettings `toml:"inspect" doc:"Request inspector limits."`
}

// serverSettings configures the HTTPS listener.
type serverSettings struct {
	Listen  string `toml:"listen" doc:"Listen address in host:port format."`
	TLSCert string `toml:"tls_cert" doc:"Path to the PEM certificate. When both files are absent, a self-signed certificate is generated in memory."`
	TLSKey  string `toml:"tls_key" doc:"Path to the PEM private key."`
}

// labSettings configures lab behaviour shared by every example.
type labSettings struct {
	DefaultLatencyMS int    `toml:"default_latency_ms" doc:"Artificial latency added to every response, in milliseconds: 0, 50, 200 or 500."`
	Compression      string `toml:"compression" doc:"Response compression: gzip or off."`
	Seed             int    `toml:"seed" doc:"Seed for the synthetic data."`
}

// inspectSettings bounds what the request inspector records.
type inspectSettings struct {
	BodyLimitBytes int `toml:"body_limit_bytes" doc:"Largest request or response body the inspector records, in bytes (at least 1024)."`
	Entries        int `toml:"entries" doc:"Number of wire entries the inspector keeps for each session, example and column (at least 10)."`
}

// fileConfig mirrors settings with pointer fields, so a key absent from the file keeps its
// default.
type fileConfig struct {
	Server  fileServer  `toml:"server"`
	Lab     fileLab     `toml:"lab"`
	Inspect fileInspect `toml:"inspect"`
}

type fileServer struct {
	Listen  *string `toml:"listen"`
	TLSCert *string `toml:"tls_cert"`
	TLSKey  *string `toml:"tls_key"`
}

type fileLab struct {
	DefaultLatencyMS *int    `toml:"default_latency_ms"`
	Compression      *string `toml:"compression"`
	Seed             *int    `toml:"seed"`
}

type fileInspect struct {
	BodyLimitBytes *int `toml:"body_limit_bytes"`
	Entries        *int `toml:"entries"`
}

// defaultSettings returns the built-in configuration.
func defaultSettings() settings {
	return settings{
		Server: serverSettings{
			Listen:  "127.0.0.1:8443",
			TLSCert: "certs/lab.pem",
			TLSKey:  "certs/lab-key.pem",
		},
		Lab: labSettings{
			DefaultLatencyMS: 0,
			Compression:      "gzip",
			Seed:             1,
		},
		Inspect: inspectSettings{
			BodyLimitBytes: 65536,
			Entries:        500,
		},
	}
}

// validate reports the first setting outside its allowed range.
func (s settings) validate() error {
	if !slices.Contains([]int{0, 50, 200, 500}, s.Lab.DefaultLatencyMS) {
		return fmt.Errorf("lab.default_latency_ms is %d; want 0, 50, 200 or 500", s.Lab.DefaultLatencyMS)
	}
	if s.Lab.Compression != "gzip" && s.Lab.Compression != "off" {
		return fmt.Errorf("lab.compression is %q; want \"gzip\" or \"off\"", s.Lab.Compression)
	}
	if s.Inspect.BodyLimitBytes < 1024 {
		return fmt.Errorf("inspect.body_limit_bytes is %d; want at least 1024", s.Inspect.BodyLimitBytes)
	}
	if s.Inspect.Entries < 10 {
		return fmt.Errorf("inspect.entries is %d; want at least 10", s.Inspect.Entries)
	}
	return nil
}

// loadSettings reads the TOML file at configPath over the defaults and validates the result.
// A missing file at the default path means the defaults. A key the configuration does not
// have is an error that names it.
func loadSettings(configPath string) (settings, error) {
	out := defaultSettings()
	_, statErr := os.Stat(configPath)
	if statErr != nil {
		if os.IsNotExist(statErr) && configPath == defaultConfigPath {
			return out, nil
		}
		return out, fmt.Errorf("config file error for %q: %w", configPath, statErr)
	}
	var cfg fileConfig
	md, err := toml.DecodeFile(configPath, &cfg)
	if err != nil {
		return out, fmt.Errorf("config parse error for %q: %w", configPath, err)
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		names := make([]string, len(unknown))
		for i, k := range unknown {
			names[i] = k.String()
		}
		return out, fmt.Errorf("config error in %q: unknown keys: %s", configPath, strings.Join(names, ", "))
	}
	override(&out.Server.Listen, cfg.Server.Listen)
	override(&out.Server.TLSCert, cfg.Server.TLSCert)
	override(&out.Server.TLSKey, cfg.Server.TLSKey)
	override(&out.Lab.DefaultLatencyMS, cfg.Lab.DefaultLatencyMS)
	override(&out.Lab.Compression, cfg.Lab.Compression)
	override(&out.Lab.Seed, cfg.Lab.Seed)
	override(&out.Inspect.BodyLimitBytes, cfg.Inspect.BodyLimitBytes)
	override(&out.Inspect.Entries, cfg.Inspect.Entries)
	if err := out.validate(); err != nil {
		return out, fmt.Errorf("config error in %q: %w", configPath, err)
	}
	return out, nil
}

// override sets *dst to *src when src is non-nil.
func override[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

// renderDocumentedConfig returns TOML for cfg, one commented key per setting, as written by gen-config.
func renderDocumentedConfig(cfg settings) (string, error) {
	var b strings.Builder
	b.WriteString("# Generated by `app gen-config`.\n")
	b.WriteString("# Source of truth: defaults defined in code.\n")
	b.WriteString("# Copy to config.toml and edit as needed.\n\n")
	t := reflect.TypeFor[settings]()
	v := reflect.ValueOf(cfg)
	if t.Kind() != reflect.Struct {
		return "", fmt.Errorf("settings must be a struct")
	}
	if err := writeSections(&b, t, v, nil, ""); err != nil {
		return "", err
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

// writeSections writes the keys of v under the section path, then its nested sections.
func writeSections(b *strings.Builder, t reflect.Type, v reflect.Value, path []string, sectionDoc string) error {
	if len(path) > 0 {
		if sectionDoc != "" {
			writeCommentBlock(b, sectionDoc)
		}
		b.WriteString("[" + strings.Join(path, ".") + "]\n")
	}
	wroteValues := false
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		name := tomlName(field)
		if name == "" {
			continue
		}
		fv := v.Field(i)
		if field.Type.Kind() == reflect.Struct {
			continue
		}
		doc := strings.TrimSpace(field.Tag.Get("doc"))
		if doc != "" {
			writeCommentBlock(b, doc)
		}
		literal, err := tomlLiteral(fv)
		if err != nil {
			return fmt.Errorf("render %q: %w", strings.Join(append(path, name), "."), err)
		}
		b.WriteString(name + " = " + literal + "\n")
		wroteValues = true
	}
	if len(path) > 0 && wroteValues {
		b.WriteString("\n")
	}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		name := tomlName(field)
		if name == "" {
			continue
		}
		if field.Type.Kind() != reflect.Struct {
			continue
		}
		if err := writeSections(b, field.Type, v.Field(i), append(path, name), strings.TrimSpace(field.Tag.Get("doc"))); err != nil {
			return err
		}
	}
	return nil
}

// writeCommentBlock writes text as TOML comment lines.
func writeCommentBlock(b *strings.Builder, text string) {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		b.WriteString("# " + trimmed + "\n")
	}
}

// tomlName returns the TOML key of field, or "" when it has none.
func tomlName(field reflect.StructField) string {
	tag := strings.TrimSpace(field.Tag.Get("toml"))
	if tag == "" || tag == "-" {
		return ""
	}
	name := strings.Split(tag, ",")[0]
	if name == "" || name == "-" {
		return ""
	}
	return name
}

// tomlLiteral returns v as a TOML literal.
func tomlLiteral(v reflect.Value) (string, error) {
	switch v.Kind() {
	case reflect.String:
		return strconv.Quote(v.String()), nil
	case reflect.Bool:
		return strconv.FormatBool(v.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(v.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(v.Float(), 'f', -1, 64), nil
	case reflect.Slice, reflect.Array:
		items := make([]string, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			item, err := tomlLiteral(v.Index(i))
			if err != nil {
				return "", err
			}
			items = append(items, item)
		}
		return "[" + strings.Join(items, ", ") + "]", nil
	default:
		return "", fmt.Errorf("unsupported type %s", v.Kind())
	}
}
