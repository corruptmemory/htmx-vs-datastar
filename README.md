# htmx vs Datastar

A lab for learning how [Datastar](https://data-star.dev/) and [htmx 4](https://four.htmx.org/)
work, by building the same UI patterns in each on one Go server and watching them side by side.

Both libraries move HTML rendering to the server, and both say most state belongs there. They
differ in what the browser keeps, what it sends, and how the server's answer lands in the page.
The lab makes those differences visible.

## What it is

One Go binary that serves an index of examples. Each example has a comparison page with three
live implementations of the same behaviour:

| Column | Library | Server code |
|---|---|---|
| ds-sdk | Datastar | Go handlers using the official Go SDK, [datastar-go](https://github.com/starfederation/datastar-go) |
| ds-raw | Datastar | The same page, with handlers written on the standard library alone |
| htmx | htmx 4 | Go handlers on the standard library |

The two Datastar columns show what the Go SDK adds. Under each column the lab shows:

- **wire:** every request and response, with each server-sent event as its own entry;
- **state:** what the server holds for the example, and what the browser holds (Datastar's
  signals, or the htmx page's forms and URL);
- **source:** the code behind that column, with line counts.

A latency knob adds 0 to 500 ms to every server reply, so you can feel what a round trip costs.

## The examples

Business-app patterns, built in Datastar first:

1. Live dashboard: cards updated from one server stream
2. Long job: progress, cancel, failure; streaming and polling
3. Admin table: filter, sort, paging, inline edit, bulk actions
4. Chart with view toggles that never touch the server
5. Busy buttons and form errors
6. Setup wizard: where half-finished answers live
7. Upload, then process

Capability probes:

- 8a. Active search on the server
- 8b. Active search in the browser: the catalog downloaded once and searched in JavaScript
- 9. Infinite scroll and lazy tabs
- 10. A shared list, live across users
- 11. TodoMVC
- 12. Fire hose: a table redrawn up to 60 times a second
- 13. Outside JavaScript: drag-and-drop and a web component

All data is synthetic and generated from a seed. Nothing calls an outside service.

## Versions

| Piece | Version |
|---|---|
| htmx | 4.0.2 (docs: [four.htmx.org](https://four.htmx.org/); htmx.org still documents 2.x) |
| Datastar | v1.0.5, the free MIT-licensed core only, no Pro features |
| datastar-go | v1.2.2 |
| todomvc-app-css | 2.4.3, CC-BY-4.0 |
| Go | 1.27.5 |

Frontend libraries are vendored into the binary; there is no npm or node.

The lab serves HTTPS only, so the browser uses HTTP/2 and every pane's event stream shares one
connection. Over HTTP/1.1 the browser's limit of six connections per host would stall requests and
blame the libraries for it.

## Setup

Once per machine, install [mkcert](https://github.com/FiloSottile/mkcert) and trust its local
certificate authority (restart the browser afterwards):

```sh
mkcert -install
```

## Running

```sh
./build.sh --refresh-vendor --certs --develop
```

Then open <https://127.0.0.1:8443/>. `./build.sh --help` lists the other steps; `./build.sh --smoke`
opens every comparison page in a headless browser and fails on a console error or an empty wire
panel. It needs [playwright-cli](https://github.com/microsoft/playwright-cli), mkcert, jq and a
Chromium-family browser: `/usr/bin/brave-origin` by default, another with
`--smoke-browser PATH`.

## Status

Examples 1 to 8b are built, each with its findings in its `notes.md`; examples 9 to 13 are
planned. The design is in
[docs/superpowers/specs/2026-12-12-htmx-vs-datastar-lab-design.md](docs/superpowers/specs/2026-12-12-htmx-vs-datastar-lab-design.md).

## License

[MIT](LICENSE). Vendored libraries keep their own licenses, which sit beside them.
