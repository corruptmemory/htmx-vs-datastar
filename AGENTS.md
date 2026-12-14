# Instructions for AI assistants

Read [README.md](README.md) first, then the design:
[docs/superpowers/specs/2026-12-12-htmx-vs-datastar-lab-design.md](docs/superpowers/specs/2026-12-12-htmx-vs-datastar-lab-design.md).
The design is the source of truth; check it before deciding an architectural question.

## This repository is public

- All data is synthetic, generated from a seed. Never bring code, names, data, screenshots or
  details from any employer, client or other project into this repository, in code, comments,
  docs or commit messages.
- Describe a pattern by what it does ("a dashboard whose cards update from a stream"), never by
  where it was seen.

## Fair comparison

- Each implementation is idiomatic for its library: follow the library's own docs and examples,
  prefer official patterns and official extensions, and do not handicap either side.
- When an implementation needs a workaround, keep it visible and record it in the example's
  `notes.md`.
- Before a byte difference is put down to a library, try the documented lighter alternatives in
  both columns, such as a shorter swap mechanism or an inherited attribute. Record each one not
  adopted in the example's `notes.md` with its measured cost.
- Configure each library as a developer would once the pattern needs it, following its docs. A
  default that fails the pattern is not something to keep for purity. Record each such setting,
  and the default behaviour it replaces, in the example's `notes.md`.
- In examples 1–7, build the Datastar implementation first; it leads, htmx follows.
- Datastar: the free core only, v1.0.5. No Pro attributes, actions or tools. Docs:
  https://data-star.dev/.
- htmx: 4.0.2. Its docs are at https://four.htmx.org/; htmx.org still documents 2.x, so do not
  take attribute names or behaviour from there.
- `ds-raw` handlers never import datastar-go: for SSE and Datastar work they use the standard
  library and the shared `internal/sse` and `internal/dsraw` helpers. `ds-sdk` handlers use
  datastar-go. Both serve the same `ds` views.
- Exception: where an example's Datastar columns do no server-side Datastar work (no signals read,
  no events sent), both may share one handler in the example's `ds` package that uses no SDK, as
  `serversearch` and `browsersearch` do.
- The libraries' own official examples and TodoMVC's spec and CSS may be adapted: name the source in
  the example's `notes.md` and list it with its license in `THIRD_PARTY_NOTICES.md`.
- Lab plumbing (inspector hooks, pane identity, latency) stays out of the example packages. The
  source the lab shows must be what a developer would write for that pattern.

## Building and testing

- Go conventions as in the `go-conventions` skill; the project starts from `go-web-scaffold`.
- Use `./build.sh` for every build, test and code generation. Never run `go build`, `go test`,
  `go generate` or `templ generate` directly.
- `go.mod` pins `toolchain go1.27.5`; do not lower it.
- Frontend libraries are vendored by `./build.sh --refresh-*` flags from pinned version constants.
  No npm, no node, no CDN at run time.
- Nothing calls an outside service at run time. The clock reaches domain code through an interface.
- Tests are table-driven; timed and concurrent code is tested in `testing/synctest` bubbles.

## Writing

- Doc comments on every package and exported declaration: documentation, not history.
- Markdown tables minimal: `| a | b |`, one space each side, no padding.

## Commands

- `./build.sh --refresh-vendor`: download the pinned htmx, Datastar, Chart.js, todomvc-app-css and modern-normalize files.
- `./build.sh --refresh-chartjs`: download the pinned Chart.js file, with its license.
- `./build.sh --refresh-todomvc`: download the pinned todomvc-app-css file, with its license.
- `./build.sh --certs`: make the local TLS certificate in `certs/` with mkcert.
- `./build.sh --generate`: run templ code generation.
- `./build.sh --build`: build `bin/app`.
- `./build.sh --test [ARGS]`: run `go test` with `ARGS` (default `./...`); it takes the rest of the line.
- `./build.sh --race`: run all tests with the race detector (needs a C toolchain).
- `./build.sh --smoke [--smoke-browser PATH]`: build, serve on 127.0.0.1:8444 and open every
  comparison page in a headless browser with playwright-cli; it fails when a page's console shows an
  error or a wire panel is still empty after 3 s. It needs playwright-cli, mkcert, jq, the
  certificate from `--certs` and a Chromium-family browser, `/usr/bin/brave-origin` unless
  `--smoke-browser` names another.
- `./build.sh --develop`: build once, then run air.
- `./build.sh --run [ARGS]`: run the app with `ARGS`; it takes the rest of the line.
