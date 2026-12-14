The catalog of example 8a, searched in the browser. The page downloads the chosen size's catalog
once, packed by column as JSON, decodes it, and searches it at every keystroke with no request.
Every keystroke shows the results, the first 50 with the match marked, and the time the search
took. A line of facts says how the catalog came: the bytes downloaded or "from the browser cache",
the time to load it, and the two decode times, parsing the JSON and building the search text.
Every column searches the one catalog `examples.All` makes from the seed, as in 8a.

The page looks like 8a's: the field, the size (100,000 chosen), the status line
`<p id="status" role="status">` and a table whose body is `<tbody id="rows">`, with the facts line
added above the status line. There is no form: nothing is submitted. All three columns load one
shared script, `catalog-search.js`, which exposes one global, `CatalogSearch.show(q, size)`. It
fetches, decodes, searches and draws, with DOM methods and `textContent`, and takes the same
search steps as 8a's server, so both show the same results. Each library only calls `show` with
the field's text and the size. Each size's `<option>` names its catalog's URL in `data-url`:
`<pane base>/catalog/<size>-<first 16 hex digits of the body's SHA-256>.json`, which both
handlers serve from one small shared package, `catalogfile`.

## Configuration

**Every column.** The catalog's URL changes whenever its content does, so it is served with
`Cache-Control: public, max-age=31536000, immutable` and `Content-Type: application/json`. Any
other file name under `/catalog/` gives 404, so a stale or hand-made name never gets another
catalog that the browser would keep for a year. One table of names, in `catalogfiletest`, is run
against `catalogfile`'s handler and against each column's (`TestHandler`, and `TestCatalogURLs`
in `ds` and `hx`): a wrong hash, another size's hash, an unknown size, `<size>.json` and others.
`TestURL` checks the URL each size's `<option>` names, and `""` for a size not offered. The
handler sends the body uncompressed and the lab's compression switch applies to it, gzip at the
default level, as to every answer. No library setting replaces a default in either column.

The status line, the live region, holds one of four lines: the prompt, the count, the no-match
line, or "Could not load the catalog: <reason>." when the chosen size's catalog failed to load.
Loading shows in the facts line alone, outside the live region. A catalog that failed to load is
asked for again at the next keystroke, or when its size is chosen again; while that load is in
flight no other starts, and after a keystroke the failure stays in both lines until it ends.

**Datastar.** The field is bound to the local signal `_q` and the size to `_size`, and the
results' table calls the shared script:

```html
<input type="search" data-bind:_q/>
<select data-bind:_size>…</select>
<table class="search-results" data-effect="CatalogSearch.show($_q, $_size)">
```

- `data-bind` with no signal declared creates the signal from the element's value (vendored
  `datastar.js`, the `bind` plugin's `M([[r,s.c(e,typeof i)]],{ifMissing:!0})`). A search input
  binds on `input` (`default:c=on(!0,"input")`) and a select on `change` (`c=jn()`).
- `data-effect` runs its expression when the page starts and again whenever a signal it reads
  changes (the `effect` plugin, `apply:({rx:e})=>A(e)`). It comes after both bindings in the page,
  so its first run reads the field's and the size's values; the first call loaded 100,000 with no
  error in either Datastar pane.
- The `_` prefix keeps both signals out of requests, although none is sent. The catalog is never
  a signal. `data-url` is not a Datastar attribute and Datastar leaves it alone; the consoles
  stayed empty.

**htmx.** One attribute on the bar that holds both controls:

```html
<div class="search-bar" hx-on="load, input -> CatalogSearch.show(find('input').value, find('select').value)">
```

- `hx-on`'s extended form takes `hx-trigger`'s event grammar and `->`
  ([hx-on](https://four.htmx.org/reference/attributes/hx-on); `htmx.org@4.0.2 dist/htmx.js:1724-1756`).
  `load` is a synthetic event that htmx fires as soon as it processes the element (`:852-855`).
  htmx starts on `DOMContentLoaded` (`:178`), after the shell's deferred `catalog-search.js` has
  run. `input` is the
  browser's event, bubbling from the field and from the select, which fires `input` as well as
  `change` when its value changes.
- `find()` is one of htmx's methods, in scope in `hx-on` code
  ([The `hx-on:*` Attributes](https://four.htmx.org/docs/#the-hx-on-attributes), "htmx methods";
  `:890-904`). There `find(selector)` starts from the element that holds `hx-on` (`:894-900`),
  but a plain selector still searches the whole document (`:1950-1953`), which holds one input
  and one select.
- The handler runs as an async function (`:911-925`, `:1728-1731`); `show` has no `await`, so the
  search runs inside the `input` event's dispatch. An error in it becomes an `htmx:error` event
  (`:1732-1733`); none occurred.

No code was copied from either library's examples. The patterns followed are the libraries'
references for these attributes: Datastar's
[`data-bind` and `data-effect`](https://data-star.dev/reference/attributes) and htmx's
[`hx-on`](https://four.htmx.org/reference/attributes/hx-on).

## Findings

Observed in the lab in headless Brave over HTTP/2, on 127.0.0.1 with the lab's certificate, gzip
on and 0 ms of latency unless stated. Each check was one Playwright script typing through the
keyboard into the focused field, setting the latency from the page with `POST /lab/prefs`, and
starting from an empty cache (a fresh browser profile or a new browser context) wherever the
cache mattered. Bytes are the wire inspector's counts of response bodies
(`/lab/stream/browsersearch`); load times, transfer sizes and the cache are the browser's
Resource Timing entries, as the facts line shows them. The consoles stayed empty in every pane
through every check but the two failed-load checks, where the browser logged each forced failure.

### Bytes

Every column downloads the same catalogs. In each pane: open the page (which loads 100,000),
choose the size (its catalog, unless 100,000), then type `widget` at 250 ms a character. No
keystroke sent a request in any column. Bytes gzip off / gzip on:

| size | column | requests | page | catalogs | all of it |
|---|---|--:|---|---|---|
| 1,000 | ds-sdk, ds-raw | 3 | 1,637 / 736 | 5,095,341 / 1,304,779 | 5,096,978 / 1,305,515 |
| 1,000 | htmx | 3 | 1,566 / 708 | 5,095,341 / 1,304,779 | 5,096,907 / 1,305,487 |
| 10,000 | ds-sdk, ds-raw | 3 | 1,637 / 736 | 5,548,962 / 1,422,033 | 5,550,599 / 1,422,769 |
| 10,000 | htmx | 3 | 1,566 / 708 | 5,548,962 / 1,422,033 | 5,550,528 / 1,422,741 |
| 100,000 | ds-sdk, ds-raw | 2 | 1,637 / 736 | 5,044,354 / 1,289,405 | 5,045,991 / 1,290,141 |
| 100,000 | htmx | 2 | 1,566 / 708 | 5,044,354 / 1,289,405 | 5,045,920 / 1,290,113 |

Each catalog alone. "Raw" and "lab gzip" are this lab's catalog (seed 1), the inspector's
counts; the browser's `transferSize` adds 300 B of headers. The last three columns are
`BenchmarkGzipPacked` in `internal/domain/catalog`, which compresses each size's packed catalog
at gzip's default and best levels. Its catalog comes from seed 7, so its raw sizes differ
slightly:

| size | raw | lab gzip | transferSize | seed 7 raw | default level | best level |
|---|--:|--:|--:|--:|--:|--:|
| 1,000 | 50,987 | 15,374 | 15,674 | 51,050 | 15,414 | 14,666 |
| 10,000 | 504,608 | 132,628 | 132,928 | 505,190 | 133,066 | 125,373 |
| 100,000 | 5,044,354 | 1,289,405 | 1,289,705 | 5,042,675 | 1,289,590 | 1,163,650 |

- In the benchmark, one compression at gzip's best level took 1.60, 34.4 and 420 ms at 1,000,
  10,000 and 100,000, and gave 4.9, 5.8 and 9.8% fewer bytes than the default level, which took
  0.50, 3.52 and 31.8 ms. The lab compresses each answer as it sends it, at the default level. A
  file compressed once, ahead of time, costs that time once, not at every download.
- The pages differ by 71 B, and 28 B with gzip. The wiring takes 75 B in Datastar (`data-bind:_q`
  13, `data-bind:_size` 16, `data-effect` 46) and 85 B in htmx (`hx-on`). The rest is the page
  shells: the library's `<script>` tags and `pane.js`'s `data-library` value, 22 B more in
  Datastar; the lab's `<pre id="lab-signals" data-json-signals hidden></pre>`, 53 B of lab
  plumbing every Datastar pane carries; and the column's name in the three catalog URLs, 2 B
  each.
- The page starts at 100,000, so a first visit that chooses 1,000 or 10,000 downloads 100,000
  too.

### Load, decode and search

Three runs at each latency, each in a new browser context (an empty cache). In each pane: wait for
100,000, type `widget`, then choose 10,000 and then 1,000. At each size, read the facts and
`widget`'s search time, then type `a` and read its search time. Ranges over all three columns, in
ms:

| latency | size | load | JSON parsed | search text built | all three | `widget` | `a` |
|---|---|--:|--:|--:|--:|--:|--:|
| 0 | 1,000 | 2–4 | 0.1 | 0.1–0.2 | 2.2–4.3 | 0.0–0.1 | 0.0–0.1 |
| 0 | 10,000 | 7–9 | 0.5–1.1 | 1.0–1.8 | 8.7–10.7 | 0.2–0.4 | 0.1–0.3 |
| 0 | 100,000 | 48–58 | 9.1–13.6 | 15.4–19.7 | 74.8–86.5 | 2.0–3.0 | 1.2–2.4 |
| 200 | 1,000 | 203–204 | 0.0–0.1 | 0.1–0.3 | 203.2–204.4 | 0.0–0.1 | 0.0–0.2 |
| 200 | 10,000 | 207–209 | 0.6–1.0 | 1.0–1.9 | 208.6–210.9 | 0.2–0.4 | 0.2–0.3 |
| 200 | 100,000 | 247–251 | 8.9–12.9 | 15.1–18.5 | 272.7–279.7 | 2.0–3.2 | 1.2–2.0 |

- "All three" is each run's load, parse and build added up: how long after its request began the
  catalog could be searched.
- The columns run the same script, and no column's range stood apart from the others' run to run.
- **From the browser cache.** On a fresh profile each pane loaded 100,000 once, 1,289,705 B
  downloaded, and the server saw one catalog request per pane. On a reload every pane showed "from
  the browser cache" (`transferSize` 0) and the server saw no catalog request. Loading took 22, 26
  and 22 ms in ds-sdk, ds-raw and htmx, parsing 15.6, 7.1 and 7.0 ms and building the search text
  17.0, 13.1 and 7.7 ms: 32.6, 20.2 and 14.7 ms of decoding.

### Same results as 8a

8a and 8b side by side in two tabs. At each size, for each query, the script entered the query in
every pane of both (select all, Backspace, then the text inserted), waited 800 ms for 8a's 200 ms
wait and answer, and read the status line and the first ten rows: each cell's text, the mark's
text and which cell holds it. It compared each 8b pane with 8a's pane of the same library.

- The queries: `WIDGET`; `  widget  `; `é`; `İ`; `K` (U+212A); `k`; `wid` led by U+00A0 and by
  U+FEFF; `wid<TAB>get`; `<TAB>  wid <U+0001> `; 150 U+1F600; 99 `a` then U+0001 and `bz`; `ab`
  75 times; `a` 150 times; `PN-0000316`; `a`; `<b>&amp;"'`; `'s`; `carpenter`; `t & t`; `zzzz`;
  `widget<U+001F>x`; `wid`; the empty field; three spaces.
- All 225 comparisons (25 queries, 3 sizes, 3 libraries) were equal, and every field held what was
  typed. At 100,000: `é`, `İ`, `K`, `wid` led by U+00A0 or U+FEFF and `zzzz` matched nothing; `k`
  gave "50 of 65,815 matches"; `wid<TAB>get` gave `widget`'s "50 of 3,146 matches"; `a` gave "50
  of 93,587 matches"; each 150-character query echoed its first 100 code points in the no-match
  line.

### A late catalog, typing while it loads, a failed load

- **A late catalog**, on a fresh profile. The script read each pane's 1,000 URL from a `fetch` of
  the pane's page and fetched it, so that only 1,000 was cached. It then opened the comparison page
  at 500 ms of latency. In each pane, once "Loading 100,000 products…" showed, it chose 1,000 and
  typed `wid`. In every pane, by its own clock, the 100,000 request ran from 548 to 1,098 ms
  (ds-sdk), 558 to 1,106 (ds-raw) and 554 to 1,102 (htmx). 1,000 came from the cache in 1 or 2 ms,
  and its "50 of 68 matches" showed at 639, 686 and 725 ms, while 100,000 was still on its way.
  Nothing changed the status line after the 100,000 answer arrived: every pane still showed "50 of
  68 matches" at 1,000 a second and a half later.
- **Typing while it loads**, on a fresh profile at 500 ms of latency: `wid` typed into each pane
  while the 100,000 catalog was on its way. The field held `wid` with no rows under the prompt
  until the catalog arrived. Then each pane's one change to the status line was "50 of 6,484
  matches", 72, 138 and 105 ms after its response ended in ds-sdk, ds-raw and htmx. The browser
  reported the three catalog requests finished within 18 ms of each other; the spread of 72 to
  138 ms fits the panes decoding them one after another on the page's one thread.
- **A failed load**, in a new browser context with the 1,000 catalog's request made to fail by
  the script, once aborted with `wid` in the field and once answered 404 with the field empty.
  In every pane the facts line and the status line, the live region, both read "Could not load
  the catalog: Failed to fetch." or "Could not load the catalog: the server answered 404.", with
  no rows. Typing `g` after the abort asked for 1,000 again, which failed again, and the failure
  stayed. With the request let through, choosing 100,000 and then 1,000 again loaded it: the
  status line showed "50 of 6,484 matches" at 100,000 and then `widg`'s "50 of 68 matches" at
  1,000, and after the 404 the prompt for 1,000. A mutation observer on each status line saw the
  sequence prompt, failure, the 100,000 line, then the 1,000 prompt and its count (or the prompt
  alone, after the 404). `CatalogSearch.show('wid', 7)`, a size the page names no catalog for,
  showed "Could not load the catalog: the page names no catalog of 7 products." in both lines.
- **A keystroke retries a failed load.** In a new browser context, with `wid` typed and 1,000
  chosen, the 1,000 catalog's request was aborted; then the request was let through and the latency
  set to 500 ms. In every pane, typing `g` started one request for 1,000, and `e` typed 100 ms later
  started none. 309 to 311 ms after `g`, with that request still in flight by the browser's request
  events, the facts line and the status line both still read the failure, with no rows. When it
  ended, 505 to 507 ms after `g`, the status line showed `widge`'s "50 of 68 matches", with rows,
  and the facts line "Loaded 1,000 products in 503 ms". The mutation observer saw the failure, then
  the count.
- In both checks the status line kept its node and its `role="status"` throughout. The browser
  logged each forced failure and nothing else. The loading line stays in the facts line, so a
  screen reader is not told that a catalog is loading, only that it failed.

### Enter, escaping, empty answers and the live region

- **Enter** in the field, right after typing `wid` and again after typing `get`, at 0 ms and at
  500 ms of latency: in every pane the frame's `location.href` and a property set on its `window`
  survived, no frame navigated, and the results ended on `widget`. The page has no form, so Enter
  does nothing.
- **Markup** typed into the field, `<b>&amp;"'`, showed as typed in "No products match
  “<b>&amp;"'”.", with no element in the status line. `t & t` marked `t & T` in "Quoit & Tansy",
  the cell's HTML `Quoi<mark>t &amp; T</mark>ansy`, in every row at every size; `carpenter` showed
  `<mark>Carpenter</mark>'s`.
- **Empty answers.** With `wid`'s 50 rows showing, clearing the field left no row and the prompt.
  `zzzz` left no row and "No products match “zzzz”.", which stayed when 1,000 was chosen. A
  property set on the status line was still there after each, and after a count at 1,000 and
  Enter, with `role="status"` on it. The script writes the status line's text only when it changes.

### The forms tried

The pages are the only part of the Bytes sequence that the wiring changes: the catalogs are the
same in every column, and no keystroke sends a request. Each form was built, checked to search,
measured, and taken out. Page bytes gzip off / on:

| column | form | page | against the adopted |
|---|---|---|---|
| ds-sdk, ds-raw | adopted: two `data-bind`s and `data-effect` on the table | 1,637 / 736 | |
| ds-sdk, ds-raw | the signals declared, `data-signals="{_q: '', _size: '100000'}"` on `<main>`, with the effect there | 1,678 / 764 (763 in ds-raw) | +41 / +28 (+27) |
| htmx | adopted: `hx-on="load, input -> …"` on the bar | 1,566 / 708 | |
| htmx | `hx-on:load="…"` and `hx-on:input="…"`, the call written twice | 1,632 / 711 | +66 / +3 |
| htmx | `find('find input')` and `find('find select')`, scoped to the bar | 1,576 / 711 | +10 / +3 |
| htmx | `hx-live="CatalogSearch.show(q('input').value, q('select').value)"` with the hx-live extension: the page, and the page with the extension's script | 1,609 / 709; 16,541 / 15,641 | +43 / +1; +14,975 / +14,933 |
| htmx | no htmx attribute: a plain `<script>` that adds an `input` listener to the bar and calls `show` once, on `DOMContentLoaded` | 1,776 / 799 | +210 / +91 |

- **Scoped `find`.** `find input` searches only inside the element that holds `hx-on`
  (`htmx.js:1914-1915`), so a second field elsewhere on the page could not be picked up. The
  page has one input and one select, so the plain selectors find the same elements 10 B sooner.
  It searched as the adopted form does ("50 of 6,484 matches" for `wid` in the bytes check).
  Not adopted.
- **hx-live** is htmx 4's reactive extension
  ([hx-live](https://four.htmx.org/extensions/hx-live)), the nearest to Datastar's `data-effect`.
  Beyond its page bytes it loads a 14,932 B script. The lab serves `/static/` files as they are,
  whatever its compression switch, so the script is 14,932 B with gzip on as well; a server that
  compressed it at gzip's default level would send 5,712 B (gzip, level 6), the page and script
  then 6,421 B, still 5,713 B more than the adopted page. It reruns its expressions after an
  `input` event only once its `live.inputDebounce` has passed, 100 ms by default. Measured with a
  mutation observer, at 100,000 and `widget` typed at 500 ms a character: each search drew 103.0
  to 104.8 ms after its keystroke with hx-live, and 2.8 to 3.3 ms with the adopted `hx-on`; the
  Datastar panes took 3.1 to 5.1 ms in both runs. The lab's keystroke timing stops at the frame
  after the keystroke, so with hx-live it read a median of 2 ms (1.6 to 11.3), before the search
  had run: that mode cannot time a debounced search. Not adopted.
- A plain script is the wiring with no library. In htmx's column it costs 210 B more than
  `hx-on`, and 91 B more with gzip.

### The Web Worker

The search would move into a Web Worker only if a keystroke over 100,000 products took more than
about 16 ms. At 100,000, five keystrokes each in every pane at 0 ms, the search times the page
showed:

| query | ds-sdk | ds-raw | htmx |
|---|--:|--:|--:|
| `a`, 50 of 93,587 | 1.3–1.7 | 1.3–1.8 | 1.3–1.9 |
| `widget`, 50 of 3,146 | 3.6–4.3 | 2.5–4.2 | 2.6–3.0 |
| `widget` and 94 `q`, 100 characters, no match | 0.5 | 0.3–0.4 | 0.4 |
| `zzzz`, no match | 2.0–2.1 | 2.0–3.5 | 1.9–2.1 |

The worst was 4.3 ms, so the search stays on the page's thread, and 8b's keystroke timing is
`lab.UntilNextFrame`. The 100-character query is longer than every product's search text, so it can
match nothing: over the 100,000 catalog file, a product's SKU, name, brand and category with the
three separators come to 73 characters at most and 49.7 on average.

### Keystroke timing

The comparison page times each keystroke in the search field until the next frame has been
painted, in each pane (`Timing: lab.UntilNextFrame`). The lab's pane script (`static/lab/pane.js`)
starts the clock at the `input` event's `timeStamp`. The keystroke's handlers run, including the
search and the drawing. The clock stops in a task posted from the next frame callback, so a sample
includes that frame's paint. No request is involved, so the libraries' request events play no
part. The clock stops at the next frame whether the keystroke drew anything or not
(`static/lab/pane.js:303`), so a keystroke while the catalog loads, or after it failed to load,
still gives a sample: its handlers and that frame alone.

Each figure is the median of 12 samples from 12 keystrokes, read from the timing lines, at 8a's
pace. One script ran per latency and size, gzip on. In one pane at a time it chose the size and
waited for its catalog. It then typed `widget`, selected the field's text and typed `widget`
again, one character every 200 ms + the latency + 300 ms (500 ms at 0 ms, 700 ms at 200 ms).
Every keystroke gave a sample, and no pane made a request while typing. 8a's figures, from its
notes, are given beside them. The "less the wait" columns leave out the 200 ms 8a waits before
each search.

| size | column | 8b, latency 0 | 8b, latency 200 ms | 8a, latency 0 | less the wait | 8a, latency 200 ms | less the wait |
|---|---|--:|--:|--:|--:|--:|--:|
| 1,000 | ds-sdk | 6 | 5 | 212 | 12 | 410 | 210 |
| 1,000 | ds-raw | 6 | 6 | 219 | 19 | 411 | 211 |
| 1,000 | htmx | 5 | 5 | 212 | 12 | 421 | 221 |
| 10,000 | ds-sdk | 6 | 6 | 221 | 21 | 411 | 211 |
| 10,000 | ds-raw | 6 | 6 | 215 | 15 | 410 | 210 |
| 10,000 | htmx | 6 | 6 | 221 | 21 | 412 | 212 |
| 100,000 | ds-sdk | 8 | 7 | 220 | 20 | 412 | 212 |
| 100,000 | ds-raw | 8 | 8 | 221 | 21 | 412 | 212 |
| 100,000 | htmx | 8 | 8 | 222 | 22 | 420 | 220 |

- In 8b the latency changes nothing after the catalog has loaded: each pane's median at 200 ms
  was within 1 ms of its median at 0 ms. Across all six runs, a pane's samples ran from 4.1 to
  18.4 ms, and the columns' medians at one size and latency differ by 1 ms at most.
- At 100,000 a pane's median is 2 to 3 ms longer than at 1,000, about the search's time there.
- **The figures share a thread with the lab.** The three panes, the comparison page (its wire
  panel and timing lines) and the lab's pane script run on one main thread. In 8b's Datastar panes
  the lab's `#lab-signals` re-renders the page's signals as JSON at every keystroke, since the
  field is bound to `_q`. A mutation observer on it saw one change per keystroke and one per size
  chosen in both Datastar panes, its callback running 3.2 to 5.1 ms after a keystroke's `input`
  event and 0.9 and 1.1 ms after a size was chosen: times that include the whole dispatch of the
  event, the binding, the effect, the search and the drawing, not the re-render alone. The htmx
  pane has no signals. The Datastar and htmx medians above are within 1 ms of each other.

### Line counts

From the source panel. Every column also uses `internal/domain/catalog`, which the panel names
without counting.

- **Every column:** 49 lines of its own (`handlers.go` 19, `views.templ` 30, in `ds` for ds-sdk
  and ds-raw and in `hx` for htmx), and 226 shared: `catalogfile.go` 36 and `catalog-search.js`
  190.
- 8a's columns have 104 (Datastar) and 107 (htmx) lines of their own and share none. Its search
  runs in the domain package, in Go.

### What each library contributes

- **Datastar** keeps the field's text and the size in signals and reruns one expression when
  either changes: two `data-bind`s and a `data-effect`. It sends no request.
- **htmx** calls one expression on its `load` event and on every `input` event that reaches the
  bar, with `find()` from its API in scope: one `hx-on`. Its requests, swaps and queues have
  nothing to do.
- **Neither** fetches, decodes, searches or draws. `catalog-search.js` does all of it, the same
  file in every column. The wiring is 75 B in Datastar and 85 B in htmx.

### One Datastar handler

Both Datastar columns are served by `ds.New`, in the example's `ds` package beside the views; each
column passes its own name, which the handler's log lines carry.

- The handler serves the page and the catalog files. It reads no signal and sends no event, so
  datastar-go v1.2.2 has nothing to do: there is nothing for an SDK column to call, and a copy of
  the handler in each column would differ only in that name.
- So "the SDK against the standard library" has nothing to compare in this example.
- `TestExample` sends both columns the page and a catalog URL: the answers have the same status,
  Content-Type and body, the pages differing only in the column's name. Both columns list the
  same own files. A failed write of a page or a catalog is logged with the column's name, unless
  the client has gone (`TestWriteFailureLogged` in `ds`, run for both names, and in `hx`).

### 8a against 8b

- **Per keystroke, 8b draws sooner at every size and latency measured.** Once its catalog is in
  the page, its medians were 5 to 8 ms. 8a's were 212 to 222 ms at 0 ms and 410 to 421 ms at
  200 ms; without its 200 ms wait, 12 to 22 ms and 210 to 221 ms. The lab found no size or
  latency at which 8a drew a keystroke's results sooner. In 8b the latency changed nothing per
  keystroke; in 8a every search pays it.
- **The first visit costs 8b the 100,000 catalog,** whatever size is then chosen. That is
  1,289,705 B over the wire with the lab's gzip (5,044,354 B raw, 1,163,650 B at gzip's best
  level for seed 7's catalog). 8a's answer of 50 rows is 1,590 to 1,717 B, 1.6 to 1.7 KB (KB
  means 1,024 B), with gzip, so the catalog weighs as much as 751 to 811 of them. On this machine
  the catalog could be searched 74.8 to 86.5 ms after its request began at 0 ms of latency, and
  272.7 to 279.7 ms after at 200 ms. Text typed meanwhile is searched when it arrives. Smaller
  sizes cost less but come after 100,000: 15,374 B and 2.2 to 4.3 ms for 1,000, and 132,628 B and
  8.7 to 10.7 ms for 10,000, at 0 ms.
- **Later visits cost 8b no catalog bytes**, as long as the browser keeps the file: 22 to 26 ms
  from the cache, then parsing and building the search text again, 14.7 to 32.6 ms at 100,000
  (each pane's reload, From the browser cache). 8a costs the same on every visit: 1.6 to 1.7 KB
  with gzip and its latency for every search.
