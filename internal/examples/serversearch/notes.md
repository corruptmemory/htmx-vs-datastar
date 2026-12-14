A search field over a catalog of made-up products, at a size the page lets you choose: 1,000,
10,000 or 100,000. Typing searches 200 ms after the last keystroke, and a new size searches at once
with the field's text. The server finds the matches, the first 50 of them with the match marked,
and answers with HTML: the rows of the results and one status line, the prompt, the count or the
no-match line. Every column searches the one catalog `examples.All` makes from the seed. It never
changes, so Reset has nothing to undo, and the state panel shows each size's packed bytes and hash,
the same in all three.

All three pages share the same shape: a form holding the field (`name="q"`) and the size
(`name="size"`, 100,000 chosen), a "Searching…" line inside it, the status line
`<p id="status" role="status">` and a table whose body is `<tbody id="rows">`. Each request sends
the form's two fields as the query string, `q=wid&size=100000`. Each answer is 200 `text/html`. The
results' styles are in `components.css`, for 8b to share. Both Datastar columns are served by one
handler, `ds.New` beside the Datastar views, since neither needs the SDK (One Datastar handler,
below); the source panel shows the same two files in each.

## Configuration

**Every column.** The server reads `q` and `size` from the query. A size the catalog does not
offer, a size that is not a number and a missing size all search at 100,000; a query is cut to 100
characters (the catalog's `NormalizeQuery`), so a 10,000-character query echoes 100 in the
no-match line. Signals sent in place of the fields (`datastar={"q":"wid","size":1000}`) are ignored
and get the prompt at 100,000. Nothing answers 400 or 500 (`TestSearchHandMade` in `ds` and
`hx`).
The status line keeps its element through every answer in every column, so a screen reader
announces each new line: a property set on it in the browser was still there after a count, a new
size, a cleared field, a no-match line and Enter, with `role="status"` still on it (Findings).

**Datastar.** One setting replaces a default: `contentType: 'form'` on each `@get`, in place of
`'json'` (`datastar@v1.0.5 library/src/plugins/actions/fetch.ts:39`), which sends the signals as
JSON in a GET's `datastar` parameter (`:140-150`). The form's fields travel lighter than signals
would (The forms tried).

- Three elements search, each with `@get('…/search', {contentType: 'form'})`: the field with
  `data-on:input__debounce.200ms`, the size with `data-on:change`, and the form with
  `data-on:submit`, which Enter fires. In form mode a GET sends the closest form's fields as query
  parameters (`fetch.ts:151-205`). The page declares
  no signals, so the requests carry none. Datastar adds `Content-Type:
  application/x-www-form-urlencoded` to these GETs, which have no body (`fetch.ts:194-196`; seen
  in the wire panel).
- `data-on:submit` on a form prevents the browser's own submit (`plugins/attributes/on.ts:66-68`),
  so Enter searches at once and never navigates.
- `requestCancellation` stays `'auto'`: a fetch action aborts the request in flight with the same
  method and the same URL argument, from any element (`fetch.ts:21-22`, `:58-63`). All three
  elements pass the same URL, so a new search from any of them aborts the one in flight.
- The answer is the rows' `<tbody id="rows">`, then `<p id="status" role="status">`, with no
  `datastar-*` header. Datastar morphs each top-level element into the element with its id. The
  morph removes any attribute the new element lacks (`plugins/watchers/patchElements.ts:751-755`),
  so the answer repeats `role="status"`. The rows come first: Datastar parses the answer inside a
  `<template>` (`patchElements.ts:127-150`), and in Brave a `<tbody>` that followed a `<p>` there
  was dropped, its cells left as bare text, while a `<p>` after a `<tbody>` was kept.
- "Searching…" is `<span class="search-busy" style="display: none" data-show="$_typing || $_sizing
  || $_submitting">`. The inline style keeps it hidden until Datastar has loaded, as the
  [`data-show` docs](https://data-star.dev/reference/attributes) advise. Each element that searches
  carries a `data-indicator` of its own: `_typing` on the field, `_sizing` on the size, and
  `_submitting` on the form (The busy indicator, below).

**htmx.** Two settings replace defaults; the triggers are the active search pattern's, less
`changed`.

- The form alone sends requests: `hx-get="…/search"` with
  `hx-trigger="input delay:200ms, change target:select, submit"`. A GET from a form sends its
  fields. The field's and the size's `input` events bubble to the form and start the 200 ms delay.
  The size's `change` passes the `target:select` filter (`htmx.org@4.0.2 dist/htmx.js:808`) and,
  like any trigger of the element, clears every pending delay of it (`:813-819`), so a new size
  sends one search at once. `submit` is Enter; htmx prevents the form's own submit (`:712-715`).
  The active search pattern's `changed` is left out: with a submit or a size change it could leave
  rows that do not match the field (The forms tried).
- `hx-sync="this:replace"` in place of the default, `queue first` (`htmx.js:690`). The queue belongs
  to the requesting element, the form, so the field's searches and the size's share it, and each
  new search aborts the one in flight (`:88-118`). On the default the pane can end on an earlier
  query's results (htmx's queue setting, below). htmx's
  [hx-sync reference](https://four.htmx.org/reference/attributes/hx-sync) calls `drop` the default
  and recommends `replace` with `delay` for search ("Keep Latest Search"); the source's default is
  `queue first`, and the panes behaved as that says.
- `hx-target="#rows" hx-swap="innerHTML swapEmpty"`. The answer is the rows' `<tr>`s, then
  `<p id="status" hx-swap-oob="innerHTML">`, whose text replaces the status line's content out of
  band; `innerHTML` keeps the element (`htmx.js:1094-1100`). `swapEmpty` replaces the default of
  skipping an empty main swap once out-of-band content was taken out (`allowEmptySwapAfterOOB`
  false, `htmx.js:206`, `:1280-1281`, `:1334-1339`;
  [hx-swap](https://four.htmx.org/reference/attributes/hx-swap), "swapEmpty"). Without it, measured,
  the 50 rows of `wid` stayed under the prompt after the field was cleared, and under "No products
  match “zzzz”." after `zzzz`.
- "Searching…" is `<span class="search-busy htmx-indicator">` inside the form. With no
  `hx-indicator`, htmx puts its request class on the requesting element, the form, and its built-in
  indicator CSS (`includeIndicatorCSS`, on by default, `htmx.js:196`, `:214-225`) shows an
  `.htmx-indicator` inside an element that has the class.
- On the first swap after a page load htmx stamps the current history entry with
  `history.replaceState` (`htmx.js:1704`), so Playwright reported a same-document navigation in
  the htmx pane on its first answer; the page did not reload (Enter, below).

No code was copied from either library's examples. The patterns followed are htmx's
[active search](https://four.htmx.org/patterns/active-search) (its `input changed delay:200ms`
without `changed`, a results target, an indicator) and Datastar's
[active search](https://data-star.dev/examples/active_search) (`data-on:input__debounce.200ms` with
`@get`).

## Findings

Observed in the lab in headless Brave over HTTP/2, at 0 ms of latency unless stated, with each
check a single Playwright script typing through the keyboard into the focused field and setting
the latency from the page with `POST /lab/prefs`. Request starts and ends are the browser's
request events; bytes are the wire inspector's counts of response bodies (`/lab/stream/serversearch`),
with each query counted as its length in characters. Statements read from source say so and cite
the file and line. KB means 1,024 B. The consoles stayed empty in every pane through every check.

### Bytes

In each pane: choose the size (none at 100,000), then type `widget` at 250 ms a character, so every
keystroke searches. Bytes gzip off / gzip on:

| size | column | searches | page | queries | answers | all of it |
|---|---|---|---|---|---|---|
| 1,000 | ds-sdk, ds-raw | 7 | 1,661 / 727 | 105 | 42,010 / 9,644 | 43,776 / 10,476 |
| 1,000 | htmx | 7 | 1,330 / 655 | 105 | 41,905 / 9,616 | 43,340 / 10,376 |
| 10,000 | ds-sdk, ds-raw | 7 | 1,661 / 727 | 112 | 43,575 / 9,926 | 45,348 / 10,765 |
| 10,000 | htmx | 7 | 1,330 / 655 | 112 | 43,470 / 9,895 | 44,912 / 10,662 |
| 100,000 | ds-sdk, ds-raw | 6 | 1,661 / 727 | 105 | 43,472 / 9,789 | 45,238 / 10,621 |
| 100,000 | htmx | 6 | 1,330 / 655 | 105 | 43,382 / 9,775 | 44,817 / 10,535 |

- No request was recorded as 200 with 0 B: at 0 ms nothing ended during the latency wait. ds-sdk
  and ds-raw were equal in every count.
- At 1,000 and 10,000 the size change is the seventh search, of the empty field: the prompt,
  112 and 113 B in Datastar and 97 and 98 B in htmx. Each pane ended on `widget`: "39 matches" at
  1,000, "50 of 302 matches" at 10,000 and "50 of 3,146 matches" at 100,000.
- An answer of 50 rows was 7,183 to 7,321 B (7.0 to 7.1 KB), and 1,590 to 1,717 B (1.6 to
  1.7 KB) with gzip; `widget` at 100,000 was 7,260 B (1,593 B) in Datastar and 7,245 B (1,591 B)
  in htmx. Datastar's answer is 15 B longer: the rows' `<tbody id="rows">` and `</tbody>` and the
  status line's `role="status"` against htmx's `hx-swap-oob="innerHTML"`. With gzip an answer of
  rows differed by 1 to 4 B, and the prompt, too short for gzip to shrink, by 15 B.
- The pages differ by 331 B, and 72 B with gzip. Datastar's attributes take 441 B: three
  `@get(…)` attributes of 94 to 109 B, each with four `&#39;`, beside three `data-indicator`s,
  `data-show` and the inline style. htmx's attributes and its indicator class take 184 B, the URL
  once on the form. Three copies of the URL and three signals are this column's choice of three
  elements that search, not Datastar's cost: the one-requester variant measured below names the URL
  once and needs one signal, and its page was 1,483 B (717 B) (The forms tried). The Datastar page
  also holds the lab's `<pre id="lab-signals" data-json-signals hidden></pre>` (53 B), lab
  plumbing that every Datastar pane carries.
- Request headers, not counted above, from the wire panel: Datastar sends `Accept`,
  `Datastar-Request` and the `Content-Type` above; htmx sends `Accept`, `HX-Request`,
  `HX-Request-Type`, `HX-Source`, `HX-Target` and `HX-Current-URL`.

### What one change sends

Type `wid`, then choose 1,000 100 ms after the last keystroke:

| column | requests | answers, gzip off / on |
|---|---|---|
| ds-sdk, ds-raw | 2, both `q=wid&size=1000` | 7,227 / 1,598 B each |
| htmx | 1, `q=wid&size=1000` | 7,212 / 1,596 B |

The size searches at once in every column. In Datastar the field's debounced search still ran
200 ms after the last keystroke, the debounce belonging to the field's attribute, and sent the same
search again; at 0 ms both were answered. In htmx the size's `change` cleared the pending delay of
the form's `input` trigger, so one search went. So did the Datastar form with every `data-on` on
the form (The forms tried): the size's `input` event restarted the form's debounce, which then ran
for that event, and its guard dropped it. With `wid` answered, Backspace and `d` within
200 ms sent `q=wid` again in every column: none checks that the text has changed since it last
searched (htmx's `changed` did, and was dropped; The forms tried).

### Cancellations

Type `widget` at 250 ms a character at 500 ms of latency, gzip on and off: each keystroke searched
200 ms after it, while the search before was still in its wait.

- Every column sent 6 searches. The browser reported the first 5 as failed when the next one
  started, about 252 ms after each began, and the 6th, `widget`, was answered after about 505 ms.
  Every pane ended on "50 of 3,146 matches" with "Searching…" hidden.
- The wire inspector recorded each of the 5 as 200 with 0 B at about 251 ms, the same in all three
  columns. They ended during the lab's latency wait, which returns without calling the handler when
  the request ends (`internal/lab/latency.go`), and the inspector records 200 for a handler that
  wrote nothing (`internal/inspect/capture.go:381-383`). The server sent no answer to them.
- Datastar aborted them through `requestCancellation: 'auto'`, htmx through `hx-sync="this:replace"`.

### Out of order

Each of these ran as one script through all three panes, at 500 ms of latency:

- `wi`, a 250 ms wait, latency set to 0, then `dget`: `wi` was still in flight when `widget` started,
  and was aborted; every pane showed "50 of 3,146 matches" for `widget`, and still did 600 ms later.
- `wi`, 210 ms, `d`, 210 ms, `get`: three searches started, about 205, 417 and 633 to 656 ms in,
  before any answer; the first two were aborted and every pane ended on `widget`.
- `wid`, 250 ms, then 1,000 chosen: the size's search aborted the field's, and every pane ended on
  "50 of 68 matches" with `wid` and 1,000 shown, and stayed there.

### Enter, escaping and the live region

- **Enter** in the field, right after typing `wid` and again once its results showed, at 0 ms and
  at 500 ms of latency: in every pane the frame's `location.href` and a property set on its
  `window` survived, and the results ended on `wid`. Datastar sent the submit's search at once and
  the field's debounced one 200 ms later; at 500 ms the second aborted the first. htmx sent one,
  the submit clearing the pending delay.
- **Markup** typed into the field, `<b>&amp;"'`, came back as the text "No products match
  “<b>&amp;"'”." with no element in the status line. `t & t` marked `t &amp; T` inside
  "Quoit & Tansy" in all 50 rows, and `carpenter` showed `<mark>Carpenter</mark>'s`.
- **The live region:** as in Configuration, in all three panes.

### The forms tried

"Lighter" counts the page, the queries and the answers of the Bytes sequence; when gzip off and on
disagree, gzip on decides. Each was built, run through the sequence in the lab, and taken out.

- **Datastar, adopted: the form's fields.** Against signals, the way of Datastar's own example
  (`data-bind:q` on the field, `size` declared as a number in `data-signals:size="100000"` and bound
  to the select, each `@get` sending `datastar={"size":100000,"q":"widget"}`), measured the same
  day: the page was 1,493 B (703 B), 168 B (24 B) less, but the queries came to 339 characters
  against 105 at 100,000, 378 against 105 at 1,000 and 385 against 112 at 10,000. In all, signals
  cost 66, 105 and 105 B more gzip off, and 210, 249 and 249 B more gzip on, at 100,000, 1,000 and
  10,000. The answers were the same.
- **Datastar: an event stream.** The same answer as one `datastar-patch-elements` event: 48 B more
  an answer, 43,760 B against 43,472 B over the 6 answers at 100,000, and 10,027 B against 9,789 B
  with gzip, 238 B more. Not adopted.
- **Datastar: every `data-on` on the form.** `data-on:input__debounce.200ms`, `data-on:change` and
  `data-on:submit`, each with the same `@get`, and one `data-indicator:_searching`, all on the
  form, with nothing on the field or the size and `data-show="$_searching"`. The `input` listener
  runs its search only when `evt.target==el.q` and the `change` listener only when
  `evt.target==el.size`, since both events bubble to the form from either control; `evt` and `el`,
  the element that holds the attribute, are in scope in a `data-on` expression
  ([attributes](https://data-star.dev/reference/attributes), `data-on`). Measured over the
  sequence, its page was 1,644 B (732 B in ds-sdk, 731 B in ds-raw) against 1,661 B (727 B), and
  the searches and answers were the same: 17 B less gzip off and 5 B more gzip on (4 B in ds-raw)
  at every size. It searched and showed "Searching…" as the adopted form does, Enter included, and
  a new size sent one search (What one change sends). Not adopted: with gzip on it is heavier.
- **Datastar: one element that searches.** The field and the size calling `el.form.requestSubmit()`
  and the form alone carrying `@get` and one indicator, `_searching`: at 100,000, 178 B less gzip
  off and 10 B less gzip on, the page 1,483 B (717 B). Not adopted: `requestSubmit` is the
  browser's API, not a Datastar pattern, and no Datastar doc or example routes searches through a
  form's submit.
- **htmx, adopted: the rows as the main swap,** with the status line out of band and `swapEmpty`.
  Against the status line's text as the main swap and `<tbody id="rows" hx-swap-oob="innerHTML">`
  out of band, which needed no `swapEmpty` since the text is never empty: that cost 14, 14 and 8 B
  more gzip off, and 10, 11 and 2 B more gzip on, at 1,000, 10,000 and 100,000, both measured
  without `changed`, as adopted.
- **htmx, adopted: `input delay:200ms`, without `changed`.** With `changed`, once the delay has
  run, the `input` trigger sends nothing when the field holds the value stored the last time that
  trigger searched; it stores the value there and nowhere else (`htmx.js:762-769`). A search from
  another trigger, `submit` or the size's `change`, clears the pending delay (`:813-819`) and
  leaves the stored value behind. Measured with `changed`, in one script per pane at 0 ms: type
  `wid` and wait 700 ms; type `get` and press Enter at once, wait 700 ms; press Backspace three
  times and wait 700 ms. The htmx pane showed `wid` in the field over `widget`'s results, "50 of
  3,146 matches" with `Widget` marked in the first row, having sent no search for `wid`; choosing
  1,000 in place of Enter left `widget`'s "39 matches" at 1,000. Both Datastar panes ended on `wid`
  ("50 of 6,484 matches", and "50 of 68 matches" at 1,000). Without `changed` the htmx pane did
  too. Dropping it saves 8 B on the page, 2 B with gzip, at every size, and costs a search when a
  pause leaves the field's text as it was last searched (What one change sends), as in Datastar.

### htmx's queue setting

Without `hx-sync`, the default `queue first` (`htmx.js:690`) admits one request, queues the next
and drops any after it while one is in flight (`:88-118`). At 500 ms of latency, `wi`, 210 ms, `d`,
210 ms, `get` sent `wi`, queued `wid` and dropped `widget`. `wid` went once `wi` was answered, and
the pane ended on "50 of 6,484 matches", the results for `wid`, with `widget` in the field. The two
Datastar panes, in the same run, ended on `widget`. The other two out-of-order scripts ended right
on the default, later: each search waited for the one before. With `hx-sync="this:replace"` on the
form all three ended right (Out of order).

### The busy indicator

Each library's documented indicator, checked at 500 ms of latency: type `wi`, wait 250 ms, then type
`d`; 100 ms after the second search started, and again after the last answer.

- **htmx** needed only the `htmx-indicator` class on a line inside the form. Every search comes
  from the form, and htmx counts requests on each indicator element, so the aborted search's end
  did not take the class off while the new one ran. "Searching…" showed 100 ms after the second
  search started, and was hidden after its answer.
- **Datastar**, as built, needed a signal for each of its three elements that search.
  `data-indicator` counts only the requests that its own element starts (vendored `datastar.js:9`,
  the `indicator` plugin's `if(c===e)`), and an aborted request ends after the request that
  aborted it has started. With one `_searching` signal on all three elements, the field's search
  aborted by a new size set it false while the size's search ran: type `wid`, wait 250 ms, choose
  1,000, and 100 ms after the size's search started "Searching…" was hidden in both Datastar panes
  and shown in htmx's. With `_typing`, `_sizing` and `_submitting` and `data-show` on any of them,
  it showed in every pane in that check and in the one above, and was hidden after the last
  answer. The need comes from `data-indicator` counting only the requests its own element starts,
  together with the column's three elements that search. In both variants where every search
  comes from the form (The forms tried), one `_searching` signal on the form passed both checks in
  both Datastar panes.
- Neither library tells assistive technology that a search is running; the status line announces
  each result.

### Keystroke timing

The comparison page times each keystroke in the search field until its results are drawn, in each
pane, and shows the timings in a line under it (`Timing: lab.UntilAnswered`). The lab's pane script
(`static/lab/pane.js`) starts the clock at the `input` event's `timeStamp`. It waits until every
request started since that keystroke has ended, as the library reports it. It then stops the clock
in a task posted from the next frame callback, so a sample includes that frame's paint. In Datastar
a request's start and end are the `datastar-fetch` events `started` and `finished`
(`fetch.ts:214`, and `:232` in a `finally`); in htmx they are `htmx:before:request` and
`htmx:finally:request`, paired by `detail.ctx` (`htmx.js:586`, and `:631` in a `finally`).

Each figure is the median of 12 samples from 12 keystrokes, read from the timing lines. One script
ran per latency and size, gzip on. In one pane at a time it chose the size, then typed `widget`,
selected the field's text and typed `widget` again, one character every 200 ms + the latency +
300 ms (500 ms at 0 ms, 700 ms at 200 ms), so each answer was drawn before the next key. Every
keystroke gave a sample, and every sample was at least 200 ms plus the latency. The figures, in
ms, include the 200 ms wait before each search, which every column has by design; the columns
headed "less the wait" leave it out.

| size | column | latency 0 | less the wait | latency 200 ms | less the wait |
|---|---|--:|--:|--:|--:|
| 1,000 | ds-sdk | 212 | 12 | 410 | 210 |
| 1,000 | ds-raw | 219 | 19 | 411 | 211 |
| 1,000 | htmx | 212 | 12 | 421 | 221 |
| 10,000 | ds-sdk | 221 | 21 | 411 | 211 |
| 10,000 | ds-raw | 215 | 15 | 410 | 210 |
| 10,000 | htmx | 221 | 21 | 412 | 212 |
| 100,000 | ds-sdk | 220 | 20 | 412 | 212 |
| 100,000 | ds-raw | 221 | 21 | 412 | 212 |
| 100,000 | htmx | 222 | 22 | 420 | 220 |

- **The requests end at the same time in every column.** In a separate run at 0 ms and 100,000,
  six keystrokes a pane at 500 ms, each library's end event came 206.5 to 212.4 ms after the
  keystroke in every column, within 0.1 ms after the change to the rows where they changed. At
  200 ms, `widget` twice at 700 ms in the htmx and ds-sdk panes, the end events came 406.7 to
  410.9 ms after the keystroke. The rest of a sample is the time from the end event to the task
  after the next paint.
- **The medians differ by less than a frame.** Frames came 16.5 to 16.8 ms apart (120 frame
  callbacks in ds-sdk's pane). In the table, the columns' medians at one size and latency differ
  by 2 to 11 ms. In the table's runs, a pane's 12 samples spanned 3.3 to 14.5 ms from lowest to
  highest (ds-raw at 200 ms and 100,000, 410.1 to 413.4; ds-sdk at 0 ms and 10,000, 208.9 to
  223.4). ds-sdk and ds-raw are served by the same handler. Five runs at 0 ms and 1,000, the
  table's first, all on one build, gave ds-sdk 212, 216, 210, 211 and 224 ms, ds-raw 219, 210,
  223, 222 and 220 ms, and htmx 212, 222, 215, 215 and 212 ms. Where each end event falls against
  the frames is a likely reason for these differences; it was not measured.
- **htmx's indicator fade.** htmx's built-in indicator CSS (`includeIndicatorCSS`, on by default,
  `htmx.js:214-225`) fades the indicator in with `transition: opacity 200ms ease-in`. At 200 ms of
  latency the fade runs until just before the answer. In those 12 keystrokes, the paint came 5.1
  to 21.0 ms after the end event in htmx, two of them 16 ms or more, and 2.6 to 5.9 ms after it in
  ds-sdk. With the transition turned off by a style added in the browser, htmx's were 4.4 to
  6.7 ms. With the same transition added to ds-sdk's "Searching…", its were 4.0 to 18.8 ms, four
  of them 16 ms or more. The requests ended at the same times in both columns; the fade alone
  moved the paint, on some keystrokes by about a frame. htmx's medians at 200 ms in the table,
  421, 412 and 420 ms, are within a frame of Datastar's, 410 to 412 ms.
- **The figures share a thread with the lab.** The three panes, the comparison page (its wire
  panel, drawn as each request arrives, and the timing lines) and the lab's pane script run on one
  main thread. The pane script also reports each pane's client state, at most every 100 ms. In a
  Datastar pane the lab's `#lab-signals` re-renders the page's signals as JSON whenever one changes:
  in 8a, at each search's start and end, when the indicator's signal changes (seen with a mutation
  observer, 201 and 207 ms after a keystroke at 0 ms). The keystroke itself changes no signal, since
  the field is not bound to one.
- **Keystrokes faster than the answers.** At 250 ms a character and 500 ms of latency, the same 12
  keystrokes gave 1 sample and 11 without a sample in every column: each key went down before the
  answer to the one before was drawn. Each column sent 12 searches. The browser reported each of
  the first 11 as failed when the next one started, about 250 ms after it began and before its
  500 ms wait was over; the 12th was answered. The sample, the last keystroke's, was 714, 713 and
  713 ms in ds-sdk, ds-raw and htmx. With `w`, 600 ms, then `i`, at 500 ms of latency, `w`'s answer
  reached the page about 700 ms in, after `i` went down and before `i`'s search started. `w` gave no
  sample, and `i` gave 719, 714 and 713 ms: the earlier answer did not stop `i`'s clock.

### The catalog's benchmarks

`BenchmarkNew` and `BenchmarkSearch` in `internal/domain/catalog`, on the catalog from seed 7:
building the catalog, all three sizes and the index of each category's products that example 9
pages through, and searching 100,000 products for a query that matches most of them (`a`), some
(`wid`) and none (`zzzz`). 8b's `BenchmarkGzipPacked` figures come from another run of the same
command:

```
./build.sh --test -run '^$' -bench 'BenchmarkNew|BenchmarkSearch|BenchmarkGzipPacked' -benchmem \
  ./internal/domain/catalog/
```

```
BenchmarkNew-20           	      16	  65315618 ns/op	72519075 B/op	  600359 allocs/op
BenchmarkSearch/a-20      	    1645	    698801 ns/op	   15712 B/op	       7 allocs/op
BenchmarkSearch/wid-20    	    1107	   1067861 ns/op	   15712 B/op	       7 allocs/op
BenchmarkSearch/zzzz-20   	    1106	   1067114 ns/op	       0 B/op	       0 allocs/op
```

Building the catalog took 65 ms. `BenchmarkIndexCategories` times the category index alone, from
the built products: 1.17 ms, 2,566,424 B and 323 allocations. A search at 100,000 took 0.70 ms
for `a` and 1.07 ms for `wid` and for `zzzz`, a small part of the 200 ms wait before each search.

### Line counts

From the source panel. Every column also uses `internal/domain/catalog`, which the panel names
without counting.

- **ds-sdk and ds-raw:** the same 104 lines (`ds/handlers.go` 26, `ds/views.templ` 78), nothing
  shared.
- **htmx:** 107 lines (`hx/handlers.go` 26, `hx/views.templ` 81).

### One Datastar handler

Both Datastar columns are served by `ds.New`, in the example's `ds` package beside the views; each
column passes its own name, which the handler's log lines carry.

- The handler reads the form's two fields from the query string and answers HTML. Neither needs
  datastar-go v1.2.2, which reads signals and writes event streams: there is nothing for an SDK
  column to call, and a copy of the handler in each column would differ only in that name.
- The forms that would give the SDK work were measured heavier (The forms tried). Signals in, the
  way of Datastar's own example, cost 66, 105 and 105 B more gzip off and 210, 249 and 249 B more
  gzip on, at 100,000, 1,000 and 10,000. An event stream out cost 48 B more an answer, 238 B more
  with gzip over the 6 answers at 100,000.
- So "the SDK against the standard library" has nothing to compare in this example.
- `TestExample` sends both columns the page, matches, a no-match with markup, a size not offered
  and a search with no fields: every answer has the same status, Content-Type and body, the pages
  differing only in the column's name, and both columns list the same own files. A failed write of
  an answer is logged with the column's name, unless the client has gone (`TestWriteFailureLogged`
  in `ds`, run for both names, and in `hx`).
