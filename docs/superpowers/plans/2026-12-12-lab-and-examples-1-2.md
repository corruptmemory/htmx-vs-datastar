# htmx vs Datastar lab, plan 1: the lab and examples 1–2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One HTTPS binary that serves the comparison lab (index, comparison pages, wire, state and
source inspectors, latency, compression, reset, kill streams) with example 1 (live dashboard) and
example 2 (long job), each in all three columns.

**Architecture:** A chi and templ single binary started from `go-web-scaffold`. Each example column is
an `http.Handler` mounted under `/x/{slug}/{column}/` and wrapped by lab middleware (session, then
capture with gzip, then kill switch, then latency). Domain state lives in actors (a metrics feed, a
job runner), one instance per column. The lab shell is plain HTML and JavaScript with one
`EventSource` per comparison page.

**Tech Stack:** Go 1.27.5 (toolchain line), chi v5, templ v0.3.1118 as a Go tool, go-flags,
BurntSushi/toml, goldmark, datastar-go v1.2.2 (ds-sdk only); vendored htmx 4.0.2 with `hx-sse`,
Datastar v1.0.5, modern-normalize; mkcert for the local certificate.

**Spec:** `docs/superpowers/specs/2026-12-12-htmx-vs-datastar-lab-design.md`. Read it first; this plan
argues from it.

This is the first of five plans, following the spec's build order: this one covers steps 1 and 2.
Later plans cover examples 3–7, 8a and 8b, 9–13, and the findings.

## Global Constraints

- Module `github.com/corruptmemory/htmx-vs-datastar`. `go.mod` has `go 1.27.0` and
  `toolchain go1.27.5`. `CGO_ENABLED=0` except for `./build.sh --race`.
- Builds, tests and generation only through `./build.sh`; never `go build`, `go test`,
  `go generate` or `templ generate` directly.
- templ is a pinned Go tool at v0.3.1118; `build.sh` and `.air.toml` call `go tool templ`.
- htmx 4.0.2 from `https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/`; its docs are four.htmx.org only
  (htmx.org documents 2.x). Extensions load by script tag; htmx 4 has no `hx-ext` attribute.
- Datastar v1.0.5 from `https://cdn.jsdelivr.net/gh/starfederation/datastar@v1.0.5/bundles/datastar.js`,
  loaded with `type="module"`. Free core only: no Pro attributes, actions or tools.
- `github.com/starfederation/datastar-go` v1.2.2 is imported only by `internal/examples/*/dssdk`
  packages, and never with its `WithCompression` option.
- `dsraw` handler packages import only the standard library, templ, `internal/sse`,
  `internal/dsraw`, `internal/session`, `internal/lab` and domain packages.
- Lab plumbing stays out of example packages, except each package's one-line `sources.go` embed,
  which the source viewer filters out.
- HTTPS only. Defaults: listen `127.0.0.1:8443`, certificate `certs/lab.pem`, key
  `certs/lab-key.pem`.
- All data synthetic; no names, code or details from any employer, client or other project. The
  repository is public.
- Doc comments on every package and exported declaration, documentation not history; tests
  table-driven; timed and concurrent code tested in `testing/synctest` bubbles; shared mutable
  state owned by an actor goroutine.
- Markdown tables minimal (`| a | b |`). Commit messages `<area>: <summary>`, ending with the
  session's attribution lines.

## Review Focus

The five uncovered conditions most likely to bite someone using the lab, each pinned by a test in
the task named:

1. **A tab closed mid-stream:** the stream handler returns and its feed or job subscription is
   released, with no goroutine left behind. Tests in Tasks 9, 10, 11 and 12
   (`Subscribers() == 0` after the request context ends).
2. **Start pressed twice, or Cancel after the job ended:** the second Start shows "A job is already
   running." in the job panel and a late Cancel changes nothing; neither is a 500. Tests in Tasks
   11 and 12.
3. **Malformed Datastar signals** (bad JSON in the `datastar` query parameter or the body): a 400
   with a short message from both ds-sdk and ds-raw, never a panic or 500. Tests in Tasks 5 and 12.
4. **A stale or tampered session cookie** (the server restarted, or a value that is not 32
   lowercase hex characters): a well-formed unknown value is kept and its state starts empty; a
   malformed one is replaced. Tests in Task 3.
5. **Certificate files present but unreadable or invalid, or only one of the pair present:**
   startup fails with an error naming the file; only when both are absent does the lab fall back to
   a self-signed certificate. Tests in Task 2.

## Decisions Made While Planning

- **Config keys carry units.** The spec's `lab.default_latency` and `inspect.body_limit` become
  `lab.default_latency_ms` and `inspect.body_limit_bytes`, because the scaffold's `gen-config`
  renders integers, not durations. `lab.compression` (`"gzip"` or `"off"`) is added for the spec's
  compression switch, which is also a per-session toggle in the comparison page header.
- **Chart.js and SortableJS refresh flags** move to the plans whose examples use them (4 and 13).
- **Kill streams aborts** each stream (`panic(http.ErrAbortHandler)`, an HTTP/2 stream reset), as a
  dropped connection would, rather than ending it cleanly.
- **htmx streams from its own POST.** htmx 4's `hx-sse` extension takes over any response whose
  `Content-Type` is `text/event-stream` (read from `dist/ext/hx-sse.js` 4.0.2, `htmx_before_response`),
  so example 2's htmx Start in stream mode returns its progress as an event stream, as Datastar's
  does. `hx-sse:connect` is used only for streams a page opens on load.
- **One `<hx-partial>` per changed element** in htmx stream messages. htmx 4.0.2 converts
  `<hx-partial>` into a template, and the main swap is skipped when a message holds only partials
  (`swapEmpty` defaults to off then). Check the partial syntax against four.htmx.org before relying
  on it; if `hx-swap-oob` turns out to be the documented choice, use that and say so in the notes.

## File Structure

```
build.sh, .air.toml, go.mod             scaffold, adapted (Task 1)
THIRD_PARTY_NOTICES.md                  vendored libraries and their licenses (Task 1)
cmd/app/main.go                         options, dispatch, route wiring
cmd/app/config.go                       settings, loading, validation, gen-config (Task 2)
cmd/app/tls.go                          certificate loading or self-signing, server (Task 2)
internal/clock/                         Clock interface and System (Task 3)
internal/session/                       lab session cookie and context (Task 3)
internal/sse/                           SSE event writer, parser, splitter (Task 4)
internal/dsraw/                         Datastar framing on the standard library (Task 5)
internal/inspect/                       capture middleware, gzip, entry store actor (Task 6)
internal/lab/                           registry, prefs, latency, kill, routes, lab stream (Task 7);
                                        pages, pane layouts, notes, sources (Task 8)
internal/web/assets/static/lab/         compare.js, pane.js, lab.css (Task 8)
internal/domain/metrics/                metrics feed actor (Task 9)
internal/domain/jobs/                   job runner actor (Task 11)
internal/examples/all.go                the example list (Task 8, grown in 10 and 12)
internal/examples/dashboard/            example 1: ds, dssdk, dsraw, hx, notes (Task 10)
internal/examples/longjob/              example 2: ds, dssdk, dsraw, hx, notes (Task 12)
```

Each example directory has the same shape:

```
internal/examples/<slug>/
  example.go        New(clk clock.Clock, seed uint64) lab.Example
  notes.md          purpose, then findings
  equiv_test.go     ds-sdk and ds-raw emit the same events
  ds/views.templ    Datastar views, shared by dssdk and dsraw
  dssdk/handlers.go New(base string, …) http.Handler, using datastar-go
  dsraw/handlers.go New(base string, …) http.Handler, standard library
  hx/views.templ    htmx views
  hx/handlers.go    New(base string, …) http.Handler
  */sources.go      //go:embed of the package's own files, for the source viewer
```

---

### Task 1: Scaffold, toolchain, vendored libraries and certificates

**Files:**
- Create from the scaffold: `.air.toml`, `build.sh`, `cmd/app/main.go`, `go.mod`, `go.sum`,
  `internal/web/assets/embed.go`, `internal/web/assets/static/{app.js,css/tokens.css,css/base.css,css/components.css}`,
  `internal/web/handlers/{home.go,ping.go}`, `internal/web/pages/{home.templ,layout.templ}`
- Create: `THIRD_PARTY_NOTICES.md`
- Modify: `.gitignore`, `AGENTS.md`
- Not kept: the scaffold's `CLAUDE.md` (the repository's `CLAUDE.md` imports `AGENTS.md`)

**Interfaces:**
- Produces: `./build.sh` flags `--refresh-htmx`, `--refresh-datastar`, `--refresh-normalize`,
  `--refresh-vendor`, `--certs`, `--generate`, `--test [go test args…]`, `--race`, `--build`,
  `--develop`, `--run [app args…]`, `--clean`. Vendored files at
  `internal/web/assets/static/vendor/htmx/htmx.min.js`, `…/vendor/htmx/ext/hx-sse.min.js`,
  `…/vendor/datastar/datastar.js`, `…/vendor/modern-normalize.css`, each with its license file and a
  `.version` file.

- [ ] **Step 1: Scaffold into scratch and copy in**

Run `python3 ~/.claude/skills/go-web-scaffold/scripts/scaffold.py app --module github.com/corruptmemory/htmx-vs-datastar --dir "$SCRATCH"`
and copy `$SCRATCH/app/` into the repository root, leaving out `CLAUDE.md` and `.gitignore`
(the repository's `.gitignore` already has `bin/`, `tmp/` and `config.toml`).

- [ ] **Step 2: Pin the toolchain and templ**

Run `go mod edit -go=1.27.0 -toolchain=go1.27.5` and
`go get -tool github.com/a-h/templ/cmd/templ@v0.3.1118`.
Expected: `go version` in the repository prints `go1.27.5`.

- [ ] **Step 3: Rework `build.sh` vendoring**

Following the scaffold's parse-then-run recipe (`DO_*` flags, implied steps, fixed order):
- htmx: `HTMX_VERSION="4.0.2"`, base `https://cdn.jsdelivr.net/npm/htmx.org@${HTMX_VERSION}`;
  download `dist/htmx.min.js` to `vendor/htmx/htmx.min.js`, each name in `HTMX_EXTS=(hx-sse)` from
  `dist/ext/<name>.min.js` to `vendor/htmx/ext/<name>.min.js`, `LICENSE` to `vendor/htmx/LICENSE`,
  and write `vendor/htmx/htmx.version`. Later plans append to `HTMX_EXTS`.
- `-S|--refresh-datastar`: `DATASTAR_VERSION="1.0.5"`, from
  `https://cdn.jsdelivr.net/gh/starfederation/datastar@v${DATASTAR_VERSION}/`, `bundles/datastar.js`
  to `vendor/datastar/datastar.js`, `LICENSE.md` to `vendor/datastar/LICENSE.md`, and
  `vendor/datastar/datastar.version`.
- modern-normalize: keep the scaffold's, and add its license file.
- `-V|--refresh-vendor`: an implied-steps line that switches on every refresh flag.
- Every download uses `curl -fsSL`, so a missing file fails the step.

- [ ] **Step 4: Add `--certs`, `--test [ARGS]` and `--race` to `build.sh`**

- `--certs` runs in the refresh position: preflight `check_available mkcert` before any slow step,
  then `mkdir -p certs` and
  `mkcert -cert-file certs/lab.pem -key-file certs/lab-key.pem localhost 127.0.0.1 ::1`.
- `-t|--test [ARGS]` captures the rest of the command line, like `--run`, and runs
  `go test "${TEST_ARGS[@]}"`, defaulting to `./...`.
- `--race` runs `CGO_ENABLED=1 go test -race -count=1 ./...`.
- Update `usage` and the scaffold layout's htmx script path to `/static/vendor/htmx/htmx.min.js`.

- [ ] **Step 5: Write `THIRD_PARTY_NOTICES.md` and update `AGENTS.md`**

`THIRD_PARTY_NOTICES.md`: a table of library, version, license and source URL for htmx, its
`hx-sse` extension, Datastar and modern-normalize, with each license name read from the downloaded
license file. `AGENTS.md`: a "Commands" list with the `build.sh` invocations from Step 7 and
`./build.sh --develop`.

- [ ] **Step 6: Run the build**

Run: `./build.sh --refresh-vendor --certs --generate --build && ./bin/app version`
Expected: prints `app 0.1.0`. These files exist: `internal/web/assets/static/vendor/htmx/ext/hx-sse.min.js`,
`internal/web/assets/static/vendor/datastar/datastar.js`, `certs/lab.pem`.

- [ ] **Step 7: Commit**

Commit everything except `certs/` (ignored), including the vendored files and generated
`*_templ.go`: `git commit -m "scaffold: Go web app with htmx 4.0.2 and Datastar 1.0.5 vendored"`.

---

### Task 2: Config and HTTPS with HTTP/2

**Files:**
- Create: `cmd/app/config.go` (settings code moved out of `main.go`), `cmd/app/tls.go`,
  `cmd/app/config_test.go`, `cmd/app/tls_test.go`
- Modify: `cmd/app/main.go` (`serve`)

**Interfaces:**
- Produces (package `main`):
  - `type settings struct { Server serverSettings; Lab labSettings; Inspect inspectSettings }`
    with TOML sections `server`, `lab`, `inspect`.
  - `serverSettings{ Listen, TLSCert, TLSKey string }`, keys `listen`, `tls_cert`, `tls_key`.
  - `labSettings{ DefaultLatencyMS int; Compression string; Seed int }`, keys
    `default_latency_ms`, `compression`, `seed`.
  - `inspectSettings{ BodyLimitBytes int; Entries int }`, keys `body_limit_bytes`, `entries`.
  - `func defaultSettings() settings`, `func loadSettings(path string) (settings, error)` (a
    missing file means defaults, as in the scaffold), `func (s settings) validate() error`.
  - `func loadCertificate(certPath, keyPath string, now time.Time) (cert tls.Certificate, generated bool, err error)`
  - `func newServer(addr string, h http.Handler, cert tls.Certificate) *http.Server`

- [ ] **Step 1: Write the failing config tests**

```go
func TestDefaultSettings(t *testing.T) // Listen "127.0.0.1:8443", TLSCert "certs/lab.pem",
	// TLSKey "certs/lab-key.pem", DefaultLatencyMS 0, Compression "gzip", Seed 1,
	// BodyLimitBytes 65536, Entries 500
func TestLoadSettingsOverrides(t *testing.T) // "[lab]\ndefault_latency_ms = 200\n" → 200, rest default
func TestValidate(t *testing.T) // rows: latency 75 → error containing "default_latency_ms";
	// compression "br" → error containing "compression"; body_limit_bytes 100 → error;
	// entries 5 → error; defaults → nil
func TestGenConfigListsEveryKey(t *testing.T) // output contains `listen = "127.0.0.1:8443"`,
	// `tls_cert = "certs/lab.pem"`, `default_latency_ms = 0`, `compression = "gzip"`,
	// `seed = 1`, `body_limit_bytes = 65536`, `entries = 500`
```

Validation rules: latency one of 0, 50, 200, 500; compression `"gzip"` or `"off"`;
`body_limit_bytes` at least 1024; `entries` at least 10.

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./cmd/app/`
Expected: FAIL (fields and `validate` undefined).

- [ ] **Step 3: Implement `config.go`**

Move the scaffold's settings, file-config, loading and `gen-config` code from `main.go` into
`config.go`, extend it with the three sections, and call `validate` from `loadSettings`.

- [ ] **Step 4: Write the failing TLS tests**

```go
func TestLoadCertificate(t *testing.T) // t.TempDir rows:
	// both missing → generated true; leaf DNSNames has "localhost", IPAddresses has 127.0.0.1
	//   and ::1, NotAfter == now+30 days
	// both present (a pair written by the test) → generated false
	// only the certificate present → error containing "lab-key.pem"
	// certificate file holds garbage → error containing "lab.pem"
	// certificate unreadable (mode 0o000; skip when running as root) → error containing "lab.pem"
func TestServeHTTP2(t *testing.T) // newServer with a generated cert, ServeTLS on 127.0.0.1:0;
	// client with that cert in RootCAs and ForceAttemptHTTP2; GET /ping → 200, ProtoMajor == 2
```

- [ ] **Step 5: Run them to see them fail**

Run: `./build.sh --test -run 'TestLoadCertificate|TestServeHTTP2' ./cmd/app/`
Expected: FAIL (undefined).

- [ ] **Step 6: Implement `tls.go` and switch `serve` to TLS**

`loadCertificate` generates an ECDSA P-256 self-signed certificate when both files are absent;
`newServer` sets `TLSConfig{Certificates: …, MinVersion: tls.VersionTLS12}` and
`ReadHeaderTimeout: 10 * time.Second`, and no write timeout (streams are long). `serve` calls
`ListenAndServeTLS("", "")`, logs `serving https://<listen>/`, and when the certificate was
generated logs a warning naming `./build.sh --certs`.

- [ ] **Step 7: Run all tests**

Run: `./build.sh --test ./cmd/app/`
Expected: PASS.

- [ ] **Step 8: Commit**

`git commit -m "app: HTTPS with HTTP/2, lab and inspector settings"`

---

### Task 3: Clock and session

**Files:**
- Create: `internal/clock/clock.go`, `internal/session/session.go`, `internal/session/session_test.go`

**Interfaces:**
- Produces:
  - `clock.Clock` interface: `Now() time.Time`, `NewTicker(d time.Duration) *time.Ticker`,
    `NewTimer(d time.Duration) *time.Timer`; `clock.System{}` implements it with package `time`.
    (Inside a synctest bubble, `System` runs on the bubble's fake clock.)
  - `session.ID` (string type), `const session.CookieName = "lab_session"`,
    `func session.Middleware(next http.Handler) http.Handler`,
    `func session.From(ctx context.Context) ID` (`""` when absent),
    `func session.With(ctx context.Context, id ID) context.Context`,
    `func session.Valid(s string) bool` (exactly 32 lowercase hex characters).

- [ ] **Step 1: Write the failing tests**

```go
func TestMiddlewareIssuesCookie(t *testing.T) // no cookie → Set-Cookie lab_session=<32 hex>,
	// Secure, HttpOnly, SameSite=Lax, Path=/; the handler's From(ctx) equals the cookie value
func TestMiddlewareKeepsWellFormedUnknown(t *testing.T) // cookie "0123456789abcdef0123456789abcdef"
	// → no Set-Cookie; From(ctx) == that value
func TestMiddlewareReplacesMalformed(t *testing.T) // rows "../etc", "", 32 uppercase hex, 33 hex
	// → a new cookie is issued and From(ctx) != the old value
func TestValid(t *testing.T)
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/session/`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement both packages**

Session values come from 16 bytes of `crypto/rand`, hex-encoded. The cookie has no expiry.

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/session/ ./internal/clock/`
Expected: PASS.

- [ ] **Step 5: Commit**

`git commit -m "session: lab session cookie; clock: Clock interface"`

---

### Task 4: SSE writer and parser

**Files:**
- Create: `internal/sse/sse.go`, `internal/sse/sources.go`, `internal/sse/sse_test.go`

**Interfaces:**
- Produces:
  - `type sse.Event struct { Name, ID string; Retry time.Duration; Data string }`
  - `func (e Event) Bytes() []byte`: lines in order `event: <Name>` (if set), `id: <ID>` (if set),
    `retry: <ms>` (if `Retry > 0`), one `data: <line>` per line of `Data` split on `\n` (none when
    `Data` is empty), then a blank line.
  - `type sse.Splitter struct{…}`; `func (s *Splitter) Feed(p []byte) []Event` returns the events
    completed by `p`, keeping a partial event for the next call. Accepts `\r\n`; ignores comment
    lines (`:` first); strips one space after the field's colon; joins data lines with `\n`.
  - `func sse.ParseAll(b []byte) ([]Event, error)`: errors on a trailing partial event.
  - `type sse.Writer struct{…}`;
    `func sse.NewWriter(w http.ResponseWriter, r *http.Request) (*Writer, error)` sets
    `Content-Type: text/event-stream` and `Cache-Control: no-cache` and flushes through
    `http.NewResponseController`, returning its error if flushing is unsupported;
    `func (w *Writer) Send(e Event) error` writes and flushes, returning the request context's
    error once the request is done.
  - `var sse.Files embed.FS` in `sources.go` (`//go:embed *.go`), for the source viewer.

- [ ] **Step 1: Write the failing tests**

```go
func TestEventBytes(t *testing.T) // rows:
	// {Name: "datastar-patch-elements", Data: "elements <p>a</p>\nelements <p>b</p>"} →
	//   "event: datastar-patch-elements\ndata: elements <p>a</p>\ndata: elements <p>b</p>\n\n"
	// {Data: "<p>x</p>"} → "data: <p>x</p>\n\n"
	// {Name: "tick", ID: "7", Retry: 2500 * time.Millisecond, Data: "1"} →
	//   "event: tick\nid: 7\nretry: 2500\ndata: 1\n\n"
func TestSplitterAtEveryBoundary(t *testing.T) // three events' bytes split at each index i →
	// Feed(b[:i]) then Feed(b[i:]) yields the same three events
func TestParseAllRejectsPartial(t *testing.T) // "data: x\n" → error
func TestParseCRLFAndComments(t *testing.T) // ": hi\r\ndata: x\r\n\r\n" → [{Data: "x"}]
func TestWriter(t *testing.T) // recorder: headers as above; after Send, rec.Flushed;
	// Send after the request context is canceled → returns context.Canceled
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/sse/`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement `sse.go` and `sources.go`**

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/sse/`
Expected: PASS.

- [ ] **Step 5: Commit**

`git commit -m "sse: event writer, splitter and parser"`

---

### Task 5: Datastar on the standard library (`internal/dsraw`)

**Files:**
- Create: `internal/dsraw/dsraw.go`, `internal/dsraw/sources.go`, `internal/dsraw/dsraw_test.go`

**Interfaces:**
- Consumes: `sse.Writer`, `sse.Event`, `sse.ParseAll` (Task 4).
- Produces:
  - `const dsraw.EventPatchElements = "datastar-patch-elements"`,
    `const dsraw.EventPatchSignals = "datastar-patch-signals"`
  - `func dsraw.ReadSignals(r *http.Request, v any) error`: for GET and DELETE, the JSON in the
    `datastar` query parameter (absent means nil and `v` untouched); otherwise the JSON body.
  - `type dsraw.Patch struct { Selector, Mode string }` (`Mode` empty or `"outer"` means the default)
  - `type dsraw.Stream struct{…}`; `func dsraw.NewStream(w http.ResponseWriter, r *http.Request) (*Stream, error)`;
    `func (s *Stream) PatchElements(html string, p Patch) error`;
    `func (s *Stream) PatchSignals(v any) error`
  - `func dsraw.RenderString(ctx context.Context, c templ.Component) (string, error)`
  - `var dsraw.Files embed.FS`
- Framing matches datastar-go v1.2.2: data lines in order `selector <s>` (if set), `mode <m>` (if
  set and not `outer`), then `elements <line>` per line of `html`; signals as `signals <line>` per
  line of compact JSON. No `id` or `retry` lines (the SDK omits `retry` at its 1000 ms default).

- [ ] **Step 1: Write the failing tests**

```go
func TestReadSignals(t *testing.T) // rows:
	// GET ?datastar={"q":"jo"} → q == "jo"; GET without the parameter → nil, v unchanged;
	// POST body {"failAt":12} → FailAt == 12; POST body `{failAt:` → error;
	// GET ?datastar=%7Bbad → error
func TestPatchElementsFraming(t *testing.T) // rows:
	// (`<div id="a">x</div>`, Patch{}) →
	//   "event: datastar-patch-elements\ndata: elements <div id=\"a\">x</div>\n\n"
	// (…, Patch{Selector: "#job", Mode: "inner"}) → "data: selector #job\ndata: mode inner\n" before elements
	// (…, Patch{Mode: "outer"}) → no mode line
	// ("<p>1</p>\n<p>2</p>", Patch{}) → two elements lines
func TestPatchSignalsFraming(t *testing.T) // map{"n":1} →
	// "event: datastar-patch-signals\ndata: signals {\"n\":1}\n\n"
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/dsraw/`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement `dsraw.go` and `sources.go`**

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/dsraw/`
Expected: PASS.

- [ ] **Step 5: Commit**

`git commit -m "dsraw: Datastar framing and signal reading on the standard library"`

---

### Task 6: Wire capture, gzip and the entry store (`internal/inspect`)

**Files:**
- Create: `internal/inspect/entry.go`, `internal/inspect/store.go`, `internal/inspect/capture.go`,
  `internal/inspect/store_test.go`, `internal/inspect/capture_test.go`

**Interfaces:**
- Consumes: `session.From`, `session.ID` (Task 3); `sse.Splitter`, `sse.Event` (Task 4).
- Produces:
  - `type inspect.Pane struct { Example string \`json:"example"\`; Column string \`json:"column"\` }`
  - `type inspect.Kind string`; `KindExchange = "exchange"`, `KindEvent = "event"`, `KindEnd = "end"`
  - `type inspect.Body struct { Text string; Size int64; Truncated bool }` (JSON `text`, `size`, `truncated`)
  - `type inspect.Entry struct` with JSON fields: `seq` (uint64), `pane` (Pane), `kind`, `req`
    (uint64, shared by a stream's entries), `at` (time), `method`, `path`, `query`, `proto`,
    `headers` (map[string]string), `reqBody` (Body), `status`, `respType`, `respBody` (Body),
    `event` (*sse.Event), `elapsedMs` (int64), `rawBytes` (int64), `wireBytes` (int64); plus
    `Session session.ID` with `json:"-"`.
  - `func inspect.NewStore(perPane int) *Store`; `(s *Store) Add(e Entry)` (assigns `Seq`, never
    blocks); `(s *Store) Recent(sess session.ID, example string) []Entry` (Seq order);
    `(s *Store) Subscribe(sess session.ID, example string) (<-chan Entry, func())`;
    `(s *Store) Clear(sess session.ID, example string)`; `(s *Store) Close()`.
  - `type inspect.Options struct { Pane Pane; BodyLimit int; Gzip func(*http.Request) bool }`;
    `func inspect.Capture(st *Store, o Options) func(http.Handler) http.Handler`.
- Behaviour:
  - Layers, outermost first: count bytes after compression (`wireBytes`), gzip when `o.Gzip(r)` and
    `Accept-Encoding` includes gzip, record, then the handler.
  - Recorded headers: request `Accept`, `Content-Type`, `Datastar-Request` and every `Hx-*`;
    response `Content-Type` and `Content-Encoding`.
  - A response whose `Content-Type` starts with `text/event-stream` gives `KindExchange` when its
    headers are written (no response body), `KindEvent` per complete event as written, and
    `KindEnd` with byte totals. Any other response gives one `KindExchange` at the end, with its
    body. Bodies beyond `BodyLimit` are truncated, with their full `Size`.
  - The end entry is emitted in a deferred call, so an aborted handler still gets one; a panic is
    re-raised afterwards.
  - The wrapper implements `FlushError() error` (gzip flush, then the underlying flush) and
    `Unwrap() http.ResponseWriter`, so `http.NewResponseController` and datastar-go work through it.
    gzip sets `Content-Encoding: gzip`, adds `Vary: Accept-Encoding`, drops `Content-Length`, and is
    flushed on every flush so each event arrives decodable.
  - The store keeps the newest `perPane` entries per session, example and column. A subscriber's
    channel holds 256; when it is full, the store closes and drops that subscriber (the lab stream
    then ends, and the browser's `EventSource` reconnects and replays `Recent`).

- [ ] **Step 1: Write the failing store tests**

```go
func TestStoreSlowSubscriberNeverBlocks(t *testing.T) // synctest: a subscriber that never reads;
	// 10_000 Adds return; its channel is closed
func TestStoreTwoSubscribers(t *testing.T) // two subscribers (two tabs) get the same Seq order
func TestStoreRecentBounded(t *testing.T) // perPane 500, 600 Adds to one column → 500 kept, newest
func TestStoreClear(t *testing.T)
```

- [ ] **Step 2: Run them to see them fail, then implement `entry.go` and `store.go` as an actor**

Run: `./build.sh --test ./internal/inspect/`
Expected: FAIL first, then PASS after implementing.

- [ ] **Step 3: Write the failing capture tests**

```go
func TestCaptureExchange(t *testing.T) // text/html "<p>hi</p>" → client gets it; one KindExchange,
	// Status 200, RespBody.Text "<p>hi</p>", RawBytes 9, Pane from Options
func TestCaptureTruncates(t *testing.T) // BodyLimit 1024, 5000-byte body → client gets 5000;
	// RespBody.Size 5000, len(RespBody.Text) 1024, Truncated
func TestCaptureRequestBody(t *testing.T) // POST {"failAt":12} read by the handler → ReqBody.Text
func TestCaptureStreamEvents(t *testing.T) // three sse.Events sent → entries exchange, 3 events
	// (same Name and Data), end; client bytes == end's RawBytes; recorder flushed
func TestCaptureGzip(t *testing.T) // Gzip on + Accept-Encoding gzip, repetitive 10 KB body →
	// Content-Encoding gzip, gunzip equals body, RawBytes 10240, WireBytes < RawBytes;
	// streamed: after each flush, the bytes so far gunzip to the events so far
func TestCaptureNoGzipWithoutAcceptEncoding(t *testing.T)
func TestCaptureAbortStillEnds(t *testing.T) // stream, then panic(http.ErrAbortHandler) →
	// a KindEnd entry exists and recover() == http.ErrAbortHandler
```

- [ ] **Step 4: Run them to see them fail, then implement `capture.go`**

Run: `./build.sh --test ./internal/inspect/`
Expected: FAIL first, then PASS after implementing.

- [ ] **Step 5: Commit**

`git commit -m "inspect: wire capture with gzip and an entry store"`

---

### Task 7: The lab core: registry, preferences, latency, kill switch, routes, lab stream

**Files:**
- Create: `internal/lab/column.go`, `internal/lab/example.go`, `internal/lab/sources.go`,
  `internal/lab/prefs.go`, `internal/lab/latency.go`, `internal/lab/kill.go`,
  `internal/lab/lab.go`, `internal/lab/stream.go`, and `_test.go` files beside them

**Interfaces:**
- Consumes: `clock.Clock`; `session`; `inspect.Store`, `inspect.Capture`, `inspect.Options`,
  `inspect.Pane`, `inspect.Entry`; `sse.Writer`, `sse.Event`.
- Produces:
  - `type lab.Column string`; `DSSDK = "ds-sdk"`, `DSRaw = "ds-raw"`, `HTMX = "htmx"`;
    `var lab.Columns = []Column{DSSDK, DSRaw, HTMX}`; `func (c Column) Label() string` →
    `"Datastar + SDK"`, `"Datastar, raw"`, `"htmx 4"`.
  - `type lab.Group string`; `AppPatterns = "app"`, `Probes = "probe"`.
  - `type lab.Observable interface { Snapshot(sess session.ID) any; Watch(sess session.ID) (<-chan struct{}, func()); Reset(sess session.ID) }`
  - `type lab.SourceKind string` (`"go"`, `"templ"`, `"js"`);
    `type lab.Source struct { Path string; Kind SourceKind; Text string; Lines int; Shared bool }`;
    `func lab.LoadSources(fsys fs.FS, dir string, shared bool) ([]Source, error)` (keeps `.go`,
    `.templ` and `.js`; drops `_test.go`, `_templ.go` and `sources.go`; `Path` is `dir/name`);
    `func lab.CountLines(kind SourceKind, text string) int` (non-blank lines outside `//` and
    `/* */` comments, and outside `<!-- -->` in templ).
  - `type lab.Impl struct { Handler http.Handler; State Observable; Sources []Source }`
  - `type lab.Example struct { Slug, Number, Title, Lede string; Group Group; Notes string; Impls map[Column]Impl; Close func() }`
  - `type lab.Prefs struct { LatencyMS int \`json:"latencyMs"\`; Gzip bool \`json:"gzip"\` }`;
    `var lab.LatencyChoices = []int{0, 50, 200, 500}`
  - `type lab.Config struct { DefaultLatencyMS int; Gzip bool; BodyLimit int }`
  - `func lab.New(cfg Config, clk clock.Clock, store *inspect.Store, examples []Example) (*Lab, error)`:
    errors on a duplicate slug or a missing column, handler or state.
  - `func (l *Lab) Routes(r chi.Router)`; `func (l *Lab) Close()` (calls each example's `Close`).
- Routes added in this task:
  - `/x/{slug}/{col}/*`: the column's handler under the chain `inspect.Capture` (Gzip from the
    session's prefs) → kill switch → latency → handler, mounted so the handler sees paths relative
    to the column (`/`, `/stream`).
  - `GET /lab/stream/{slug}`: an `sse.Writer` stream. On connect, a `state` event per column, then
    `Recent` as `wire` events; then live. `wire` data is an `Entry` as JSON; `state` data is
    `{"column": "<col>", "server": <snapshot>}`. At most one `state` event per column per 100 ms;
    the first is immediate.
  - `POST /lab/prefs` (form `latency_ms`, `gzip` = `on`/`off`) → 204; invalid → 400 with
    `latency_ms must be one of 0, 50, 200, 500`, keeping the previous value. `GET /lab/prefs` → JSON.
  - `POST /lab/reset/{slug}` → each column's `Reset(sess)` and `store.Clear(sess, slug)`; 204.
  - `POST /lab/kill/{slug}` → cancels every open pane request of this session and example with a
    "killed" cause; JSON `{"killed": n}`. The kill middleware then panics with
    `http.ErrAbortHandler`, resetting the stream.
  - Unknown slug or column → 404.
- Latency waits on `clk.NewTimer`, or returns without calling the handler if the request ends first.

- [ ] **Step 1: Write the failing tests**

```go
func TestNewRejects(t *testing.T) // duplicate slug → error; an Impls map missing "htmx" → error
func TestCountLines(t *testing.T) // rows per kind: blank, "// c", "x // c" (counts), "/* a\nb */",
	// templ "<!-- c -->"
func TestLoadSourcesFilters(t *testing.T) // fstest.MapFS {handlers.go, handlers_test.go,
	// views_templ.go, sources.go, views.templ} → handlers.go (go) and views.templ (templ) only
func TestPaneMount(t *testing.T) // GET /x/demo/ds-sdk/hello → the ds-sdk handler sees "/hello";
	// the store holds an entry with Pane{"demo", "ds-sdk"}
func TestLatency(t *testing.T) // synctest: prefs 200 → handler runs at exactly +200ms;
	// /lab/prefs answers at +0
func TestPrefsEndpoint(t *testing.T) // rows: latency_ms=50&gzip=off → 204, GET shows {50,false};
	// latency_ms=75 → 400, unchanged; latency_ms=abc → 400
func TestKill(t *testing.T) // a pane handler blocked on its context; POST /lab/kill/demo →
	// {"killed":1}; the handler's context cause is the kill; the chain panics http.ErrAbortHandler
func TestReset(t *testing.T) // fake Observables record Reset(sess) for all three columns;
	// store.Recent(sess, "demo") is empty
func TestLabStreamReplaysRecent(t *testing.T) // three stored entries → first wire events in Seq order
func TestLabStreamThrottlesState(t *testing.T) // synctest: ten changes within 50ms → two state
	// events for that column within the first 100ms (the immediate one and one trailing)
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/lab/`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the files**

Prefs and the kill registry are actors keyed by session (prefs) and by session and example (kill).

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/lab/`
Expected: PASS.

- [ ] **Step 5: Commit**

`git commit -m "lab: example registry, prefs, latency, kill switch and lab stream"`

---

### Task 8: Lab pages, pane layouts, inspector UI and wiring

**Files:**
- Create: `internal/lab/pages.templ` (`Index`, `Compare`), `internal/lab/layouts.templ`
  (`DatastarPage`, `HTMXPage`), `internal/lab/notes.go`, `internal/lab/pages_test.go`,
  `internal/web/assets/static/lab/{compare.js,pane.js,lab.css}`, `internal/examples/all.go`
- Modify: `internal/lab/lab.go` (routes `GET /` and `GET /x/{slug}`), `cmd/app/main.go`
- Delete: `internal/web/pages/home.templ`, `internal/web/handlers/home.go` (and their generated files)

**Interfaces:**
- Consumes: Task 7's types; `github.com/yuin/goldmark` (new dependency, default safe rendering).
- Produces:
  - `templ lab.DatastarPage(title string)`: the page shell (normalize and the token, base and
    component CSS), `<script type="module" src="/static/vendor/datastar/datastar.js">`, a hidden
    `<pre id="lab-signals" data-json-signals>`, `/static/lab/pane.js` (deferred,
    `data-library="datastar"`), then `{ children... }`.
  - `templ lab.HTMXPage(title string, exts ...string)`: the same shell with
    `/static/vendor/htmx/htmx.min.js` followed by `/static/vendor/htmx/ext/<ext>.min.js` for each
    ext, and `pane.js` with `data-library="htmx"`.
  - `type examples.Deps struct { Clock clock.Clock; Seed uint64 }`;
    `func examples.All(d Deps) []lab.Example` (empty in this task).
  - `main` wiring: `inspect.NewStore(settings.Inspect.Entries)`;
    `examples.All(examples.Deps{Clock: clock.System{}, Seed: uint64(settings.Lab.Seed)})`;
    `lab.New` with `Config{DefaultLatencyMS, Gzip: Compression == "gzip", BodyLimit}`,
    `clock.System{}`, the store and the examples; `session.Middleware` on the router,
    `l.Routes(r)`, `/static/*`, `/ping`; `l.Close()` when `serve` returns.
- Page behaviour (spec, "The comparison page"):
  - `Index`: examples grouped under "Business-app patterns" and "Capability probes", each a link to
    `/x/{slug}` with its number, title and lede.
  - `Compare`: a header with number, title, latency choices (current one checked), a gzip toggle,
    Reset and Kill streams; three columns in `lab.Columns` order, each with its label, a hide
    toggle, an `<iframe src="/x/{slug}/{col}/">`, `#wire-{col}`, `#totals-{col}`, `#server-{col}`,
    `#client-{col}`, and a source panel with a tab per file and the counts
    `"<own> lines + <shared> shared"` (or `"<own> lines"` with no shared code); then the notes as
    HTML.
  - `pane.js` finds its column in `location.pathname` (`/x/{slug}/{col}/`) and posts
    `{lab: "client-state", column, kind, state}` to `window.parent` with target origin
    `location.origin`, at most every 100 ms. Datastar: `kind: "signals"`, the parsed text of
    `#lab-signals`, watched with a `MutationObserver`. htmx: `kind: "page"`,
    `{url, forms: [[name, value], …]}` on load, `input`, `change` and `htmx:after:swap`.
  - `compare.js` opens `EventSource("/lab/stream/" + slug)`; renders `wire` entries newest first
    (at most 200 rows per column; an exchange row shows method, path, protocol, status, type,
    sizes and elapsed time, and expands to headers and bodies; an event row shows its name, data
    and elapsed time); keeps totals (requests = exchange entries; bytes = `wireBytes` of non-stream
    exchanges and of end entries, raw bytes beside them); renders `state` JSON into `#server-{col}`
    and pane messages into `#client-{col}`; posts prefs, reset (then reloads the iframes) and kill.
    Plain JavaScript, no library.

- [ ] **Step 1: Write the failing page tests**

```go
func TestIndexGroupsExamples(t *testing.T) // one app and one probe example → both titles, links
	// "/x/<slug>", under "Business-app patterns" and "Capability probes" respectively
func TestCompareRendersPanes(t *testing.T) // iframes "/x/demo/ds-sdk/", "/x/demo/ds-raw/",
	// "/x/demo/htmx/" in that order; labels "Datastar + SDK", "Datastar, raw", "htmx 4";
	// latency radio 200 checked when prefs say 200; fixture sources → "12 lines + 30 shared" in
	// ds-raw and "9 lines" in ds-sdk; notes "## Findings" → "<h2"
func TestDatastarPageLayout(t *testing.T) // contains `type="module"`, "datastar.js",
	// "data-json-signals", "/static/lab/pane.js"
func TestHTMXPageLayout(t *testing.T) // exts "hx-sse": htmx.min.js appears before
	// ext/hx-sse.min.js; pane.js present
func TestCompareUnknown404(t *testing.T)
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/lab/`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the templates, `notes.go`, the routes, the JavaScript and CSS, `all.go`
and the `main` wiring**

- [ ] **Step 4: Run all tests and the server**

Run: `./build.sh --test && ./build.sh --build && ./bin/app serve`
Expected: tests PASS; `https://127.0.0.1:8443/` loads in the browser without a certificate warning
and shows an empty index.

- [ ] **Step 5: Commit**

`git commit -m "lab: index and comparison pages, pane layouts, inspector UI"`

---

### Task 9: The metrics feed

**Files:**
- Create: `internal/domain/metrics/metrics.go`, `internal/domain/metrics/feed.go`,
  `internal/domain/metrics/feed_test.go`

**Interfaces:**
- Consumes: `clock.Clock`, `session.ID`.
- Produces:
  - `type metrics.CardID string`;
    `type metrics.Card struct { ID CardID; Title, Unit string; Value float64; History []float64; Updated time.Time }`
    (JSON lower-case names; `History` only for sparkline cards, newest last, at most 30).
  - `type metrics.Spec struct { ID CardID; Title, Unit string; Every time.Duration; Min, Max float64; Spark bool }`
  - `var metrics.DefaultSpecs`:

| ID | Title | Unit | Every | Min | Max | Spark |
|---|---|---|---|---|---|---|
| orders | Orders per minute | /min | 1s | 40 | 120 | no |
| queue | Queue depth | jobs | 500ms | 0 | 250 | no |
| errors | Error rate | % | 2s | 0 | 5 | no |
| p95 | p95 latency | ms | 1s | 80 | 400 | no |
| users | Active users | | 3s | 200 | 900 | no |
| throughput | Throughput | req/s | 1s | 300 | 1500 | yes |

  - `func metrics.NewFeed(clk clock.Clock, seed uint64, specs []Spec) *Feed` (starts the actor);
    `(f *Feed) Cards() []Card` (spec order); `(f *Feed) Subscribe() (<-chan Card, func())`
    (buffer 64; a full subscriber misses that update, since the card's next update supersedes it);
    `(f *Feed) Subscribers() int`; `Snapshot(session.ID) any` (all cards), `Watch(session.ID)`,
    `Reset(session.ID)` (no-op), which together satisfy `lab.Observable`; `(f *Feed) Close()`.
- Values: each card starts at `(Min+Max)/2`; on each tick
  `next = clamp(prev + (rng.Float64()*2-1)*(Max-Min)*0.1, Min, Max)`, rounded to one decimal, with
  `rng = rand.New(rand.NewPCG(seed, uint64(specIndex)))`.

- [ ] **Step 1: Write the failing tests**

```go
func TestFeedTicksAtSpecRates(t *testing.T) // synctest: specs {a, 1s}, {b, 500ms}; after 2.001s
	// fake time, a updated 2 times and b 4 times
func TestFeedDeterministic(t *testing.T) // two feeds, same seed → the same first 10 updates
func TestFeedValuesInRange(t *testing.T) // 1000 ticks stay within [Min, Max]
func TestFeedSparkHistoryCapped(t *testing.T) // 40 ticks → len(History) == 30, newest last
func TestUnsubscribeReleases(t *testing.T) // Subscribe, stop() → Subscribers() == 0
func TestSlowSubscriberDoesNotStall(t *testing.T) // one subscriber never reads; another receives
	// every update over 10s fake time
func TestWatchSignalsOnUpdate(t *testing.T)
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/domain/metrics/`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the feed as an actor**

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/domain/metrics/`
Expected: PASS.

- [ ] **Step 5: Commit**

`git commit -m "metrics: a seeded metrics feed for the dashboard"`

---

### Task 10: Example 1, the live dashboard

**Files:**
- Create: `internal/examples/dashboard/{example.go,notes.md,equiv_test.go,example_test.go}`,
  `internal/examples/dashboard/ds/{views.templ,sources.go}`,
  `internal/examples/dashboard/dssdk/{handlers.go,sources.go,handlers_test.go}`,
  `internal/examples/dashboard/dsraw/{handlers.go,sources.go,handlers_test.go}`,
  `internal/examples/dashboard/hx/{views.templ,handlers.go,sources.go,handlers_test.go}`
- Modify: `internal/examples/all.go`

**Interfaces:**
- Consumes: `lab.DatastarPage`, `lab.HTMXPage`, `lab.Example`, `lab.Impl`, `lab.LoadSources`,
  `lab.Observable`; `metrics.Feed`, `metrics.Card`, `metrics.DefaultSpecs`; `sse.Writer`,
  `sse.Files`; `dsraw.Stream`, `dsraw.RenderString`, `dsraw.Files`; datastar-go `NewSSE`,
  `PatchElementTempl`.
- Produces:
  - `ds.Page(base string, cards []metrics.Card)`: inside `@lab.DatastarPage("Live dashboard")`, a
    `<section id="cards" data-init="@get('<base>/stream')">` with a `ds.Card` per card.
    `ds.Card(c metrics.Card)`: root `<article id="card-<id>" class="card">` with title, value, unit,
    update time, and for sparkline cards an inline SVG `<polyline>` over `History`.
  - `dssdk.New(base string, feed *metrics.Feed) http.Handler` and
    `dsraw.New(base string, feed *metrics.Feed) http.Handler`: `GET /` renders `ds.Page`;
    `GET /stream` subscribes and sends one element patch per updated card (default `outer` mode,
    matched by id) until the request ends, then unsubscribes. ds-sdk uses `PatchElementTempl`;
    ds-raw uses `RenderString` and `PatchElements`.
  - `hx.Page(base string, cards []metrics.Card)`: inside `@lab.HTMXPage("Live dashboard", "hx-sse")`,
    a `<section id="cards" hx-sse:connect="<base>/stream">` with an `hx.Card` per card (the same
    markup as `ds.Card`); `hx.Partial(c metrics.Card)`:
    `<hx-partial hx-target="#card-<id>" hx-swap="outerMorph">` around `hx.Card(c)`.
  - `hx.New(base string, feed *metrics.Feed) http.Handler`: `GET /`, and `GET /stream` sending one
    unnamed event per updated card whose data is the rendered `hx.Partial`.
  - `dashboard.New(clk clock.Clock, seed uint64) lab.Example`: slug `dashboard`, number `1`, title
    `Live dashboard`, group `lab.AppPatterns`, lede "Cards that each refresh from one server
    stream, and what happens when the stream drops."; one feed per column (each its `State`);
    bases `/x/dashboard/<col>`; sources: ds-sdk = `ds` + `dssdk`; ds-raw = `ds` + `dsraw` + shared
    `internal/dsraw` and `internal/sse`; htmx = `hx` + shared `internal/sse`; `Close` closes the
    feeds. `notes.md` holds a paragraph on what the example shows and an empty `## Findings`
    section, filled in Task 13.
  - `examples.All` returns `[]lab.Example{dashboard.New(d.Clock, d.Seed)}`.

- [ ] **Step 1: Write the failing tests**

```go
// dssdk and dsraw, the same tests in each package:
func TestPageRenders(t *testing.T) // GET / → 200; body contains "/x/dashboard/ds-sdk/stream"
	// (ds-raw: ".../ds-raw/stream") and six `id="card-`
func TestStreamPatchesCards(t *testing.T) // synctest, DefaultSpecs: run /stream 1.1s fake time →
	// exactly 5 events (orders, queue ×2, p95, throughput), each Name "datastar-patch-elements",
	// first data line prefixed `elements <article id="card-`
func TestStreamReleasesOnDisconnect(t *testing.T) // cancel the request → handler returns;
	// feed.Subscribers() == 0
// hx:
func TestPageConnects(t *testing.T) // contains `hx-sse:connect="/x/dashboard/htmx/stream"`
func TestStreamSendsPartials(t *testing.T) // synctest 1.1s → 5 unnamed events; each Data starts
	// `<hx-partial hx-target="#card-` and contains `hx-swap="outerMorph"`
func TestStreamReleasesOnDisconnect(t *testing.T)
// dashboard:
func TestSDKAndRawEmitSameEvents(t *testing.T) // synctest: two feeds, same seed, 3.1s each →
	// sse.ParseAll of both bodies are equal; the two pages are equal once "ds-raw" reads "ds-sdk"
func TestNewExample(t *testing.T) // three columns, distinct non-nil State; ds-raw Sources include
	// shared paths under "internal/dsraw/" and "internal/sse/"; ds-sdk has no shared source;
	// var _ lab.Observable = (*metrics.Feed)(nil)
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/examples/...`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the views, handlers, `example.go`, `notes.md` and `all.go`**

Datastar first: `ds`, then `dssdk`, then `dsraw`; then `hx`.

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/examples/...`
Expected: PASS.

- [ ] **Step 5: Check it in the browser**

Run: `./build.sh --build && ./bin/app serve`, open `https://127.0.0.1:8443/x/dashboard`.
Expected: all three panes' cards update; each wire panel shows one stream with events arriving;
Kill streams resets them, and each pane's reconnection shows up in its wire panel. If htmx ignores
`<hx-partial>`, switch to `hx-swap-oob` per four.htmx.org and update the htmx test.

- [ ] **Step 6: Commit**

`git commit -m "dashboard: example 1 in Datastar with and without the SDK, and htmx"`

---

### Task 11: The job runner

**Files:**
- Create: `internal/domain/jobs/jobs.go`, `internal/domain/jobs/runner.go`,
  `internal/domain/jobs/runner_test.go`

**Interfaces:**
- Consumes: `clock.Clock`, `session.ID`.
- Produces:
  - `type jobs.ID string` (`"job-1"`, `"job-2"`, … per runner); `type jobs.Status string`;
    `StatusRunning = "running"`, `StatusSucceeded = "succeeded"`, `StatusFailed = "failed"`,
    `StatusCanceled = "canceled"`.
  - `type jobs.Job struct { ID ID; Steps, Done, FailAt int; Status Status; Log []string; Started, Ended time.Time }`;
    `(j Job) Percent() int`; `(j Job) Finished() bool`.
  - `type jobs.Spec struct { Steps, FailAt int }`; `const jobs.DefaultSteps = 20`;
    `var jobs.ErrBusy` ("a job is already running"), `var jobs.ErrNoJob`.
  - `func jobs.NewRunner(clk clock.Clock, seed uint64) *Runner`;
    `(r *Runner) Start(sess session.ID, s Spec) (Job, error)` (validates `1 ≤ Steps ≤ 100`,
    `0 ≤ FailAt ≤ Steps`; `ErrBusy` while one runs; a finished job is replaced);
    `(r *Runner) Cancel(sess session.ID) (Job, error)` (running → canceled; finished → unchanged,
    nil error; none → `ErrNoJob`); `(r *Runner) Current(sess session.ID) (Job, bool)`;
    `(r *Runner) Updates(sess session.ID) (<-chan Job, func())` (a copy on start and after every
    step and status change; buffer 16; a full channel drops its oldest copy, so a reader always sees
    the latest); `(r *Runner) Subscribers(sess session.ID) int`; `Snapshot`, `Watch`, `Reset`
    (cancels and forgets) satisfying `lab.Observable`; `(r *Runner) Close()`.
- Behaviour: each step lasts `150ms + rng.IntN(451) ms`, with
  `rng = rand.New(rand.NewPCG(seed, jobNumber))`. After each step, `Done++` and the log gains
  `step <d> of <n> done`. At step `FailAt` the job fails with
  `step <k> of <n> failed: the made-up service refused the request`. Cancel logs
  `canceled at step <done> of <n>`.

- [ ] **Step 1: Write the failing tests**

```go
func TestJobRunsToSuccess(t *testing.T) // synctest: Start(Spec{Steps: 20}); after 20×600ms →
	// succeeded, Done 20, len(Log) 20, Percent 100
func TestJobFailsAtStep(t *testing.T) // FailAt 12 → failed, Done 11, last log contains
	// "step 12 of 20 failed"
func TestCancelRunning(t *testing.T) // → canceled, last log starts "canceled at step"
func TestCancelFinishedIsNoOp(t *testing.T) // job unchanged, nil error
func TestCancelWithoutJob(t *testing.T) // ErrNoJob
func TestStartWhileRunningIsBusy(t *testing.T) // ErrBusy; the running job is unchanged
func TestStartValidation(t *testing.T) // rows Steps 0, Steps 101, FailAt -1, FailAt 21 → error
func TestUpdates(t *testing.T) // a reading subscriber sees 21 copies (start + 20 steps), the last
	// succeeded; stop() → Subscribers(sess) == 0
func TestDeterministicDurations(t *testing.T) // two runners, same seed → equal Ended-Started
func TestReset(t *testing.T) // running job canceled; Current → false
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/domain/jobs/`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the runner as an actor**

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/domain/jobs/`
Expected: PASS.

- [ ] **Step 5: Commit**

`git commit -m "jobs: a seeded job runner with progress, failure and cancel"`

---

### Task 12: Example 2, the long job

**Files:**
- Create: `internal/examples/longjob/` with the same shape as `dashboard` (Task 10)
- Modify: `internal/examples/all.go`

**Interfaces:**
- Consumes: as Task 10, with `jobs.Runner`, `jobs.Job`, `jobs.Spec`, `jobs.ErrBusy`,
  `jobs.ErrNoJob`, `session.From`; datastar-go `ReadSignals`.
- Produces:
  - `ds.Panel(base string, job jobs.Job, has bool, msg string)`: root `<section id="job">`. With no
    job, "No job yet" and a Start button; running, a `<progress max=Steps value=Done>`, the
    percentage, the last 8 log lines and a Cancel button; finished, the status, the log and Start
    again; `msg`, when set, in a `role="alert"` paragraph. Start is
    `data-on:click="@post('<base>/start')"`; Cancel is `@post('<base>/cancel')`; a select bound
    with `data-bind:fail-at` (signal `$failAt`) offers none (0), 5, 12 and 18.
  - `ds.Page(base string, job jobs.Job, has bool)`: inside `@lab.DatastarPage("Long job")`, a root
    with `data-signals="{failAt: 0}"` and `data-init="@get('<base>/watch')"`, around `ds.Panel`.
  - `dssdk.New(base string, runner *jobs.Runner) http.Handler`,
    `dsraw.New(base string, runner *jobs.Runner) http.Handler`:
    - `GET /`: the page.
    - `POST /start`: read signals `{failAt int}` (malformed → 400 `bad signals: <err>`);
      `ErrBusy` → one patch of the panel with msg "A job is already running.", then end; a
      validation error → 400. Otherwise subscribe to `Updates(sess)`, then `Start`, and patch the
      panel on every update until the job is finished.
    - `POST /cancel` → 204, whether or not a job was running.
    - `GET /watch`: no running job → one patch of the current panel, then end; running → patch on
      every update until finished.
  - `hx.Panel(base, mode string, job jobs.Job, has bool, msg string)`: the same content as
    `ds.Panel`, root `<section id="job">`, with mode links `?mode=stream` and `?mode=poll`. Start is
    `<form hx-post="<base>/start?mode=<mode>" hx-target="#job" hx-swap="outerMorph">` with
    `<select name="fail_at">`; Cancel is
    `<button hx-post="<base>/cancel?mode=<mode>" hx-target="#job" hx-swap="outerMorph">`. In poll
    mode a running panel's root also carries `hx-get="<base>/progress?mode=poll"`,
    `hx-trigger="every 1s"` and `hx-swap="outerMorph"`.
  - `hx.Page(base, mode string, job jobs.Job, has bool)`: inside
    `@lab.HTMXPage("Long job", "hx-sse")`; in stream mode with a running job, the panel sits inside
    `<div hx-sse:connect="<base>/watch" hx-target="#job" hx-swap="outerMorph">`.
  - `hx.New(base string, runner *jobs.Runner) http.Handler`: `mode` is `stream` (the default) or
    `poll`, anything else → 400.
    - `GET /`: the page.
    - `POST /start`: form `fail_at` (not an integer → 400). `ErrBusy` → 200 with the panel and the
      message. Stream mode → an `sse.Writer` sending one unnamed event per update, the rendered
      panel as data, until finished. Poll mode → the panel.
    - `GET /progress`: the panel. `POST /cancel`: cancel, then the panel.
    - `GET /watch`: unnamed events of the panel until finished.
  - `longjob.New(clk clock.Clock, seed uint64) lab.Example`: slug `longjob`, number `2`, title
    `Long job`, group `lab.AppPatterns`, lede "Start a job, watch its progress, cancel it or let it
    fail; reload and pick it up again."; one runner per column; sources and `Close` as in Task 10.
  - `examples.All` returns dashboard, then longjob.

- [ ] **Step 1: Write the failing tests**

```go
// dssdk and dsraw, the same tests in each package (synctest, session set with session.With):
func TestStartStreamsUntilDone(t *testing.T) // POST /start {"failAt":0} → 21 patch-elements
	// events; the last contains "succeeded"
func TestStartBadSignals(t *testing.T) // body `{failAt:` → 400, body starts "bad signals"
func TestStartWhileRunning(t *testing.T) // second POST → one event containing
	// "A job is already running."
func TestCancel(t *testing.T) // stream running; POST /cancel at +1s → 204; the stream's last
	// event contains "canceled"; a second cancel → 204 and nothing new
func TestWatchWithoutJob(t *testing.T) // one event containing "No job yet", then the body ends
func TestStreamReleasesOnDisconnect(t *testing.T) // cancel mid-job → Subscribers(sess) == 0
// hx:
func TestStartStreamMode(t *testing.T) // Content-Type text/event-stream; unnamed events whose
	// Data starts `<section id="job"`; the last contains "succeeded"
func TestStartPollMode(t *testing.T) // text/html with `hx-trigger="every 1s"`; GET /progress after
	// the job ends → no hx-trigger
func TestStartBadForm(t *testing.T) // fail_at=abc → 400; mode=fast → 400
func TestBusy(t *testing.T) // second start → 200 containing "A job is already running."
// longjob:
func TestSDKAndRawEmitSameEvents(t *testing.T) // same session, signals and seed → equal events
func TestColumnsHaveSeparateRunners(t *testing.T) // a job started through ds-sdk leaves the htmx
	// column's Snapshot without a job
```

- [ ] **Step 2: Run them to see them fail**

Run: `./build.sh --test ./internal/examples/longjob/...`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the views, handlers, `example.go`, `notes.md` and `all.go`**

Datastar first: `ds`, then `dssdk`, then `dsraw`; then `hx`.

- [ ] **Step 4: Run the tests**

Run: `./build.sh --test ./internal/examples/...`
Expected: PASS.

- [ ] **Step 5: Check it in the browser**

Open `https://127.0.0.1:8443/x/longjob`. Expected: in each pane Start shows progress to the end;
Cancel stops it; failing at step 12 shows the failure; reloading a pane mid-job picks the job up;
the htmx pane works in both modes, and its wire panel shows one stream (stream mode) or a request
a second (poll mode).

- [ ] **Step 6: Commit**

`git commit -m "longjob: example 2 in Datastar with and without the SDK, and htmx"`

---

### Task 13: Smoke test, findings for examples 1 and 2, README

**Files:**
- Modify: `build.sh` (`--smoke`), `internal/examples/dashboard/notes.md`,
  `internal/examples/longjob/notes.md`, `README.md`, `AGENTS.md`

**Interfaces:**
- Consumes: the running binary (`serve --listen`), every example's comparison page.

- [ ] **Step 1: Add `./build.sh --smoke`**

It implies `--build`. Preflight: `check_available playwright-cli mkcert` before any slow step. It
starts `bin/app serve --listen 127.0.0.1:8444` in the background, waits for `/ping` with
`curl --cacert "$(mkcert -CAROOT)/rootCA.pem"`, then for each `/x/<slug>` link on the index opens
the page in Brave (`/usr/bin/brave-origin`) with `playwright-cli`, as
`~/.claude/docs/playwright-cli.md` describes, waits 3 seconds, and fails if the console has an
error or any `#wire-<col>` list is empty. It stops the server on exit (`trap`).

- [ ] **Step 2: Run the whole suite and the smoke test**

Run: `./build.sh --test && ./build.sh --race && ./build.sh --smoke`
Expected: all PASS.

- [ ] **Step 3: Write the findings**

For each of the two examples, exercise every column in the lab and fill `## Findings` in its
`notes.md` with observed numbers only:
- where the state lived, per column, as the state panels showed it;
- requests and bytes for the same interaction (dashboard: 10 seconds of streaming, with gzip on and
  off; long job: one run to completion, and for htmx both modes);
- each column's line count, own and shared, from the source panel;
- what Kill streams did in each column (reconnected or not, and how soon);
- what was awkward, and any workaround kept.

- [ ] **Step 4: Update the README and AGENTS.md**

README "Status": examples 1 and 2 are built and 3–13 planned; add "Running":
`./build.sh --refresh-vendor --certs --develop`, then `https://127.0.0.1:8443/`. AGENTS.md
"Commands" gains `--smoke` and `--race`.

- [ ] **Step 5: Check the documentation**

Run `go doc -all` on each package under `internal/` and `cmd/app`.
Expected: every package and exported declaration has a doc comment that reads as documentation.

- [ ] **Step 6: Commit**

`git commit -m "lab: smoke test, findings for examples 1 and 2"`
