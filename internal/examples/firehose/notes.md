A table of 50 rows, `Row 1` to `Row 50`, by 10 columns, `A` to `J`, of whole numbers from 0 to
9,999 grouped by commas, captioned `Update 1,234`. Start makes the server change 50 cells of it,
each to a new value, at the rate chosen under "Updates a second": 1, 5, 10, 20, 30 or 60, 10 to
begin with. Stop ends the updates and Start resumes them, the update number going on. The status
line, a live region, says `Stopped.` or `Running at 10 a second.` and changes only on Start, Stop
and a rate change. The page loads stopped, showing the session's current table. Each page opens
one event stream when it loads, `GET <pane>/updates`, and every update is one event on it holding
the whole table, which the page morphs in. The comparison page counts the frames each pane shows
against the updates sent to it. Each column keeps a hose of its own, a table per session, drawn
from one seed, so every column starts from the same table and makes the same updates. The state
panel shows the rate, whether it runs, the update number, the updates made, sent and skipped, and
the first row. The styles are in `components.css`, under the example's page, `.hose-page`.

## Configuration

**Both columns.**

- The server updates only while the session runs and at least one of its streams is open, on the
  lab's clock. An open stream gets the newest table: an update made while a stream is still writing
  the last replaces any update waiting for it, and counts as skipped. A new stream starts from the
  table current when it opens and sends nothing until the next update. A rate change while running
  restarts the ticker without reopening the stream.
- Every update is one event holding the whole table, 8.3 KB, morphed into `<table id="hose">`.
  Neither library is told which cells changed; the morph finds them.
- Start, Stop and a rate change are answered 200 `text/html`, the status line's text alone. A rate
  that is not one of the choices is answered 400 `firehose: rate is not one of the choices: 7`, a
  rate change whose input is malformed 400, and anything asked of a closed hose 503.
- A control is dimmed while its request is in flight, by one rule:
  `.hose-page .hose-controls :is(.htmx-request, [aria-busy="true"])`.

**Datastar.** The column follows Datastar's fire hose example,
[DBmon](https://data-star.dev/examples/dbmon): a section that opens its stream with
`data-init="@get(…)"`, every event a `datastar-patch-elements` of the whole table in the default
mode, `outer`, which morphs it by its id. The stream's options are the
[actions](https://data-star.dev/reference/actions#options) reference's; the busy state is
[click to load](https://data-star.dev/examples/click_to_load)'s, `data-indicator` and `data-attr`.

- The stream: `data-init="@get('…/updates', {retry: 'always', retryMaxCount: Infinity,
  retryMaxWait: 5000})"` on the section around the table, as the live dashboard and the shared live
  list open theirs, for the reasons the dashboard's notes give. Each replaces a default:
  `retry: 'auto'`, which does not reopen a stream the server ends cleanly; `retryMaxCount: 10`,
  which ends the stream for good at its eleventh drop; and `retryMaxWait: 30000`. `openWhenHidden`
  keeps its default, `false` for `@get` (read from source, `fetch.ts:241`): a hidden page closes its
  stream, and while no stream of the session is open the hose makes no updates.
- The rate choice: `data-on:change="@post('…/rate', {payload: {rate: +el.value}})"`, whose
  `payload` is sent in place of the signals, `{"rate":30}` (The forms tried). Start and Stop are
  `data-on:click="@post('…/start')"` and `@post('…/stop')`, sending the page's signals, `{}`: every
  signal of the page is local.
- Each control carries `data-indicator:_rate` (`_start`, `_stop`) and
  `data-attr:aria-busy="$_rate && 'true'"`. Datastar sends an action that met a network error again
  after 1 s (`retry: 'auto'`, read from source, `fetch.ts`), so a control can be waiting longer than
  its click suggests.
- An answer carries `datastar-selector: #status` and `datastar-mode: inner`, in place of the
  defaults, no selector, under which each element of the body is patched into the element with its
  id, and `outer`. With both, the text goes inside the status line, which keeps its element.
- `requestCancellation` keeps its default, `'auto'`, which aborts an open request with the same
  method and URL: a rate chosen while the last change is open aborts it, and the server keeps the
  last choice (Rate changes in flight).

**htmx.** The stream follows the [SSE extension](https://four.htmx.org/extensions/hx-sse/); the
morph is the [morphing guide](https://four.htmx.org/docs/morphing-swaps-guide/)'s `outerMorph`.

- The stream: `hx-sse:connect="…/updates" hx-target="#hose" hx-swap="outerMorph"` on the section
  around the table. Each unnamed message is morphed into the table, `outerMorph` in place of the
  default swap, `innerHTML`, which would put the table inside the old one. The section that
  connects is never swapped, so a rate change reaches the stream it opened (Rate changes in
  flight). hx-sse's defaults are kept: it reconnects without limit, after 500 ms ±30%, doubling up
  to 60 s, and closes while the page is hidden (read from source, `hx-sse.js:13-19`).
- A workaround: `hx-trigger="load, htmx:error delay:1s"` on the section, in place of the default
  `load`, as in the live list and TodoMVC. hx-sse retries a stream that has opened, but a first
  connection that fails is an ordinary request, never retried: without the trigger the pane never
  opened its stream (A first connection that fails). While a stream exists the trigger does nothing.
- `hx-target:inherited="#status"` on the controls' `<div>`: each action's answer goes into the
  status line, `innerHTML`, the default swap.
- The rate choice: `<select name="rate" hx-post="…/rate" hx-sync="this:replace">`; a select is
  triggered by `change` and sends its own field, `rate=30`. `hx-sync="this:replace"`
  ([hx-sync](https://four.htmx.org/reference/attributes/hx-sync/), "Keep Latest Search") replaces
  the default, `queue first`, which lets the change in flight finish, keeps one waiting and drops
  every later one (read from source, `htmx.js:91-128`, `:688-693`): with it the server kept an
  earlier rate than the choice showed (Rate changes in flight). Start and Stop are
  `hx-post="…/start"` and `hx-post="…/stop"`.
- htmx gives the element of a request in flight the class `htmx-request`, its default, which the
  rule above dims.

No code was copied from either library's examples; the patterns followed are named above.

## Findings

Observed in the lab in headless Brave over HTTP/2, in a 1280 × 800 window with the three panes side
by side, at 0 ms of latency unless stated. Each check is one Playwright script. Bytes are the wire
inspector's counts of response bodies (`/lab/stream/firehose`); bytes sent are the browser's: the
characters of each query after the `?` and each request body's size. "Frames shown" and "updates
sent" are the comparison page's line: the frames each pane's page counts from its load, one for each
animation frame in which the page changed, and the `/updates` events the lab stream reported live.
Statements read from source say so: htmx 4.0.2's `dist/htmx.js` and `dist/ext/hx-sse.js`, and
Datastar 1.0.5's `library/src/…`.

### The standard sequence

Reset, which loads each pane's page and with it the update stream; Start at 10 a second; wait 10 s;
Stop; wait 1 s. Each column ran alone, the others stopped, and each stream sent 100 updates. Bytes
gzip off / gzip on:

| | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page | 9,763 / 2,789 | 9,763 / 2,788 | 9,519 / 2,679 |
| stream, 100 events | 833,152 / 37,046 | 833,052 / 37,047 | 829,052 / 37,006 |
| 2 answers | 31 / 91 | 31 / 91 | 31 / 91 |
| sent | 19 | 19 | 0 |
| all of it | 842,965 / 39,945 | 842,865 / 39,945 | 838,602 / 39,776 |

- The table is the same markup in every column, 8,278 B for the first. An event is the table and
  its framing: Datastar's `event: datastar-patch-elements`, `data: elements ` and the blank line
  come to 40 B an event more than htmx's `data: ` in ds-raw, 41 B in ds-sdk.
- Gzip compresses the stream as one body, so each table after the first costs about what changed
  since the one before: 370 B an event in every column, against about 8.3 KB without gzip.
- The answers are the same in both libraries: Start's `Running at 10 a second.`, 23 B, and Stop's
  `Stopped.`, 8 B; with gzip each was larger on the wire, 53 B and 38 B.
- Sent: Datastar sends 19 B, the stream's query, `datastar=%7B%7D`, 15 characters, and `{}` with
  Start and with Stop, every signal of the page being local. htmx sends no query and no body.
- The page was 244 B longer in Datastar, 110 B with gzip, all of it outside the table: the busy
  state on the three controls, 182 B; the actions' and the stream's attributes, 78 B more than
  htmx's, with `&#39;` for each `'` around a URL; the markup before `<main>`, 14 B, Datastar's one
  script and the lab's hidden `<pre id="lab-signals">` against htmx's two scripts; less htmx's
  `hx-target:inherited="#status"` on the controls' `<div>`, 30 B.

### Frames shown and updates sent

Reset, choose the rate in the pane, Start, 10 s, Stop, wait 1 s, read the pane's line: one column at
a time with the other two stopped. In every run updates sent equalled the `/updates` events the
check's own lab stream received and the server's count of updates sent; the server sent every update
it made and skipped none, and the pane ended on the server's last update. Frames shown / updates
sent / dropped:

| rate | gzip | ds-sdk | ds-raw | htmx |
|---|---|---|---|---|
| 1 | off | 13 / 10 / 0 | 13 / 10 / 0 | 13 / 10 / 0 |
| 1 | on | 13 / 10 / 0 | 13 / 10 / 0 | 13 / 10 / 0 |
| 10 | off | 102 / 100 / 0 | 102 / 100 / 0 | 102 / 100 / 0 |
| 10 | on | 102 / 100 / 0 | 102 / 100 / 0 | 102 / 100 / 0 |
| 30 | off | 305 / 302 / 0 | 305 / 302 / 0 | 304 / 301 / 0 |
| 30 | on | 304 / 301 / 0 | 304 / 301 / 0 | 304 / 301 / 0 |
| 60 | off | 578 / 605 / 27 | 607 / 610 / 3 | 516 / 607 / 91 |
| 60 | on | 605 / 606 / 1 | 605 / 607 / 2 | 602 / 608 / 6 |

- A frame is counted for each animation frame in which the page changed, so the status line's
  changes count too: Start and Stop, and at 1, 30 and 60 a second the rate chosen after Reset. Below
  60 a second every update had a frame of its own in every column.
- Dropped is updates sent less frames shown, never below 0, so it hides as many updates that shared
  a frame as there were status frames: up to 3.
- At 60 a second, as often as the browser drew frames here, the updates that shared a frame came and
  went from run to run in every column. In another pass of the same runs htmx dropped 88 with gzip
  on, ds-raw 30 with gzip off and ds-sdk at most 2. The counts at 60 a second do not tell the
  libraries apart (Several updates in one frame).

### Several updates in one frame

A counter of the check's own in each pane, with the line's rule for a frame, noted at each frame how
far the caption's update number had moved since the last. Each column alone at 60 a second for 10 s,
gzip on, twice:

| run | column | frames shown | updates sent | frames of 2 updates |
|---|---|---|---|---|
| 1 | ds-sdk | 609 | 608 | 0 |
| 1 | ds-raw | 594 | 609 | 16 |
| 1 | htmx | 599 | 607 | 9 |
| 2 | ds-sdk | 545 | 610 | 67 |
| 2 | ds-raw | 609 | 609 | 2 |
| 2 | htmx | 603 | 608 | 7 |

- Every update sent reached the page, in every run: the number moved by exactly the updates sent.
  No frame showed more than two.
- Five times in ds-sdk's second run the number moved by two between one mutation the counter saw and
  the next: the first of those updates was never in the page when it looked.
- Which column had the most frames of two changed from pass to pass: in two other passes of this
  check it was htmx, with 102, and ds-raw, with 84.

### The lab under load

All three panes at 60 a second together for 30 s, gzip on. The server sent every update it made and
skipped none, but each pane drew about 21 frames a second where alone it drew 60: after 30 s, 645
frames for 1,815 updates (ds-sdk), 641 for 1,813 (ds-raw) and 639 for 1,810 (htmx). That check held
a lab stream of its own, as the frame runs do. The wire panels' totals rose every 5 s, to 631.1 KB
(14.4 MB raw), 630.4 KB and 629.2 KB, and the comparison page's lab stream stayed open throughout.

The panes are frames of the comparison page and share its main thread. A second check, holding no
lab stream of its own, ran the panes at 60 a second for about 10 s at a time, a counter in each pane
counting its frames and the updates they showed. Frames a second / updates a frame:

| run | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| comparison page | 23.2 / 2.56 | 23.4 / 2.55 | 23.9 / 2.49 |
| comparison page, wire lists hidden | 59.5 / 1.01 | 59.4 / 1.01 | 57.7 / 1.03 |
| bare page, three panes | 57.2 / 1.04 | 59.7 / 1.00 | 59.5 / 1.00 |
| bare page, each pane alone | 60.1 / 1.00 | 60.0 / 1.00 | 59.9 / 1.00 |

- Each run's time is the check's, from before its Start click to after its Stop click. On the
  comparison page with the lists shown the clicks were slow, and the runs lasted 11.2 to 12.1 s.
- The wire lists were hidden by a style the check added, `display: none`: the page still received
  every entry and built its rows, but laid out and painted none. Nothing else changed, and every
  pane drew a frame for each update.
- The bare page was a file of the lab's own origin whose body held only the three panes' iframes,
  at the comparison page's iframe size, 380 × 350: no wire panels and no lab stream.
- So three panes morphing 60 tables a second each kept up on one thread; laying out and painting
  the wire lists is what slowed them. The frame runs above run one pane with the other two stopped.

### A pane hidden by its toggle

Each column alone at 60 a second: shown for 3 s, 180 frames for 180 updates (htmx 177 for 181); then
hidden with its toggle for 3 s, which takes the iframe out of the layout (`display: none`), 179
frames for 185 updates (htmx 180 for 185). The hidden pane was not drawn, yet its page counted
frames as fast as when it was: the browser kept running its animation frames. The line then carries
"hidden for part of the run, not comparable"; in the run under load, hiding ds-raw's pane for 2 s
put the note on its line alone.

### Reloads

- **The comparison page reloaded** after 5 s at 10 a second: every line read "frames shown: none
  yet", though the lab stream replays the run's events to the page. Started again at 1 a second for
  3 s, each pane's line counted the 3 updates sent live, and 6 frames shown, with the rate chosen,
  Start and Stop.
- **A pane's document reloaded** 3 s into a run at 10 a second: at the iframe's load its line read
  "frames shown: none yet", and both counts began again from that load. The new page showed the
  session's current table and status, and its stream sent from the next update on: 4 s later and
  after Stop, 41 frames for 40 updates in every column.
- **A reloaded pane shows the server's rate.** With 30 chosen in the pane and 60 then set from
  outside it, as another window of the session would, the reloaded pane showed 60 in every column:
  Brave did not restore the choice made before the reload. After Reset each showed 10.

### Streams that drop

- **Kill streams**, all three panes running at 10 a second: Kill ended the three streams. Every
  column showed updates again at 10 a second, its update number going on from where it stood, 31 to
  32 in ds-sdk: Datastar 1,185 and 1,187 ms after the Kill, htmx 583 ms. At 500 ms of latency, 1,710
  and 1,711 ms in Datastar and 1,062 ms in htmx, the number going on again, 26 to 27 in ds-sdk.
  Datastar waits `retryInterval`, 1 s; htmx 500 ms ±30%. Each pane opened one new stream. The hose
  makes no update while no stream of the session is open, so none was lost in the gap.
- **A first connection that fails.** The check failed each pane's first `/updates` request when
  Reset reloaded the pane, aborting it in Playwright as a connection that failed. Datastar's panes
  opened their stream 1,098 and 1,100 ms after Reset, retrying a network error after
  `retryInterval`; htmx's at 1,102 ms, by the trigger. Without the trigger the htmx pane sent no
  second request in 6 s, and after Start it still showed `Update 0`.

### Rate changes in flight

At 500 ms of latency, in each pane: 200 ms after Start the button was marked busy and the status
still said `Stopped.`; once the answer was in, it was not busy and said `Running at 10 a second.`.
Then three rate choices, 20, 30 and 60, 100 ms apart: in every column the browser aborted the first
two requests and the third was carried out, and the pane ended with 60 chosen, `Running at 60 a
second.` and the server at 60. With htmx's default `hx-sync`, 20 and 30 were both carried out and 60
never sent: the server ran at 30, which the status line said, under a choice of 60.

### Hand-made requests

From the comparison page, with its session cookie, `fetch` to each column of a session running at 20
a second. No request got a 500, and after them every session still ran at 20, its pane saying so.

- Rates not among the choices, 7, 0, -1 and 61: 400 `firehose: rate is not one of the choices: 7`
  in every column.
- Malformed signals in Datastar, `{"rate":"x"}`, `{"rate":10.5}`, `{"rate":"10"}`, `{"rate":`,
  `[10]`, an empty body and a form, `rate=10`: 400 `bad signals: ` and the JSON decoder's words,
  after the SDK's `failed to unmarshal: ` and ds-raw's `decode signals: `. `{"rate":null}` and `{}`:
  400 `bad signals: no rate`.
- Malformed forms in htmx, `rate=x`, `rate=1e1` and `rate=`: 400 `bad rate: strconv.Atoi: …`. No
  rate, two rates, `speed=10` and a JSON body: 400 `bad form: want one rate`. `rate=%zz`: 400
  `bad form: invalid URL escape "%zz"`.
- Methods and paths the page never uses, GET `/start` and `/rate`, POST `/updates` and `/`, PUT
  `/stop` and DELETE `/start`: 405; GET `/nope`: 404.
- At 500 ms of latency the same requests got the same answers, and every session kept its rate.

### Console

Datastar itself logged nothing. The browser logged each stream Kill ended,
`net::ERR_HTTP2_PROTOCOL_ERROR`, each first connection failed by the check,
`net::ERR_CONNECTION_FAILED`, and each hand-made request refused,
`Failed to load resource: the server responded with a status of 400 ()`, or of 404 or 405. htmx
logged `htmx:sse:error: network error` each time a stream ended under it, on Reset and on Kill, and
`htmx:error: Failed to fetch`, with its stack, for the first connection that failed.

### The forms tried

"Lighter" counts the page, the queries, the answers and the stream of the standard sequence; when
gzip off and on disagree, gzip on decides. Each form was built and run against the columns as built
here, on the same day.

**Adopted.**

- **The whole table in every event,** morphed into the table by its id in Datastar and by
  `outerMorph` in htmx, as DBmon sends its whole `<div id="demo">`. Both forms below were lighter
  over this sequence and were not adopted: the table whole in every event is the load this example
  measures, and either form makes the page carry an id or a signal for each of its 500 cells, and
  the stream remember what it last sent.
- **Datastar: an answer of the status line's text with two headers.** Measured against
  `<p id="status" role="status">…</p>` patched by its id with no headers: that answer came to 97 B
  for Start and Stop against 31 B, 157 B against 91 B with gzip, the rest unchanged. The headers,
  `datastar-selector: #status` and `datastar-mode: inner`, are 42 B of names and values the wire
  panel does not count.
- **Datastar: a busy state on each control,** `data-indicator` and `data-attr:aria-busy`. Without
  them the page was 182 B smaller, 62 B with gzip.
- **Datastar: the rate as the action's payload,** `@post('…/rate', {payload: {rate: +el.value}})`,
  measured against Datastar's two other ways to send it: the standard sequence in ds-sdk, gzip off /
  gzip on, and one rate change's request body (ds-raw's figures differ only by its stream's 100 B
  less):

  | form | page | sent | all of it | a rate change |
  |---|---|---|---|---|
  | `payload` | 9,763 / 2,789 | 19 | 842,965 / 39,945 | `{"rate":30}`, 11 B |
  | `contentType: 'form'` | 9,788 / 2,793 | 19 | 842,990 / 39,949 | `rate=30`, 7 B |
  | `data-bind:rate` | 9,748 / 2,768 | 62 | 842,993 / 39,967 | `{"rate":"30"}`, 13 B |

  - `contentType: 'form'` ([actions](https://data-star.dev/reference/actions#options)) posts the
    fields of the form around the element (read from source, `fetch.ts:151-200`), so the select
    took `name="rate"` and a `<form>` around its label, and the handlers read the form as htmx's do.
    The page grew by 25 B, 4 B with gzip, and each rate change sent 4 B less. With gzip it was
    4 B heavier over the sequence, which changes no rate; one rate change makes up the difference,
    and each later one saves 4 B.
  - `data-bind:rate` ([data-bind](https://data-star.dev/reference/attributes#data-bind)) on the
    select, with `@post('…/rate')` sending the signals. The page was 15 B smaller, 21 B with gzip,
    but the signal, no longer local, went with every request: `{"rate":"10"}` with Start and with
    Stop, and in the stream's query, `datastar=%7B%22rate%22%3A%2210%22%7D`, 62 B sent against
    19 B. A select bound to a signal with no value binds the option's text, a string (read from
    source, `bind.ts:71`), so the server read `"30"`. It was heavier over the sequence and on each
    rate change.
- **htmx: `hx-sync="this:replace"` on the rate choice.** `hx-sync="this:queue last"` also ended on
  the last choice, sending the first change and the last, 2 requests where `replace` sent 3 and
  aborted 2; its page was 3 B larger, 4 B with gzip. `hx-sync="replace"`, the strategy alone, which
  htmx's code reads as the element itself (`htmx.js:695-705`) but the reference does not show, was
  5 B smaller in both, and ended on the last choice too.

**Not adopted.**

- **Datastar: each changed cell patched by its id; htmx: each changed cell out of band.** Every
  `<td>` carries `id="r12c3"` and the caption's number sits in `<span id="update">`; each event
  holds the cells that changed since the table the stream last sent, then the number's span. The
  order is forced by the HTML parser, which both libraries run on a `<template>` (read from source,
  `patchElements.ts`; `htmx.js`, `#makeFragment`): in Brave, cells after a `<caption>` were wrapped
  in a `<tbody>` and `<tr>` of no id, which Datastar skips with a warning, and a caption after cells
  was dropped, so the number moved into a span of its own, after the cells. Datastar patched each
  element by its id; htmx's section took them as out-of-band swaps with `hx-select-oob="td,span"`
  ([hx-select-oob](https://four.htmx.org/reference/attributes/hx-select-oob/)). Gzip off / gzip on:

  | | ds-sdk | ds-raw | htmx |
  |---|---|---|---|
  | page | 15,248 / 4,082 | 15,248 / 4,082 | 14,989 / 3,954 |
  | stream, 100 events | 131,148 / 31,509 | 131,048 / 31,586 | 127,048 / 31,253 |
  | all of it | 146,446 / 35,701 | 146,346 / 35,778 | 142,068 / 35,298 |

  Against the whole table, each column's sequence came to 4,244 B (ds-sdk), 4,167 B (ds-raw) and
  4,478 B (htmx) less with gzip, about 11%, and 696,519 B, 696,519 B and 696,534 B less without: the
  stream lost what each table repeats of the last, 5,537 B in ds-sdk with gzip, and the page gained
  an id for every cell, 5,485 B, 1,293 B with gzip. The same form with `hx-swap-oob="true"` on each
  element, in place of the section's `hx-select-oob`, came to 238,944 B / 37,852 B in htmx: its
  stream 223,948 B / 33,820 B. At 60 a second, gzip on, the panes showed 609 frames for 608 updates
  (ds-sdk), 608 for 607 (ds-raw) and 601 for 608 (htmx). A pane reloaded while its hose ran at 60 a
  second ended with every cell the server's, in every column: the hose makes no update while no
  stream is open.
- **Datastar: the table's text from signals,** as Datastar's
  [bad apple](https://data-star.dev/examples/bad_apple) shows its frames with `data-text`. The table
  starts its signals with `data-signals="{&#34;_h&#34;:…}"`, the whole table as JSON, each cell is
  `<td data-text="$_h.r12.c"></td>` and the caption `data-text="'Update ' + $_h.u"`; each event is a
  `datastar-patch-signals` of the cells that changed and the number. The page came to 33,042 B /
  4,792 B, the stream 90,750 B / 28,807 B (ds-sdk) and 90,650 B / 28,899 B (ds-raw), all of it
  123,842 B / 33,709 B and 123,742 B / 33,802 B. Against the whole table it came to 6,236 B (ds-sdk)
  and 6,143 B (ds-raw) less with gzip, and 719,123 B less without: the page grew by 23,279 B,
  2,003 B with gzip, the table's numbers as JSON and a `data-text` on every cell, whose text is
  empty until Datastar has run, and the stream shrank by 742,402 B, 8,239 B with gzip. At 60 a
  second, gzip on, 604 frames for 608 updates (ds-sdk) and 604 for 607 (ds-raw).
- **htmx without the trigger workaround** (A first connection that fails).

### Line counts

From the source panel. Every column also uses `internal/domain/firehose`, which the panel names
without counting.

- **ds-sdk:** 162 lines (`ds/signals.go` 4, `ds/views.templ` 65, `dssdk/handlers.go` 93), nothing
  shared in the repository.
- **ds-raw:** 171 lines (`ds/signals.go` 4, `ds/views.templ` 65, `dsraw/handlers.go` 102) + 146
  shared (`internal/dsraw` 85, `internal/sse` 61).
- **htmx:** 170 lines (`hx/handlers.go` 106, `hx/views.templ` 64) + 61 shared (`internal/sse`).

### The SDK against the standard library

- The ds-raw handler is 9 lines longer than ds-sdk's: it renders each table to a string before
  sending it, and answers 500 when a stream cannot start.
- The SDK ends each event with one more blank line, 1 B an event: 100 B over the sequence.
  `TestSDKAndRawEmitSameEvents` runs, in both columns, the page, then with a stream open Start, 300
  ms at 10 a second, a change to 60, 100 ms, Stop and a second, then the rates 7 and x and the
  hand-made requests. It finds the same page, the same 9 events and the same answers, but for the
  JSON decoder's own words after `bad signals: `.

### What was awkward

- **htmx's default `hx-sync` kept an earlier rate.** Three choices made quickly at 500 ms of
  latency left the server on the second while the choice showed the third;
  `hx-sync="this:replace"` fixes it. Datastar's default cancellation needed nothing.
- **htmx does not retry a first connection.** The column keeps a workaround for it, the trigger
  above, which, unlike either library's own retries, never backs off.
- **Per-cell patches fight the HTML parser** in both libraries: a fragment of table parts parses as
  it would inside a table, so the caption cannot travel with the cells.
- **A pane hidden with its toggle counts frames it never drew** (A pane hidden by its toggle); the
  line's note says so.
