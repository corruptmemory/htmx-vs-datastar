# htmx vs Datastar: a comparison lab

Design, 2026-12-12. Status: complete, awaiting approval. This document is the source of truth for
the build. Calls made while writing it, rather than agreed in conversation, are marked "a design
call".

## Intent

Learn how Datastar and htmx 4 work by building the same UI patterns in each, on one Go server, and
seeing them side by side. Three questions drive every example:

1. **How does each library work?** What the page declares, what the browser sends, what the server
   answers, and how the answer lands in the page.
2. **Where does the state live?** On the server, in the page (form values, attributes, the URL), or
   in client-side reactive state (Datastar's signals, htmx 4's `hx-live`).
3. **What are the trade-offs?** Code size, bytes and requests on the wire, latency, what was
   natural, what needed a workaround, and where each library gave out.

Two kinds of example answer them:

- **Business-app patterns** (examples 1–7): dashboards that update live, long jobs, admin tables,
  charts, busy buttons, wizards, uploads. These are what the author builds for a living, so they
  carry a possible decision: whether new apps should start from Datastar instead of htmx. Datastar
  **leads** here: it is built first and shown first, and htmx follows.
- **Capability probes** (examples 8–13): the patterns both projects show off, plus stress cases
  that find the edges of each.

The lab also measures what Datastar's Go SDK is worth: every Datastar example is served twice, once
by handlers written with the SDK and once by handlers written with the standard library alone.

## Goals

- One binary that serves a lab: an index of examples, and for each example a comparison page with
  three live implementations side by side, each with inspectors for the wire and for state.
- For every example, three implementations of the same behaviour:
  - **ds-sdk**: Datastar, Go handlers using `github.com/starfederation/datastar-go`.
  - **ds-raw**: Datastar, the same page, Go handlers using the standard library only. Where an
    example's Datastar columns do no server-side Datastar work, both share one handler with no SDK,
    as 8a and 8b do.
  - **htmx**: htmx 4, Go handlers using the standard library (htmx has no Go SDK).
- Inspectors that make the comparison visible without the browser's dev tools: every request and
  response of each pane (server-sent events included, one entry per event), the server's state for
  the example, and the client's state.
- The source of each implementation shown on its comparison page, with a line count, so code cost
  is visible next to behaviour.
- Written findings: a short notes file per example, and a summary of trade-offs and of where state
  lives across all examples.

## Non-goals

- Production hardening: no authentication, no persistence beyond memory, no deployment.
- Datastar Pro. Only the free, MIT-licensed core is used. Where a Pro feature would have helped
  (for instance `data-query-string`, `data-replace-url`, `data-persist`), the notes say so.
- htmx 2.x. The lab uses htmx 4; notes may mention a 2.x difference where it explains something.
- Benchmark rigour. Timings and byte counts are indicative, taken on one machine.
- npm, node or any bundler.

## Anti-goals

These would make the lab fail even if it worked:

- **A straw man.** Each implementation must be idiomatic for its library: follow the library's own
  docs and examples, prefer its official patterns and official extensions, and do not handicap
  either side. When an implementation needs a workaround, keep it and document it; do not hide it.
  Configure each library as a developer would once the pattern needs it, following its docs:
  comparing defaults with defaults is hit or miss, since each library picks defaults that suit some
  cases and not others. A default that fails the pattern is not kept for purity; each such setting,
  and the default behaviour it replaces, is recorded in the example's `notes.md`.
- **Lab plumbing in the example code.** The source a reader sees must be what a developer would
  write for that pattern. Inspector hooks, pane identity and the latency knob live outside the
  example packages, and their code is never shown or counted as the example's.
- **Borrowed material.** All data is synthetic and generic. No code, names, data, screenshots or
  details from any employer, client or the author's other projects go into this repository, which
  is public. This does not cover the libraries' own material: Datastar's and htmx's official
  examples and docs, the datastar-go examples, and TodoMVC's app spec and shared CSS
  (`todomvc-app-css`) may be adapted, with the source named in the example's `notes.md` and listed
  with its license in `THIRD_PARTY_NOTICES.md`.

## Constraints

- Go conventions as in the `go-conventions` skill: go-flags parsed into an options struct and
  dispatched on `parser.Active`; builds, tests and generation only through `./build.sh`; doc
  comments on every package and exported declaration; TOML config whose path is a flag, with a
  reflection-based `gen-config`; the actor pattern for shared mutable state; table-driven tests,
  and `testing/synctest` for anything timed or concurrent.
- Start from the `go-web-scaffold` skill (chi, templ, single binary, embedded assets, design
  tokens, `build.sh`, air). Deviations below are deliberate.
- Go: `go 1.27.0` with `toolchain go1.27.5` in `go.mod` (1.27.4 has known CVEs; the toolchain line
  makes an older local Go fetch 1.27.5). `CGO_ENABLED=0`.
- templ pinned as a Go tool (`go get -tool github.com/a-h/templ/cmd/templ@latest`, v0.3.1118 at
  the time of writing).
- Frontend libraries are vendored under `internal/web/assets/static/vendor/`, each downloaded by a
  `build.sh --refresh-*` flag from a pinned version constant, with its license file and a
  `.version` file beside it:
  - **htmx 4.0.2** (`https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/htmx.min.js`) and the official
    extensions the examples use, from `dist/ext/` (at least `hx-sse.min.js`; `hx-live.min.js` and
    others as examples need them). Reference docs: https://four.htmx.org/.
  - **Datastar v1.0.5** (`https://cdn.jsdelivr.net/gh/starfederation/datastar@v1.0.5/bundles/datastar.js`,
    loaded with `type="module"`). Reference docs: https://data-star.dev/.
  - **Chart.js** for example 4 and **SortableJS** for example 13, latest stable at build time.
  - modern-normalize, as the scaffold has it.
- `github.com/starfederation/datastar-go` v1.2.2 (or the latest v1.x at build time). It is imported
  only by the `ds-sdk` packages.
- Local first: no external service at run time. Every dataset is generated deterministically from a
  seed. The clock reaches domain code through an interface, so tests use a fake one.

## Approaches considered

- **A. A lab with built-in inspectors (chosen).** One binary; each example has a comparison page
  with the three implementations in iframes and wire, state and source panels under each. The cost
  is building the inspector, about a fifth of the work. It is worth it because both libraries stream
  server-sent events over `fetch`, which the browser's Network panel shows poorly (its event-stream
  view covers `EventSource`), and because the inspector puts server and client state next to each
  other, which is the point of the lab.
- **B. Plain pages and the browser's dev tools.** Cheaper, but "where does the state live" would be
  reconstructed by hand every time, and the streaming examples would be the hardest to watch.
- **C. A separate small app per library.** Dropped: it loses the side-by-side view.

## Architecture

### One binary

Commands, per the scaffold: `serve` (the default), `gen-config`, `version`. Config settings, with
defaults suited to running the lab locally:

| Setting | Default | Meaning |
|---|---|---|
| `server.listen` | `127.0.0.1:8443` | Listen address (HTTPS only; see Transport) |
| `server.tls_cert` | `certs/lab.pem` | TLS certificate, made by `./build.sh --certs` |
| `server.tls_key` | `certs/lab-key.pem` | TLS key |
| `lab.default_latency_ms` | `0` | Added delay on example responses, in milliseconds (0, 50, 200 or 500), until a session picks its own |
| `lab.compression` | `"gzip"` | Response compression, `gzip` or `off`, until a session picks its own |
| `lab.seed` | `1` | Seed for every synthetic dataset |
| `inspect.body_limit_bytes` | `65536` | Largest request or response body the wire inspector records whole, in bytes |
| `inspect.entries` | `500` | Wire entries kept per session and pane |

### URLs

| Path | What |
|---|---|
| `/` | Lab index: the examples, grouped, with one line each |
| `/x/{example}` | Comparison page: three panes, inspectors, source, notes |
| `/x/{example}/ds-sdk/…` | Pane: Datastar page and its SDK handlers |
| `/x/{example}/ds-raw/…` | Pane: the same Datastar page and its standard-library handlers |
| `/x/{example}/htmx/…` | Pane: htmx page and its handlers |
| `/lab/…` | Lab endpoints: wire and state streams, latency, reset, kill streams |
| `/static/…` | Embedded assets |
| `/ping` | Health check |

Every request a pane makes stays under its own prefix. That prefix is how the lab knows which pane
a request belongs to, so example code never has to say.

### Packages

```
cmd/app/                  main: options, config, route wiring
internal/lab/             index and comparison pages, example registry, lab session,
                          latency knob, reset, source viewer
internal/inspect/         wire-capture middleware, per-session store (an actor), streams
                          to the inspector panels
internal/sse/             a small standard-library SSE writer (event, data lines, id, retry,
                          flush), used by htmx and ds-raw handlers and the lab
internal/dsraw/           Datastar framing and signal reading, standard library only
internal/session/         the lab session, read from the request context
internal/domain/<name>/   synthetic data and behaviour: catalog, jobs, metrics, users,
                          sales, wizard, uploads, livelist, todos, firehose
internal/examples/<name>/
    ds/                   Datastar templ views, shared by ds-sdk and ds-raw
    dssdk/                Datastar handlers using datastar-go
    dsraw/                Datastar handlers using the standard library
    hx/                   htmx templ views and handlers
    notes.md              findings for this example
```

`dsraw` may use `internal/sse` for generic SSE framing, as any developer would write such a helper
once. Everything Datastar-specific in `dsraw` (event names, the `elements`/`selector`/`mode` data
lines, reading signals from the `datastar` query parameter or the JSON body, the
`Datastar-Request` header) is written in the example or in one small shared helper package,
`internal/dsraw`. The difference between the ds-sdk and ds-raw columns is then what the SDK buys.
Where an example's Datastar columns do no server-side Datastar work (no signals read, no events
sent), both share one handler with no SDK, in the example's `ds` package, as 8a and 8b do.

**Counting shared code (a design call).** A shared package is counted once, not per example. Each
column's source panel shows the example's own lines plus the shared packages it uses as a separate
figure: ds-raw shows "+ N shared" for `internal/dsraw` and `internal/sse`, htmx shows "+ N shared"
for `internal/sse`, and ds-sdk shows none (the SDK takes their place). The findings report both the
per-example figures and the shared totals.

The lab shell (index, comparison page, inspectors) is written in plain HTML and JavaScript with
native `EventSource`, using neither library, so the frame around the panes favours neither.

### The comparison page

```
Active Search (8a)            latency [0 | 50 | 200 | 500 ms]   [reset] [kill streams]
┌ Datastar + SDK ─┐ ┌ Datastar, raw ──┐ ┌ htmx 4 ─────────┐
│ (live iframe)   │ │ (live iframe)   │ │ (live iframe)   │
├ wire ───────────┤ ├ wire ───────────┤ ├ wire ───────────┤
│→ GET …?datastar=│ │→ same request   │ │→ GET …?q=jo     │
│← patch-elements │ │← same events    │ │← <tr>…</tr>     │
│ 3 req · 4.1 KB  │ │ 3 req · 4.1 KB  │ │ 3 req · 2.7 KB  │
├ state ──────────┤ ├ state ──────────┤ ├ state ──────────┤
│ server: {…}     │ │ server: {…}     │ │ server: {…}     │
│ client: signals │ │ client: signals │ │ client: form,URL│
├ source ─────────┤ ├ source ─────────┤ ├ source ─────────┤
│ view 41 · go 38 │ │ view 41 · go 77 │ │ view 36 · go 35 │
└─────────────────┘ └─────────────────┘ └─────────────────┘
notes ▸
```

- Panes are ordered ds-sdk, ds-raw, htmx. Each pane can be hidden, so two can share a narrow screen.
- Each pane is an iframe, so the libraries never share a page.
- **Wire panel:** one entry per request, newest first: method, path and query, the request headers
  each library adds (`Datastar-Request`, `HX-Request`, `HX-Target` and so on), the request body
  (signals JSON, form fields), status, response type and body. A `text/event-stream` response
  becomes one entry per event as the server flushes it, with its time. Running totals of requests
  and bytes, an open stream's bytes so far included, reset with the pane.
- **State panel:** the server's state for this example and session, pushed when it changes, and
  the client's state, in the same terms for both libraries: the URL, the values of the page's named
  controls and its disabled controls; with Datastar's signals, or the htmx elements whose request
  is in flight and any `hx-live` state the example keeps.
- **Source panel:** the example's own files for that column, tabbed (templ, Go, JavaScript), with
  non-blank, non-comment line counts. Shared domain code is named, not counted.
- **Notes:** the example's `notes.md`, rendered below the panes.

### How the inspector works

- **Lab session.** A cookie set by the lab shell identifies the browser. The panes inherit it.
  Handlers read the session from the request context through a small `session` package, as a real
  app reads its own session; that call is ordinary example code.
- **State scope (a design call).** Each column has its own server state: domain state is keyed by
  session within a store the lab builds once per example and column, and hands to that column's
  handlers through their constructors. A job started in the ds-sdk pane never appears in the htmx
  pane, so each column's wire and state panels tell only its own story. Reset clears all three
  columns' state for this session and example. Example 10 is the exception that proves the rule:
  each column has one list shared by every session and user of that column, a pane button opens
  the same column in a new window as another user (a user name in the URL), and the connected count
  counts that column's open streams. So its Reset restores each column's shared list to its
  starting items for everyone, whichever session asks (a design call: the list belongs to no
  session, and open panes show the reset list through their streams).
- **Wire capture.** Middleware on `/x/{example}/{impl}/` wraps the `ResponseWriter`: it records the
  request, tees the response to the store as it is written, keeps `http.Flusher` working, and for
  event streams splits the teed bytes into events. Bodies over `inspect.body_limit_bytes` are
  recorded truncated, with their full size. The store is an actor holding a bounded buffer per session and
  pane, publishing new entries to subscribers.
- **Server state.** Each domain store offers a snapshot for a session as JSON and notifies the lab
  when it changes; the lab streams snapshots to the state panel.
- **Client state.** The pane layout (lab code, outside the example's package) adds a small script
  that reports client state to the parent page with `postMessage`. For both libraries: the URL's
  path, query and hash, the values of named controls inside and outside forms, and the disabled
  controls. For Datastar, also the signals, read from a hidden element carrying
  `data-json-signals`; for htmx, also the elements that carry htmx's request class, and any
  `hx-live` state. The example's own source never contains this script.
- **One inspector stream per page (a design call).** The comparison page opens a single lab stream
  that carries every wire entry and state snapshot for its three panes, rather than one stream per
  panel, to spend as few of the browser's connections as possible (see the open question below).
- **Latency.** Middleware delays each example response by the session's setting before the handler
  runs. Event streams are delayed only at their start. Static assets and lab endpoints are never
  delayed.
- **Timing (a design call).** The wire panel shows server-side times for each entry: request
  received, first byte, each event, end. The latency knob is for feeling the difference, not for
  measuring it. Time from a user's action to the updated page is measured in the pane only where
  the number is the point: examples 8a and 8b (keystroke to results drawn), by lab code using each
  library's documented events, and 12 (frames shown and updates dropped). Example 12 counts frames
  shown with a `MutationObserver` and `requestAnimationFrame`, the same in every column, because
  Datastar documents no event after a patch (a design call). Updates sent are the events of the
  pane's update stream as the inspector recorded them, and updates dropped are sent minus shown.
- **Compression (a design call).** One lab-wide switch, off or gzip, on by default, applied by lab
  middleware to every column alike. gzip comes from the standard library and is flushed after each
  event, so streams stay live and keep their compression window across events. No column uses its
  own compression, the SDK's included, so none gets an advantage; the notes record what the SDK
  offers. Capture sits inside the compressor, so the wire panel shows readable bodies, and an outer
  counter records bytes after compression; the panel shows both sizes.
- **Reset and kill streams.** Reset clears this session's state for the example and reloads the
  panes. Kill streams closes every open event stream of the example's panes, to show how each
  library reconnects.

## The examples

Each row names what the example teaches; the domain data is made up. "Server" and "client" say
where its state is expected to live; the notes record where it actually ended up.

### Business-app patterns (Datastar first)

| # | Example | What it shows | Server state | Client state |
|---|---|---|---|---|
| 1 | Live dashboard | Five or six cards (made-up metrics, a sparkline) updating at different rates from one stream per page; behaviour when the stream drops and comes back | Metric values | None |
| 2 | Long job | Start a made-up job of N steps, watch progress and a log, cancel it, make it fail; reload mid-job and pick it up again. Streaming against polling | The job, owned by a runner actor | None |
| 3 | Admin table | About 500 made-up users: text filter, role filter, column sort, paging, click-to-edit row, row selection with a bulk action, delete with a confirm dialog; the URL reflects filter, sort and page so Back works | Users | Filter, sort, page, selection |
| 4 | Chart with view toggles | Made-up daily sales by channel over 60 days in Chart.js; Units/Dollars and per-series toggles that never touch the server; a date range that does | Sales figures | Measure, visible series |
| 5 | Busy buttons and form errors | A form whose submit takes one to three seconds and can fail validation: busy state on the pressed button, no double submit, errors beside fields, focus on the first error | Saved record | Pending state |
| 6 | Setup wizard | Four steps (account, preferences, a slow "test connection", review), Back and Next, validation per step, and what survives a reload | Drafts or the result | Drafts, perhaps |
| 7 | Upload, then process | Upload a generated CSV with progress, then process it as a long job (reusing example 2's runner) with row-level errors | Upload and job | Upload progress |

Notes on these:

- **2:** the htmx pane offers both polling (`hx-trigger` every second) and streaming (`hx-sse`),
  switchable, since both are idiomatic there. Datastar streams.
- **3:** the free Datastar core has no URL-syncing attribute (that is Pro). The Datastar pane does
  it the free way, in a `data-effect` expression or from the server, and the notes discuss it.
- **4:** this is the example most likely to show client-only state. htmx may use `hx-live` (an
  official htmx 4 extension) or plain JavaScript, whichever is more idiomatic once tried; Datastar
  uses signals and `data-effect`.
- **5:** Datastar has `data-indicator`; htmx 4 has its indicator and disable attributes and the
  official `hx-pending` extension. Use what each documents.
- **6:** each pane uses its library's natural place for drafts: signals across steps for Datastar,
  a server-side draft per session for htmx. The notes compare what a reload does to each.
- **7:** both libraries now send requests with `fetch`, which reports no upload progress. If that
  holds, each pane shows the smallest honest workaround and the notes say so. Datastar's file
  upload example encodes files into signals as base64; check whether a multipart form
  (`contentType: 'form'`) suits a large file better, and record the bytes on the wire either way.

### Capability probes

| # | Example | What it shows | Server state | Client state |
|---|---|---|---|---|
| 8a | Active search, on the server | Search a made-up product catalog of 1K, 10K or 100K records as the user types (debounced); results as HTML | Catalog | Query |
| 8b | Active search, in the browser | The same catalog downloaded once and searched in JavaScript, no request per keystroke | None after download | Catalog and query |
| 9 | Infinite scroll and lazy tabs | Rows that load as they scroll into view; tabs whose content loads on first open | Data | Which tab |
| 10 | Shared live list | A list several users edit at once, every change pushed to every open pane; a count of who is connected | The list, a broadcast hub | None |
| 11 | TodoMVC | The TodoMVC behaviour: add, toggle, edit on double-click, delete, filters, clear completed, toggle all, counts | Todos | Editing, filter |
| 12 | Fire hose | A table of 50 rows by 10 columns redrawn from the server at a chosen rate, 1 to 60 a second; frames shown, counted in the pane by lab code, against updates sent, counted from the wire capture | Table values | None |
| 13 | Outside JavaScript | Drag-and-drop reordering with SortableJS saved on the server, and a made-up web component (a star rating) whose events reach the server and whose attributes the server sets | Order, ratings | Drag in progress |

Notes on these:

- **8a and 8b share one catalog** (SKU, name, brand, category, price, stock), generated from the
  seed at three sizes, so the two can be compared at each size and at each latency setting.
- **8b's catalog** is served packed compactly (columnar, not an array of objects), compressed, from
  a URL that includes a hash of its contents and is cached for good. The pane shows the bytes
  downloaded, the time to load and decode, and the search time per keystroke. The search is a plain
  case-insensitive substring match over the joined fields, top 50 results with the match marked.
  If a keystroke over 100K records takes more than about 16 ms, the search moves to a Web Worker.
- **8b's rendering:** neither library renders a list from client data in its free core (Datastar's
  Rocket can, but is in beta; htmx 4's `hx-live` would build HTML from strings). So 8b uses one
  shared plain-JavaScript search and renderer, and each pane wires it in its library's way.
  Datastar keeps the query in a local signal (`$_q`), which a leading underscore keeps out of every
  request; the catalog is never a signal, since signals are sent with requests by default. The
  shared module is counted once and shown separately.
- **12** uses morphing in both: Datastar's default `outer` mode and htmx 4's `outerMorph` swap.

## Testing

- **Domain:** table-driven tests; `synctest` bubbles for the job runner, the metrics feed, the
  broadcast hub and the fire hose ticker, so timed behaviour runs in no real time.
- **Handlers:** `httptest` tests per implementation: the pane page renders, and each action returns
  the expected fragment or events. A small test helper parses SSE frames.
- **SDK against raw:** for each Datastar example, the ds-sdk and ds-raw handlers, given the same
  signals and state, must produce equivalent events (same event types, same patched elements and
  signals, ignoring formatting the SDK chooses). This keeps the ds-raw column honest. Where an
  example's Datastar columns do no server-side Datastar work, both share one handler with no SDK,
  as 8a and 8b do, and the test checks that both columns serve it alike.
- **Inspector:** the bytes the client receives equal the bytes recorded (within the body limit);
  events split correctly; flushing still works through the wrapper; a slow subscriber never blocks
  a response.
- **Browser smoke:** a script, run on demand, opens each comparison page in the local browser and
  fails on console errors. Builder's choice of tool.

## Build order

1. **Scaffold and lab.** Scaffold with `go-web-scaffold`; replace htmx 2 with htmx 4.0.2 in
   `build.sh`; add the Datastar, Chart.js and SortableJS refresh flags and `--certs`; pin the
   toolchain; serve over TLS; build the lab shell, the inspector, latency, compression, reset and
   the source viewer.
2. **Examples 1 and 2.** They prove streams end to end through the inspector, in all three panes.
3. **Examples 3 to 7.**
4. **Examples 8a and 8b.**
5. **Examples 9 to 13.**
6. **Findings:** `docs/findings.md`, a summary across examples: where state lived, code size per
   column, bytes and requests for the same interaction, what each library made easy or hard, and
   what the Go SDK added.

Each example is done when its three panes behave the same, its tests pass, and its `notes.md` is
written. Datastar is built first in examples 1–7.

## Left to the builder

- Visual design within the scaffold's design tokens, and how panes fit narrow screens.
- The made-up domains' exact fields, sizes and rates, within what the tables say.
- Whether the server-state panel is pushed on change or sampled, as long as it keeps up.
- Helper and file names, and how `internal/sse` and the `dsraw` helpers are cut.
- Which official htmx extensions an example uses beyond `hx-sse`, following four.htmx.org.
- The browser smoke-test tool.
- Small library facts this document could not confirm (attribute spellings, extension file names):
  check them against the official docs for the pinned versions, and record surprises in the notes.

## Transport: TLS with HTTP/2

Decided 2026-12-12. Over HTTP/1.1 a browser opens at most six connections to one host and port,
shared by every tab. Three panes' event streams, the inspector's stream and the panes' own requests
come close to that in examples 1 and 2, and pass it in example 10 with several users open; requests
would then wait in the browser's queue and look like a library's latency. Browsers speak HTTP/2
only over TLS, so the lab serves HTTPS only, and one connection carries every stream, as in
production. (Rejected: plain HTTP with a port per pane, which avoids certificates but makes the
panes cross-origin and measures HTTP/1.1.)

- **Certificates.** `./build.sh --certs` runs `mkcert` to write `certs/lab.pem` and
  `certs/lab-key.pem` for `localhost`, `127.0.0.1` and `::1`, after a preflight check that `mkcert`
  is installed. Each machine needs `mkcert` (Arch `extra`) and one `mkcert -install`, which trusts
  its local CA in the system store and the browser's. `certs/` is gitignored.
- **Fallback.** If the configured files are missing at startup, the lab makes a self-signed
  certificate in memory, logs a warning that names `./build.sh --certs`, and serves with it; the
  browser warns once.
- **Config.** `server.tls_cert` and `server.tls_key` (defaults `certs/lab.pem` and
  `certs/lab-key.pem`); `server.listen` defaults to `127.0.0.1:8443`.
- Go's `http.Server` negotiates HTTP/2 over TLS by itself. The wire panel shows each request's
  protocol, so an HTTP/1.1 fallback is visible.

## Follow-up outside this repository

The `go-web-scaffold` skill pins htmx 2.0.11 and calls a move to 4.x a migration. Once this lab has
shown what htmx 4 needs (renamed attributes, `hx-sse`, the extensions), update the skill to htmx 4.
