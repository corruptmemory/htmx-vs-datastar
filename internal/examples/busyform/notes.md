A form for a new customer, with a name, an email address, a plan and a number of seats, whose save
takes one to three seconds on the server and can fail validation. While the save is in flight the
button is disabled and reads "Saving…", and a second press, or Enter in a field, does nothing. A
failed save puts each message in `<p id="<field>-error">` beside its field, marks the field
`aria-invalid="true"` with `aria-describedby` naming the message, and focuses the first invalid
field. A good save clears the form, says "Saved <name> (customer <id>)." in the status line,
`<p id="form-msg" role="status">`, and lists the customer in `<ul id="saved">`; a failed save
empties the status line. Each column saves to a desk of its own, one list of customers per session,
which Reset empties. The desk waits on the request's context, so a request that ends early, a closed
tab or a reload, stores nothing. Datastar keeps the fields in signals and posts them as JSON; a
failed save's answer replaces the form, a good save's morphs the cleared form in, patches the list
and empties the signals, and both patch the status line. htmx posts the form's fields; the answer,
422 with the form and its messages or 200 with the cleared form, replaces the form, and carries the
status line's text and, after a save, the list out of band.

## Configuration

**Both columns.** The form carries `novalidate`, so every draft reaches the server, which
validates it; the fields still carry `required` and the email field `type="email"`, so without
`novalidate` the browser would check them first (Findings). Seats is a text field with
`inputmode="numeric"`, so "abc" reaches the server and comes back as a message. Each answer
carries the whole form, which each column replaces where its library's morph fails the pattern,
below. The status line sits after the form, outside it, so no swap of the form touches it: a live
region has to be in the page before its text changes for a screen reader to announce the change,
and one put in with its text already in it may not be. Each answer sets the line's text and keeps
the element; in the browser a property set on `#form-msg` before the sequence was still on it
after every answer, in all three panes (Findings).

**Datastar.** One setting replaces a default, the patch mode of a failed save's form.

- Signals: `name`, `email`, `plan` and `seats`, declared on `<main>` as
  `data-signals="{name: '', email: '', plan: '', seats: ''}"` and bound to the fields with
  `data-bind`; `ds/signals.go` reads them into a draft.
- The form: `data-indicator:_saving data-on:submit="@post('…/save')"`. `data-indicator` "creates a
  signal and sets its value to true while a fetch request is in flight", which the docs suggest for
  "disabling a button" ([attributes](https://data-star.dev/reference/attributes)). `_saving` starts
  with an underscore, so requests leave it out (`exclude = /(^|\.)_/`, read from source,
  `datastar@v1.0.5 library/src/plugins/actions/fetch.ts:40`). Datastar prevents the form's own
  submit.
- The button: `data-attr:disabled="$_saving"` and `data-text="$_saving ? 'Saving…' : 'Save'"`.
- Focus: the first invalid field carries `data-init="el.focus()"` in the patched form.
- A failed save's form patch uses mode `replace`, the SDK's `WithModeReplace()`, in place of the
  default `outer`, which morphs. `data-init` runs "when an element is patched into the DOM, and any
  time the attribute is modified" ([attributes](https://data-star.dev/reference/attributes)), and
  Datastar's morph sets an attribute only when its value differs (read from source, the morph's
  attribute loop in the vendored `datastar.js`). With the morph, the first failed save focused
  Name, and a second failed save of the same empty form left focus on `<body>`: the field already
  carried the same `data-init`, so it did not run again. With `replace` each answer's fields are
  new elements; the inputs bind again to the signals, which still hold what was typed, and Name
  took focus both times. The replace costs 19 B a failed save, the `mode replace` line. A good
  save's form keeps the default morph: the cleared form carries no `data-init`, the signals patch
  after it empties the fields, and the morph keeps each field, so focus stayed where it was.
- The status line: `ds.Status`, patched in the default mode. The morph matches it by its id and
  changes its text, so it stays the same element.
- A failed save answers 200 with two `datastar-patch-elements` events: the form with its messages,
  replaced, then `<p id="form-msg" role="status"></p>`. A good save answers 200 with four, in the
  default mode: the cleared form, the status line with its message, `#saved`, then
  `{"name":"","email":"","plan":"","seats":""}`, which empties the fields.
- Both answers stay event streams, though Datastar also patches a plain answer: `text/html` as
  elements, each by its id, or `application/json` as signals
  ([actions reference](https://data-star.dev/reference/actions), "Response Handling"; read from
  source, `datastar.js:9`). A good save patches signals as well as elements, and a plain answer
  carries one kind of patch. A failed save patches elements only, but in two modes, the form
  replaced and the status line morphed, and a plain `text/html` answer gives every element one
  mode, the default or the one its `datastar-mode` header names. Both were measured, and each
  lost one of the two, so the stream's framing is what keeping both costs (Lighter markup).
- `requestCancellation` stays `'auto'` (`datastar@v1.0.5 library/src/plugins/actions/fetch.ts:43`):
  a second `@post` to the same URL, from any element, would abort the first (`:58-62`). No second
  request reached it (Findings).

**htmx.** Two settings replace defaults, the swap and the indicator.

- The form: `hx-post="…/save" hx-target="this" hx-swap="outerHTML"`. The default swap is
  `innerHTML`, which would put the answer's form inside the old one.
- `outerHTML`, not `outerMorph`. htmx's morph "preserves the user's value unless the `value`
  attribute changes between old and new content" ([morphing
  guide](https://four.htmx.org/docs/morphing-swaps-guide), and
  `htmx.org@4.0.2 dist/htmx.js:2205-2216`). The empty form and the cleared form both carry
  `value=""`, so with `outerMorph` a good save made straight from the empty form showed "Saved Mara
  Quill (customer 1)." with the fields still holding Mara Quill, mara@example.com, team and 12.
  `outerHTML` puts in new fields, holding what the server sent.
- `hx-indicator="find button" hx-disable="find button"` on the form. In htmx 4, `hx-disable` takes a
  selector and disables those elements for the duration of the request
  ([docs](https://four.htmx.org/docs), "Disabling Elements";
  `htmx.org@4.0.2 dist/htmx.js:1786-1796`); htmx 2's `hx-disable`, which turned htmx off for an
  element, is `hx-ignore` in htmx 4 (`:240-242`). `hx-indicator` puts the request class,
  `htmx-request`, on the button in place of the default, the requesting element, here the form
  (`:1758-1774`).
- The busy text: the button holds `<span class="idle">Save</span><span class="busy">Saving…</span>`,
  and a `<style>` in the page shows one or the other by the request class:
  `.busy-form .busy, .busy-form .htmx-request .idle { display: none; }` and
  `.busy-form .htmx-request .busy { display: inline; }`, after the docs' "Custom Request Indicator
  CSS". The rules sit in `hx/views.templ`, so the source panel counts them.
- Focus: the first invalid field carries `autofocus`. htmx 4 honours it in swapped content: after
  each swap it focuses the first `[autofocus]` in the new content itself
  (`htmx.org@4.0.2 dist/htmx.js:1196-1200`, called at `:1507`), with `outerMorph` and with
  `outerHTML`. The browser does not: on each swap it logged, at info level, "Autofocus processing
  was blocked because a document already has a focused element." After a good save, focus went back
  to the field where Enter was pressed: htmx gives focus back after an `outerHTML` swap to the new
  element with the old one's `id` (`:1396-1406`, `:1478-1483`).
- The status line: each answer carries `<p id="form-msg" role="status" hx-swap-oob="innerHTML">`
  after the form, holding the line's text. `hx-swap-oob` takes a swap style
  ([docs](https://four.htmx.org/docs), "Customizing OOB Swaps"); with `innerHTML` htmx strips the
  answer's element and puts its content into `#form-msg` (`htmx.org@4.0.2 dist/htmx.js:1091-1109`),
  so the element stays.
- A failed save answers 422 with the form and the emptied status line. htmx 4.0.2 swaps every
  response except 204 and 304 (`config.noSwap`, `htmx.org@4.0.2 dist/htmx.js:203`, `:2272-2285`)
  into the element's own target, so the 422 lands in `hx-target="this"` with no `hx-status`
  attribute, and its out-of-band element is swapped too; in the browser the messages showed, and the
  status line emptied, after every failed save. A good save answers 200 with the cleared form, the
  message out of band and `<ul id="saved" hx-swap-oob="true">`.
- `hx-sync` keeps its default, `queue first` (`htmx.org@4.0.2 dist/htmx.js:690`, `:90-117`): no
  second request reached it (Findings).
- `hx-pending`, the official extension to "show custom content during requests"
  ([docs](https://four.htmx.org/docs), extensions), is not used: the busy button needs only the
  request class and `hx-disable`.

No code was copied from either library's examples; the patterns followed are named above.

## Findings

Observed in the lab in headless Brave over HTTP/2, at 200 ms of latency. Statements read from
source rather than seen say so and cite the file and line: htmx 4.0.2's `dist/htmx.js`, and
Datastar 1.0.5's `library/src/plugins/actions/fetch.ts`, whose bundle is the vendored
`datastar.js`.

### The sequence

Reset, then in each pane in turn: Save on the empty form; Save again; fill in Mara Quill,
mara@example.com, team and 12, double-click Save, then focus Seats and press Enter while the save
is in flight; then Mara Quill, mara@example.com, starter and 3, and Save. In all three panes:

- the button was disabled and read "Saving…" when first read after the click, 32 to 69 ms later,
  and still 150 ms later, and read "Save" again once the answer was in;
- both empty saves showed the four messages, marked all four fields invalid and put focus on Name;
- the double-click and the Enter made one request between them, and one customer was saved: the
  form cleared, "Saved Mara Quill (customer 1)." showed in the status line, focus stayed on Seats,
  and the list held one customer;
- the same email again showed "That email address is already saved." beside Email, marked only
  Email invalid, put focus on Email, kept the other fields as typed, emptied the status line, and
  saved nothing;
- a property set on `#form-msg` before the first Save was still on it after each of the four
  answers, and `#form-msg` was never inside the form: the status line stayed one element.

The Datastar consoles stayed empty. The htmx console logged the browser's "Failed to load
resource: the server responded with a status of 422" for each failed save, and the autofocus line
above.

### What disabled the button, and what stopped the second request

- **Datastar:** `data-indicator:_saving` sets `_saving` to true when its own element's fetch starts,
  and `data-attr:disabled="$_saving"` sets the attribute. Both happen inside the submit handler: the
  `@post` action dispatches its start before its first `await`
  (`datastar@v1.0.5 library/src/plugins/actions/fetch.ts:214`), and Datastar runs a `data-on`
  handler in a batch whose effects run as it ends (read from source, the `on` plugin in
  `datastar.js`).
- **htmx:** `hx-disable` sets `disabled` on the button before the fetch
  (`htmx.org@4.0.2 dist/htmx.js:581`), with no `await` before it on this form: `#handleTriggerEvent`
  awaits only `hx-vals` and `hx-headers` that return promises (`:471-544`).
- **The second request** was stopped by the disabled button in every column, before either
  library saw it: a disabled button takes no click, and Enter in a field does nothing when the
  form's default button is disabled. A capturing `submit` listener counted one submit event for the
  double-click and the Enter together, and one for two `click()` calls on the button in one task,
  in all three panes; the wire showed one POST each time. Neither `requestCancellation` nor
  `hx-sync` was reached.

**A second submit that gets past the button.** `form.requestSubmit()` ignores the button, so it
stands for any submit the button does not guard. Each run: Save a valid draft, then 300 ms later
change its email and call `requestSubmit()`, which sends the draft with the new email.

| | requests | server | page |
|---|---|---|---|
| Datastar, `requestCancellation: 'auto'` | first aborted, the server logging 503 after 310 ms; second 200 | the second saved | the second |
| htmx, `hx-sync` default (`queue first`) | first 200, then second 200, sent after the first's answer | both saved | the first only: 3 customers listed, 4 on the server |
| htmx, `hx-sync="this:drop"` | first 200; second never sent | the first saved | the first |
| htmx, `hx-sync="this:replace"` | first aborted, 503 after 311 ms; second 200 | the second saved | the second |

With the default, htmx queued the second submit and sent it once the first had answered; its answer
was not swapped, since its target, the form, had been replaced (`htmx.org@4.0.2 dist/htmx.js:613`),
so the page showed one customer fewer than the server held. `this:drop` or `this:replace` would
guard against it, at 20 or 23 B a form; neither is set, since no click or key reaches it.

### Focus

- **Datastar:** `data-init="el.focus()"` on the first invalid field, run as the replaced form goes
  in. With the default morph, a repeated failure on the same field did not move focus
  (Configuration).
- **htmx:** `autofocus` on the first invalid field, focused by htmx after the swap.
- After a good save focus stayed on Seats, where Enter was pressed, in all three panes: Datastar's
  morph keeps the field, and htmx gives focus back after an `outerHTML` swap to the new element
  with the old one's `id`.

### Without `novalidate`

With `novalidate` removed in the browser, Save on the empty form sent nothing in all three panes:
the capturing listener counted no submit event, the wire showed no request, the browser focused Name
and marked all four fields `:invalid`, and an email of "x" got the browser's own "Please include an
'@' in the email address. 'x' is missing an '@'." The browser validates before it fires `submit`, so
neither library sees the press, and the server's messages, the duplicate email's included, show only
for drafts the browser lets through; "abc" in Seats passes the browser. htmx would also call
`reportValidity()` itself for a form without `novalidate` (`htmx.org@4.0.2 dist/htmx.js:403`,
`:1808-1809`); Datastar checks validity only for `contentType: 'form'`
(`datastar@v1.0.5 library/src/plugins/actions/fetch.ts:160`).

### Typing while the save is in flight

The fields stay enabled during a save in every column. Typing "Zed Moor" into Name 300 ms after
Save on the empty form: after the failed save, both Datastar panes showed "Zed Moor", since the
replaced input binds to the signal the typing set, and the htmx pane showed the empty value the
server sent back.

### Leaving mid-save

Reloading each pane 500 ms after Save on a valid draft saved nothing in any column; the server
logged each POST as 503 after 0.84 to 1.15 s, the time its context ended.

### Where the state lived

- **Server, every column:** the desk's customers for the session. The state panel showed the count
  and the last 10 customers, newest first, `{"count": 0, "customers": []}` after Reset.
- **Browser, ds-sdk and ds-raw:** the signals. During a save the client panel showed `name`,
  `email`, `plan`, `seats` and `"_saving": true`, and the disabled button; afterwards
  `"_saving": false`. Each POST carried the four field signals as JSON, 43 B for the empty form and
  75 B for Mara Quill's draft.
- **Browser, htmx:** the form's fields. During a save the client panel showed the disabled button
  and the button among the elements in flight (`requesting button.button`). Each POST carried the
  fields form-encoded, 25 B for the empty form and 59 B for Mara Quill's draft.

### Requests and bytes for the sequence

One request per save in every column. Bytes per answer, gzip off / gzip on, as the wire panel
counts them (response bodies):

| step | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| empty form | 1,520 / 669 | 1,518 / 667 | 1,456 / 544 |
| empty form again | 1,520 / 669 | 1,518 / 667 | 1,456 / 544 |
| good save | 1,428 / 796 | 1,424 / 792 | 1,276 / 499 |
| email taken | 1,295 / 611 | 1,293 / 609 | 1,267 / 520 |
| 4 requests | 5,763 / 2,745 | 5,753 / 2,735 | 5,455 / 2,107 |

- The page load: ds-sdk and ds-raw 1,843 B (754 B with gzip), htmx 1,897 B (752 B), the htmx page
  holding its 144 B `<style>`.
- Datastar answered with `text/event-stream`, every status 200: two events for a failed save,
  four for a good one. htmx answered with `text/html`, 422 for a failed save.
- In the failed save's answer, Datastar's form was 1,368 B against htmx's 1,397 B: htmx's fields
  carry `name` and `value`, its form five `hx-*` attributes and its button two spans, against
  Datastar's `data-bind`, `data-on:submit`, `data-indicator`, `data-attr` and `data-text`.
  Datastar's other 152 B in ds-sdk (150 B in ds-raw) were the two events' framing (the event line,
  the `mode replace` line in the first, the `elements` prefix and the blank lines), 68 B and 49 B in
  ds-sdk and 67 B and 48 B in ds-raw, and the 35 B status line; htmx's other 59 B the status line
  with `hx-swap-oob="innerHTML"`. The framing is what keeping both the status line's element and
  focus costs in Datastar with these views: as one `text/html` body the answer was 1,403 B, 53 B
  under htmx's, but a plain answer gives all its elements one mode, and it lost either the status
  line's element or focus on a repeated failure (Lighter markup).
- The good save's answer carried a form of 1,033 B in Datastar against 1,075 B in htmx; Datastar's
  other 395 B were four events' framing, the status line, `#saved` and the emptied signals, htmx's
  other 201 B the status line and the list out of band.
- **What keeping the status line costs,** against a build that carried it inside the form: in
  Datastar 49 B a failed save, an event of its own, and 30 B a good save, the same 49 B less the
  19 B `mode replace` line the good save no longer sends (ds-raw: 48 B and 29 B); in htmx 24 B an
  answer, `hx-swap-oob="innerHTML"`. The page is the same size: the line moved.

### Lighter markup, considered and not adopted

Raw bytes unless stated; "counted" means worked out from the answers above, not run.

- **htmx: `hx-target="this"`** is the default target (`htmx.org@4.0.2 dist/htmx.js:455-464`);
  dropping it saves 17 B in each form, on the page and in every answer. Kept: the plan's markup
  names it.
- **htmx: `hx-indicator="find button"`.** Without it the request class lands on the form, and
  `.busy-form.htmx-request .idle` would do the same; 27 B a form. Kept: the plan names the button
  as the indicator.
- **htmx, considered and not built: the `htmx-indicator` class.** htmx's own indicator CSS shows
  an `.htmx-indicator` element by opacity inside an element in flight
  ([docs](https://four.htmx.org/docs), "Request Indicators"), so
  `<span class="htmx-indicator">Saving…</span>` would need no `<style>` for that span. It hides
  nothing, though: "Save" would stay, and the hidden span would take its width when idle, so the
  idle text would still need a rule of its own.
- **Datastar: backtick strings.** `` @post(`…/save`) `` in place of `@post('…/save')` avoids the
  two `&#39;` templ writes for the quotes, 8 B in each form, on the page and in every answer
  (counted, not run; the longjob and admintable notes ran it). Datastar's docs write
  `@post('/endpoint')`, so the column keeps the quotes, as those columns do.
- **Datastar: the default morph for a failed save** saves the 19 B `mode replace` line, measured on
  the wire (1,452 B against 1,471 B for a failed save, with the status line still in the form), and
  loses focus on a repeated failure.
- **Datastar: one event for a good save.** A `datastar-patch-elements` event "patches one or more
  elements", matching each top-level element by its id
  ([SSE events](https://data-star.dev/reference/sse_events)). Sending the cleared form, the status
  line and the list in one event, with `templ.Join` in ds-sdk, ran the sequence with the same
  results, focus on Seats and the status line kept, and the good save's answer was 1,330 / 629 B
  against 1,428 / 796 B, gzip off / on. A failed save's two patches cannot share an event: the
  form is replaced and the status line morphed. Not adopted: the column keeps one patch for each
  part of the page, the shape the plan sets out, and records the cost here.
- **Datastar: a failed save as one `text/html` body, with `datastar-mode: replace`.** Datastar reads
  an HTML answer's mode from that response header (read from source, `datastar.js:9`, the
  `"selector","mode",…` it reads as `datastar-*` headers). The form and the emptied status line,
  joined with `templ.Join`, were 1,403 B (544 B with gzip) in both Datastar columns against
  1,520 B and 1,518 B (669 B and 667 B) as two events, and the taken email 1,178 B (491 B) against
  1,295 B and 1,293 B (611 B and 609 B). The header adds 20 B of name and value, which the wire
  panel does not count. Name took focus on both empty saves and Email on the taken one, but the
  status line was replaced with the form: the property set on `#form-msg` was gone after the first
  failed save, in both Datastar panes. Not adopted: the status line must stay the element a screen
  reader watches.
- **Datastar: the same body in the default mode,** with no header: the same bytes, and
  `#form-msg` kept its element through every answer, but the second empty save left focus on
  `<body>` in both Datastar panes, as the morphed form's unchanged `data-init` did not run again.
  Not adopted: focus on the first invalid field is part of the pattern.
- **htmx: `<hx-partial id="form-msg">`.** htmx 4's partial targets the element with its id and
  swaps its inner HTML by default ([docs](https://four.htmx.org/docs), "Partials"), 20 B shorter
  than `<p id="form-msg" role="status" hx-swap-oob="innerHTML">`. It ran the sequence with the same
  results and the status line kept, every answer 20 B smaller (1,436 B for a failed save, 1,256 B
  for the good one). Not adopted: the list already goes out of band with `hx-swap-oob`, and one
  mechanism in an answer reads more simply; the docs allow both in one response.

### Line counts

From the source panel. Every column also uses `internal/domain/customers`, which the panel names
without counting.

- **ds-sdk:** 128 lines (`ds/signals.go` 11, `ds/views.templ` 73, `dssdk/handlers.go` 44),
  nothing shared in the repository.
- **ds-raw:** 140 lines (`ds/signals.go` 11, `ds/views.templ` 73, `dsraw/handlers.go` 56) + 196
  shared (`internal/dsraw` 85, `internal/sse` 111).
- **htmx:** 129 lines (`hx/handlers.go` 34, `hx/views.templ` 95, the `<style>` rules included).

### The SDK against the standard library

- The ds-raw handler is 12 lines longer than ds-sdk's: it renders each element to a string before
  sending it, passes the patch mode, and answers 500 when a stream cannot start, where the SDK's
  `NewSSE` panics (each column's `TestStreamSetupFailure`).
- The SDK ends each event with one more blank line, 1 B an event. `TestSDKAndRawEmitSameEvents`
  runs the page and every answer of `/save` in both columns and finds the same events.

### What was awkward

- **Each library's morph fails a form that is answered whole, in one case each.** Datastar's
  leaves an unchanged `data-init` alone, so focus is lost on a repeated failure, and the Datastar
  columns replace a failed save's form; a good save's form morphs, since its fields take their
  values from signals. htmx's leaves an input's value alone when its `value` attribute has not
  changed, so a good save would not clear the form, and the htmx column replaces the form on
  every answer.
- **The status line stays outside the form, by the column's choice.** A status line inside the form
  would keep its element in Datastar on a good save, which morphs the form, and lose it on a failed
  save, which replaces the form, though that answer empties the line anyway. The column keeps the
  line after the form so that it is the same element in every answer, which a screen reader may
  announce more reliably (not checked with a screen reader; the element was checked to survive every
  answer). That costs a patch of its own in each answer, an event in Datastar and an out-of-band
  element in htmx (Requests and bytes). The good save's four events are also the column's choice,
  not the library's: one event can carry them all (Lighter markup). The variant with the line inside
  the form saves about 49 B an answer in Datastar (49 B a failed save and 30 B a good save in
  ds-sdk, 48 B and 29 B in ds-raw), and keeps the node except on a failed save.
- **htmx's busy text takes markup and CSS:** two spans and two rules, against one `data-text`
  expression in Datastar.
- **htmx's queued second submit.** Had a second submit got past the button, the default `hx-sync`
  would have sent it after the first and saved a second customer the page never showed; Datastar's
  default cancels the first, and the server saves only the second.
- **A failed save answers 422 in htmx,** which the browser logs as an error in the console;
  Datastar answers 200, which it does not.
- No column keeps a workaround.
