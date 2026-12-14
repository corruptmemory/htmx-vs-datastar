A table of 500 made-up users that the page filters by a search and a role, sorts by any column,
pages 20 at a time, edits a row in place, deletes a row after a confirm, and activates or
deactivates the users ticked in the table. The query lives in the URL, so Back and Forward step
through the tables shown and a reload or a pasted link opens the same one. Each column keeps its own
store, one list per session, which Reset restores. Datastar keeps the query, the ticks and the
fields of each row being edited in signals, and each change asks the server for the table, which
replaces the section, or for one row, which it morphs. htmx keeps them in form fields and asks for
the table with the fields in the URL, and swaps the section. Back in Datastar asks the server for
the table of the URL it lands on; in htmx it asks for the whole page at that URL.

## Configuration

**Both columns.** The server reads the query from the URL (`q`, `role`, `sort`, `desc`, `page`)
and answers with the canonical form: a page beyond the end shows the last page, an unknown sort or
role is dropped, and a search over 100 characters is cut to 100. The page's search box shows that
canonical search, so `/?q=%20ada%20` shows `ada` in both. The filter bar sits outside the
section that each answer replaces, as in htmx's active search example: htmx's swap would otherwise
replace the input while the user types (What was awkward). Nothing in the bar comes back from the
server after a filter, so what was typed stays as typed. The confirm before a delete is the
browser's own dialog in both.

**Datastar.** Two settings replace defaults, the signals a request for the table sends and the
patch mode of the table (below); the rest are the choices the pattern needed.

- Signals: the query, `selected`, and `edit`. Each row's checkbox binds `selected.u<id>`, and each
  row open for editing binds its fields to `edit.u<id>.name`, `.email` and `.role`. Keys by user
  id keep the rows apart: two rows open at once each hold their own fields, and Save sends the
  fields of its own row. The search and role inputs bind `q` and `role`; a change sets `$page = 1`
  and asks for the table (next), the search after `__debounce.300ms`.
- A request for the table sends the query's signals alone. By default a request carries "all
  existing signals, except those beginning with an underscore"
  ([actions reference](https://data-star.dev/reference/actions)), and most of a `GET`'s query was
  then the selection, which `GET /rows` never reads: it removes the whole selection in its answer
  (below). So the search, the role, the sort headers and the pager call
  `@get('…/rows', {filterSignals: {include: /^(q|role|sort|desc|page)$/}})`, with the docs'
  `filterSignals` option, whose `include` replaces the default `/.*/`; the default `exclude` stays.
  Back sends none, `{filterSignals: {include: /^$/}}`, whose pattern matches only the empty name:
  its query is the address's. Edit, Delete, Save and the bulk actions send every signal. A bulk
  action reads the selection, Save its row's fields, and each of them the query, for the table its
  answer can be. Edit, Delete and Save do not read the selection, which is 436 of the 561
  characters of Edit's query in the sequence below. Leaving it out would take an option on each
  row's buttons, written 40 times or more in every table answer; that cost is not measured.
  Measured on the sequence below (Lighter markup).
- The URL: Datastar's free core has no attribute that writes the URL; `data-query-string` and
  `data-replace-url` are Pro ([attributes](https://data-star.dev/reference/attributes), Pro). So
  after each table the server sends a script, `history.pushState({}, "", "<url>")`, as a
  `datastar-patch-elements` event that appends `<script data-effect="el.remove()">` to the body.
  It is the event the SDK's `ExecuteScript` sends (`dssdk/handlers.go:94`); ds-raw sends the same
  bytes through `internal/dsraw`'s `ExecuteScript` (`dsraw/handlers.go:106`).
- Back: `data-on:popstate__window` on `<main>` asks for `…/rows?back=1&` and the URL's query,
  sending no signals. The server reads the query from those parameters, patches the table and
  every signal of the query, `q` included, and pushes nothing.
- A filter, sort or page answer patches the query's signals except `q`, so it neither overwrites
  what the user typed after the request left nor trims a trailing space.
- Every answer with a table clears the selection. It sends the signals first, with `selected`
  set to `null` ("Signals can be removed by setting their values to `null`",
  [SSE events](https://data-star.dev/reference/sse_events)), which removes every key, a box
  ticked after the request left included, though the request did not carry it. Then it patches
  the section in mode `replace`, the SDK's `WithModeReplace()`, in place of the default `outer`:
  the docs say `outer` "Morphs" and `replace` "Replaces the outer HTML of the elements". The new
  checkboxes bind afresh and create their keys unticked. A morph keeps each checkbox element, its
  tick and its binding to the removed key: with the morph, a box ticked during a same-page answer
  stayed ticked with its key `false`, and Deactivate then left it out. The same signals remove the
  `edit` signals, since the new table has no edit row: always after a filter, sort, page or Back,
  whose request does not say whether a row is open, 12 B (`"edit":null,`), and after Delete or a
  bulk action when the request carried them. With rows 102 and 106 open, a sort and then Back each
  left no `edit` signal and no edit row in both Datastar columns.
- The replace costs keyboard focus. Next, a sort header or Deactivate, focused and pressed with
  Enter, left focus on `<body>` after the answer in both Datastar columns; in a build that kept
  the morph, not kept, focus stayed on the control. With an `id` on each control, the replace
  still left focus on `<body>`; Datastar has no setting that keeps focus across a replace. The
  status line, `<p id="table-msg" role="status">`, is a new element after each table answer, which
  screen readers announce less reliably than text changed in place (not checked with a screen
  reader). htmx pays both costs too (below).
- Edit patches the row's `edit` signals, then the edit row, so its inputs bind to signals that
  already hold the user's fields. Save and Cancel patch the display row, then remove that row's
  `edit` signals. The order is not needed: a table answer removes `selected` and `edit` while
  their inputs are still bound, and with the removal first, Save and Cancel left the same rows and
  signals, with no console errors, in a build not kept.
- Focus: the edit row's name field carries `data-init="el.focus()"`, and so does Edit in the
  display row that Save and Cancel patch in. `data-init` runs "when an element is patched into the
  DOM" ([attributes](https://data-star.dev/reference/attributes), `data-init`). The table's rows
  carry none, and neither does a failed save's edit row: the morph would leave its unchanged
  `data-init` alone, and focus stays on Save. Each row answer carries the 23 B (Findings).
- A failed save answers 200 `text/html`: the edit row with its messages, which Datastar morphs
  into the row with its id, as it does a `datastar-patch-elements` event
  ([actions reference](https://data-star.dev/reference/actions), "Response Handling"; read from
  source, `datastar.js:9`). It replaces a stream of one event. datastar-go v1.2.2 writes event
  streams only, so ds-sdk writes this answer with templ's handler, as ds-raw does. The patch is
  the answer, as in htmx, whose failed save answers 422.
- Every other answer stays an event stream. A plain answer carries one kind of patch, elements
  (`text/html`), signals (`application/json`) or a script (`text/javascript`), and each of these
  carries two or three:
  - `GET /rows`: the query's signals, the section in mode `replace`, and the push script; with
    `back=1`, the signals and the section.
  - `GET /users/{id}/edit`: the row's edit signals, then the edit row.
  - `GET /users/{id}` and a save that succeeds: the display row, then the removal of its edit
    signals.
  - `DELETE /users/{id}`, `POST /bulk/{action}` and any request about a user that is gone: the
    signals that clear the selection, then the section.
- `requestCancellation` stays `'auto'`: a new `@get` to the same URL, `…/rows`, cancels one still in
  flight, from any element.

**htmx.** Settings that replace a default, each because the default fails the pattern:

- `hx-target:inherited="#users" hx-swap:inherited="outerHTML"` on `<main>`. The default swaps
  `innerHTML` of the requesting element. `outerHTML` replaces the whole section, which also clears
  the checkboxes, as in htmx's bulk-update example.
- The swap costs keyboard focus as Datastar's replace does: after Next, a sort header or Deactivate
  with Enter, focus was on `<body>`, and the status line is a new element. htmx 4 gives focus back
  after an `outerHTML` swap only to an element with an `id` (read from source,
  `htmx.org@4.0.2 dist/htmx.js:1401-1406` and `:1478-1483`). With an `id` on each sort, page and
  bulk control, focus stayed on the control, at 146 B more per table answer (9,508 B against 9,362 B
  for page 1). Not adopted, since Datastar's replace has no counterpart. htmx's own `outerMorph`
  swap would keep the elements, and with them a tick, since its morph copies attributes, not the
  `checked` state (`htmx.org@4.0.2 dist/htmx.js:2193-2215`).
- The filter form: `hx-trigger="submit, input changed delay:300ms target:#q, change target:#role"`
  in place of a form's default `submit`; `hx-vals="page:1"`, so a new filter starts at page 1; and
  `hx-sync="this:replace"`. The default, `queue first`, lets the request in flight finish, queues
  the next and drops every later one (read from source, `htmx.org@4.0.2 dist/htmx.js:95-118`), so
  the table could stop at an earlier search than the input shows. `replace` aborts the one in
  flight.
- The table's sort, direction and page sit in hidden inputs in `<div id="query" hidden>` inside the
  section. The form sends them with `hx-include="#query"`; the rows' Edit, Delete and Cancel inherit
  `hx-include:inherited="#filters, #query"` from `<tbody>`, as htmx's delete-row example hoists its
  row attributes; Activate and Deactivate add `[name=id]`. A GET from an element outside a form
  sends no fields by default (`htmx.org@4.0.2 dist/htmx.js:1842`).
- Save carries the query in its URL (`hx-put="…/users/55?q=an"`), with `hx-include="closest tr"`
  for the row's own fields. The edit row's role field is named `role`, as the filter's is, so
  including the filter form would send two `role` values.
- Focus: an edit row that opens marks its name field `autofocus`, and the display row that Save
  and Cancel answer with marks Edit. After settling, htmx 4 focuses the first `[autofocus]` in what
  it swapped in (read from source, `htmx.org@4.0.2 dist/htmx.js:1196-1200`, `:1503-1508`); the live
  demo of htmx's edit-in-place pattern marks its form's name field the same way
  ([edit in place](https://four.htmx.org/patterns/edit-in-place)). The table's rows carry none,
  and neither does a failed save's edit row: htmx also focuses an `[autofocus]` in a row it
  morphs (`:1441-1443`). Each row answer carries the 10 B (Findings).
- A failed save answers 422 with the edit row and `HX-Reswap: outerMorph`, which "overrides the
  swap style used when inserting the response"
  ([HX-Reswap](https://four.htmx.org/reference/headers/HX-Reswap/)), here the `outerHTML` that
  `<main>` sets. That swap replaced the row and left focus on `<body>`. `outerMorph` "Morphs
  entire element, preserving state and focus"
  ([hx-swap](https://four.htmx.org/reference/attributes/hx-swap/)): the row keeps its elements, and
  focus stays on Save, where Datastar's morph keeps it (Findings). htmx 4 swaps every status but
  204 and 304 (`htmx.org@4.0.2 dist/htmx.js:203`), so the 422 needs no setting.
- The URL: `GET /rows` answers with `HX-Push-Url` (`hx/handlers.go:78`). On Back, htmx asks for the
  URL itself with `HX-History-Restore-Request: true` and swaps the body
  (`htmx.org@4.0.2 dist/htmx.js:1633-1672`), so `GET /` answers the whole page.
- A request about a user that no longer exists answers the table with "That user no longer
  exists." and `HX-Retarget: #users` (`hx/handlers.go:56`), since Edit and Cancel target the row.

No code was copied from either library's examples; the patterns followed are named above.

## Findings

Observed in the lab in headless Brave over HTTP/2, with latency at 0 ms unless stated. Statements
read from source rather than seen say so and cite the file and line. KB means 1,024 B.

**A closed store.** After the store is closed, every request answers 503 in every column. Datastar
patches nothing for a non-200 answer (read from source,
`library/src/plugins/actions/fetch.ts:594-607`); htmx 4 swaps the text body into the target, since
`noSwap` is only 204 and 304 (`htmx.org@4.0.2 dist/htmx.js:203`, `:2272-2285`).

### Where the state lived

- **Server, every column:** the session's list of users. The state panel showed its count, the
  active users, the count per role and the latest changes; after the sequence below, in all three:
  499 users, 464 active, and `"deactivated 3 users"`, `"deleted user 131"`, `"updated user 55"`.
- **Browser, ds-sdk and ds-raw:** the URL and the signals. The client panel showed `q`, `role`,
  `sort`, `desc`, `page`, `selected` with a key for each of the 20 rows shown (`"u102": false`, …),
  and, while a row was open for editing, `edit` with that row's fields. A filter, sort or page sent
  the query's signals as `datastar=` in the URL, 119 or 120 characters encoded, and Back none,
  27 and 38 characters of query with `back=1`; Edit and Delete sent every signal, 561 characters,
  the two `PUT`s 394 B and 416 B of JSON and the bulk `POST` 325 B.
- **Browser, htmx:** the URL and the form fields. The client panel showed `q` and `role`; the
  hidden inputs hold only what differs from the default. The sequence's URLs carried 4 to 22
  characters of query (`q=an&role=&page=1`), the two `PUT`s 36 B and 60 B of form fields and the
  bulk `POST` 30 B (`q=an&role=&id=55&id=250&id=440`).

### Requests and bytes for the sequence

Reset, then in each pane in turn: type "an" in the search, sort by email, go to page 2, Back twice
(`history.back()` in the pane), Edit the first row (user 55), save the email "bad", save a valid
email, Delete the second row (user 131) and accept the confirm, tick 3 rows and Deactivate, then
Next. In all three panes, with gzip on and off, the URL and the table stepped back both times
(`/?page=2&q=an&sort=email`, then `/?q=an&sort=email`, then `/?q=an`, each with its table); the bad
email showed "Enter an email address like name@example.com." beside the field, marked invalid;
the fixed email showed in the display row; the confirm read "Delete Ada Rowan?"; Deactivate
answered "Deactivated 3 users." with no box ticked; and Next showed page 2 of 4 with no box ticked
and, in Datastar, no key of `selected` true.

Bytes per answer, gzip off / gzip on, as the wire panel counts them (response bodies), all from
one run in headless Brave at 0 ms of latency. With gzip on, a sequence's total varies by a few
bytes between runs of the same build (ds-sdk 13,961 B and 13,964 B on the build before the table
requests were filtered, htmx 13,164 B to 13,184 B). Each comparison below sets a variant against
a baseline measured on the same build, so its figures carry that spread. The htmx column was
measured again by the same steps once its failed save answered with `HX-Reswap` (Configuration),
three runs on that build and three on the one before it: with gzip off the page and every answer
came out as below, and with gzip on each was within 3 B of it, the page 1,829 B and the 11 requests
13,181 B in all six runs.

| step | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| type "an" (`GET /rows`) | 11,158 / 1,720 | 11,155 / 1,717 | 9,445 / 1,411 |
| sort by email | 11,170 / 1,730 | 11,167 / 1,727 | 9,522 / 1,428 |
| page 2 | 11,223 / 1,717 | 11,220 / 1,712 | 9,699 / 1,424 |
| Back | 10,983 / 1,557 | 10,981 / 1,556 | 10,651 / 1,891 |
| Back | 10,982 / 1,555 | 10,980 / 1,552 | 10,574 / 1,877 |
| Edit | 788 / 429 | 786 / 427 | 634 / 318 |
| Save, bad email | 680 / 330 | 680 / 331 | 702 / 345 |
| Save, fixed | 584 / 404 | 582 / 401 | 406 / 255 |
| Delete | 10,988 / 1,598 | 10,986 / 1,596 | 9,472 / 1,409 |
| Deactivate | 10,996 / 1,601 | 10,994 / 1,599 | 9,480 / 1,415 |
| Next | 11,208 / 1,710 | 11,205 / 1,708 | 9,589 / 1,414 |
| 11 requests | 90,760 / 14,351 | 90,736 / 14,326 | 80,174 / 13,187 |
| the page | 12,311 / 1,942 | 12,311 / 1,942 | 10,489 / 1,832 |
| requests' queries and bodies | 2,800 | 2,800 | 238 |
| all of it | 105,871 / 19,093 | 105,847 / 19,068 | 90,901 / 15,257 |

- Datastar answered every request with status 200: the bad save with `text/html`, the edit row,
  and every other with `text/event-stream`. A filter, sort or page sent 3 events (the signals,
  the section, the push script); Back 2 (the signals, the section); Edit 2 (the signals, the
  row); the good save 2 (the row, the removal of its signals); Delete and Deactivate 2 (the
  signals, the section).
- htmx answered with `text/html`: the section, the row, or on Back the whole page,
  `GET /?q=an&sort=email` and `GET /?q=an`; the bad save was 422.
- The bad save's answer is the edit row in both libraries: 680 B in Datastar against 702 B in
  htmx, whose inputs carry `name` and the `value` sent, where Datastar's carry `data-bind`.
- The page load before the sequence: ds-sdk and ds-raw 12,311 B (1,942 B with gzip), htmx 10,489 B
  (1,832 B).
- The requests: Datastar's 8 `GET` and `DELETE` URLs carried 1,665 characters of query, and its
  `PUT`s and bulk `POST` 1,135 B of JSON; htmx's carried 112 characters of query and 126 B of form
  fields. "All of it" counts each query character as a byte. A query travels in the `:path`
  header, which HTTP/2's HPACK may Huffman-code, at 5 to 30 bits a character; the bodies are sent as
  they are.

Where a table answer's bytes go, page 1 of all 500 users in ds-raw and htmx: Datastar's stream was
11,157 B against htmx's 9,362 B. Of the 1,795 B between them, 960 B is the rows (451 B a row against
403 B), 468 B the rest of the section, 342 B of it the `filterSignals` option of the 4 sort headers
and 2 pager buttons, and 367 B the event framing, the signals (with `"selected":null` and
`"edit":null`), the line `mode replace` and the push script. In a Datastar row, each `@get('…')`
costs 8 B more for the two `'`, which templ writes as `&#39;`, and the confirm costs `&#34;` twice
and `&amp;&amp;`; the paths name the column, and `ds-raw` is 2 characters longer than `htmx`, 48
times in Datastar's table. With gzip on, Datastar's table answers were 13% to 22% larger than
htmx's (1,599 B against 1,415 B for Deactivate in ds-raw, 1,720 B against 1,411 B for the filter in
ds-sdk), and htmx's Back, a whole page, was the largest answer, 1,891 B.

### Lighter markup, measured: two adopted, the others not

- **Datastar, adopted: the query's signals alone on table requests.** Without `filterSignals`,
  every request sent every signal: the sequence's `GET` and `DELETE` URLs carried 4,519 characters
  of query, each table request 558 to 580, of which 436 in the first were the selection. With the
  option on the filters, the sort headers and the pager, and none sent on Back, they carried
  1,665, a table request 119 or 120 and Back 27 or 38 with `back=1`. The answers grew: the option
  costs 57 B each time it is written, 6 times in each table answer and 8 times on the page, Back's
  34 B more, and a filter, sort, page or Back answer removes the edit signals unasked, 12 B. On the
  same build without it, the page was 11,821 B (1,890 B with gzip) against 12,311 B (1,939 B), and
  the sequence's answers 87,906 B (13,964 B) in ds-sdk and 87,882 B (13,939 B) in ds-raw against
  90,714 B (14,310 B) and 90,690 B (14,287 B). Counting both ways in ds-sdk, the page, the answers,
  the queries and the 1,135 B of JSON bodies came to 105,825 B against 105,381 B with gzip off,
  444 B more, and 19,049 B against 21,508 B with gzip on, 2,459 B less, each query character
  counted as a byte. HPACK may Huffman-code the `:path` header that carries a query, at 5 to 8 bits
  for each character these queries hold, so the 2,854 characters the option removed weigh 1,784 B
  to 2,854 B on the wire: the 2,459 B saving is an upper bound, at least 1,389 B, and the 444 B
  more a lower bound, at most 1,514 B (counted). Every check of the sequence came out the same, and
  a second run with two rows open for editing confirmed the edit signals go on a sort and on Back.
  Adopted: the docs give the option for this, and with gzip, the usual setting, the sequence and its
  page cost less on the wire, though the page alone costs more, 1,939 B against 1,890 B. Sending the
  five query signals on Back as well, measured on the same build, cost 23 B on the page and 105
  characters on each Back for signals the server does not read.

- **Datastar, not adopted: Back's `{payload: {}}`.** A fetch action's `payload` option is sent in
  place of the signals, and for a `GET` as `datastar=` in the URL, as the signals are (read from
  source, `datastar.js:6`). In place of `{filterSignals: {include: /^$/}}` it is 19 B shorter.
  Built in both Datastar columns: each Back still carried `datastar=%7B%7D`, 27 and 38 characters
  of query, every check of the sequence came out the same, and every answer was the same size. The
  page was 12,292 B against 12,311 B, but 1,951 B against 1,942 B with gzip, 9 B more, the same in
  three loads. Not adopted: with gzip on, the column is heavier.
- **htmx, adopted: `hx-include` hoisted to `<tbody>`.** With `hx-include="#filters, #query"` on
  each row's Edit and Delete, the section was 1,160 B larger: the same sequence came to 89,554 B,
  13,207 B with gzip, against 80,154 B and 13,179 B. htmx's delete-row example hoists its row
  attributes onto the `<tbody>` with `:inherited`, so the column does the same; Save keeps its own
  `hx-include="closest tr"`.
- **Datastar, not adopted: backtick strings.** A Datastar expression takes a template literal as a
  string (as the longjob notes describe). With every URL and the sort field in backticks,
  `` @get(`…/rows`) ``, both Datastar columns ran the sequence with the same results and no console
  errors; each table answer was 416 B smaller and each row answer 16 B, 85,253 B for the sequence
  in ds-sdk against 88,629 B on the same build, before the edit signals were keyed by user. With
  gzip on the saving was 2 to 10 B an answer, 13,861 B against 13,945 B. Datastar's docs and
  examples write `@get('/endpoint')`, so the column keeps the quotes.
- **htmx, considered and not built: `hx-boost` on the links.** Each sort and page link carries its
  URL twice, in `href` for a reload or a new tab and in `hx-get` for `/rows`, 6 links in a table
  with a next and a previous page. A boosted link would follow its `href` alone, but `GET /` would
  then answer the section to a boosted request and the whole page otherwise, beside htmx's history
  restore, which asks for the same URL.
- **Datastar, not adopted: the removal of the selection in an event of its own.** With
  `{"selected":null}` sent alone before the section and the query's signals after it, each table
  answer was 4 events. In ds-sdk the sequence came to 88,339 B, 14,619 B with gzip, against
  87,955 B and 13,992 B with the removal in the query's signals, on the same build, before the
  failed save answered with HTML: about 100 B more with gzip on each table answer, for an event
  that opens the stream.
- **Datastar, measured and not adopted: one array for the selection.** Datastar's bulk-update
  example binds every row's checkbox to one array, `selections`. With each checkbox's `value` set to
  the user's id, as the `data-bind` reference shows for checkboxes bound to an array
  ([attributes](https://data-star.dev/reference/attributes)), the array holds the ticked ids and
  `""` for the rest, and the server reads the ids from it; a table answer sets `"selections": []`,
  which replaces the array whole. Built in both Datastar columns, it ran the sequence above with the
  same steps. Each `GET` carried 324 to 348 characters against 558 to 580, the two `PUT`s 197 and
  219 B against 394 and 416, and the bulk `POST` 140 B against 325: 3,187 characters of requests in
  the sequence against 5,654. The answers grew by 140 B a table (about 5 B with gzip), since
  `data-bind:selections value="…"` is longer than `data-bind="selected.u…"`: 89,082 B and 14,035 B
  with gzip for the sequence in ds-sdk against 87,955 B and 13,994 B, and 89,057 B and 14,012 B in
  ds-raw against 87,930 B and 13,966 B, on the same build, before the failed save answered with HTML
  and before the table requests were filtered; with only the query's signals sent for a table, the
  array would shorten only Edit, Delete, Save and the bulk action (counted). It lost ticks with two
  rows open for editing. Datastar 1.0.5 gives each checkbox its index in the array when it binds, by
  counting the bound checkboxes before it in the document (read from source, the `bind` plugin in
  `internal/web/assets/static/vendor/datastar/datastar.js`), and an edit row has none. With rows 2
  and 3 open, saving row 3 and then row 2 bound both new checkboxes to index 1: ticking row 2
  unticked row 3, and Deactivate after ticking both answered "Deactivated 1 user." Keys by user id
  keep the boxes apart, at the request cost above, which the filter now limits to those four. The
  example's own form, a boolean per position, leaves the server to map positions to the rows it
  sent; not built.
- **Datastar, measured and not adopted: an event stream for the failed save,** the way both
  columns answered before: one `datastar-patch-elements` event holding the edit row. In the
  sequence it was 729 B in ds-sdk and 728 B in ds-raw (368 B and 367 B with gzip) against 680 B
  (330 B and 331 B) as HTML. Either way the row kept its element (a property set on it before the
  save was still on it), focus stayed on Save, and the message showed beside Email, marked
  invalid; the event's framing, 49 B in ds-sdk and 48 B in ds-raw, was all of the difference.
  Not adopted: an answer of one body needs no stream, and Datastar's docs list `text/html` among
  the answers an action handles (Configuration). The other answers each carry two kinds of patch
  and stay streams.

### Focus after Edit, Save and Cancel

Checked in headless Brave at 0 ms of latency, gzip on and off, with the keyboard alone, Tab, Enter
and typing, after one programmatic focus on the first row's Edit (user 102): Edit; type " Q" at the
end of the name and Save; Edit; Cancel; Edit; replace Email with "bad" and Save; Cancel. After each
answer the check read `document.activeElement` in each pane. In all three panes, each Edit put focus
on the row's Name field, each Save and Cancel on the row's Edit, and the failed save left it on
Save. Without the focus markup, htmx left focus on `<body>` each time; Datastar's morph kept it on
the element pressed, which became Save after Edit, Delete after Cancel, and Edit after Save. Before
htmx's failed save answered with `HX-Reswap`, it too left focus on `<body>`, and the Tab that
followed went to a checkbox in another row. In a second check, two failed saves in a row kept the
row and its Save as the same elements, a property set on each before the first still on it, with
focus on Save, in all three panes; a valid save then showed the display row, focus on Edit.

Bytes, from the same check, gzip off / gzip on; with gzip off each answer was its raw size:

| answer | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| Edit | 800 / 429, 23 / 11 more | 798 / 427, 23 / 12 more | 637 / 317, 10 / 6 more |
| Save | 602 / 409, 23 / 14 more | 600 / 407, 23 / 15 more | 423 / 262, 10 / 9 more |
| Cancel | 602 / 409, 23 / 14 more | 600 / 407, 23 / 15 more | 423 / 262, 10 / 9 more |
| Save, bad email | 686 / 333, unchanged | 686 / 331, unchanged | 704 / 348, unchanged (422) |

The page did not change in any column: its rows carry no focus.

- **Datastar, not adopted: `autofocus` in place of `data-init="el.focus()"`.** Built in both
  Datastar columns: 13 B less on each row answer (6 to 8 B with gzip), but no focus moved: after
  Edit it stayed on the element pressed, morphed into Save, and after Cancel on the one morphed into
  Delete. Datastar has no focus code, and the browser acts on `autofocus` when a page loads.
- **htmx, not adopted: `autofocus` on Save.** Built: a failed save's edit row marked Save
  `autofocus`, which htmx focuses after the swap, as it does Edit (Configuration). Focus ended on
  Save in the check above, gzip off and on, but the answer grew by the 10 B: 714 / 354 against
  704 / 348 there, and 712 / 353 against 702 / 345 in the sequence, whose 11 requests came to
  80,184 B and 13,189 B against 80,174 B and 13,181 B. `HX-Reswap` adds nothing to the body; its
  header, 19 characters of name and value, is not counted, since the wire panel counts response
  bodies. Adopted for that, and because the morph leaves focus where it was, as Datastar's does,
  where `autofocus` moves it to Save.
- Delete replaces the table, and focus was on `<body>` after it in all three panes, as after the
  table answers (Configuration). No column moves focus to the invalid field after a failed save.

### Typing while a request is in flight

Each pane typed "anna" once for each gap between keys, 0, 40, 310, 340, 400, 520 and 700 ms, at each
latency, 0, 50, 200 and 500 ms: 28 runs a pane.

- **Before the filter bar moved out of the section,** htmx lost keys: at 50 ms of latency with 310
  or 340 ms between keys, at 200 ms with 310 to 400 ms, and at 500 ms with 520 or 700 ms, the input
  and the table ended at "an" after 2 requests. The section's swap replaced the input with the value
  its request had sent, dropping the key typed since, and htmx does not send a request whose element
  has left the page (`htmx.org@4.0.2 dist/htmx.js:474`), so the dropped key's own request never
  went. With the bar outside the section every run ended at "anna" in all three columns.
- **Datastar's cancellation and the SDK.** A new `@get` to the same URL cancels one in flight
  (`requestCancellation: 'auto'`, read from source,
  `datastar@v1.0.5 library/src/plugins/actions/fetch.ts:56-62`), and a cancel could put a stack
  trace in ds-sdk's log: `datastar.NewSSE` panics when its first flush fails, and chi's `Recoverer`
  logs the panic with a stack trace (the dashboard's notes). In this run no request was cancelled
  once its handler had started, so none was seen. At 500 ms of latency, with 310, 340 or 400 ms
  between keys, each Datastar column had 9 requests cancelled, all while the lab's latency held
  them: the server logged each with status 000, 0 B, after 318 to 415 ms, and the handler never ran.
  At 0, 50 and 200 ms nothing overlapped: the 300 ms debounce spaces the requests, and a table took
  0.47 to 1.31 ms to answer in ds-sdk, from the server log. The log held no panic in either column.
  A cancel that lands between the start of the handler and its first flush would still panic in
  ds-sdk and answer 500 in ds-raw, as each column's `TestStreamSetupFailure` pins.

### Ticking while a table request is in flight

At 500 ms of latency, each pane ticked a box 100 ms after Next, then pressed Deactivate on the new
page; then ticked a box 100 ms after a Deactivate with nothing ticked, an answer that keeps the
page. In all three the new page showed no tick and Deactivate answered "Select at least one user.",
and the same-page answer left no box ticked. On the earlier answer, which cleared only the keys
the request carried, `TestTableClearsTicksMadeInFlight` failed in both Datastar columns: a key the
request did not carry outlived a page change, and a box ticked during a same-page answer kept its
key `true`; in both cases a Deactivate sent next answered "Deactivated 2 users." for the two boxes
ticked in flight. With the whole selection removed but the table still morphed, the browser showed
the box ticked during the same-page answer still ticked, with its key `false` (Configuration).

### Two rows open for editing

Before the edit signals were keyed by user, both Datastar edit rows bound one `edit` signal: with
rows 102 and 361 open, row 102 showed user 361's email and role, and its Save would have sent
them. Keyed by user, each row held its own fields in all three columns: with both open, each
saved its own new email, and the `edit` signal was gone from Datastar's client panel after the
second save. htmx's rows are independent forms, as its edit-row pattern needs.

### Line counts

From the source panel. Every column also uses `internal/domain/users`, which the panel names
without counting.

- **ds-sdk:** 441 lines (`ds/signals.go` 57, `ds/views.templ` 204, `dssdk/handlers.go` 180),
  nothing shared in the repository.
- **ds-raw:** 474 lines (`ds/signals.go` 57, `ds/views.templ` 204, `dsraw/handlers.go` 213) + 146
  shared (`internal/dsraw` 85, `internal/sse` 61). It uses every function of `internal/dsraw`.
  Its handler is 33 lines longer than ds-sdk's: it renders each element to a string before sending
  it, and answers 500 when a stream cannot start. The failed save is the same code in both
  columns.
- **htmx:** 352 lines (`hx/handlers.go` 131, `hx/views.templ` 221).
- Datastar's views hold what the server does with the signals: their type, the selected IDs, and
  the signals to patch after a table, an edit and a save. htmx gets the same from form fields.

### The SDK against the standard library

- The SDK has `ReplaceURL` and `ReplaceURLQuerystring`, which send `window.history.replaceState`
  (read from source, datastar-go v1.2.2 `datastar/execute-script.go:298-305`), and no function that
  pushes. Replacing the entry would leave Back nothing to return to, so both Datastar columns push
  with a script of their own, sent through `ExecuteScript` in ds-sdk and through the same event in
  ds-raw. `TestSDKAndRawEmitSameEvents` runs every route in both columns and finds the same
  status and Content-Type for every answer, the same body for the failed save's HTML, and the
  same events for every stream.
- A stream that cannot start panics inside the SDK and answers 500 in ds-raw, as in the dashboard
  and longjob examples; see the previous section for when that happens here.

### What was awkward

- **Datastar's free core cannot write the URL,** so the server pushes it with a script, and Back
  needs a `popstate` listener and a second route mode (`back=1`), in which the server reads the
  query from the URL and patches the signals, `q` included.
- **A Datastar request carries every signal unless it names them.** By default each `GET` of the
  sequence carried 558 to 580 characters against htmx's 4 to 22, and a block of fields per row
  being edited went too. Most of it was the selection, a `false` per row shown under the user's
  key: 436 of the first `GET`'s 558 characters, against 122 for `datastar=` and the query's
  signals. The table requests now name the query's signals with `filterSignals`, 119 or 120
  characters, and Back sends none; the option is written 6 times in every table answer, 342 B, and
  each table answer removes the edit signals unasked (Lighter markup). Edit and Delete still carry
  every signal, 561 characters, of which the selection, which neither reads, is 436; they need only
  the query, for the table their answer can be. Naming it would take the option on each row's
  buttons, written 40 times or more in every table answer, a cost not measured. The array form cut
  the selection to 202 characters, but lost ticks with two rows open for editing (Lighter markup).
- **Datastar's recommended patch mode keeps a stale tick.** A box ticked while a table request is
  in flight is in no request the server sees, so the server removes the whole selection, and the
  table must then be replaced, not morphed with the default `outer`, or the kept box goes on
  showing its tick. htmx's `outerHTML` swap starts every box afresh without a setting. Each
  column now replaces the section, and each loses keyboard focus to `<body>` on a table answer
  (Configuration).
- **htmx's swap replaces the input it holds.** With the filter bar inside the section, typing while
  a request was in flight lost keys (above). Moving the bar out of the section needed the table's
  own query in hidden inputs inside it, which every request then includes.
- **htmx's field names collide.** The edit row's `role` field and the filter's `role` cannot be
  sent together, so Save carries the query in its URL.
- **A failed save answers 422 in htmx,** which the browser logs in the console as "Failed to load
  resource: the server responded with a status of 422"; htmx swaps it and nothing else reaches the
  console. Datastar answers 200, which the browser does not log.
- Workarounds kept: in the two Datastar columns, the `history.pushState` script after each table
  and the `popstate` listener with its `back=1` mode; in htmx, Save's query in its URL, since the
  edit row's `role` field and the filter's collide.
