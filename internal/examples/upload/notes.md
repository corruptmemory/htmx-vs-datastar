A page that uploads a CSV of made-up customers, which the server checks and then processes as a
job that reports bad rows without stopping. The page offers three sample files of 200, 2,000 and
20,000 rows, generated from the lab's seed with a few bad rows in each. An upload is checked whole
before anything starts: a file that cannot be processed at all (empty, a wrong header, no rows,
not valid CSV, over 20,000 rows or over 5 MiB) is refused with a message and starts nothing. A
file that passes starts a job on the long job's runner (example 2), whose 20 steps each take a
slice of the rows and add that slice's row errors as they complete. The answer to the upload is
the panel of the running job, and that panel holds the element that opens the job's event stream,
as in the long job. Datastar posts the form with `@post(…, {contentType: 'form'})`, morphs the
HTML of the answer into the page by id, and follows the job with `datastar-patch-elements`
events; htmx posts it with `hx-post` and `hx-encoding`, and follows the job with
`hx-sse:connect`.

## Configuration

**The server, the same in every column.** `POST /upload` wraps the body in `http.MaxBytesReader`
at 5 MiB, then reads the file with `r.FormFile("file")` and checks it with `uploads.Parse`.

- A body over 5 MiB, whether the file or any other part makes it so, is "The file is over 5 MiB."
  The limit counts the whole body: the multipart envelope around one file was 190 B here
  (126,786 B for the 126,596 B 2,000-row file), so a file within about that much of 5 MiB is
  refused too. The 20,000-row cap stops a well-formed file long before that: the largest sample is
  1.3 MB.
- No file part, or a file part with no file chosen, is "Choose a file to upload." The input has no
  `required`, so the browser lets an empty form through and the server says so.
- A file that cannot be processed gives its own message: "The file is empty.", "The file has no
  rows after the header.", "The first line must be the header id,name,email,country,plan,signed_up.",
  "Line 1 is not valid CSV." for an image, and "The file has more than 20,000 rows."
- A job already running in the session is "A job is already running."
- A body that is not multipart at all (JSON, no content type, a broken envelope) answers 400; no
  page sends one.

The file is never stored: the handler parses it and keeps only the job's row errors. Under the
5 MiB cap, `FormFile`'s 32 MiB in-memory limit keeps the whole part in memory.

`GET /sample.csv?rows=N` answers `text/csv; charset=utf-8` with `Content-Disposition: attachment;
filename="customers-N.csv"` for N of 200, 2,000 or 20,000, and 400 for anything else.

**The end of a job, the same in every column.** The last message of `GET /watch`, the panel of the
finished job, also empties `#upload-msg`, so that "A job is already running." does not stay
beside "succeeded". It does so at the end of every job, whether or not a refusal is showing:
sending the clear only after a refusal would take state the server does not otherwise keep, a
record per session of its last answer, shared between `POST /upload` and `GET /watch` in each
column. The clear costs 36 B in Datastar and 60 B in htmx once a job (counted), in streams of
26,810 B to 30,107 B here. It also empties a file problem shown while the job ran.

**Datastar.** Two headers on a refusal replace defaults.

- **`POST /upload` answers `text/html`.** Datastar patches a 200 `text/html` answer as it does a
  `datastar-patch-elements` event ([actions reference](https://data-star.dev/reference/actions),
  "Response Handling"; read from source, `datastar.js:9`:
  `if(ce?.includes("text/html"))return await k("datastar-patch-elements",…)`). An accepted file is
  answered with the panel of the running job and `#upload-msg` emptied, each morphed into the
  element with its id, the default. Each answer is one body, so it needs no stream. datastar-go
  v1.2.2 writes event streams only, so ds-sdk writes this answer with templ's handler, as ds-raw
  does, and the two columns' `/upload` code is the same. `GET /watch` stays an event stream. The
  event-stream answer was built and measured too (Lighter markup).
- **A refused file is answered with its message alone,** escaped by templ, and two headers:
  `datastar-selector: #upload-msg`, in place of the default, no selector, under which each element
  of the body is patched into the element with its id; and `datastar-mode: inner`, in place of the
  default, `outer`, which morphs the element whole. With both, the message goes inside
  `#upload-msg` in place of its content, as htmx's `innerHTML` swap puts it. A body with no element
  has no id to match, and Datastar refuses a mode other than `outer` or `replace` without a
  selector (`PatchElementsExpectedSelector`, `datastar.js:9`), so the answer needs both. The
  accepted answer cannot take this form: its two elements, the panel and the emptied line, could
  not share one selector.
- `{contentType: 'form'}` on the form's `@post`. The default, `'json'`, sends the signals, not the
  form. In form mode Datastar builds `new FormData(form)` and sends it as `multipart/form-data` only
  when the form's `enctype` attribute says so; otherwise it sends the form URL-encoded, which
  carries the file as the text `[object File]` (What was awkward; read from source,
  `internal/web/assets/static/vendor/datastar/datastar.js:8`:
  `let Z=b.getAttribute("enctype")==="multipart/form-data";Z||(j["Content-Type"]="application/x-www-form-urlencoded")`).
  So the form carries `enctype="multipart/form-data"`; the [actions
  reference](https://data-star.dev/reference/actions) says of it, "This should be used when
  uploading files." A form request sends no signals.
- `data-on:submit` on the form: Datastar prevents the browser's own submit for a `submit` handler on
  a form ([attributes reference](https://data-star.dev/reference/attributes), `data-on`).
- `data-indicator:_uploading` on the form, true while a request the form started is in flight
  (`datastar.js:9`); `data-attr:disabled="$_uploading"` on the Upload button; and
  `data-show="$_uploading"` on the uploading line, with `style="display: none"` so it stays hidden
  before Datastar runs, as the reference advises for `data-show`. By default nothing marks the
  request in flight.
- The button is disabled because the default `requestCancellation: 'auto'` aborts an earlier
  request with the same method and URL, from any element (`datastar.js:6`): a second Upload would
  abort the first upload and start again.
- `data-on:change` on the file input puts `el.files[0]`'s name and size in the local signals
  `_file.name` and `_file.size`, which the uploading line's `data-text` shows.
- The running panel opens `GET /watch` with `data-init="@get('…/watch')"` and keeps every fetch
  default, for the reasons the long job's notes give.

**htmx.**

- `hx-encoding="multipart/form-data"`, the attribute htmx's docs name for file uploads
  ([hx-encoding](https://four.htmx.org/reference/attributes/hx-encoding/)). htmx sends multipart
  when `hx-encoding`, or failing that the form's `enctype`, says so, and URL-encoded otherwise
  (read from source, `internal/web/assets/static/vendor/htmx/htmx.min.js`:
  `"multipart/form-data"!==(this.#E(t,"hx-encoding")??s?.enctype)`). The form also carries
  `enctype`, the look both columns share, so here the attribute repeats it (Lighter markup).
- `hx-target="#job"` and `hx-swap="outerMorph"`: the default target is the form and the default
  swap `innerHTML` (`defaultSwap:"innerHTML"`); the answer is the panel, morphed in place.
- `hx-status:422="target:#upload-msg swap:innerHTML"`. htmx 4.0.2 swaps every response except 204
  and 304 (`noSwap:[204,304]`), so without it a refused file's 422 would replace the panel with the
  bare message. With it, the message goes inside `#upload-msg`.
- `hx-indicator="#upload-sending"`: without it htmx's request class goes on the requesting element,
  the form, and the uploading line sits after the form. htmx's own indicator CSS
  (`includeIndicatorCSS`, on by default) shows the line while the class is on it.
- `hx-disable="find button"` disables Upload while the request runs. By default nothing is
  disabled, and the default `hx-sync`, "queue first", would send a second Upload after the first
  had finished, to be told a job is running.
- `hx-on:change` on the file input writes the file's name and size into the uploading line's
  label.
- The running panel's `#job-progress` carries `hx-sse:connect="…/watch"`, `hx-target="#job"` and
  `hx-swap="outerMorph"`, the long job's stream mode. There is no poll mode here.
- Cancel answers 204 in every column, which htmx does not swap; the stream brings the canceled
  panel, as it does in Datastar.

## Findings

Observed in the lab in headless Brave over HTTP/2, with latency at 500 ms and gzip on unless
stated. Statements read from source rather than seen say so. Every upload chose its file with
Playwright's `setInputFiles`, which also lets the image past the input's
`accept=".csv,text/csv"`, as a person can by choosing "All files" in the picker. KB means 1,024 B.

**A closed store.** After the runner is closed, Upload and Cancel answer 503 in every column and
`/watch` ends after its first message. Datastar patches nothing for a non-200 answer (read from
source, `library/src/plugins/actions/fetch.ts:594-607`); htmx 4 swaps the text body into the target,
since `noSwap` is only 204 and 304 (`htmx.org@4.0.2 dist/htmx.js:203`, `:2272-2285`).

### The sequence

Reset, then in each pane in turn: tag `#upload-msg` with a property; download the 2,000-row
sample by its link; upload a 1,795 B PNG; press Upload with no file; upload a 6 MiB CSV; upload
the 2,000-row sample; upload the 200-row sample while that job runs; watch the job to its end;
download the 20,000-row sample, upload it and watch it to its end.

All three panes showed the same, in the same order:

| step | `#upload-msg` | panel |
|---|---|---|
| image | Line 1 is not valid CSV. | No file processed yet. |
| no file | Choose a file to upload. | No file processed yet. |
| 6 MiB | The file is over 5 MiB. | No file processed yet. |
| 2,000 rows | empty | customers-2000.csv running, 1 row error after the first step |
| 200 rows while it ran | A job is already running. | the 2,000-row job going on |
| 2,000 rows, at the end | empty | succeeded, 60 row errors, 20 listed, "and 40 more" |
| 20,000 rows | empty | customers-20000.csv running |
| 20,000 rows, at the end | empty | succeeded, 735 row errors, 20 listed, "and 715 more" |

- The downloads were `customers-2000.csv` and `customers-20000.csv`, 126,596 B and 1,305,482 B.
- The first row error in both jobs was "Row 85: the sign-up date must be YYYY-MM-DD."
- Each job's `/watch` stream ended once the job had finished, and no request followed.
- "A job is already running." stayed until the 2,000-row job had finished, and the job's last
  message emptied it.
- The browser logged "Failed to load resource: the server responded with a status of 422" four
  times, once for each refused upload in the htmx pane. Datastar answers a refused file with 200
  and HTML, so its panes logged nothing.

### `#upload-msg` keeps its node

A property set on `#upload-msg` before the sequence was still on it after every answer, in every
pane: the four refusals, the two good uploads that emptied it, the job's patches of the panel
beside it, and the job's last message that emptied it. Datastar puts a refusal's message inside
it, as the answer's headers say, and morphs the emptied element of a good upload and of the job's
last message by its id; htmx swaps the 422's text into it, and the good upload's out-of-band copy
with `hx-swap-oob="innerHTML"` replaces only its content. Its `role="alert"` stayed. Not checked
with a screen reader.

### What each pane could show during an upload

Both libraries send the request with `fetch` (`datastar.js:9`, `await fetch(o,{…,signal:H})`;
`htmx.min.js`, `e.fetch(e.request.action,e.request)`), and neither file holds any upload progress:
no `XMLHttpRequest`, and not the word "progress", in either (read from source). A `fetch` reports
nothing until the response's headers arrive, so neither library can say how much of the file has
gone. Each pane shows what the browser knows before sending: the file's name and size, read from
the input's `File` on `change`, beside a `<progress>` with no value, which the browser draws as
indeterminate.

Sampled 100 ms and 400 ms after each Upload click:

- **Datastar:** the uploading line was shown at 100 ms (`display: flex`), labelled "Uploading
  customers-2000.csv (124 KB)…" or "Uploading customers-20000.csv (1,275 KB)…", or "Uploading…"
  with no file chosen, and Upload was disabled; the line was hidden and the button enabled again
  once the answer came.
- **htmx:** the same label and the same disabled button, with the line still fading in at 100 ms
  (opacity 0.23 to 0.32, htmx's 200 ms transition) and fully shown at 400 ms.

A real percentage would need code outside both libraries: an `XMLHttpRequest` with
`upload.onprogress` posting the same `FormData`, the same hand-written script in either column.
Not built. On this machine the upload itself is too quick to watch: the wire panel timed each
20,000-row upload at 509 ms to 514 ms, 500 ms of it the lab's latency.

The 6 MiB file did not have to be sent whole. The server read 5 MiB and 1 B, the most the limit
lets through (the wire panel's request body, 5,242,881 B, against the file's 6,291,539 B), and
answered at once: the wire panel timed it at 514 ms to 515 ms, 500 ms of it the lab's latency, and
each pane showed the message.

### Where the state lived

- **Server, every column:** one job per session in the column's own runner. The state panel showed
  `null` before the first good upload, then the job: id, steps, steps done, status, the file's
  name, and the row errors so far. The file itself is not kept.
- **Browser, ds-sdk and ds-raw:** the URL, the file input, and the local signals `_file` (name and
  size) and `_uploading`. Datastar sends no signal whose name starts with `_` (the default
  `filterSignals` excludes `/(^|\.)_/`, `datastar.js:6`), and a form request sends none, so no
  request carried them: `GET /watch` went out with `datastar=%7B%7D`, the empty object.
- **Browser, htmx:** the URL and the file input, which the client panel showed as
  `file = customers-20000.csv`. During an upload the client panel showed
  `disabled button.button "Upload"` and `requesting div#upload-sending` in htmx, and
  `disabled button.button "Upload"` with `"_uploading": true` in Datastar.

### Requests and bytes for the sequence

Bytes are raw / sent with gzip. The page is from a fresh session; every other answer is from the
sequence above. Run again with gzip off, every answer was sent at its raw size.

| request | ds-sdk | ds-raw | htmx |
|---|--:|--:|--:|
| page | 1,808 / 847 | 1,808 / 847 | 1,794 / 820 |
| image refused | 24 / 49 | 24 / 49 | 24 / 49 |
| no file | 24 / 49 | 24 / 49 | 24 / 49 |
| 6 MiB refused | 23 / 48 | 23 / 48 | 23 / 48 |
| 2,000 rows accepted | 445 / 274 | 445 / 273 | 469 / 292 |
| its `/watch` | 27,647 / 1,303 | 27,626 / 1,299 | 26,810 / 1,251 |
| busy | 25 / 50 | 25 / 50 | 25 / 50 |
| 20,000 rows accepted | 446 / 276 | 446 / 275 | 470 / 293 |
| its `/watch` | 30,107 / 1,320 | 30,087 / 1,317 | 29,311 / 1,293 |

- **The uploads were the same in every column:** 1,978 B for the image, 188 B with no file,
  126,786 B for 2,000 rows, 12,469 B for 200 rows and 1,305,673 B for 20,000 rows, each the file
  and a multipart envelope of about 190 B. Neither library compresses a request body. The headers
  differ, which the wire panel does not count: Datastar adds `Datastar-Request: true`, htmx
  `HX-Request`, `HX-Request-Type`, `HX-Source`, `HX-Target` and `HX-Current-URL`.
- **A refused file:** both libraries answer with the message alone, 23 B to 25 B, Datastar with
  200 and htmx with 422. With gzip on, answers this small grow by 25 B. The headers differ, and the
  wire panel counts bodies only. Datastar names the target in each refusal's headers,
  `datastar-selector: #upload-msg` and `datastar-mode: inner`, 46 B of names and values (54 B as
  HTTP/1.1 header lines). htmx names it once, in the page: the form's
  `hx-status:422="target:#upload-msg swap:innerHTML"`, 50 B of the page's 1,794 B, compressed with
  the rest of the page when gzip is on.
- **The refusals' headers over HTTP/2.** HPACK sends a header in full the first time on a
  connection and after that as an index into a table, 1 B a header here. Measured with the
  DevTools protocol (the HEADERS frame, `Network.responseReceived`'s `encodedDataLength`), pressing
  Upload with no file in one pane on a fresh connection, gzip off: the first refusal's headers were
  79 B in each Datastar column against 42 B for htmx's first 422, and every later one 15 B against
  13 B. In a run of both gzip modes, later ones were 15 B against 13 B with gzip off and 17 B
  against 15 B with gzip on. Answering the element whole, without the two headers (Lighter
  markup), the same run gave 13 B against 13 B with gzip off and 15 B against 17 B with gzip on:
  later headers vary by a few bytes with what the table holds, and the two headers' own share is
  their 2 B of references. An answer in a new second carried the new `Date`, about 23 B more, in
  every column. The three panes share one connection, so in the lab the second Datastar pane
  reuses the entries the first one added.
- **An accepted file:** the panel is the same 409 B in both libraries. Datastar's other 36 B are
  the emptied `#upload-msg`; htmx's other 60 B are the same element with
  `hx-swap-oob="innerHTML"`, which sends it out of band. The Datastar answer is 24 B smaller, 17 B
  to 19 B with gzip; with htmx's `<hx-partial>` (Lighter markup) the gap would be 5 B.
- **The `/watch` streams** sent 19 to 21 events, the count depending on how far the job had got
  when the stream opened, so their totals differ by run, not by library. The last event also
  empties `#upload-msg` (Configuration). The long job's notes compare bytes per event.
- **The sample downloads,** the same in each column: 126,596 B (25,527 B with gzip) and
  1,305,482 B (247,296 B).

### Lighter markup, measured and not adopted

Each was built in a scratch copy, run in the browser and measured as above, unless it says
"counted".

- **Datastar: an event stream for the upload's answer,** as examples 1 to 6 still answer where
  one answer patches signals and elements, or elements in two modes; built and run first. A refused
  file was one `datastar-patch-elements` event, 107 B to 110 B (142 B to 145 B with gzip), against
  59 B to 61 B (84 B to 86 B) for the element as HTML, the next alternative. An accepted file was
  two events, the panel and then the
  emptied `#upload-msg`, 541 B to 544 B (387 B to 392 B), or 494 / 311 B
  as one event holding both ([SSE events](https://data-star.dev/reference/sse_events): an event
  patches every top-level element in it by its id), against 445 B to 446 B (273 B to 276 B) as
  HTML. The elements, the morph by id and the node kept were the same; the event framing was all
  of the difference. Not adopted: an answer of one body needs no stream, and Datastar's docs list
  `text/html` among the answers an action handles (Configuration).
- **Datastar: a refusal answered as the element,** the way both columns answered before:
  `<p id="upload-msg" role="alert">` holding the message, with no headers, which Datastar morphs
  into the element with its id in the default mode, as it does the accepted answer's elements. The
  image and no file were 60 / 85 B, the 6 MiB file 59 / 84 B and the busy refusal 61 / 86 B,
  against 24 / 49 B, 24 / 49 B, 23 / 48 B and 25 / 50 B; the 36 B are the element's tags. Its
  later headers were 13 B with gzip off and 15 B with gzip on, 2 B fewer than with the two headers
  (Requests and bytes). The morph kept the element, its role and the messages, and the uploading
  line hid and the button came back, as with the two headers. Not adopted: htmx sends the message
  alone into the kept element, and Datastar does the same with two headers: 36 B less a body, for
  2 B more of headers on each later refusal, and on a connection's first refusal 79 B of headers
  against htmx's 42 B.
- **htmx: `<hx-partial id="upload-msg"></hx-partial>`** in place of the out-of-band
  `<p … hx-swap-oob="innerHTML">`. htmx 4's partial swaps the inner HTML of the element with its id
  ([hx-partial](https://four.htmx.org/reference/tags/hx-partial/)). The answer was 450 / 276 B
  against 469 / 292 B, and `#upload-msg` was emptied and kept its node; the job's last `/watch`
  message would be 19 B smaller too (counted). Not adopted: the column uses `hx-swap-oob`, as the
  earlier examples do for an element out of band.
- **htmx: no `hx-encoding`.** With the attribute removed from the form in the live pane, the
  200-row upload still went as `multipart/form-data` (12,469 B) and the job ran to "succeeded",
  because htmx falls back to the form's `enctype`. The page would be 34 B smaller, 8 B with gzip.
  Dropping `enctype` and keeping `hx-encoding` would save 30 B in htmx alone (counted). Not
  adopted: htmx's docs name `hx-encoding` for uploads, and both columns' forms share
  `enctype="multipart/form-data"`, which the Datastar column needs.
- **htmx: the uploading line inside the form.** htmx would then show it with no `hx-indicator`,
  since the request class lands on the form and its indicator CSS shows an `.htmx-indicator`
  inside a requesting element: 51 B less on the page, the attribute and the line's `id` (counted).
  Not adopted: both columns show the line under the form.
- **Datastar: the file as base64 in a signal,** the approach of Datastar's
  [file upload example](https://data-star.dev/examples/file_upload): an input with
  `data-bind:csv` and `@post` in the default JSON mode, the server decoding the base64. The signal
  must not start with `_`, or Datastar would not send it. With the 2,000-row file the signal held
  168,796 B of base64, the POST body was 168,867 B against the multipart upload's 126,786 B
  (+33%), and the job ran to "succeeded". The signal then went with every later request:
  `GET /watch` carried the whole file again in its URL, a query of 168,932 B. With the 20,000-row
  file the POST body was 1,740,716 B, and the `/watch` URL of 1,740,826 B never reached the server;
  the same URL fetched by hand from the pane failed with `TypeError: Failed to fetch`. Keeping the
  signal out of later requests would take a patch that empties it or a `filterSignals` option on
  each of them. The example's own form says "Pick anything less than 1MB". Not adopted: the
  [actions reference](https://data-star.dev/reference/actions) says `multipart/form-data` "should
  be used when uploading files".
- **Datastar: backtick strings.** ``@post(`…/upload`, {contentType: `form`})`` would avoid four
  `&#39;`, 16 B on the page, and the running panel's two URLs 16 B in each answer and event that
  carries it (counted). Not adopted: Datastar's docs write `@post('/endpoint')`, as the earlier
  examples' columns keep.

### The long job's runner, reused

The runner is example 2's, unchanged in shape: one job per session, `Start` refusing a second
with `ErrBusy`, `Cancel`, and `Watch` for the stream. A checked file becomes its spec through
`Result.Spec(name)`: the file's name, 20 steps (fewer for a file of fewer rows), and each bad row's
message on the step that processes that row. A step adds its messages when it completes, so the
count and the list grow with the progress bar, and a bad row never fails the job. The panel and
its `/watch` stream follow the long job's shape in every column.

### Line counts

From the source panel. Every column also uses `internal/domain/jobs` and
`internal/domain/uploads`, which the panel names without counting.

- **ds-sdk:** 200 lines (`ds/views.templ` 93, `dssdk/handlers.go` 107), nothing shared in the
  repository.
- **ds-raw:** 211 lines (`ds/views.templ` 93, `dsraw/handlers.go` 118) + 196 shared
  (`internal/dsraw` 85, `internal/sse` 111).
- **htmx:** 227 lines (`hx/handlers.go` 117, `hx/views.templ` 110) + 111 shared (`internal/sse`).

Each column reads the file and turns errors into messages in its own two small functions, `read`
and `problem`, the same in all three.

### The SDK against the standard library

- `POST /upload` is the same code in both columns. datastar-go v1.2.2 writes event streams only,
  so the SDK column writes its HTML answer with templ's handler and sets a refusal's two headers
  itself, as ds-raw does.
- The ds-raw handler is 11 lines longer than ds-sdk's, all in `/watch`: it renders each patch to a
  string before sending it, and answers 500 when the stream cannot start, where the SDK's
  `NewSSE` panics (each column's `TestStreamSetupFailure`).
- The SDK ends each event with one more blank line, 1 B an event. `TestSDKAndRawEmitSameEvents`
  runs the page, every refused file, an accepted one, a busy one, the running page, `/watch`, a
  sample and Cancel in both columns. It finds the same status, Content-Type, `datastar-selector`
  and `datastar-mode` for every answer, the same body for every answer but `/watch`, and the same
  events for `/watch`; each refusal goes inside `#upload-msg`.

### What was awkward

- **Neither library can show upload progress.** Both send with `fetch`, so each pane can name the
  file and its size and show an indeterminate bar, nothing more (What each pane could show).
- **The uploading line moves the page in Datastar and holds its place in htmx.** `data-show` hides
  an element with `display: none` (`datastar.js:9`), so the Datastar panel moves down a line when
  an upload starts and back when it ends. htmx's built-in indicator CSS (`includeIndicatorCSS`, on
  by default) hides an `.htmx-indicator` with `opacity:0; visibility: hidden`, so the line keeps
  its room and the htmx panel sits a line lower at rest. Neither library forces this; one line
  aligns either pane with the other, and both were tried in the live panes:
  - htmx: the rule `.upload-sending.htmx-indicator:not(.htmx-request){display:none}` let the panel
    rest where Datastar's does, 127 px down the pane against 161 px, and the line still showed
    during an upload;
  - Datastar: `data-style:visibility="$_uploading ? 'visible' : 'hidden'"` in place of `data-show`
    let the panel rest where htmx's does, at 161 px.

  Each column keeps the way its library's docs show a line while a request runs: `data-show` in
  Datastar, the `htmx-indicator` class in htmx.
- **Datastar's form mode depends on an HTML attribute.** With `enctype` removed from the form in
  the ds-sdk pane, the upload went URL-encoded as `file=%5Bobject+File%5D`, 22 B, and the server
  answered 400. The page showed nothing; only the browser's console logged the 400.
- **The obvious Datastar approach doesn't scale.** The official example's base64 signal costs a
  third more on the upload and goes with every later request until it is emptied (Lighter markup).
- **A refused file answers 422 in htmx,** which the browser logs as an error in the console;
  Datastar answers 200, which it does not.
- **Known gap: focus after Upload and Cancel.** Upload disables its button while the file goes,
  and Cancel's answer takes its button away. Pressed with Enter at 0 ms of latency, each left focus
  on `<body>` in all three panes. No column moves it.
- No column keeps a workaround.
