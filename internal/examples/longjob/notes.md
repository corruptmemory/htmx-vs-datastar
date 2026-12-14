A made-up job of 20 steps, each taking a fraction of a second on a seeded runner on the server,
which the page starts, follows to the end, cancels, or sets to fail at a chosen step. The server
holds one job per session, so a reload, a second tab or a dropped connection finds the job where
it is. Starting a job answers with the panel of the running job, and that panel holds the element
that opens the job's event stream. Each message replaces the panel until the job ends; then the
server ends the stream, and the finished panel has no such element. With its default `retry`,
Datastar does not reopen a stream the server has ended; htmx would, but the finished panel removes
the element, and htmx closes a connection whose element leaves the page. Datastar opens the stream
with `data-init="@get(…)"` and morphs each `datastar-patch-elements` event into the panel; htmx
opens it with `hx-sse:connect` and morphs each message into the panel (`hx-swap="outerMorph"`),
or, in its poll mode, asks for the panel every second while the job runs. Kill streams drops the
streams mid-job, which shows how each library resumes one.

## Configuration

**Start, then watch.** `POST /start` starts the job and answers at once with the running panel;
`GET /watch` is the only stream. It sends the current panel, then a panel for every change, and
ends once the job has finished. The stream belongs to a GET because a library resumes a dropped
stream by sending the same request again. Sent again, a POST that starts work would start a second
job, or find the first one running and say so, and the progress would stop. A GET only watches, so
it can be sent any number of times, by a retry, a reload or a second tab. Datastar's own
[progress bar](https://data-star.dev/examples/progress_bar) example opens its stream the same way,
from its progress element with `data-init="@get(…)"`; there, though, the GET itself drives the
progress, with no separate start.

The element that opens the stream has an id, `job-progress`, in both libraries, so each morph
matches it to itself on every patch of the panel and leaves its attributes as they are. An
unchanged element is not opened again: Datastar runs a `data-*` attribute again only when the
morph changes it, and htmx sets an element up again only when one of its `hx-*` attributes changes.
In the lab, each running pane kept the same element and made one `/watch` request per job.

The Datastar panel opens its stream with a plain `@get('…/watch')`, keeping `openWhenHidden` at its
default, `false` for `@get`. A hidden page closes the stream, and the page reopens it as soon as it
is shown, without spending a retry (read from source, as in the dashboard's notes:
`fetch.ts:498-512`, `:537-549`). The progress bar example sets `openWhenHidden: true` because
there the GET itself drives the progress: the server sends the bar while the request runs, so the
stream must stay open for the progress to go on. Here the server owns the job, which runs whether
anyone watches or not, and `/watch` opens with the current panel, so a page that was hidden loses
nothing. In the lab:

- A pane hidden at step 3 for 2 s reopened its stream 2 ms after it was shown, and was at the
  current step, 8, within 100 ms.
- A pane hidden until the job had finished reopened its stream on show and received the finished
  panel, and the stream ended.

htmx closes and reopens the same way by default.

**Answers in Datastar.** `POST /start` answers 200 `text/html`, the running panel, or the running
job's panel with "A job is already running." It replaces a stream of one
`datastar-patch-elements` event. Datastar patches a `text/html` answer as elements, each morphed
into the element with its id, as it does that event
([actions reference](https://data-star.dev/reference/actions), "Response Handling"; read from
source, `internal/web/assets/static/vendor/datastar/datastar.js:9`:
`if(ce?.includes("text/html"))return await k("datastar-patch-elements",…)`), so the panel morphs
into `#job` as before. datastar-go v1.2.2 writes event streams only, so ds-sdk writes this answer
with templ's handler, as ds-raw does. `GET /watch` stays an event stream: it lasts as long as the
job. `POST /cancel` answers 204, which Datastar does not patch, in every column. An answer other
than 200, such as the 400 for a bad `failAt`, patches nothing in either form: Datastar reads the
body only of a 200 (read from source, `datastar.js:9`, `if(S!==200){…return}`). The event-stream
answer was measured too (Lighter markup).

Datastar's other fetch options keep their defaults as well (Datastar 1.0.5,
`library/src/plugins/actions/fetch.ts`), unlike the live dashboard's retry options:

- `retry: 'auto'` retries a dropped stream but not one the server ends cleanly. That is the right
  answer here, because `/watch` ends cleanly exactly when the job has ended. `'always'` would
  request the finished job's panel again every time the stream ends, until the retries ran out
  with an error.
- `retryMaxCount: 10` counts retries per `@get` call. Each running panel's element makes a new
  call, so every job starts with 10 retries, ample for a job of a few seconds. The dashboard's
  single stream lasts as long as the page, so its count and its doubling wait run on through the
  page's life.
- `requestCancellation: 'auto'` cancels an earlier request with the same method and URL. It does
  not cancel a request when its element leaves the page; only `'cleanup'` does. The finished panel
  removes the element, but the server has already ended the stream, so nothing needs cancelling.

In the lab, Kill streams mid-job was followed by a new `/watch` 1004 ms later in both Datastar
panes, starting from the current step, and the job ran to the end.

The htmx stream needs no settings. `hx-sse:connect` reconnects after a dropped stream with a delay
of 500 ms ±30% once it notices the drop; in the lab Kill streams was followed by a new `/watch`
638 ms later. It would also reconnect after a clean end, but the finished panel removes the
element first, and htmx closes a connection when its element leaves the page (`hx-sse.js` keeps
reading only while the element is connected, and closes the stream when htmx cleans the element
up). By default (`sse.pauseOnBackground`) a hidden page closes the stream and reopens it when
shown; in the lab it reopened 387 ms after the pane was shown, and its first message brought the
pane to the current step.

The htmx poll mode puts `hx-get`, `hx-trigger="every 1s"` and `hx-swap="outerMorph"` on the root of
a running panel. The finished panel's root has none of them, and when a morph removes an `hx-*`
attribute htmx sets the element up again, which clears its interval, so the polling stops with the
job. The htmx docs also describe load polling, an element that replaces itself and polls again on
each `load` with a delay, for a poll that has an end point; both stop when the server stops sending
the attribute.

htmx 4 streams any response whose type is `text/event-stream`, a POST's included, so `/start`
could stream the job itself. `sse.reconnect` is off for such a request by default, and when it is
on, a reconnect sends the same request again: here, a POST that starts a job. The docs describe no
streamed response that resumes another way, so htmx uses the same start-then-watch shape.

## Findings

Observed in the lab in headless Brave over HTTP/2, with latency at 0 ms. Statements read from
source rather than seen say so and cite the file and line. Within one run the three columns ran
the same seeded job, so their timings match; jobs in different runs take different times. KB
means 1,024 B.

**A closed store.** After the runner is closed, Start and Cancel answer 503 in every column and
`/watch` ends after its first message. Datastar patches nothing for a non-200 answer (read from
source, `library/src/plugins/actions/fetch.ts:594-607`); htmx 4 swaps the text body into the target,
since `noSwap` is only 204 and 304 (`htmx.org@4.0.2 dist/htmx.js:203`, `:2272-2285`).

### Where the state lived

- **Server, every column:** one job per session in the column's own runner. The state panel showed
  `null` before the first job, then the job: id, steps, steps done, the step it fails at, status,
  log and start time. Three seconds into a run all three showed job-2 at step 7.
- **Browser, ds-sdk and ds-raw:** the URL and one signal, `failAt`, bound to the select, which has
  no name and so shows no control value. The page seeds the signal from the session's job
  (`data-signals="{failAt: 12}"` after a job set to fail at step 12, `0` before the first job), so
  the choice outlives a reload: with step 12 chosen, the select and the signal still held 12 after
  a reload while the job ran and after it had failed. The client panel showed `{"failAt": 0}`
  throughout the runs below. Datastar sends every signal with each request: `GET /watch` carried
  `datastar={"failAt":0}` in its query, URL-encoded, and `POST /start` carried `{"failAt":0}` as
  its body, 12 B.
- **Browser, htmx:** the URL, `/x/longjob/htmx/` or `/x/longjob/htmx/?mode=poll`, and the form's
  `fail_at` whenever the start form was on the page; while a job ran the panel showed "no control
  values". The finished panel's form marks the job's step ` selected`, so here too the choice
  outlived a reload. `POST /start` carried `fail_at=0`, 9 B, and `GET /watch` carried nothing.
- **Requests in flight:** with latency at 500 ms the htmx client panel showed htmx's request class
  on the start form during `POST /start` (`requesting form.job-controls`) and on the panel's root
  during each poll (`requesting section#job`), and on nothing while a stream was open. The
  Datastar panes have no such line: Datastar's fetch marks no element, and reports a request only
  through `datastar-fetch` events (read from source, `fetch.ts:214`, `:232`) and the
  `data-indicator` signals, which these pages do not use.

### Requests and bytes for one run

Reset, then Start in the three panes at once, until all three showed the finished job.

- **Stream mode, gzip off, a job of 7.0 s:**
  - ds-sdk: `POST /start` 325 B (`text/html`) and `GET /watch` 11,811 B (21 events): 2 requests,
    12,136 B.
  - ds-raw: 325 B and 11,790 B: 2 requests, 12,115 B.
  - htmx: `POST /start` 487 B (`text/html`) and `GET /watch` 14,335 B (21 events): 2 requests,
    14,822 B.
  - The page load before it was 1,054 B, 1,054 B and 1,158 B; with it the totals read
    "3 req · 12.9 KB", "12.9 KB" and "15.6 KB". Each Datastar page holds the 57 B of lab plumbing
    described in the dashboard's notes; without it, 997 B.
- **Stream mode, gzip on, a job of 8.2 s, bytes sent:** ds-sdk 209 B and 953 B, 1,162 B; ds-raw
  208 B and 957 B, 1,165 B; htmx 275 B and 1,049 B, 1,324 B. The totals read
  "3 req · 1.7 KB (12.9 KB raw)", "1.7 KB (12.9 KB raw)" and "1.8 KB (15.6 KB raw)".
- **A start while a job runs,** sent from each pane 1.5 s into the job, gzip off / on: 467 / 269 B
  in both Datastar columns, the running panel with the message, and 629 / 338 B in htmx.
- **htmx poll mode** (the Datastar panes streamed alongside, with the numbers above):
  - gzip off, a job of 8.1 s: `POST /start` 495 B and 8 `GET /progress` of 600 B to 1,121 B, one a
    second: 9 requests, 6,384 B.
  - gzip on, a job of 8.3 s: `POST /start` and 9 polls: 10 requests, 3,252 B sent (6,988 B before
    compression). Each poll's answer is compressed on its own, 301 B to 405 B.
  - Switching to poll mode loads the page again (`GET /?mode=poll`), so the totals read
    "12 req · 4.2 KB (9.1 KB raw)" and "11 req · 8.5 KB".
  - The finished job showed at the next poll: in the 8.3 s run, 9,120 ms after Start, against
    8,277 ms in the ds-sdk pane; in the 8.1 s run a poll came just after the end, and the finished
    job showed 3 ms after it did in the streaming panes.

### Bytes per event

The htmx stream sends no envelope: the target and swap sit on the `hx-sse:connect` element, so a
message is `data: `, the panel and the blank line, 8 B around the HTML. Datastar's framing is the
dashboard's, 48 B (ds-raw) and 49 B (ds-sdk) with `elements `. Yet htmx's events were larger: 683 B
on average, against 561 B (ds-raw) and 562 B (ds-sdk), gzip off. The difference is in the panel's
HTML. At step 5 the running panel was 456 B in Datastar and 618 B in htmx:

- 112 B: the Stream/Poll switch, which only the htmx panel has, since only the htmx column has two
  modes;
- 25 B: the progress element's `hx-sse:connect`, `hx-target` and `hx-swap`, against Datastar's
  `data-init="@get(…)"`;
- 25 B: the Cancel button's `hx-post`, `hx-target` and `hx-swap`, against
  `data-on:click="@post(…)"`; 12 B of it is the `?mode=stream` in its URL, which also exists only
  for the two modes.

Without the two modes' 124 B, an htmx running-panel event would be 502 B, against 504 B (ds-raw)
and 505 B (ds-sdk): about equal. Within that, htmx names a target and a swap on both elements,
`hx-target="#job" hx-swap="outerMorph"`, 38 B each, which Datastar's patch, matched by the
section's id, does not need. On the other side, Datastar's expressions take 18 B more syntax than
htmx's attributes (`data-on:click="@post('…')"` against `hx-post="…"`), templ's escaping of each
`'` quoting a URL as `&#39;` takes 16 B, the column name in each URL is 2 B longer (`ds-raw` and
`ds-sdk` against `htmx`, 4 B in all), and the framing takes 40 B more per event (41 B in ds-sdk).

The finished panel differed by 145 B: the switch (112 B), the same `?mode=stream` in the start
form's URL (12 B), and ` selected` on the job's step (9 B). Both columns keep the last job's step
chosen: htmx's form carries it in each finished panel's HTML, while Datastar's `data-bind` sets
the select from the `failAt` signal, which the page seeds once from the job (`data-signals`, the
same bytes as a constant `{failAt: 0}`, 1 B more for a two-digit step). The other 12 B are the
`<form>` with `hx-post`, `hx-target` and `hx-swap` against Datastar's `div` and the button's
`data-on:click`, net of Datastar's 8 B of `&#39;` and its 2 B longer column name.

With gzip on, an event cost 44.8 B (ds-sdk), 45.1 B (ds-raw) and 49.5 B (htmx) on average, 23 B to
282 B each; the first, which the compressor has nothing earlier to refer back to, is the largest.

`POST /start` answers with plain HTML in all three columns, so its bytes are the running panel's:
325 B in Datastar against 487 B in htmx, the same 162 B of switch and attributes as in the
running-panel events above.

### Lighter markup, measured and not adopted

Each alternative was built, checked in the browser and measured as above (stream mode, gzip off,
then on). The first two repeat something their library lets a developer write once or shorter;
neither column's docs designate its alternative for this case, and repetition is not a failure,
so both columns keep their markup.

- **htmx: `hx-target` and `hx-swap` hoisted.** htmx 4's docs: "Attribute inheritance allows you to
  “hoist” attributes up the DOM, in order to avoid code duplication"
  ([docs](https://four.htmx.org/docs/), "Attribute Inheritance"); in htmx 4 inheritance is explicit,
  with the `:inherited` modifier. With `hx-target:inherited="#job"` and
  `hx-swap:inherited="outerMorph"` on `<main>`, outside the swapped panel, neither attribute on the
  progress element, the Cancel button or the start form, and no `hx-swap` on the polling root, every
  one of them resolved both: Start, Cancel, Start again, the stream's messages and the polls each
  replaced the one `#job`, with no console errors. The running panel shrank by 76 B (the two 38 B
  pairs) and the finished panel by 38 B: `POST /start` answered 411 B against 487 B, the events were
  419 B to 1,093 B against 495 B to 1,131 B, and the stream 12,777 B against 14,335 B, 11% less. The
  page grew by 20 B, to 1,178 B: 58 B on `<main>` less the form's 38 B. With gzip on the stream sent
  1,014 B against 1,049 B. The htmx column would have been 199 lines against 202, on that build.
- **Datastar: backtick strings.** A Datastar 1.0.5 expression takes a template literal as a string,
  as it does `'…'` and `"…"`: the compiler skips the text of all three when it rewrites `$` and `@`
  (read from source, `internal/web/assets/static/vendor/datastar/datastar.js:6`). Written
  ``@get(`…/watch`)``, the URL needs no `'`, which templ escapes as `&#39;` in an attribute, 4 B
  more each. Start, the stream and Cancel worked as before in both Datastar columns, with no console
  errors. The running panel shrank by 16 B and the finished panel by 8 B, and every answer and
  event that carries one with it: the stream was 11,483 B against 11,811 B (ds-raw 11,462 B against
  11,790 B). The page shrank by 8 B, to 1,046 B. With gzip on the stream sent 947 B against 951 B
  (ds-raw 952 B against 957 B), measured on an earlier build with a job of 7.1 s; gzip figures
  shift by a few bytes from run to run. Datastar's docs and examples write the URL in single quotes,
  `@get('/endpoint')`.
- **Datastar: an event stream for `POST /start`'s answer,** the way both columns answered before:
  one `datastar-patch-elements` event holding the panel. It was 374 B in ds-sdk and 373 B in ds-raw
  (246 B and 245 B with gzip) against 325 B (209 B and 208 B) as HTML, and a start while a job ran
  516 B and 515 B (307 B and 309 B) against 467 B (269 B). Both forms carry the same panel, which
  Datastar morphs into `#job` by the same patch; with the HTML answer, a property set on `#job`
  before Start was still on it after, and its progress element opened one `/watch`. The event's
  framing, 49 B in ds-sdk and 48 B in ds-raw, was all of the difference. Not adopted: an answer of
  one body needs no stream, and Datastar's docs list `text/html` among the answers an action
  handles (Configuration).

### Line counts

From the source panel, and the same in the two independent counts described in the dashboard's
notes; no file here has a `/*` inside a string. Every column also uses `internal/domain/jobs`,
which the panel names without counting.

- **ds-sdk:** 139 lines (`ds/views.templ` 60, `dssdk/handlers.go` 79), nothing shared in the
  repository; datastar-go's package holds 995 lines of code outside the panel.
- **ds-raw:** 150 lines (`ds/views.templ` 60, `dsraw/handlers.go` 90) + 196 shared
  (`internal/dsraw` 85, `internal/sse` 111). Of the shared lines this example uses 71 of
  `internal/dsraw` (all but `PatchSignals` and `ExecuteScript`) and the 57 of `internal/sse` that
  write events. Its handler is 11 lines longer than ds-sdk's, all in `/watch`: it renders each
  panel to a string before sending it, and answers 500 when the stream cannot start. `POST /start`
  is the same code in both columns.
- **htmx:** 210 lines (`hx/handlers.go` 121, `hx/views.templ` 89) + 111 shared (`internal/sse`), of
  which it uses the same 57 as ds-raw. Its extra lines carry the poll mode: the `/progress` route,
  the mode in every route and the switch.

### Kill streams

- **Mid-job, at step 5:** "killed 3 open requests", and every `/watch` failed with
  `net::ERR_HTTP2_PROTOCOL_ERROR`. htmx opened a new `/watch` 539 ms later, ds-sdk and ds-raw
  1,035 ms later. The first patch of each new stream brought the pane to the current step: 300 ms
  after the last reconnect all three showed step 10. All three ran to "succeeded", with 2 `/watch`
  requests each.
- **Twice in one job:** ds-sdk and ds-raw reconnected after 1,030 ms, then 2,028 ms; htmx after
  535 ms, then 591 ms. Datastar's wait doubles within one `@get`, and each running panel makes a new
  one, so each job starts again at 1 s (Configuration).
- **htmx in poll mode:** "killed 2 open requests", the two Datastar streams, which came back after
  1,054 ms; htmx's polls went on, one a second.
- **Console:** the browser's `Failed to load resource: net::ERR_HTTP2_PROTOCOL_ERROR` for each
  stream, and htmx's `htmx:sse:error: network error` once per kill; Datastar logged nothing of its
  own.

### Hidden page

Simulated as in the dashboard's notes: each pane's `document.hidden` and `visibilityState`
overridden and a `visibilitychange` event dispatched, since headless Brave stays `visible`.

- **Hidden at step 3 for 2.5 s:** all three closed `/watch` 4 ms after the hide and made no request
  while hidden, and each pane stayed at step 3. On show ds-sdk and ds-raw opened `/watch` 2 ms
  later and showed step 11, the current step, within 150 ms; htmx opened it 621 ms later and showed
  step 12 within 750 ms.
- **Hidden from step 3 until the job had finished, 9.5 s:** on show ds-sdk and ds-raw opened
  `/watch` 2 ms later and htmx 636 ms later. Each got the finished panel and its stream ended; no
  request followed in the next 3 s.

htmx's `pauseOnBackground` acts here as in the dashboard: it ends the request on hide and
reconnects about half a second after the show.

### Poll mode: Start again

After a job had finished in poll mode, "Start again" started a new one. While it ran, the panel's
root carried `hx-get`, `hx-trigger="every 1s"` and `hx-swap` again, and 8 polls followed, 1 s
apart. Once the job had finished the root carried none of them, and no request followed in 4 s.

### The SDK against the standard library

As in the dashboard's notes, read from source in datastar-go v1.2.2: `Connection: keep-alive` on
HTTP/1 only (absent here on HTTP/2), and a mutex that one writer per stream never contends
(`dssdk/handlers.go:68-92`). For this example:

- `datastar.NewSSE` panics when its first flush fails, on `GET /watch` (`dssdk/handlers.go:74`),
  by the SDK's design for a fault of the environment; ds-raw answers 500 there
  (`dsraw/handlers.go:74-78`), and htmx on its `/watch` (`hx/handlers.go:93-97`). `POST /start`
  answers HTML and needs no flush. As the dashboard's notes describe, the app's `Recoverer` turns the
  panic into a 500 too, and without it net/http would reset the stream. With the default
  `retry: 'auto'`, Datastar retries a reset stream (`fetch.ts:687-697`) but not a 500
  (`fetch.ts:594-607`).
- `POST /start` reads the signals from the request body with no cap on its size, in both columns
  (`dssdk/handlers.go:40` through `datastar/signals.go:104-113`; `dsraw/handlers.go:40` through
  `internal/dsraw/dsraw.go:37-42`).
- Neither handles a `\r` in the HTML; the panels here hold none.

### What was awkward

- Both libraries resume a dropped stream by sending its request again, so in neither can the POST
  that starts the job be the stream; both start with a POST and watch with a GET (Configuration).
- In each of 6 runs watched to the end, the browser reported the htmx pane's last `/watch` as
  failed with `net::ERR_ABORTED`, because the morph removes the connecting element as the server
  ends the stream; it is cosmetic: nothing reaches the console, and the wire panel records that
  stream's end with status 200 and all 21 events and their bytes.
- Poll mode shows each change up to a second late and makes a request a second while the job runs;
  Kill streams does not reach it, since it holds nothing open.
- **Known gap: focus after Start, Cancel and a job's end.** Each answer takes away the button
  pressed, and a job's last patch takes away Cancel. Pressed with Enter at 0 ms of latency, Start
  and Cancel each left focus on `<body>` in all three panes, and so did a job that ended while Cancel
  had focus. No column moves it.
- No column keeps a workaround.
