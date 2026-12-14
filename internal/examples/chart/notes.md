A line chart of made-up daily sales for four channels, Web, Store, Phone and Partner, drawn with
Chart.js over a range of days, the last 60 at first. Two toggles change the view and never touch the
server: the measure, units or dollars, and which channels are drawn. The page already holds both
measures of every channel. A new date range does ask the server, which answers with the figures of
that range, or, for a range it cannot show, with a message, while the chart keeps what it had. Each
column draws from a book of its own, 180 days made from the seed, which never changes, so Reset has
nothing to undo. Datastar keeps the toggles, the range, the figures and the range's message in
signals; its canvas redraws in a `data-effect` whenever a signal the drawing read changes, and a new
range patches the figures' signal or the message's. htmx keeps the toggles and the range in form
controls and the figures in a `<script type="application/json">`; its canvas redraws in an
`hx-live` expression, which htmx's `hx-live` extension runs again after any input, change or swap
in the page, and a new range swaps the script.

Both columns draw with one shared script, `internal/web/assets/static/examples/chart/sales-chart.js`.
Its `SalesChart.draw(canvas, series, measure, visible)` makes the chart on the first call and
replaces the chart's data on each later one.

## Configuration

**Both columns.** The date inputs carry no `min` or `max`, so every range goes to the server, which
checks it. A date that is not YYYY-MM-DD, a start after the end, or a day outside the book comes
back as a message in `<p id="range-error" role="alert">`, and the chart keeps its figures; a good
range empties the line. Each answer changes the line's text and keeps the element: a live region
has to be in the page before its text changes for a screen reader to announce the change. In the
browser a property set on `#range-error` stayed on it through every answer in all three panes
(Findings). Chart.js and `sales-chart.js` load as deferred scripts before the library's own script
tag.

**`sales-chart.js` gives Chart.js copies of the arrays.** Chart.js marks each data array it draws
with a `_chartjs` property and wraps the array's mutating methods. Handed Datastar's signals
directly, the chart drew once, and the effect's second run, during the page load, failed with
`TypeError: r[o] is not a function`, thrown in Datastar's signal proxy under Chart.js's
`LineController._destroy`. A Datastar signal object answers a read of a key it lacks by creating a
signal for that key (read from source, the proxy's `get` in the vendored `datastar.js`). Chart.js's
check for `_chartjs` created one, Chart.js then defined `_chartjs` as a plain object on the proxy's
target in its place, and the next read called that object. `draw` now passes `[...series.days]` and
`[...c[measure]]`, so Chart.js never holds the caller's arrays. The change is in the shared script
and both columns carry it; htmx parses fresh arrays from the JSON on every draw and would not need
it. With it the console stayed clean and `#lab-signals` held no key beyond the figures'.

**Datastar.** No setting replaces a default.

- Signals: `_measure` (`"units"` or `"dollars"`), `_show` (`web`, `store`, `phone` and `partner`,
  all `true`), `from` and `to` (YYYY-MM-DD), and `_series`, the figures. `<main>` declares them in
  `data-signals`, from `ds/signals.go`. `_error`, why the range asked for has no figures, is not
  declared: "If a signal is used without having been created, it will be created automatically and
  its value set to an empty string"
  ([reactive signals](https://data-star.dev/guide/reactive_signals), "data-signals"), and the
  line's `data-text` reads it as the page loads.
- The canvas: `data-effect="SalesChart.draw(el, $_series, $_measure, $_show)"`. The effect reads
  `_series`, `_measure` and, inside `draw`, each key of `_show`, so it runs again when one of those
  changes and not when `from` or `to` does.
- The measure radios carry `data-bind:_measure`; Datastar names a radio without a name after its
  signal. Each channel checkbox carries `data-bind="_show.<channel>"`. Neither sends a request.
- The range form: `data-on:submit="@get('…/series')"`, with `data-bind:from` and `data-bind:to` on
  the date inputs. Datastar prevents the form's own submit.
- The line: `<p id="range-error" role="alert" data-text="$_error">`. `data-text` sets the
  element's text from the signal, so an answer changes the text and never the element.
- `_series`, `_error`, `_measure` and `_show` start with an underscore, so `@get` leaves them out:
  requests carry "all existing signals, except those beginning with an underscore"
  ([actions](https://data-star.dev/reference/actions); read from source, the `filterSignals`
  default `exclude: /(^|\.)_/` in the vendored `datastar.js`). The figures and the message travel
  only from the server, and the toggles, which the server never reads, stay in the browser: each
  request carries `from` and `to` alone, as htmx's form does. As ordinary signals the toggles would
  travel with every request (Lighter alternatives).
- `GET /series` answers 200 `application/json`, which Datastar patches into the signals, as it does
  a `datastar-patch-signals` event ([actions reference](https://data-star.dev/reference/actions),
  "Response Handling"; read from source, `datastar.js:9`). A good range answers
  `{"_error":"","_series":…}`, the figures and an empty line; a range error answers
  `{"_error":"…"}` alone, the reason, escaped by `encoding/json`, and the figures stay. Each answer
  is one body of one kind of patch, signals, with no `datastar-*` header, in place of a stream of
  two events for a good range and a `text/html` answer for a range error (Lighter alternatives).
  datastar-go v1.2.2 writes event streams only, so ds-sdk writes this answer with `encoding/json`,
  as ds-raw does; it reads the signals with the SDK's `ReadSignals`.
- `requestCancellation` stays `'auto'`: a new `@get` with the same method and URL, from any element,
  cancels one still in flight.

**htmx.** One extension and three settings that replace defaults.

- The `hx-live` extension, vendored from htmx 4.0.2 (`HTMX_EXTS` in `build.sh`,
  `./build.sh --refresh-htmx`). The canvas carries
  `hx-live="SalesChart.draw(this, JSON.parse(q('#series').textContent), q('[name=measure]:checked').value, Object.fromEntries(q('[name=show]').map(c => [c.value, c.checked])))"`.
  The extension's docs describe a bare `hx-live` attribute as "an escape hatch … for multi-step
  logic and side effects" ([hx-live](https://four.htmx.org/extensions/hx-live)), and drawing a chart
  is a side effect. hx-live runs every expression again after any change to the DOM, any `input`
  event (debounced 100 ms) or `change` event from a control, and the end of each swap (read from
  source, `htmx.org@4.0.2 dist/ext/hx-live.js:25-33`, `:836`), so the expression lists nothing it
  depends on.
- The figures: `<script id="series" type="application/json">`, written by templ's
  `templ.JSONScript`.
- The range form: `hx-get="…/series" hx-target="#series" hx-swap="outerHTML"`. A GET from a form
  sends the form's own fields, `from` and `to`; the toggles sit outside it and are not sent. A good
  range answers 200 with the new script and `<p id="range-error" role="alert"
  hx-swap-oob="innerHTML"></p>`, which empties the line out of band.
- `hx-swap-oob="innerHTML"` on that line, in place of `true`, which means `outerHTML`
  (`htmx.org@4.0.2 dist/htmx.js:1096`): only the line's content is swapped, so it stays the element.
  With `true`, measured, a property set on the line was gone after each good range (Lighter
  alternatives).
- `hx-status:422="target:#range-error swap:innerHTML"` on the form. htmx 4.0.2 swaps every response
  except 204 and 304 (`config.noSwap`, `htmx.org@4.0.2 dist/htmx.js:203`), error statuses included,
  into the element's own target, so without this attribute a 422 would replace `#series` with the
  reason. `hx-status:422` points the 422 at `#range-error`
  (`htmx.org@4.0.2 dist/htmx.js:2272-2290`), and the 422's body is the reason alone, as text, which
  goes inside the line in place of its content.
- `hx-sync="this:replace"` on the form, in place of the default, `queue first`
  (`htmx.org@4.0.2 dist/htmx.js:690`). At 500 ms of latency, with three ranges applied 150 ms apart,
  the default sent the first, queued the second and dropped the third (`:110-113`). It then
  discarded the second's answer: htmx resolves a request's target when the request is made (`:418`)
  and does not swap into a target that has left the page (`:613`), and the first answer had replaced
  that `#series`. The chart ended on the first range while the inputs showed the third. With
  `replace` the first two were aborted, the server logging each with status 000 after about 150 ms,
  inside the lab's latency wait, and the chart and the inputs ended on the third, as in both
  Datastar columns.

No code was copied from either library's examples; the patterns followed are named above.

## Findings

Observed in the lab in headless Brave over HTTP/2, at 0 ms of latency unless stated. Statements read
from source rather than seen say so and cite the file and line, in htmx 4.0.2's `dist/` files. KB
means 1,024 B. The book's 180 days end on the day the server starts, and a weekend lowers a day's
figures, so the figures of a range, and the bytes that carry them, differ by a few from one day to
the next. The sequence and its table below come from one day's run; each alternative was measured
against the columns as built on its own day.

**A closed store.** The book never changes, so a closed one answers as an open one in every column
and has no 503 to show; on any non-200 answer Datastar patches nothing (read from source,
`library/src/plugins/actions/fetch.ts:594-607`), while htmx 4 swaps the text body into the target,
since `noSwap` is only 204 and 304 (`htmx.org@4.0.2 dist/htmx.js:203`, `:2272-2285`).

### The sequence

In each pane: switch to Dollars and hide Phone; apply 2026-11-01 to 2026-11-30; then apply
2026-11-30 to 2026-11-01. In all three panes, with gzip on and off:

- the toggles redrew the chart, Web's first point going from 126 units to 5,027 dollars and Phone's
  line hidden, and the wire panel showed no request;
- the 30-day range drew 2026-11-01 to 2026-11-30, still in dollars and without Phone (Web's first
  point 7,048), with one request and an empty error line;
- the reversed range showed "The start date is after the end date." with one request, and the chart
  kept its 30 days, in dollars, without Phone;
- an emptied start date, applied, showed "Enter dates as YYYY-MM-DD." and kept the chart;
- a property set on `#range-error` before the sequence was still on it after every answer, the
  30-day range, the reversed range, the 30-day range again and the emptied start date, and focus
  stayed on Apply.

The console stayed empty in both Datastar panes. In the htmx pane each range error logged the
browser's own "Failed to load resource: the server responded with a status of 422", and nothing
else.

### Where the state lived

- **Server, every column:** the book. The state panel showed its 180 days, first and last day,
  channels and totals, the same in all three, and never changed.
- **Browser, ds-sdk and ds-raw:** the signals. After the toggles the client panel showed
  `"_measure": "dollars"`, `"_show": {"partner": true, "phone": false, "store": true, "web": true}`,
  `from`, `to`, `_series` holding every figure of the range, both measures of all four channels,
  and `"_error": ""`, created when the line first read it; after a range error `_error` held the
  reason. Each `@get` carried `from` and `to` alone: 74 characters of query
  (`datastar={"from":"2026-11-01","to":"2026-11-30"}`, encoded).
- **Browser, htmx:** the form controls and the `#series` script. The client panel showed `from`,
  `to`, `measure = dollars`, `show = web`, `show = store` and `show = partner`: an unticked box sends
  nothing, so a hidden channel is a missing `show`. The figures sit in the script element, which the
  client panel does not list. Each GET carried `from` and `to`: 29 characters of query.

### Requests and bytes for the sequence

Bytes per answer, gzip off / gzip on, as the wire panel counts them (response bodies), from one run
in headless Brave at 0 ms of latency:

| step | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page (`GET /`) | 5,661 / 2,108 | 5,661 / 2,108 | 5,086 / 2,128 |
| Dollars, hide Phone | no request | no request | no request |
| 30-day range | 1,578 / 673 | 1,578 / 673 | 1,669 / 767 |
| reversed range | 50 / 75 | 50 / 75 | 37 / 62 |
| 3 requests | 7,289 / 2,856 | 7,289 / 2,856 | 6,792 / 2,957 |
| the queries | 148 | 148 | 58 |
| all of it | 7,437 / 3,004 | 7,437 / 3,004 | 6,850 / 3,015 |

- Datastar answered `/series` with status 200 and `application/json`: a good range
  `{"_error":"","_series":…}`, 1,578 B, against htmx's script and out-of-band line, 1,669 B
  (673 B against 767 B with gzip); a range error the reason in `_error`, 50 B, and 39 B for an
  emptied start date.
- htmx answered with `text/html`: the script and the out-of-band line with 200, the reason alone
  with 422, 37 B, and 26 B for an emptied start date.
- A range error's body is 13 B longer in Datastar, the reason inside `{"_error":"…"}`. Neither
  column's answer carries a header of its library's: htmx names the target and swap once, in the
  page, `hx-status:422="target:#range-error swap:innerHTML"`, 51 B of the page's 5,086 B, and
  Datastar names the line's signal once, `data-text="$_error"`, compressed with the rest of the
  page when gzip is on.
- The connection is HTTP/2, whose HPACK compression sends a header in full the first time on a
  connection and after that as an index into a table, 1 B a header here. Measured with the
  DevTools protocol (the HEADERS frame, `Network.responseReceived`'s `encodedDataLength`), in a
  fresh browser context for each pane, applying the reversed range twice, the 30-day range twice
  and the reversed range again, gzip off and on, in three runs, the third reading each answer's
  `Date` and `content-length` beside it. Gzip off / gzip on:
  - the first range error: 51 / 53 B in each Datastar column against 42 / 44 B for htmx's first
    422. In each run one first answer read less, 19 B (htmx), 30 B (ds-sdk) and 30 B (ds-raw),
    left out here;
  - an answer whose status, type and length the connection had carried, in the same second as
    the answer before it: 13 / 15 B in every column;
  - the first good range, whose length was new: 17 / 19 B in every column;
  - an answer in a new second, with a new `Date`: 23 B more than the same answer in the same
    second, in every column.

  The three panes share one connection, so in the lab the second Datastar pane reuses the
  entries the first one added.

### The first page

Both columns embed the default range's figures, 60 days, in the first page.

- Datastar holds them in `data-signals`: 3,783 B, the signals' 3,063 B of JSON with each of its 180
  quotes written `&#34;` by templ, 720 B more.
- htmx holds them in the `#series` script: 2,986 B, whose 2,933 B of JSON needs no escaping inside a
  script element.
- Around them, htmx's page carries more: its canvas tag is 204 B against Datastar's 119 B, its
  controls carry names and values, and its date inputs their values.
- With gzip the escaping costs nothing that shows: 2,108 B for Datastar against 2,128 B for htmx.
- Static files, which the wire panel does not count: Chart.js 222,343 B and `sales-chart.js` in both;
  `datastar.js` 35,673 B; `htmx.min.js` 37,477 B and `hx-live.min.js` 14,932 B.

### Redraws per action

Counted by wrapping `SalesChart.draw` in each pane, after each action settled:

| action | ds-sdk, ds-raw | htmx |
|---|---|---|
| hide a channel | 1 | 2 |
| change a date input | 0 | 2 |
| set both dates and apply a good range | 1 | 4 |
| empty the start date and apply | 0 | 4 |
| 3 s idle | 0 | 0 |

The Datastar columns, counted again once the range's message became the signal `_error`, gave the
same counts: the drawing does not read `_error`. Datastar runs the effect only when a signal the
drawing read changes. hx-live runs the expression
after each `input` event and again after each `change`, and after the swap. Chart.js's own changes
to the canvas did not set hx-live off again: no redraw while idle. hx-live logs a warning when its
expressions take more than 16 ms (`htmx.org@4.0.2 dist/ext/hx-live.js:58-61`); none appeared.

### Lighter alternatives, measured: one adopted, the others not

"Lighter" counts the page, the queries and the answers of the sequence; when gzip off and on
disagree, gzip on decides.

- **Datastar, adopted: the line bound to a signal, every answer JSON.** `#range-error` carries
  `data-text="$_error"`; a good range answers `{"_error":"","_series":…}` and a range error
  `{"_error":"…"}`, both `application/json`, where the columns answered a good range with a stream
  of two events, the figures and an emptied line, and a range error with the reason alone as
  `text/html`, with `datastar-selector: #range-error` and `datastar-mode: inner`. Measured against
  that build on the same day, gzip off and on: the page grew by 20 B, `data-text="$_error"`,
  5,661 B against 5,641 B (2,108 B against 2,098 B with gzip); the 30-day range was 1,578 B
  (673 B) against 1,699 B in ds-sdk and 1,697 B in ds-raw (811 B and 809 B); the reversed range
  50 B (75 B) against 37 B (62 B), and an emptied start date 39 B (64 B) against 26 B (51 B). The
  3 requests came to 7,289 B in both columns against 7,377 B and 7,375 B, and to 2,856 B against
  2,971 B and 2,969 B with gzip; with the 148 B of queries, unchanged, 88 B and 86 B less gzip
  off, 115 B and 113 B less gzip on. Every check of the sequence came out the same, the line
  keeping its element and focus staying on Apply, and the Datastar consoles stayed empty; the
  client panel gained `_error`, and the chart redrew as often as before (Redraws per action).
  ds-raw's handler is 15 lines shorter and ds-sdk's 3, and neither starts a stream. A
  connection's first range error carries 51 B of headers with gzip off and a later one 13 B
  (Requests and bytes); the same measurement on an earlier day, with the two headers, gave 80 B
  and 15 B.
- **Datastar, not adopted: `_error` declared,** `"_error":""` in `<main>`'s `data-signals`, as the
  other signals are. Built and measured on the same day as the adopted form, in both columns: the
  page was 28 B larger, 5,689 B (2,119 B with gzip in ds-sdk, 2,118 B in ds-raw) against 5,661 B
  (2,108 B), and every answer the same size; every check came out the same, and the client panel
  listed `_error` before `_series` instead of after it. Not adopted: it is heavier with gzip on,
  and the guide documents the signal's creation on first use (Configuration).
- **htmx, plain JavaScript listeners in place of `hx-live`.** An inline script after the chart
  defined `redraw()`, holding the same call, and ran it on `DOMContentLoaded`, on `change` from the
  toggles' container and on `htmx:after:swap`; the canvas took `id="chart"`, and the page loaded no
  extension. The sequence gave the same results. The page was 5,365 B, 2,234 B with gzip, against
  5,061 B and 2,102 B for the `hx-live` page on the same build, before `hx-sync` was added: 304 B
  more, 132 B with gzip, and no 14,932 B extension to fetch. It redrew once a toggle, never for a
  date edit, and once for each range answer, good or bad. Not adopted: `hx-live` works, and reads as
  idiomatic: one attribute holding the same call as Datastar's `data-effect`, and the official
  extension for what neither HTML nor CSS can do, by its docs' mental model. The listeners name the
  events that redraw, so a new control that changes the view needs a listener of its own; the
  `hx-live` expression names none.
- **Datastar, the toggles as ordinary signals,** `measure` and `show`, the way both columns were
  built before. Every `@get` carried them with `from` and `to`, 210 characters of query against 74,
  though the server reads only the dates. Measured before the line was bound to a signal: the page
  was 10 B smaller, 5,631 B against 5,641 B, and 2 B larger with gzip, 2,100 B against 2,098 B, the
  answers were the same bytes, and the 3 requests came to 7,367 B (2,973 B) in ds-sdk and 7,365 B
  (2,971 B) in ds-raw against 7,377 B (2,971 B) and 7,375 B (2,969 B). The sequence gave
  the same results. Not adopted: the toggles never touch the server, and an underscore is how
  Datastar keeps a signal out of requests, for 10 B of names on the page.
- **Datastar, `filterSignals` on `@get`,** with the toggles as ordinary signals.
  `@get('…/series', {filterSignals: {include: /^(from|to)$/}})` left out `measure` and `show`: 74
  characters of query, as now. The page grew by 43 B, 36 B with gzip, and the answers were the same
  bytes (measured on an earlier day's book). Not adopted: the underscore keeps the toggles out of
  every request the same way, with no option on the action and 33 B less on the page.
- **Datastar's escaped signals.** The 720 B of `&#34;` come from writing JSON in an HTML attribute,
  not from Datastar's protocol, and gzip takes them back. Not chased.
- **Datastar, an event stream for a range error,** the way both columns answered before the line
  was answered as HTML, measured then: one `datastar-patch-elements` event holding `#range-error`.
  The reversed range was 123 B in ds-sdk and 122 B in ds-raw (158 B and 157 B with gzip) against
  74 B (99 B) for the line as HTML, the next alternative. Either way the line showed the message
  and kept its element (a property set on it before the sequence was still on it), the chart kept
  its 30 days, and focus stayed on Apply; the event's framing, 49 B in ds-sdk and 48 B in ds-raw,
  was all of the difference. Not adopted: an answer of one body needs no stream; the JSON answer,
  adopted, is one body too.
- **Datastar, the line as the answer,** the way both columns answered before the reason alone
  with two headers: `text/html` holding `<p id="range-error" role="alert">` with the reason, no
  headers, which Datastar morphs into the element with its id in the default mode. Every figure
  here was taken on an earlier day's book, against the reason alone with the two headers, the
  column's answer then: the reversed range was 74 B (99 B with gzip) in both Datastar columns
  against 37 B (62 B), an emptied start date 63 B (88 B) against 26 B (51 B), and the 3 requests
  7,403 B (2,997 B) in ds-sdk and 7,401 B (2,995 B) in ds-raw against 7,366 B (2,960 B) and
  7,364 B (2,958 B). Its later headers were 13 B with gzip off and 15 B with gzip on, 2 B fewer
  than with the two headers. The morph kept the line's element, its role and the messages, and
  focus stayed on Apply. Not adopted: it was heavier than the reason alone with two headers, which
  the JSON answer, adopted, is lighter than in turn.
- **htmx, the line swapped whole,** the way the column answered before:
  `hx-status:422="target:#range-error swap:outerHTML"` with the whole `<p id="range-error"
  role="alert">` as the 422's body, and `hx-swap-oob="true"` on the emptied line. The reversed
  range was 74 B (99 B with gzip) against 37 B (62 B), the 30-day range 1,665 B (755 B) against
  1,670 B (765 B), and the 3 requests 6,823 B (2,970 B) against 6,791 B (2,945 B). The line showed
  the same messages, the chart kept its 30 days and focus stayed on Apply, but a property set on
  the line was gone after every answer: each put in a new element. Not adopted: the line must stay
  the element a screen reader watches, as the live regions of examples 5 to 7 do.

### Line counts

From the source panel. Every column also uses `internal/domain/sales`, which the panel names without
counting.

- **ds-sdk:** 122 lines (`ds/signals.go` 35, `ds/views.templ` 33, `dssdk/handlers.go` 54) + 29
  shared (`sales-chart.js`).
- **ds-raw:** 122 lines (`ds/signals.go` 35, `ds/views.templ` 33, `dsraw/handlers.go` 54) + 225
  shared (`internal/dsraw` 85, `internal/sse` 111, `sales-chart.js` 29). Of the shared lines it
  uses 49: `ReadSignals`, 20 of `internal/dsraw`, and `sales-chart.js`; nothing of `internal/sse`.
- **htmx:** 101 lines (`hx/handlers.go` 38, `hx/views.templ` 63) + 29 shared (`sales-chart.js`).
- `ds/signals.go` is Datastar's signal model, the page's signals and the answers' patches; htmx
  gets the same from form fields and a script element.

### The SDK against the standard library

- `TestSDKAndRawEmitSameEvents` runs a good range and each kind of range error in both columns and
  finds the same status, Content-Type and body for every answer, each `application/json` with no
  `datastar-selector` or `datastar-mode` header; the pages differ only in the column's name.
- The two handlers are the same length and differ in one call: ds-sdk reads the signals with
  `datastar.ReadSignals`, ds-raw with `internal/dsraw`'s. Neither starts an event stream, all that
  datastar-go v1.2.2 writes: every answer here is one JSON body. A failed write of the answer is
  logged, unless the client has gone (`TestWriteFailureLogged` in each column).
- Both read the signals from the GET's `datastar` parameter and answer a malformed one with 400.

### What was awkward

- **Chart.js and Datastar's signals.** The error came from inside Datastar's bundle, under Chart.js's
  stack, on the effect's second run, and finding its cause took reading both libraries. The fix is
  two copies in the shared script (Configuration).
- **htmx's default `hx-sync` lost ranges.** Applied quickly at 500 ms of latency, the chart stopped
  at the first of three ranges while the inputs showed the last; `hx-sync="this:replace"` fixes it
  (Configuration). Datastar's default cancellation needed nothing.
- **hx-live redraws more than the change needs:** 2 to 4 times an action against Datastar's 0 or 1,
  each time parsing the figures again. At 60 days no slow-expression warning appeared.
- **A range error answers 422 in htmx,** which the browser logs in the console; Datastar answers 200.
- Workarounds kept: the array copies in `sales-chart.js`, which both columns carry, and htmx's
  `hx-sync="this:replace"`.
