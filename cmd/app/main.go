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
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/web/assets"
	"github.com/corruptmemory/htmx-vs-datastar/internal/web/handlers"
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

// serve loads the config at configPath, applies cmd's overrides, and serves the lab until the
// listener fails. The lab, then the inspector's store, are closed when it returns.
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

	store := inspect.NewStore(settings.Inspect.Entries)
	defer store.Close()
	exs := examples.All(examples.Deps{Clock: clock.System{}, Seed: uint64(settings.Lab.Seed)})
	l, err := lab.New(lab.Config{
		DefaultLatencyMS: settings.Lab.DefaultLatencyMS,
		Gzip:             settings.Lab.Compression == "gzip",
		BodyLimit:        settings.Inspect.BodyLimitBytes,
	}, clock.System{}, store, exs)
	if err != nil {
		return err
	}
	defer l.Close()

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Logger)
	r.Use(session.Middleware)

	l.Routes(r)
	r.Get("/ping", handlers.Ping())
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	cert, generated, err := loadCertificate(settings.Server.TLSCert, settings.Server.TLSKey, time.Now())
	if err != nil {
		return err
	}
	if generated {
		log.Printf("warning: %s and %s not found; using a self-signed certificate that browsers will not trust (run ./build.sh --certs)",
			settings.Server.TLSCert, settings.Server.TLSKey)
	}
	log.Printf("serving https://%s/", settings.Server.Listen)
	return newServer(settings.Server.Listen, r, cert).ListenAndServeTLS("", "")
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
