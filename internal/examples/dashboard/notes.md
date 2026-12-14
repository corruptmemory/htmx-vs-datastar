Six cards of made-up metrics, one with a sparkline, each updated at its own rate by a seeded
feed on the server. Each page opens one event stream when it loads, and the server sends a card
whenever that card changes. Datastar opens it with `data-init="@get(…)"` and morphs each
`datastar-patch-elements` event into the card with the same id; htmx opens it with
`hx-sse:connect`, and each message is a card marked `hx-swap-oob="outerMorph"`, which htmx morphs
into the card with the same id. Kill streams drops every stream at once, as a lost connection
would, which shows how each library notices and reconnects, and what the cards show until it
does.

## Configuration

Each stream begins with one event holding every card's current state, sent right after the server
subscribes to the feed, so that a page which has just reconnected shows current values at once
instead of stale ones until each card's next update (up to 3 s for the slowest).

The Datastar page opens its stream with
`@get('…/stream', {retry: 'always', retryMaxCount: Infinity, retryMaxWait: 5000})`. Datastar's own
live-update example, [DBmon](https://data-star.dev/examples/dbmon), passes no options and relies
on the defaults; these are what a developer adds once the defaults show their behaviour on a page
that stays open. Each replaces a default that fails this pattern (Datastar 1.0.5,
`library/src/plugins/actions/fetch.ts`; timings measured in the lab with Kill streams):

- `retryMaxCount: Infinity` (default 10). The retry count belongs to the `@get` call, which here
  lasts as long as the page, and a successful reconnect never resets it. With the default, the
  11th drop in the page's life ends the stream for good: Datastar dispatches `retries-failed`,
  throws an uncaught `FetchFailed` into the console, and the cards stop updating with nothing on
  the page to say so.
- `retryMaxWait: 5000` (default 30000). The wait doubles from `retryInterval` (1 s) with every
  retry and returns to 1 s only after a stream that ends cleanly, never after a reconnect that
  follows a drop. With the default, successive drops waited 1, 2, 4, 8, 16 s, then 30 s for every
  drop after that, though the server was back at once. Capped, the waits are 1, 2, 4, then 5 s,
  and attempts are still spaced out during a real outage.
- `retry: 'always'` (default `'auto'`, which retries network errors only). Under `'auto'` a
  stream that the server ends cleanly, as a restart or a proxy's time limit may, is not reopened:
  the cards keep their last values and stop. `'always'` reopens it after `retryInterval`. It also
  retries a 4xx or 5xx answer, such as a failed stream setup; with no retry limit, a page whose
  stream is gone for good keeps asking every 5 s.

`openWhenHidden` keeps its default, `false` for `@get`: a hidden page closes its stream and
reopens it as soon as it is shown, without spending a retry. Read from source: on hide the
visibility handler aborts the request, and on show it calls the same rebuild that a retry's timer
calls, while only the retry path counts a retry (`fetch.ts:498-512`, `:537-549`). Each stream
begins with every card's current state, so nothing is lost while hidden: on show every card is
current as soon as the stream reopens. The reference calls `openWhenHidden: true` "useful for
dashboards" at a cost in battery and connections, and Datastar's
[progress bar](https://data-star.dev/examples/progress_bar) example sets it so that a running
job's progress keeps arriving; this dashboard needs nothing from the stream while no one is
looking. htmx closes and reopens the same way by default (`sse.pauseOnBackground`).

Every Datastar answer here is that stream: `GET /stream` lasts as long as the page, and there is
no one-shot request. A plain `text/html` or `application/json` answer, which Datastar also patches
(the long job's notes, Configuration), ends with its body, so it has no place here, and the
two Datastar columns answer with `text/event-stream` only.

The htmx page needs no settings for this pattern. `hx-sse:connect` reconnects without limit,
after a clean end as well as a drop, waiting 500 ms ±30% once it notices the drop and doubling
only across failed attempts, so every drop reconnected in about half a second. Its 60 s cap
(`sse.reconnectMaxDelay`) is reached only after about a minute of failed attempts, an outage this
example does not stage.

## Findings

Observed in the lab in headless Brave over HTTP/2, with latency at 0 ms. Statements read from
source rather than seen say so and cite the file and line. KB means 1,024 B.

**A closed store.** The feed has no action to refuse: after it is closed, `/stream` sends its first
message and ends in every column. A 503 would patch nothing in Datastar (read from source,
`library/src/plugins/actions/fetch.ts:594-607`), and htmx 4 would swap its text body into the
target, since `noSwap` is only 204 and 304 (`htmx.org@4.0.2 dist/htmx.js:203`, `:2272-2285`).

### Where the state lived

- **Server, every column:** a seeded feed of its own. The state panel showed the six cards (id,
  title, unit, value, time of the last update), and for the throughput card a history of 30
  readings for its sparkline. The three columns showed the same values, since their feeds share a
  seed and start together.
- **Browser, ds-sdk and ds-raw:** no signals; the client panel showed the URL
  (`/x/dashboard/ds-sdk/`, `/x/dashboard/ds-raw/`), `signals {}` and no control values. The cards
  exist only as the page's elements.
- **Browser, htmx:** the URL `/x/dashboard/htmx/` and no control values. No element carried htmx's
  request class while the stream was open: for `hx-sse:connect` the request's lifecycle, which
  shows indicators, ends "when SSE takes over (after headers arrive)"
  ([SSE extension](https://four.htmx.org/extensions/hx-sse/), `sse.releaseOn`; read from source,
  `dist/ext/hx-sse.js:20`, `:131`).

### Requests and bytes in 10 seconds

The panes were reloaded with Reset and left streaming for 10 s, then closed: the streams never end
on their own, so each column was measured over the same 10 s. Each column made 2 requests:
`GET /` and one `GET /stream`.

- **gzip off, 59 events in each stream:**
  - ds-sdk: page 2,735 B; stream 23,652 B.
  - ds-raw: page 2,735 B; stream 23,593 B.
  - htmx: page 2,636 B; stream 22,833 B.
- **gzip on, 54 events in each stream, bytes sent (and before compression):**
  - ds-sdk: page 987 B (2,733); stream 2,723 B (21,777).
  - ds-raw: page 987 B (2,733); stream 2,720 B (21,723).
  - htmx: page 897 B (2,634); stream 2,702 B (21,038).

The wire panel's totals read "2 req · 25.8 KB", "25.7 KB" and "24.9 KB" with gzip off, and
"2 req · 3.6 KB (23.9 KB raw)", "3.6 KB (23.9 KB raw)" and "3.5 KB (23.1 KB raw)" with gzip on.

Each Datastar page carries 57 B of lab plumbing that the htmx page does not: the hidden
`<pre id="lab-signals" data-json-signals hidden></pre>` (53 B) from which the client panel reads
the signals, and a `pane.js` tag 4 B longer (`data-library="datastar"` against `"htmx"`), both
from `internal/lab/layouts.templ:15-16`. Without them the Datastar page is 2,678 B, 42 B more than
htmx's.

### What the wire panel counts

Read from source: the inspector counts each response body twice, as the handler wrote it and as it
left the server after gzip (`internal/inspect/capture.go:158-171`, `:291`, `:385-386`;
`entry.go:97-104`). The totals and each end-of-stream row show the compressed size first, then the
size before compression in parentheses when the two differ
(`internal/web/assets/static/lab/compare.js:29-44`); with gzip off they show one number. Headers,
HTTP/2 framing and TLS are not counted. An open stream counts with the bytes it has sent so far,
which each newer entry of the stream replaces (`compare.js:50-88`). In one run, read every second
after Reset, the totals grew from "2 req · 6.8 KB" at 1 s to "15.2 KB" at 5 s in ds-sdk and from
6.7 KB to 14.8 KB in htmx. In three more runs, 5 s after Reset, they read 13.3 KB to 15.5 KB in
ds-sdk, 13.2 KB to 15.5 KB in ds-raw and 12.9 KB to 15.0 KB in htmx, with 28 to 34 rows in each
list. Event rows show no size; the sizes per event below come from the running byte counts each
wire entry carries.

### Bytes per event

Every column sends the same card markup, about 234 B to 743 B per card (the throughput card, with
its sparkline, is the large one); a test renders both libraries' cards and compares them
(`card_test.go`). Around it, each event carried:

- **ds-raw, 48 B:** the line `event: datastar-patch-elements` (31 B with its newline),
  `data: elements ` (15 B), the newline that ends the data line and the blank line that ends the
  event.
- **ds-sdk, 49 B:** the same and one more newline. Read from source: datastar-go v1.2.2 writes a
  newline after each data line and then two more (`datastar/sse.go:199-213`), so its events end
  `</article>\n\n\n`, where ds-raw's events end `</article>\n\n`; a capture with curl showed
  both.
- **htmx, 33 B:** `data: ` (6 B), ` hx-swap-oob="outerMorph"` (25 B) inside the card's opening tag,
  and the blank line (2 B). htmx sends no event name; the attribute tells it to take the card out
  of the message and morph it into the element with the card's id.

With gzip off, an htmx card update was 15 B smaller than ds-raw's and 16 B smaller than ds-sdk's:
357.7 B on average over 58 updates, against 372.7 B (ds-raw) and 373.7 B (ds-sdk). The snapshot
that opens each stream carries the attribute on each of its six cards, where Datastar sends one
event of six cards: 2,087 B against 1,977 B and 1,978 B.

With gzip on, each stream has one compressor, which sees the framing repeat: an update cost 39.3 B
on the wire on average in both Datastar columns and 38.9 B in htmx, 12 B to 151 B each (the
sparkline card's updates averaged 145 B to 146 B, since every point moves). The snapshot cost
629 B and 627 B against 628 B. Over the 10 s, htmx's stream was about 3% smaller before
compression and under 1% smaller as sent.

### The other htmx pattern, measured and not adopted

htmx 4 sends content beyond the main swap in two ways, and its docs say when each fits
([docs](https://four.htmx.org/docs/), "OOB vs `<hx-partial>`"): "OOB swaps were designed for
simple one-for-one replacements in the DOM. They make sense when you have one element that you
want to replace directly with another single element." and "Partials are more general but
correspondingly more complicated. They make sense when you want to replace arbitrary content (not
just content keyed by id) with any form of content." The
[`<hx-partial>` reference](https://four.htmx.org/reference/tags/hx-partial/) calls `hx-swap-oob`
"an alternative for simple ID-based updates". Each card replaces the one element with its id, so
the htmx column uses `hx-swap-oob`. The [SSE extension](https://four.htmx.org/extensions/hx-sse/)
shows both in stream messages: they are taken out before the main swap, which each message makes
with `swapEmpty:false`, so a message of cards alone leaves the connecting element as it is (read
from source, `dist/ext/hx-sse.js:306-310`). With a swap style as its value, `hx-swap-oob` keeps the
card's own tag for every `outer` style (`dist/htmx.js:1100`; the
[reference](https://four.htmx.org/reference/attributes/hx-swap-oob/) says the tag is stripped "for
all strategies other than `outerHTML`"). In the lab each card kept its element across updates, and
no element on the page carried `hx-swap-oob` afterwards: htmx reads the attribute only in a
swapped response and removes it before the swap (`dist/htmx.js:1111-1130`). So the cards the page
renders on load do not carry it.

The same page with each update wrapped in `<hx-partial hx-target="#card-…" hx-swap="outerMorph">`
instead, measured the same way and not adopted:

- **Around each card, 73 B plus its id, 76 B to 83 B:** `data: ` (6 B),
  `<hx-partial hx-target="#card-` (29 B), the id, `" hx-swap="outerMorph">` (23 B),
  `</hx-partial>` (13 B) and the blank line (2 B): 40 B plus the id more than `hx-swap-oob`.
- **gzip off:** an update averaged 401.7 B over 59, against 371.0 B (ds-raw) and 372.0 B (ds-sdk)
  in the same run, about 8% more; the snapshot was 2,356 B against 1,971 B and 1,972 B.
- **gzip on:** an update cost 39.6 B on average against 38.9 B and 39.0 B; the snapshot 674 B
  against 632 B and 633 B.

### Line counts

From the source panel, and the same in two independent counts of lines that hold more than space
and comments, one that skips string literals and one with grep. No file in these columns has a
`/*` inside a multi-line string, which the panel's counter would misread, and a test fails if any
file in any column ends inside what the counter takes for a comment
(`internal/examples/all_test.go`). Every column also uses `internal/domain/metrics`, which the
panel names without counting.

- **ds-sdk:** 99 lines (`ds/views.templ` 55, `dssdk/handlers.go` 44), nothing shared in the
  repository. It relies on datastar-go, whose package holds 995 lines of code outside the panel.
- **ds-raw:** 113 lines (`ds/views.templ` 55, `dsraw/handlers.go` 58) + 196 shared
  (`internal/dsraw` 85, `internal/sse` 111). Of the shared lines this example uses 51 of
  `internal/dsraw` (all but `ReadSignals`, `PatchSignals` and `ExecuteScript`) and 57 of
  `internal/sse` (the writer, not the splitter and parser the wire inspector uses). Its handler is
  14 lines longer than ds-sdk's: it renders each view to a string before sending it, and answers
  500 when the stream cannot start.
- **htmx:** 125 lines (`hx/handlers.go` 58, `hx/views.templ` 67) + 111 shared (`internal/sse`), of
  which it uses the same 57 as ds-raw. Its views hold a card and the stream's message, the same
  card with `hx-swap-oob`, as two templates over one private one.

### Kill streams

Seven kills on a freshly loaded page, each once every pane had reconnected. Every kill answered
"killed 3 open requests", and every pane reconnected. The time from each click to the column's
next `GET /stream`:

- **ds-sdk and ds-raw** (within 1 ms of each other): 1,028, 2,040, 4,026, 5,037, 5,035, 5,039 and
  5,039 ms. The wait doubles from 1 s with each drop in the page's life and stops at the 5 s cap
  set under Configuration.
- **htmx:** 469, 413, 601, 459, 491, 459 and 680 ms: a delay of 500 ms ±30% each time, plus the time
  to notice the drop.

Until a pane reconnected its cards kept their last values, and nothing on the page showed that the
stream was down. The first event of each of the 8 streams per column was the six-card snapshot, so
the cards were current as soon as a stream reopened: after the 7th kill every card in every pane
read within 3 s of the clock, the users card's interval. Each kill put the browser's
`Failed to load resource: net::ERR_HTTP2_PROTOCOL_ERROR` in the console once per stream; htmx also
logged `htmx:sse:error: network error` at error level each time, and Datastar logged nothing of its
own.

### Hidden page

Headless Brave kept `document.visibilityState` at `visible` even with its window minimized, so the
hide was simulated in each pane: `document.hidden` and `visibilityState` overridden and a
`visibilitychange` event dispatched, which is what both libraries act on (Datastar 1.0.5
`library/src/plugins/actions/fetch.ts:507-517`, htmx 4.0.2 `dist/ext/hx-sse.js:157-169`). Over four
hides of 4 s:

- All three columns closed their stream 2 ms to 6 ms after the hide (`net::ERR_ABORTED`) and made no
  request while hidden; the cards stopped changing.
- On show, ds-sdk and ds-raw reopened their stream 2 ms to 3 ms later: the default
  `openWhenHidden: false` of `@get`, and the reopen spends no retry (Configuration).
- htmx reopened 398 ms to 537 ms later. `pauseOnBackground` does not keep a connection waiting: on
  hide it cancels the reader, which ends the request, and on show it reconnects after its usual
  delay, with its attempt count set back to 1 (read from source, `hx-sse.js:157-169` and
  `:186-194`).
- The snapshot at the start of each new stream made every card current; 1.5 s after the show the
  three panes showed the same times.

### The SDK against the standard library

Read from source, datastar-go v1.2.2, with what the lab showed:

- `datastar.NewSSE` sets `Connection: keep-alive` only when `r.ProtoMajor == 1`
  (`datastar/sse.go:49-51`). With curl over HTTP/1.1 the ds-sdk stream answered with
  `Connection: keep-alive` and ds-raw's and htmx's did not; over HTTP/2, which the lab's browser
  uses, all three sent the same headers, `cache-control: no-cache` and
  `content-type: text/event-stream`.
- `datastar.NewSSE` panics when its first flush fails (`datastar/sse.go:72-79`); the comment there
  calls the panic a deliberate choice, for a fault of the environment that should never occur.
  ds-raw and htmx get an error back and answer 500 (`dsraw/handlers.go:28-32`,
  `hx/handlers.go:28-32`). In this lab the panic does not reach net/http: chi's `Recoverer`, which
  the app installs on every route (`cmd/app/main.go:128`), logs it with a stack trace and answers
  500 (chi v5.2.5 `middleware/recoverer.go:24-41`). A one-off test that ran the ds-sdk handler
  behind it on a writer that cannot flush got a 500 with an empty body and the `text/event-stream`
  type the SDK had set; ds-raw's and htmx's 500 carries the error as text. Without such a
  middleware, net/http recovers the panic, logs it, and resets the HTTP/2 stream or closes the
  HTTP/1 connection (Go 1.27.5 `net/http/server.go:82-88`). Under this page's `retry: 'always'`
  Datastar retries either answer, a 500 or a reset (`fetch.ts:594-607`, `:687-697`). Each column's
  `TestStreamSetupFailure` pins its handler's answer (`dssdk/handlers_test.go:104`).
- The SDK locks a mutex around every send, so that several goroutines may share a stream
  (`datastar/sse.go:20`, `:55`, `:148-149`). Here one goroutine, the handler's, writes each stream
  (`dssdk/handlers.go:25-48`), so the lock is never contended.
- Neither the SDK nor `internal/dsraw` handles a `\r` in the HTML: both split it on `\n` alone
  (`datastar/elements.go:131-136`; `internal/dsraw/dsraw.go:85`, `internal/sse/sse.go:44`), and a
  client ends an event-stream line at a lone `\r` too: the
  [event-stream format](https://html.spec.whatwg.org/multipage/server-sent-events.html#parsing-an-event-stream)
  separates lines by CRLF, LF or a lone CR, and both libraries' parsers split there (Datastar
  `fetch.ts:361-366`, htmx `dist/ext/hx-sse.js:59-60`). The streams captured here held none. Neither
  caps the size of a request body it reads signals from (`datastar/signals.go:104-113`,
  `internal/dsraw/dsraw.go:37-42`); this example reads no signals.

### What was awkward

- Datastar's retry defaults did not fit a stream that lasts as long as the page; three options fix
  it (Configuration). Configured, a page that has lost its stream several times waits 5 s before
  each later reconnect, where htmx waits about half a second. Read from source, the wait goes back
  to 1 s only after a stream that ends cleanly (`fetch.ts:676-678`), which these streams never do.
- Without a snapshot at the start of each stream, a pane that reconnects would show each card stale
  until its next update, up to 3 s for the users card (read from source,
  `internal/domain/metrics/metrics.go:52`). All three columns send one (Configuration).
- In ds-sdk a stream that cannot start panics inside the SDK, by design, instead of returning an
  error for the handler to answer; here the app's `Recoverer` turns it into a 500 like the other
  columns', with a stack trace in the log.
- No column keeps a workaround.
