// Command app is a single-binary web application: the HTTP server, its templates
// and its static assets are all built into one file.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/corruptmemory/htmx-vs-datastar/internal/web/assets"
	"github.com/corruptmemory/htmx-vs-datastar/internal/web/handlers"
	"github.com/BurntSushi/toml"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jessevdk/go-flags"
)

const version = "0.1.0"
const defaultConfigPath = "./config.toml"

// options is the whole command line: the options every command shares, then the commands.
// main runs the active command by name (parser.Active), so each command can read the
// shared options.
type options struct {
	Config    string           `long:"config" default:"./config.toml" description:"Path to TOML config file"`
	Serve     serveCommand     `command:"serve" description:"Run the web server (the default)"`
	GenConfig genConfigCommand `command:"gen-config" description:"Generate documented TOML config from code defaults"`
	Version   versionCommand   `command:"version" description:"Print version information"`
}

// serveCommand holds the options of the serve command.
type serveCommand struct {
	Listen string `long:"listen" description:"Listen address (host:port); overrides the config file"`
}

// genConfigCommand holds the options of the gen-config command.
type genConfigCommand struct {
	Output string `long:"output" default:"-" description:"Output path, or - for stdout"`
}

// versionCommand is the version command, which takes no options.
type versionCommand struct{}

func main() {
	var opts options
	// Not flags.Default: its PrintErrors would print a parse error before main does.
	parser := flags.NewParser(&opts, flags.HelpFlag|flags.PassDoubleDash)
	parser.SubcommandsOptional = true // no command means serve
	rest, err := parser.Parse()
	if err == nil && len(rest) > 0 {
		// With SubcommandsOptional, go-flags hands back a word it doesn't know, such as a
		// mistyped command, instead of failing.
		err = fmt.Errorf("unexpected argument %q; see --help", rest[0])
	}
	if err != nil {
		var flagsErr *flags.Error
		if errors.As(err, &flagsErr) && flagsErr.Type == flags.ErrHelp {
			fmt.Fprintln(os.Stdout, err)
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := run(parser.Active, opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run executes the active command, or serve when none was given.
func run(active *flags.Command, opts options) error {
	command := "serve"
	if active != nil {
		command = active.Name
	}
	switch command {
	case "serve":
		return serve(opts.Config, opts.Serve)
	case "gen-config":
		return genConfig(opts.GenConfig)
	case "version":
		_, err := fmt.Fprintln(os.Stdout, "app "+version)
		return err
	}
	return fmt.Errorf("unknown command %q", command)
}

// serve loads the config at configPath, applies cmd's overrides, and serves the app until the
// listener fails.
func serve(configPath string, cmd serveCommand) error {
	settings, err := loadSettings(configPath)
	if err != nil {
		return err
	}
	if cmd.Listen != "" {
		settings.Server.Listen = cmd.Listen
	}

	staticFS, err := fs.Sub(assets.StaticFS, "static")
	if err != nil {
		return err
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Logger)

	r.Get("/", handlers.Home())
	r.Get("/ping", handlers.Ping())
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	log.Printf("listening on %s", settings.Server.Listen)
	return http.ListenAndServe(settings.Server.Listen, r)
}

// genConfig writes the documented default config to cmd.Output, or to stdout for "-".
func genConfig(cmd genConfigCommand) error {
	content, err := renderDocumentedConfig(defaultSettings())
	if err != nil {
		return err
	}
	if cmd.Output == "-" {
		_, err = os.Stdout.WriteString(content)
		return err
	}
	return os.WriteFile(cmd.Output, []byte(content), 0o644)
}

type settings struct {
	Server serverSettings `toml:"server" doc:"HTTP server settings."`
}

type serverSettings struct {
	Listen string `toml:"listen" doc:"Listen address in host:port format."`
}

type fileConfig struct {
	Server fileServer `toml:"server"`
}

type fileServer struct {
	Listen *string `toml:"listen"`
}

func defaultSettings() settings {
	return settings{
		Server: serverSettings{
			Listen: ":8080",
		},
	}
}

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
	if _, err := toml.DecodeFile(configPath, &cfg); err != nil {
		return out, fmt.Errorf("config parse error for %q: %w", configPath, err)
	}
	if cfg.Server.Listen != nil {
		out.Server.Listen = *cfg.Server.Listen
	}
	return out, nil
}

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

func writeCommentBlock(b *strings.Builder, text string) {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		b.WriteString("# " + trimmed + "\n")
	}
}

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
