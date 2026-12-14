Four tabs of made-up products, Kitchen, Garden, Office and Outdoor, each a category of the
100,000-product catalog that `examples.All` makes from the seed and that 8a and 8b search. Each
tab's panel is a scroll box, 60% of the pane's height, holding a table of SKU, name, brand, price
and stock, formatted as in 8a. The page arrives with Kitchen selected and its first 25 rows; another
tab loads its first 25 rows when it is first opened, and a tab opened before shows at once, with no
request. When the end of a panel's rows scrolls into view the next 25 load, and if the end is still
in view after a load the next load follows without scrolling. Below each box is the panel's live
region, `<span role="status">`, holding the count line, "Showing 25 of 4,867 Kitchen products.",
and at the end "All 4,867 Kitchen products shown."; the "Loading more…" line is in the box,
outside the live region. A load whose request fails shows "Could not load more Kitchen products."
in its place, with a Try again button that loads the rows that failed. The tabs follow the WAI-ARIA
tabs pattern with automatic activation: Left and Right select the tab before or after the focused
one, wrapping, and Home and End the first and the last, with focus following. Which tab shows is
the page's own state, so a reload returns to Kitchen. The server keeps nothing per session: a load
names the category and the offset of the first row it wants, `GET …/rows/Kitchen?offset=25`, and
the state panel shows the catalog, read-only and shared by every column. The styles are in
`components.css`, beside the search results' rules they share.

## Configuration

**Both columns.**

- All four panels are in the page from the start, the three not yet opened empty, and the browser
  shows one and hides the others. Each panel's rows end in the line that loads more, so an empty
  panel's line asks for its first rows the first time the panel shows: in a hidden panel the line
  is not rendered and never intersects, and no request named another category until its tab was
  opened (Tabs, below).
- The count line is `<span id="kitchen-count">` inside the live region, and each answer replaces
  it by its id, a morph in Datastar and an out-of-band swap in htmx. The live region, its parent,
  stays the same element; the failure check compared the node before the failure and after the
  rows that Try again loaded, in every pane.
- A failed load puts `hidden` on the line that loads more, and CSS shows the failure line and
  Try again in place of the count: `[role="tabpanel"]:has(.scroll-more[hidden])`. A line that is
  not rendered cannot fire, so scrolling sends nothing while the failure shows. Try again sends the
  load itself, and its answer brings in the next line without `hidden`, which brings the count
  back. A build whose Try again only showed the line again, for its observer to send the load,
  failed in both Datastar panes: with the line hidden, the end of the box is the last row, so the
  line came back just below the box's fold and sent nothing until the box was scrolled further.
- The box carries `tabindex="0"`, so that the keyboard can reach it and scroll it.
- Requests the page never sends: a category that is not one of the four tabs gives 404,
  `no such tab`; an offset that is negative, not a whole number, or past the category's total gives
  400, `offset must be a whole number from 0 to 4867`. An offset equal to the total gives 200 with no
  rows and the "All … shown." line. These are plain-text answers from `http.Error`, with the same
  status in every column (each column's `TestHandMade`; and with curl against the server).

**Datastar.** One setting replaces a default: a load is not retried, `retryMaxCount: 0` in place
of 10.

- Tabs: `data-signals="{_tab: 0}"` on `<main>`, the index of the selected tab, a local signal that
  requests leave out. Each tab carries `data-attr:aria-selected="String($_tab == 0)"`,
  `data-attr:tabindex="$_tab == 0 ? 0 : -1"` and `data-on:click="$_tab = 0"`; each panel
  `data-show="$_tab == 0"`, and every panel but the first `style="display: none"`, which the docs
  advise "to prevent flickering of the element before Datastar has processed the DOM"
  ([attributes](https://data-star.dev/reference/attributes), `data-show`). `String(…)` is there
  because `data-attr` writes `true` as an empty attribute and removes one that is `false` (read
  from source, `library/src/plugins/attributes/attr.ts:15-18`), and `aria-selected` takes `"true"`
  and `"false"`. The tablist's `data-on:keydown` maps the key to an index, wraps it, sets `$_tab`
  and focuses that tab.
- The line that loads more:
  `<p id="kitchen-more" class="scroll-more" data-on-intersect="@get('…/rows/Kitchen?offset=25', {retryMaxCount: 0})">`,
  after the table, as Datastar's [infinite scroll](https://data-star.dev/examples/infinite_scroll)
  example puts its `data-on-intersect` element after its table. An answer is two
  `datastar-patch-elements` events: the rows, appended to `#kitchen-rows` (`selector
  #kitchen-rows`, `mode append`, as the example's answer appends its rows); then the count line and
  the next line that loads more, morphed by their ids. At the end the second event holds the count
  line alone, and a third removes `#kitchen-more`.
- The example keeps the offset in signals, `{offset: 10, limit: 10}`, which each answer patches,
  and never sends its line again. Here the offset is in the line's URL, and each answer morphs the
  line with the next offset. A changed attribute value gives the line a new observer (read from
  source, `library/src/engine/engine.ts:216-241`), and a new observer reports at once when the
  line is in view, so a pane taller than a page of rows keeps loading (Loads in a tall pane). The
  example's unchanged line, still in view after an append, does not fire again (Two checks of the
  triggers).
- `retryMaxCount: 0` on both `@get`s. By default `@get` retries "on network errors only", up to
  10 times, waiting 1 s and then twice as long each time, up to 30 s
  ([actions](https://data-star.dev/reference/actions): `retry`, `retryInterval`, `retryScaler`,
  `retryMaxWait`, `retryMaxCount`). With the default, a load killed while it waited was sent again
  1 s later, and its answer brought the rows (Datastar's default retries, below). The failure line
  would show only once ten retries had failed, after waits of 181 s in all (counted, not run), with
  nothing on the page meanwhile but the line that loads more. With `retryMaxCount: 0` the first
  failure ends the load: Datastar dispatches `retries-failed` on the document with the element
  that sent the request (read from source, `library/src/plugins/actions/fetch.ts:545-547`,
  `:254-259`), and each panel listens for it with
  `data-on:datastar-fetch="evt.detail.type == 'retries-failed' && el.contains(evt.detail.el) && (el.querySelector('.scroll-more').hidden = true)"`;
  a `data-on` for `datastar-fetch` listens on the document
  (`library/src/plugins/attributes/on.ts:54-59`).
- Try again: `data-on:click="@get('…/rows/Kitchen?offset=' + document.getElementById('kitchen-rows').rows.length, {retryMaxCount: 0})"`.
  The rows shown are the offset the failed load began at; the answer is the line's.
- `requestCancellation` stays `'auto'`: a second `@get` to the same URL aborts the first (read from
  source, `library/src/plugins/actions/fetch.ts:51-62`). The line fires each time it comes into
  view, so when it leaves and comes back while its load is open the second request replaces the
  first, and the rows still come once (Loads that fire twice).

**htmx.** One setting replaces a default, the swap, as the pattern sets it.

- The line that loads more is the table's last row,
  `<tr class="scroll-more" hx-get="…/rows/Kitchen?offset=25" hx-trigger="revealed" hx-swap="outerHTML"><td colspan="5">Loading more…</td></tr>`,
  after htmx's [infinite scroll](https://four.htmx.org/patterns/infinite-scroll/) pattern, whose
  answer is the next rows and a new last row, with none on the last page. `outerHTML` replaces the
  default `innerHTML`, which would put the rows inside the row. The answer adds the count line out
  of band, `<span id="kitchen-count" hx-swap-oob="true">`.
- `revealed`, as in the pattern's code. The pattern says to use `intersect once` "if your container
  has `overflow-y: scroll`", and its live demo does, in a 300 px box; in 4.0.2 both use the same
  IntersectionObserver with the same options, and `revealed` disconnects it after its first entry
  (read from source, `htmx.org@4.0.2 dist/htmx.js:823-840`). In a 300 px box, a row below the box's
  fold fired neither until the box scrolled (Two checks of the triggers), and `intersect once`
  measured heavier (The forms tried).
- Tabs: the tablist's
  `hx-on:click="let t = event.target.closest('[role=tab]'); if (t) for (let b of this.children) { … }"`
  sets every tab's `aria-selected` and `tabIndex`, and every panel's `hidden`, from the tab
  clicked. Its `hx-on:keydown` focuses and clicks the tab before or after the focused one, or the
  first or last, as the [tabs](https://four.htmx.org/patterns/tabs/) pattern's keydown does
  (`tabs.indexOf(document.activeElement)`, wrapping, then `next.focus(); next.click()`). Every
  panel but the first starts `hidden`.
- A failed load: htmx does not retry. On a network error it triggers `htmx:error` on the row, which
  bubbles, and logs it at error level (read from source, `dist/htmx.js:620-622`, `:1513-1519`).
  Each panel's `hx-on::error="event.target.hidden = true"` hides the row.
- Try again:
  `hx-on:click="let m = this.closest('[role=tabpanel]').querySelector('.scroll-more'); htmx.ajax('GET', m.getAttribute('hx-get'), {source: m})"`,
  the row's own request with the row as its source, so the row's `hx-swap` applies and the answer
  takes its place (`dist/htmx.js:1599-1624`).
- `hx-sync` keeps its default, `queue first` (`dist/htmx.js:689-692`): `revealed` sends one request
  per row, and nothing was queued.

**The tabs depart from both libraries' tab examples.** Both keep the selected tab on the server.
Datastar's [lazy tabs](https://data-star.dev/examples/lazy_tabs) fetch the tablist and the panel
on every click, `data-on:click="@get('/examples/lazy_tabs/0')"`; htmx's tabs pattern is
"server-driven": "Each response carries the full tab strip and the panel", fetched by each tab's
`hx-get`. Neither keeps a panel already opened. Here which tab shows is the page's own state and an
opened tab shows with no request, so each column keeps all four panels in the page and switches
them in the browser: Datastar with a local signal, `data-attr` and `data-show`, htmx with one
`hx-on:click` script. A panel's first load is the infinite scroll's own line, which fires when the
panel first shows.

No code was copied from either library's examples; the pages followed are named above.

## Findings

Observed in the lab in headless Brave over HTTP/2, in a 1280 × 800 window with the three panes side
by side, at 0 ms of latency unless stated. Each check is one Playwright script; keys are pressed on
the focused element, and requests are the browser's request events. Bytes are the wire inspector's
counts of response bodies (`/lab/stream/scrolltabs`), with each query counted as its length in
characters. Statements read from source say so and cite the file and line: htmx 4.0.2's
`dist/htmx.js`, and Datastar 1.0.5's `library/src/…`, whose bundle is the vendored `datastar.js`.
In this window a row was about 63 px tall: 25 rows took 1,571 px.

### The standard sequence

Reset, then in each pane: scroll Kitchen's box to its end three times, loading rows 26–100; open
Garden, its first load; open Kitchen again. Every pane ended with Kitchen's rows 1–100 once each in
catalog order, "Showing 100 of 4,867 Kitchen products.", and Kitchen at the scroll position it was
left at; Garden showed its first 25 rows after one request, and Kitchen's second opening sent none.
The consoles stayed empty. Bytes gzip off / gzip on:

| | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page | 8,497 / 2,130 | 8,497 / 2,131 | 7,718 / 2,055 |
| Kitchen from 25 | 3,185 / 1,125 | 3,183 / 1,123 | 3,057 / 1,037 |
| Kitchen from 50 | 3,194 / 1,125 | 3,192 / 1,123 | 3,066 / 1,038 |
| Kitchen from 75 | 3,149 / 1,105 | 3,147 / 1,103 | 3,021 / 1,014 |
| Garden from 0 | 3,164 / 1,115 | 3,162 / 1,113 | 3,038 / 1,028 |
| 4 answers | 12,692 / 4,470 | 12,684 / 4,462 | 12,182 / 4,117 |
| queries (characters) | 99 | 99 | 35 |
| all of it | 21,288 / 6,699 | 21,280 / 6,692 | 19,935 / 6,207 |

- Every answer was 200: `text/event-stream` in Datastar, `text/html` in htmx.
- An answer's 25 rows were the same bytes in every column, 2,773 to 2,820 B. Datastar's answer was
  128 B longer than htmx's: 145 B of framing for its two events in ds-sdk (143 B in ds-raw), and a
  line that loads more 2 B longer, against the 19 B of htmx's `hx-swap-oob="true"` on the count
  line. With gzip the difference was 87 to 91 B an answer.
- The Datastar page was 779 B longer, 75 B with gzip. The panels' opening tags took 541 B more
  (`data-show`, the inline style and the `datastar-fetch` listener, against `hidden` and
  `hx-on::error`); the four tables' `<tbody id="…-rows">`, which the appends target, 70 B; the
  page's frame 75 B, of which 53 B is the lab's `<pre id="lab-signals">`, lab plumbing in every
  Datastar pane; the Try again buttons 56 B; `data-signals` on `<main>` 25 B; the tablist and the
  lines that load more 6 B each.
- Datastar adds the signals to a GET's query, `datastar=%7B%7D` when none is sent (read from source,
  `library/src/plugins/actions/fetch.ts:139-149`): 16 characters a load, 64 over the sequence.

### Loads that fire twice

At 500 ms, each pane's script scrolled Kitchen's box to its end, then within 300 ms 200 px up and
back to the end, and asserted that the first load was still open when the end came back into view.

- **Datastar:** the line fired again when it came back into view, 204 ms after the first request;
  the second `@get` to the same URL aborted the first (`net::ERR_ABORTED`), and its answer brought
  rows 26–50, 708 ms after the first request, in both Datastar panes. The server logged the aborted
  request as ended after 203 ms with nothing written, inside the lab's 500 ms wait.
- **htmx:** one request, its rows 504 ms after it was sent: `revealed` had disconnected its observer
  after the first entry.
- Every box ended with rows 1–50 once each, in catalog order, the same in every pane.

### Loads in a tall pane

The script set the lab's frame height to 3,000 px and then 6,000 px, in a viewport tall enough to
show the whole pane, and reloaded each pane's document, at 0 ms and at 500 ms.

- At 3,000 px the box was 1,797 px tall and the first 25 rows 1,571 px, so the line was in view at
  load. Every column loaded rows 26–50 without scrolling and stopped, its line 3,242 px from the top
  of the pane, below the box's fold at 1,849 px, with no request in the next 3 s.
- At 6,000 px (a box of 3,597 px) every column loaded twice, to 75 rows, and stopped the same way.
  The second load came in Datastar from the morphed line's new observer, in htmx from the new row.

### A failed load

In each pane, at 500 ms with the lab's Kill streams while the load waited, and at 0 ms with the
browser offline when the load was sent and online again 500 ms later:

- The panel showed "Could not load more Kitchen products." and Try again, and hid the count and
  the line that loads more; the live region was the same element throughout.
- Nothing was sent in the next 5 s, with the box scrolled 300 px up and back to its end.
- Try again sent one request, for offset 25, and the box showed rows 1–50 and "Showing 50 of 4,867
  Kitchen products.".
- After a second failure, with the box scrolled 300 px up, away from the end, Try again sent the
  request for offset 50 at once; back at the end, the next line loaded rows 76–100.
- The consoles: the browser logged the failed resource, `net::ERR_HTTP2_PROTOCOL_ERROR` after a
  kill and `net::ERR_INTERNET_DISCONNECTED` offline. htmx logged `htmx:error: Failed to fetch` at
  error level. In each Datastar pane the page reported an uncaught error, `FetchFailed`, with a
  link to `data-star.dev/errors/fetch_failed`: Datastar throws it once the retries are spent
  (read from source, `library/src/plugins/actions/fetch.ts:222-225`).

### Datastar's default retries

In the ds-sdk pane, a probe gave Kitchen's line the same `@get` without `{retryMaxCount: 0}`,
scrolled to it, and killed its load at 500 ms while it waited. Datastar dispatched `retrying` 35 ms
after the kill and sent the request again 1,038 ms after it; the answer, 504 ms later, brought rows
26–50 and "Showing 50 of 4,867 Kitchen products.". The failure line never showed, and the console
held only the failed resource. Nothing on the page showed the retry while it waited: the line that
loads more stayed as it was, since no markup here reacts to `retrying`.

### Tabs

- **Keyboard,** at 0 ms and 500 ms, in each pane: after a click on Kitchen, Right, Right, Left,
  Left, Left, Right, End and Home, pressed on the focused tab, selected Garden, Office, Garden,
  Kitchen, Outdoor (wrapping), Kitchen (wrapping), Outdoor and Kitchen. After each key the one
  selected tab had `aria-selected="true"`, the one Tab stop (`tabindex="0"`) and focus, and its
  panel alone showed. Each panel the keys opened held its first 25 rows once each.
- **Opening again:** with Kitchen's box scrolled to 543 px, opening Garden and then Kitchen again
  sent no request and kept Kitchen at 543 px, in every pane.
- **A panel shown while its first load is open,** at 500 ms: in both Datastar panes Garden and
  Outdoor were each requested twice, the first aborted, as the keys passed over them and back.
  Each time the panel shows, its line comes into view and fires again, and the second `@get`
  aborts the first; the rows still came once. htmx sent each panel's first load once.
- **Unopened tabs:** after a Reset, at 0 ms and at 500 ms, the only requests in 4 s were the three
  pages, and the panels held 25, 0, 0 and 0 rows.
- **A reload:** with Office opened and its 25 rows loaded, and Kitchen's box scrolled, a reload
  of each pane's document came back on Kitchen, its box at the top with its first 25 rows, and
  Office closed and empty, in every pane.

### Two checks of the triggers

- **htmx's `revealed` and `intersect` in a scroll box.** In the htmx pane, a 300 px scroll box fixed
  at the top held a 310 px spacer, then a row with `hx-trigger="revealed"` and one with
  `hx-trigger="intersect"`, inside the pane's viewport but below the box's fold (asserted); each
  request was cancelled in `htmx:before:request` and recorded. Neither fired in 1 s; both fired
  when the box scrolled them into view; after the box scrolled back to the top and down again,
  `intersect` fired again and `revealed` did not. In 4.0.2, then, `revealed` inside a scroll box
  waits for the box to show the row, as `intersect` does.
- **Datastar's `data-on-intersect` after an append.** In the ds-sdk pane, a 300 px box held a list
  and then an element whose `data-on-intersect` recorded a mark. It fired once in view. Three rows
  appended above it, leaving it inside the box (asserted), did not fire it again. A new attribute
  value fired it at once, as did taking it out and putting it back, and hiding it with
  `display: none` and showing it again.

### The forms tried

Each was run through the standard sequence in every pane, gzip on and off, and compared with the
build above, which differs from it in that form only; gzip on decides. Figures are all of the
sequence, gzip off / gzip on.

- **htmx, adopted: one `hx-on:click` on the tablist,** in place of one on each tab. Each tab's own
  handler, `for (let b of this.parentElement.children) { … }`, gave 20,543 B / 6,210 B, 608 B and
  3 B more; the sequence ran the same either way. With gzip the two forms are within a few bytes:
  on an earlier build the per-tab handlers were the lighter, by 4 B.
- **htmx, not adopted: `intersect once`** in place of `revealed`, as the pattern's demo has it:
  19,983 B / 6,225 B, 48 B and 18 B more: 6 B in each line that loads more, four on the page and
  one in each answer.
- **htmx, not adopted: rows appended, the line out of band.** `<tbody id="kitchen-rows">`, with the
  line a `<p id="kitchen-more">` after the table, `hx-target="#kitchen-rows" hx-swap="beforeend"`;
  each answer carried the rows and the next line with `hx-swap-oob="true"`, and at the end
  `<p id="kitchen-more" hx-swap-oob="delete">`: 20,243 B / 6,294 B, 308 B and 87 B more.
- **Datastar, not adopted: backtick strings.** `` @get(`…?offset=25`, …) `` in place of
  `@get('…?offset=25', …)` avoids the `&#39;` templ writes for each quote: 21,160 B / 6,685 B in
  ds-sdk, 128 B and 14 B less. Datastar's docs and examples write `@get('/endpoint')`, so the
  columns keep the quotes, as earlier examples do.
- **Datastar, not adopted: one `data-on:click` on the tablist,**
  `const i = [...el.children].indexOf(evt.target); i < 0 || ($_tab = i)`, in place of one on each
  tab: 21,269 B / 6,723 B in ds-sdk, 19 B less and 24 B more.
- **Datastar, not adopted: one `data-attr` object** on each tab,
  `{'aria-selected': String($_tab == 0), tabindex: $_tab == 0 ? 0 : -1}`, in place of two keyed
  attributes: 21,300 B / 6,710 B, 12 B and 11 B more.
- **Datastar, not adopted: a `text/html` answer.** With the line a `<tr>` at the end of the table
  and the answer the rows and the next line, sent with the headers `datastar-selector:
  #kitchen-more` and `datastar-mode: replace`, ds-sdk's sequence was 20,634 B / 6,330 B, 654 B and
  369 B less, but the count line never changed: a plain answer gives all its elements one selector
  and mode, and the rows must replace the line while the count line is morphed by its id. The
  two headers, 50 B of names and values an answer (counted), are not in the wire panel's count.
  With `datastar-mode: append` into `#kitchen-rows` (considered, not run) the line would not change
  either, and keep its offset, so its next firing would ask for the same rows again.
- **Datastar, considered and not built: the example's signals.** The example's line is never sent
  again, so in a pane taller than a page of rows it would not fire after the first load (Two checks
  of the triggers), and the pane would stall.

### Line counts

From the source panel. Every column also uses `internal/domain/catalog`, which the panel names
without counting.

- **ds-sdk:** 159 lines (`ds/views.templ` 94, `dssdk/handlers.go` 65), nothing shared in the
  repository.
- **ds-raw:** 171 lines (`ds/views.templ` 94, `dsraw/handlers.go` 77) + 146 shared
  (`internal/dsraw` 85, `internal/sse` 61).
- **htmx:** 138 lines (`hx/handlers.go` 44, `hx/views.templ` 94).

### The SDK against the standard library

- The ds-raw handler is 12 lines longer than ds-sdk's: it renders each patch to a string before
  sending it, and answers 500 when a stream cannot start, where the SDK's `NewSSE` panics.
- The SDK ends each event with one more blank line, 1 B an event: 2 B an answer of two events.
  `TestSDKAndRawEmitSameEvents` runs the page and every load in both columns and finds the same
  events, and the same status and body for three refused requests.

### What was awkward

- **Datastar's line fires each time it comes into view.** When it comes back while its load is
  open, the second request aborts the first: the rows come once, but 200 ms or so later, as the
  second request waits over again. The same happens when a tab is shown again before its first
  load has answered. htmx's `revealed` fires once a row.
- **Neither library marks a failed load on the element.** Datastar's failure is a document event
  each panel filters by the element that sent it; htmx's is an error event on the row. Both
  columns then set `hidden` and leave the copy to one CSS rule. Try again in Datastar works out its
  offset from the rows shown, since the line's URL is inside an expression; htmx's sends the row's
  own request again with `htmx.ajax`.
- **Client-side tabs take a script in htmx:** one `hx-on:click` that sets three attributes on every
  tab and panel, where Datastar binds them to a signal.
- **A failed load leaves an error in the console in both:** an uncaught `FetchFailed` in Datastar,
  an error-level `htmx:error` log in htmx.
- No column keeps a workaround.
