A four-step setup wizard: an account (workspace name and email), preferences (time zone, theme and
a daily digest), a connection (host and port) and a review, with Back on steps 2 to 4 and Next on
steps 1 to 3. Step 3 has a Test connection button whose test takes one to three seconds on the
server; while it runs the button is disabled and reads "Testing…", and its result lands in
`<p id="conn-result" role="status">`. Next on step 3 asks for a test first: "Test the connection
before going on." Step 4 shows the draft and a Create button; after Create the pane reads
"Workspace <name> is ready." with a Start over link. Every Next re-checks the steps before it, and
a failure shows the first failing step, with each message in `<p id="<field>-error">` beside its
field, the field marked `aria-invalid="true"` with `aria-describedby` naming the message, and focus
on the first invalid field. Each column works with a desk of its own, which keeps per session the
connections tested, the workspaces created and, for htmx, the draft and its step; Reset empties
it. Datastar keeps the draft in signals: all four steps are in the page, each shown while the
signal `step` holds its number, Back changes that signal in the browser, Next and Create post every
signal as JSON, and Test posts the host and port alone. htmx keeps the draft on the server: the page
holds one step, each Next or Back posts the step's fields and the answer is the next step, holding
the draft's values.

## Configuration

**Both columns.** Every form carries `novalidate`, so every draft reaches the server, which
validates it; the fields still carry `required` and the email field `type="email"`. Port is a text
field with `inputmode="numeric"`, so "0" or "abc" reaches the server and comes back as a message.
Each step's fields sit in `<div id="step-<n>-fields">`, the unit both columns send back with
messages. The result line sits beside the Test button, outside that block, and each answer that
changes it sets its text and keeps the element: a live region has to be in the page before its
text changes for a screen reader to announce the change. In the browser a property set on
`#conn-result` stayed on it through every answer in all three panes (Findings).

**Datastar.** Two settings replace defaults, the patch mode of a failing step's fields and the
signals Test sends.

- Signals: `step` and the draft's seven fields, declared on `<main>` with `data-signals` from
  `ds.PageSignals`, whose JSON takes its keys from the draft's `json` tags and its defaults from
  the desk: `{"step":1,"workspace":"","email":"","timeZone":"UTC","theme":"system","digest":true,
  "host":"","port":"5432"}`. Each field binds with `data-bind`; `data-bind:time-zone` binds
  `timeZone`, since "hyphenated names are automatically converted to camel case"
  ([attributes](https://data-star.dev/reference/attributes)). The digest box binds the boolean.
- The steps: four forms, each `data-show="$step == <n>"`. Steps 2 to 4 also start with
  `style="display: none"`, which the docs suggest "to prevent flickering of the element before
  Datastar has processed the DOM" (attributes, `data-show`).
- Back: `data-on:click="$step = $step - 1"`, a `type="button"`; it makes no request.
- Next and Create: `data-on:submit="@post('…/next')"` on steps 1 to 3 and `@post('…/create')` on
  step 4; Datastar prevents the form's own submit.
- Test connection: `data-indicator:_testing data-attr:disabled="$_testing"
  data-on:click="@post('…/test', {filterSignals: {include: /^(host|port)$/}})"
  data-text="$_testing ? 'Testing…' : 'Test connection'"`. `data-indicator` "creates a signal and
  sets its value to `true` while a fetch request is in flight" (attributes); `_testing` starts with
  an underscore, so requests leave it out (`exclude = /(^|\.)_/`, read from source,
  `datastar@v1.0.5 library/src/plugins/actions/fetch.ts:40`).
- Test sends the host and port alone. By default a request carries "all existing signals, except
  those beginning with an underscore"
  ([actions reference](https://data-star.dev/reference/actions)), and `/test` reads only `host`
  and `port`, so the action takes the docs' `filterSignals` option, whose `include` replaces the
  default `/.*/`; the default `exclude` stays. Next and Create send every signal: the server checks
  the whole draft. Measured on the sequence below (Lighter markup).
- The review: each `<dd>` reads the signals with `data-text`, so step 4 needs no request.
- A failing Next or Create answers with two events: `{"step": <failing step>}`, then the failing
  step's fields with their messages and `data-init="el.focus()"` on the first invalid field. The
  signals go first, so the step is shown before the field in it is focused; an element under
  `display: none` cannot take focus. A failure on step 3 sends a third event, an empty
  `#conn-result`, so that a result an earlier test left does not stay beside the new messages.
- That fields patch uses mode `replace`, the SDK's `WithModeReplace()` and ds-raw's
  `dsraw.Patch{Mode: "replace"}`, in place of the default `outer`, which morphs. `data-init` runs
  when an element is patched in and when the attribute changes, and the morph sets an attribute
  only when its value differs, so a repeated failure on the same field would not focus it again.
  Measured with the default morph in both Datastar panes: after a second Next on the empty step 1,
  focus stayed on Next; after a second Test with the host "bad host", it fell to `<body>`. With
  `replace` the first invalid field took focus every time. The replaced inputs bind again to the
  signals, which still hold what was typed.
- A good Next answers `{"step": <n+1>}`, then, leaving step 1 or 3, that step's fields without
  messages, in the default mode. All four steps stay in the page, so without that patch, messages
  from an earlier failure would still show on that step after Back; it is a cost chosen for Back,
  428 B from step 1 and 400 B from step 3 (Findings). Step 2's selects offer only listed values
  and its box binds a boolean, so only tampered signals can fail it, and a good Next from it sends
  the signals patch alone, as `application/json` (below).
- Next on step 3 with no test of the host and port answers `text/html`: step 3's fields without
  messages, then `#conn-result` holding "Test the connection before going on.", each morphed by
  its id. The page already shows step 3, so the answer patches no step. Create on step 4 with an
  untested connection answers a stream: `{"step": 3}`, which shows step 3 again, then the same
  two elements.
- Test answers step 3's fields, then `#conn-result` with the result. A malformed host or port is
  answered at once with the fields and their messages, replaced as on a failing Next, and an empty
  `#conn-result`; any other answer morphs the fields in without messages, which clears those a
  malformed test left. `#conn-result` is patched in the default mode: the morph matches it by id
  and changes its text. It cannot be the text alone, aimed by `datastar-selector` and
  `datastar-mode` headers as htmx's result is aimed by `hx-target`: the same answer patches step
  3's fields, and a plain answer's headers give all its elements one selector and one mode. A
  stream could aim the text with an event of its own, at about 141 B of framing for the two events
  against the element's 38 B of tags (counted).
- Create's success patches `#wizard` with the done view, in the default mode.
- Focus after a step change: `#wizard` carries `data-on-signal-patch="patch.step &&
  el.querySelector('#step-' + $step + ' h2').focus()"`, and each step's heading `tabindex="-1"`,
  without which a heading takes no focus. The attribute "Runs an expression whenever any signals
  are patched", with the patch in `patch` ([attributes](https://data-star.dev/reference/attributes),
  `data-on-signal-patch`). A patch holds only the signals whose value changed (read from source,
  `datastar@v1.0.5 library/src/engine/signals.ts:268`, `:695-697`), so `patch.step` is set when the
  shown step changes, by Back in the browser or by an answer, and not by a failing Next on the shown
  step, whose field's `data-init` takes focus. Datastar sends the event after the batch's effects,
  `data-show` among them, have run (`signals.ts:78-82`), so the step is shown when its heading is
  focused. No answer carries a byte of it; the page carries 144 B (Findings).
- Answers: Datastar patches a `text/html` answer as elements, each by its id, and an
  `application/json` answer as signals, as it does the events of a stream
  ([actions reference](https://data-star.dev/reference/actions), "Response Handling"; read from
  source, `datastar.js:9`). Four answers are plain: a good Next from step 2 is
  `application/json`, `{"step":3}`, and an untested Next from step 3, a test that ran, whatever
  its result, and Create's success are `text/html`, the fields and `#conn-result` or the done
  view, all in the default mode. Each replaces a stream holding the same patches as events, and
  the untested Next a step patch that changed nothing (Lighter markup). Every other answer stays
  a stream: a failing Next or Create, an untested Create, and a good Next from step 1 or 3, patch
  signals as well as elements, and a plain answer carries one kind; a malformed test replaces the
  fields and morphs the result line, and a plain answer gives all its elements one mode, so it
  lost either the result line's element or focus (Lighter markup). datastar-go v1.2.2 writes event
  streams only, so ds-sdk writes the plain answers with templ's handler and `encoding/json`, as
  ds-raw does.
- `requestCancellation` stays `'auto'` (`datastar@v1.0.5 library/src/plugins/actions/fetch.ts:43`,
  `:58-62`): a second `@post` to the same URL, from any element, would abort the first. The vendored
  bundle keys its abort controllers by method, then URL: `Ee("post","POST")` makes the action, and
  `'auto'` runs `tn.get(t)`, then `j.get(a)?.abort()`, with `t` the method and `a` the URL. No
  second Test reached it: the button is disabled while one runs.

**htmx.** Each setting below replaces a default on one path.

- The step's form: `hx-post="…/step/<n>" hx-target="#wizard" hx-swap="outerMorph"`. The defaults are
  the element itself and `innerHTML`. Every answer is the whole `#wizard`: the step, its fields
  holding the draft and, on step 3, the result line. The step forms and fields have ids of their
  own, and the morph soft-matches an element only when it has no id or the same id
  (`htmx.org@4.0.2 dist/htmx.js:2154-2160`), so a step's inputs are never morphed into another
  step's. In the browser no value crossed from one step to another. `outerMorph` keeps
  `#conn-result` and the focused button through a step-3 answer; with `outerHTML` on the form and
  Back, measured, the 422 for an untested connection put in a new `#conn-result`, the tagged element
  gone, and focus fell to `<body>`, where the morph kept it on Next.
- Back: `hx-post="…/back"` with its own `hx-target="#wizard" hx-swap="outerMorph"`, since htmx 4
  does not inherit attributes unless asked (`implicitInheritance: false`,
  `htmx.org@4.0.2 dist/htmx.js:204`). A POST includes its enclosing form (`:483-487`), so Back sends
  the step's fields; `/back` keeps them in the draft, unchecked, when the form holds the draft's
  step, by the step's first field. This matches the Datastar columns, whose signals keep what was
  typed on a step left with Back. Measured with `/back` ignoring them, the htmx pane lost such an
  edit: a theme changed to light came back dark after Back and Next, and a host typed on step 3 came
  back empty. Keeping them costs nothing on the wire, since htmx sends the fields either way.
- Test connection: `hx-post="…/test" hx-target="#conn-result" hx-swap="innerHTML swapEmpty:true"
  hx-disable="this"`. `hx-disable` disables the button for the request. Two defaults do the rest:
  the POST carries the fields of the enclosing form ("the values of all the `inputs` of the
  associated form will be included", [docs](https://four.htmx.org/docs), "Input Values";
  `htmx.org@4.0.2 dist/htmx.js:483-487`), and the button, the requesting element, carries the
  request class ("In the absence of an explicit indicator, the `htmx-request` class will be added
  to the element triggering the request",
  [hx-indicator](https://four.htmx.org/reference/attributes/hx-indicator); `:1758-1765`).
- `swapEmpty:true` replaces the default for an answer whose main content is empty: when an answer
  carries out-of-band content, htmx skips an empty main swap (`allowEmptySwapAfterOOB: false`,
  `htmx.org@4.0.2 dist/htmx.js:206`, `:1279-1281`, `:1334-1339`). The answer to a malformed host is
  empty but for the fields out of band, and the modifier makes it empty `#conn-result`. Measured
  without it: after "Connected to db.example.com:5432.", a Test of "bad host" showed the message
  beside Host and left "Connected to db.example.com:5432." in the result line.
- The test's answer: the result as text, the main content, and step 3's fields out of band as
  `<div id="step-3-fields" hx-swap-oob="outerMorph">`, with their messages on a malformed host or
  port, which answers 422 at once. `hx-swap-oob="true"` means `outerHTML`
  (`htmx.org@4.0.2 dist/htmx.js:1096`). The fields hold the draft's values, as the page's do, not
  the values the form sent. Both choices keep what is typed while the test runs. The morph sets an
  input's live value only when its `value` attribute changes and the input is not focused
  (`:2205-2216`); with the draft's values the attribute does not change. Measured, typing "x" after
  the host 400 ms into a test: with `outerMorph` and the draft's values the host kept
  "db.example.comx" with focus still on Host and after moving to Port; with the form's values, it
  reverted after moving to Port; with `outerHTML`, it reverted in both cases.
- Focus: the first invalid field carries `autofocus`, which htmx 4 focuses after each swap, out of
  band too (`htmx.org@4.0.2 dist/htmx.js:1196-1200`). An answer that shows another step with no
  message marks that step's heading `tabindex="-1" autofocus`: a good Next, Back, and Create with
  an untested connection, which shows step 3 again. After settling, htmx focuses the first
  `[autofocus]` in what it swapped in, for `outerMorph` the morphed `#wizard` (`:1440-1442`,
  `:1503-1508`), and the morph removes attributes the answer does not carry (`:2219-2226`), so a
  heading marked by one answer is plain again after the next. The page's own step and an answer
  that keeps the step, such as the untested Next on step 3, leave the heading plain: the browser
  applies `autofocus` itself when a page loads, and the untested Next leaves focus on Next. The
  live demo of htmx's edit-in-place pattern marks its form's field the same way
  ([edit in place](https://four.htmx.org/patterns/edit-in-place)). The two attributes cost 24 B in
  each answer that changes step (Findings).
- A failing step answers 422 with the failing step, its messages and the draft. htmx 4.0.2 swaps
  every response but 204 and 304 (`config.noSwap`, `htmx.org@4.0.2 dist/htmx.js:203`), so the 422
  lands in `#wizard`.
- The busy text: the button holds `<span class="idle">Test connection</span><span
  class="busy">Testing…</span>`, and a `<style>` in the page shows one or the other by the
  button's request class, as in example 5, where the class is the form's.
- `hx-sync` keeps its default, `queue first`; no second Test reached it.

The answer to a malformed host or port, which both columns treat alike: the messages beside the
fields as on a failing Next, the first invalid field focused, and the result line emptied. Datastar
sends the fields replaced and an empty `#conn-result`; htmx answers 422 with no main content,
emptied through `swapEmpty:true`, and the fields out of band.

No code was copied from either library's examples; the patterns followed are named above.

## Findings

Observed in the lab in headless Brave over HTTP/2, at 200 ms of latency. Statements read from
source rather than seen say so and cite the file and line: htmx 4.0.2's `dist/htmx.js`, and
Datastar 1.0.5's `library/src/plugins/actions/fetch.ts`, whose bundle is the vendored
`datastar.js`.

**A closed store.** After the desk is closed, every action that calls it answers 503 in every
column: Test and Create in all three, Next from step 3 in the Datastar columns, and Next, Back and
Create in htmx. Datastar patches nothing for a non-200 answer (read from source,
`library/src/plugins/actions/fetch.ts:594-607`); htmx 4 swaps the text body into the target, since
`noSwap` is only 204 and 304 (`htmx.org@4.0.2 dist/htmx.js:203`, `:2272-2285`).

### The sequence

The notes' standard sequence. Reset, then in each pane in turn: Next on the empty step 1, twice;
fill in Acme Ops and ada@example.com and Next; on step 2 choose Europe/Berlin and dark, untick the
digest, and Next; on step 3 type "zzz" in Host and Back; on step 2 choose light and Back; Next,
Next; on step 3 type db.invalid and Next; Test; type db.example.com and Test; reload the pane; in
the Datastar panes fill in step 1 again and Next twice; type db.example.com on step 3 and Next;
Create. In all three panes:

- both empty Nexts showed both messages on step 1, marked both fields invalid and focused
  Workspace name;
- the walk reached step 3 with the preferences as chosen; Back from step 3 showed step 2 with
  Europe/Berlin, dark and no digest, and Back again step 1 with Acme Ops and ada@example.com; going
  forward, step 2 showed light and step 3 "zzz": each step showed what was last typed on it;
- Next on step 3 untested stayed on step 3 and put "Test the connection before going on." in the
  result line, focus staying on Next;
- each Test disabled the button and made it read "Testing…" when first read, 40 ms after the
  click, the previous result staying until the answer; db.invalid answered "Could not reach
  db.invalid:5432: no such host.", and db.example.com "Connected to db.example.com:5432.";
- after the reload, Next on step 3 with db.example.com went on to step 4 without another test,
  the desk keeping tested connections for the session;
- step 4 showed the draft, and Create showed "Workspace Acme Ops is ready." with Start over.

A property set on `#conn-result` was still on it after every answer on step 3, in all three panes:
two Tests, the untested Next, and in a second run, at 200 ms of latency, gzip off and on, a Test of
db.example.com, a Next with "bad host", whose Datastar answer empties the line with a third event,
a Test of "bad host" twice, of port 0, of db.example.com again, and a Next with "bad host" again.
The Datastar consoles stayed empty. The htmx console logged the browser's "Failed to load
resource: the server responded with a status of 422" for each 422, and once a run, at info level,
"Autofocus processing was blocked because a document already has a focused element."

**Malformed host or port.** A Test of "bad host" showed "Host names have no spaces." beside Host,
marked Host invalid, focused it and emptied the result line, at once, in all three panes; a second
Test did the same, focus on Host again. Port 0 did the same on Port with "Enter a port from 1 to
65535.".

**A failing Next on step 3 after a test.** The Datastar columns send a third event after the
failing step's signals and fields: an empty `#conn-result`. In the second run, after "Connected to
db.example.com:5432.", a Next with "bad host" showed "Host names have no spaces." beside Host,
marked Host invalid, focused it and emptied the result line, in all three panes; htmx's answer
renders the whole step. Before that event, Datastar left "Connected to db.example.com:5432." there.
The third event was 87 B in ds-sdk and 86 B in ds-raw, 97 B and 96 B as flushed with gzip on, in
answers of 662 B and 659 B (448 B and 445 B with gzip); htmx's 422 was 1,124 B (488 B). Each event's
size is the growth of the wire panel's byte count from the event before. The sequence above has no
failing Next on step 3, so no figure in it changes.

### What a reload kept

- **Datastar:** nothing of the draft. The pane came back at step 1 with the defaults: the signals
  lived in the page. The desk's tested connections were kept, so a retyped draft could go on
  without testing again.
- **htmx:** the step and the draft. The pane came back at step 3 with every field as last sent by
  Next or Back. Host read db.invalid, sent by the untested Next, not db.example.com, typed and
  tested since: a test does not save the draft.

### Where the state lived

- **Server, Datastar columns:** the desk's tested connections and workspaces for the session. The
  state panel showed `{"tested": ["db.example.com:5432"], "workspaces": []}` at step 3, and no
  draft.
- **Server, htmx:** the same, with the draft and its step: at step 3 the panel showed `"draft"`
  holding the seven fields and `"step": 3` beside `"tested"` and `"workspaces"`. After Create the
  draft was gone.
- **Browser, Datastar columns:** the signals. At step 3 the client panel showed `step`, the seven
  draft fields and `"_testing": false`. Next and Create carried the eight non-underscore signals as
  JSON, 108 B with the empty step 1 and up to 151 B with the whole draft; Test carried `host` and
  `port` alone, 35 B and 39 B.
- **Browser, htmx:** the current step's fields; at step 3 the client panel showed `host` and
  `port`. Each POST carried the step's fields form-encoded: 17 to 42 B for Next, 18 to 36 B for
  Back, nothing for Create, whose step has no fields.

### Requests and bytes for the sequence

Datastar's Back made no request. Bytes per answer, gzip off / gzip on, as the wire panel counts
them (response bodies); with gzip off each answer was the same size on the wire as its raw size,
and every pane behaved the same. Measured in headless Brave at 200 ms of latency, one run each with
gzip off and on.

| step | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page, step 1 | 4,554 / 1,358 | 4,554 / 1,358 | 1,336 / 590 |
| Next on step 1, empty | 701 / 376 | 699 / 374 | 816 / 372 (422) |
| Next on step 1, empty, again | 701 / 376 | 699 / 374 | 816 / 372 (422) |
| Next on step 1 | 485 / 284 | 483 / 282 | 1,284 / 502 |
| Next on step 2 | 10 / 35 | 10 / 35 | 1,054 / 452 |
| Back from step 3 | none | none | 1,276 / 499 |
| Back from step 2 | none | none | 679 / 332 |
| Next on step 1 | 485 / 284 | 483 / 282 | 1,276 / 500 |
| Next on step 2 | 10 / 35 | 10 / 35 | 1,057 / 454 |
| Next on step 3, untested | 425 / 220 | 425 / 220 | 1,076 / 460 (422) |
| Test db.invalid | 435 / 231 | 435 / 231 | 448 / 237 |
| Test db.example.com | 422 / 224 | 422 / 224 | 435 / 233 |
| reload at step 3 | 4,554 / 1,358 | 4,554 / 1,358 | 1,744 / 732 |
| Next on step 1, after the reload | 485 / 284 | 483 / 282 | none |
| Next on step 2, after the reload | 10 / 35 | 10 / 35 | none |
| Next on step 3 | 457 / 281 | 455 / 279 | 642 / 353 |
| Create | 134 / 132 | 134 / 132 | 132 / 131 |
| 14 requests after the page | 9,314 / 4,155 | 9,302 / 4,143 | 12,735 / 5,629 |
| the page and 14 requests | 13,868 / 5,513 | 13,856 / 5,501 | 14,071 / 6,219 |
| request bodies | 1,552 | 1,552 | 351 |
| all of it | 15,420 / 7,065 | 15,408 / 7,053 | 14,422 / 6,570 |

- The Datastar page holds all four steps, 4,554 B against htmx's 1,336 B for one step; htmx sends
  each step as it is reached, 642 to 1,284 B a Next or Back. With the first page counted, the
  answers came to 13,868 B in ds-sdk and 13,856 B in ds-raw against htmx's 14,071 B, gzip off,
  and 5,513 B and 5,501 B against 6,219 B with gzip.
- Request bodies are not compressed: 1,552 B in each Datastar column against htmx's 351 B. With
  them, the page, requests and answers came to 15,420 B in ds-sdk and 15,408 B in ds-raw against
  htmx's 14,422 B, gzip off, and 7,065 B and 7,053 B against 6,570 B with gzip. Request headers,
  which HTTP/2 compresses, are not counted.
- The 14 requests include the reload, whose page is 4,554 B in Datastar, all four steps, against
  htmx's 1,744 B for step 3. Without it, the Datastar answers came to 4,760 B in ds-sdk against
  htmx's 10,991 B, gzip off.
- A Datastar Next answers with events, except from step 2 and an untested one from step 3. A good
  Next from step 1 or 3 is the signals patch, 57 B, then that step's fields without messages,
  428 B or 400 B; from step 2 it is `{"step":3}` as JSON, 10 B, and 35 B with gzip, whose own
  header and trailer outweigh its saving on so small an answer. An untested Next from step 3 is
  step 3's fields and the request for a test as HTML, 425 B. A failing Next on step 1 sends 644 B
  of fields with messages. Requests carried 35 to 151 B of signals, against htmx's 0 to 42 B.
- A Test answered 422 to 435 B in Datastar, as HTML, and 435 to 448 B in htmx. Both carry step 3's
  fields, about 400 B, so a good test clears the messages a malformed one left; Datastar's answer
  also holds the result line's element, htmx's the result as text and the fields' `hx-swap-oob`.
  Create's answer was 134 B in Datastar and 132 B in htmx. A malformed host is answered at once,
  with events in Datastar: 605 B in ds-sdk and 603 B in ds-raw (381 B and 379 B with gzip), and
  486 B in htmx (255 B), 422 (the second run).

### Focus after a step change

Checked in headless Brave at 0 ms of latency, gzip on and off, with the keyboard alone, Tab, Enter
and typing, after one programmatic focus on Workspace name: Next on the empty step 1; fill in step 1
and press Enter in Email; Next on step 2; type a host on step 3 and Back; Back; Next from the
button; Next; Next on step 3 untested; Test; Next, after a second programmatic focus on Host, since
Test left focus on `<body>`; Back from step 4; Next; Create. After each answer the check read
`document.activeElement` in each pane. In all three panes, every good Next and every
Back put focus on the new step's heading ("Step 2 of 4: Preferences" and the others); the failing
Next left it on Workspace name and the untested Next on Next. Without the change, every good Next
and Back left it on `<body>`, in all three panes: the button pressed is hidden in Datastar and
replaced in htmx.

Bytes, from the same check, gzip off / gzip on; with gzip off each answer was its raw size. The
check ran before Test sent the host and port alone, which adds 45 B (35 B with gzip) to the Datastar
page:

| answer | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page | 4,509 / 1,323, 144 / 59 more | 4,509 / 1,323, 144 / 59 more | 1,336 / 590, unchanged |
| Next on step 1 | 485 / 284, unchanged | 483 / 282, unchanged | 1,284 / 502, 24 / 18 more |
| Next on step 2 | 10 / 35, unchanged | 10 / 35, unchanged | 1,054 / 452, 24 / 17 more |
| Back to step 1 | none | none | 679 / 332, 24 / 16 more |
| Next on step 3, tested | 457 / 281, unchanged | 455 / 279, unchanged | 632 / 346, 24 / 16 more |
| the page and every answer: 10 in Datastar, 13 in htmx | 8,095 / 3,475, 144 / 59 more | 8,085 / 3,465, 144 / 59 more | 12,788 / 5,690, 216 / 149 more |

The other answers, a failing or untested Next, Test and Create, did not change in any column.

- **Datastar, not adopted: `data-on-signal-patch-filter="{include: /^step$/}"`,** the docs' way to
  watch one signal, in place of the `patch.step &&` guard. Built in both Datastar columns: the same
  focus in every step of the check, and 36 B more on the page, 17 B with gzip.
- **Datastar, not built: `data-effect`,** which reruns when a signal it reads changes, but also
  "Executes an expression on page load" ([attributes](https://data-star.dev/reference/attributes),
  `data-effect`), so it would take focus to step 1's heading as the page loads.
- **htmx, not adopted: one handler on the page,** `hx-on::before:swap` keeping the form's id and
  `hx-on::after:settle` focusing the heading when the form changed, with `tabindex="-1"` on every
  heading and no `autofocus`; htmx fires `htmx:after:settle` just before its autofocus pass
  (`htmx.org@4.0.2 dist/htmx.js:1502-1508`). Built: the same focus in every step of the check; the
  page 180 B more (88 B with gzip), each answer that changes step 10 B less, each failing or
  untested Next 14 B more, and the page and 13 answers 12,906 B (5,737 B) against 12,788 B
  (5,690 B). The notes' sequence reloads the page once, which would pay the handler again
  (counted).
- **Known gaps.** Test connection disables its button while the test runs, and Create replaces
  the step with the done view; after each, focus was on `<body>` in all three panes.

### Lighter markup: three adopted, the others not

Raw bytes unless stated; "counted" means worked out from the answers above, not run. Each adopted
change, and each one built and not adopted, was measured against the build before it on the same
day, in all three panes, gzip off and on, with every check of the sequence coming out the same.
"Lighter" counts the page, the requests and the answers of the standard sequence (The sequence), not
the focus check's; when gzip off and on disagree, gzip on decides.

- **htmx, adopted: the Test button's defaults.** `hx-include="closest form"` and
  `hx-indicator="this"` repeat what htmx does without them (Configuration), and cost 46 B wherever
  step 3 is rendered. Measured on the build before focus moved to the new step's heading: with
  them, Next on step 2 was 1,076 B and 1,079 B (455 B and 458 B with gzip), the untested Next
  1,122 B (477 B), the reload at step 3 1,790 B (751 B), and the 14 requests 12,751 B (5,586 B);
  without them, on that build, 1,030 B and 1,033 B (435 B and 439 B), 1,076 B (460 B), 1,744 B
  (732 B) and 12,567 B (5,511 B). Without them the button was still disabled and read "Testing…"
  during each test, and each test carried the host and port, 25 B and 29 B as before.
- **Datastar, adopted: Test sends the host and port alone.** With
  `{filterSignals: {include: /^(host|port)$/}}` on Test connection, the page grew by 45 B, 4,554 B
  against 4,509 B (1,358 B against 1,323 B with gzip), paid at both page loads; the two Tests
  carried 35 B and 39 B against 151 B and 155 B, and every answer was the same size. Over the
  sequence the page, requests and answers came to 15,420 B in ds-sdk and 15,408 B in ds-raw against
  15,562 B and 15,550 B, gzip off, 142 B less, and to 7,065 B and 7,053 B against 7,227 B and
  7,215 B with gzip, 162 B less. In the second run the five Tests carried 33 B to 39 B against
  139 B to 145 B. Next and Create send every signal: the server checks the whole draft.
- **Datastar, adopted: no step patch on an untested Next.** The untested Next from step 3 was a
  stream of three events, `{"step": 3}` for a page already at step 3, the fields and the result
  line: 580 B in ds-sdk and 577 B in ds-raw (414 B and 411 B with gzip), against 425 B (220 B) as
  one `text/html` body in both columns. On that build, before focus moved to the new step's
  heading and before Test sent the host and port alone, the 14 requests came to 9,280 B and
  9,265 B (4,255 B and 4,240 B) with the step patch against 9,125 B and 9,113 B (4,061 B and
  4,049 B) without it. The result line kept its element and focus stayed on Next either way.
  Create's untested answer keeps the step patch: it comes from step 4.
- **htmx: `hx-swap="swapEmpty:true"`.** A swap spec that starts with a modifier takes the default
  style, `innerHTML` (`htmx.org@4.0.2 dist/htmx.js:1142-1150`), so `innerHTML ` could go, 10 B.
  Kept: the swap reads more plainly with its style named.
- **htmx: emptying `#conn-result` out of band** in the 422 answer to a malformed test, in place of
  `swapEmpty:true`: `<p id="conn-result" role="status" hx-swap-oob="innerHTML"></p>`, 62 B for
  each such answer, against the modifier's 15 B for each render of step 3 (counted). Not adopted:
  the modifier keeps the answer to one shape for every test.
- **htmx, not adopted: `hx-target:inherited` and `hx-swap:inherited` on the form,** which htmx 4
  reads for the form and its descendants (`htmx.org@4.0.2 dist/htmx.js:288-300`), so that Back drops
  its own `hx-target` and `hx-swap`. The docs offer inheritance "to avoid code duplication"
  ([docs](https://four.htmx.org/docs), "Attribute Inheritance"). Built, with
  `hx-target:inherited="#wizard" hx-swap:inherited="outerMorph"` on the form: every check of the
  sequence and of the second run came out the same, focus included. Steps 2 to 4 were 21 B smaller
  and step 1 20 B larger, gzip off, but with gzip on every answer that renders a step grew, by 2 B
  to 11 B, and the page by 7 B; the Tests and Create, which render none, did not change. Next on
  step 1 answered 1,263 B (504 B) against 1,284 B (502 B), the reload at step 3 1,723 B (743 B)
  against 1,744 B (732 B). Over the standard sequence the page and answers came to 88 B less gzip
  off and 75 B more gzip on; the requests were unchanged. Not adopted: gzip on decides, and with it
  the column is heavier.
- **Datastar: clearing only what a failure marks.** A good Next from step 1 or 3 morphs the step's
  whole fields block in. Patching just its two inputs and two message lines, by id, in one event
  would save 184 B from step 1 and 167 B from step 3 (counted from the measured events). Not
  adopted: it needs a second rendering of each step's controls beside `Fields`. Sending nothing
  would save 428 or 400 B, and Back would show messages a step no longer earns.
- **Datastar: the default morph for a failing step's fields** saves the 19 B `mode replace` line,
  and loses focus on a repeated failure (Configuration).
- **Datastar: backtick strings.** templ writes each `'` in `@post('…')` as `&#39;`, 8 B for each of
  the page's five actions (counted). Datastar's docs write `@post('/endpoint')`, so the columns
  keep the quotes, as earlier examples do.
- **Datastar: event streams for three of the plain answers,** the way both columns answered before:
  the same patches as events. Measured in the standard sequence on the same build before the change,
  gzip off and on: a good Next from step 2 was 57 B in ds-sdk and 56 B in ds-raw (92 B and 91 B)
  against 10 B (35 B) as JSON; the Test of db.invalid 533 B and 531 B (302 B and 301 B) against
  435 B (231 B), and of db.example.com 520 B and 518 B (344 B and 342 B) against 422 B (224 B);
  Create 183 B and 182 B (173 B) against 134 B (132 B). The 14 requests came to 9,666 B and 9,643 B
  (4,658 B and 4,637 B), against 9,280 B and 9,265 B (4,255 B and 4,240 B) on that build. Every
  check of the sequence and of the second run came out the same both ways, the result line keeping
  its element and the fields theirs. The difference is the events' framing. Not adopted: an answer
  of one kind of patch in one mode needs no stream, and Datastar's docs list both types among the
  answers an action handles (Configuration).
- **Datastar: a malformed test as one `text/html` body.** The fields with their messages and the
  emptied result line, joined with `templ.Join`, were 488 B (256 B with gzip) in both Datastar
  columns against 605 B and 603 B (381 B and 379 B) as two events, measured at no added latency.
  With `datastar-mode: replace`, a header Datastar reads for an HTML answer (read from source,
  `datastar.js:9`), Host took focus on both Tests of "bad host", but the result line was replaced:
  the property set on `#conn-result` was gone after the first, in both panes. In the default mode
  the line kept its element, but the second Test left focus on `<body>`. Not adopted: the line must
  stay the element a screen reader watches, and the first invalid field must take focus.

### Line counts

From the source panel. Every column also uses `internal/domain/wizard`, which the panel names
without counting.

- **ds-sdk:** 297 lines (`ds/signals.go` 16, `ds/views.templ` 144, `dssdk/handlers.go` 137),
  nothing shared in the repository.
- **ds-raw:** 324 lines (`ds/signals.go` 16, `ds/views.templ` 144, `dsraw/handlers.go` 164) + 196
  shared (`internal/dsraw` 85, `internal/sse` 111).
- **htmx:** 274 lines (`hx/handlers.go` 131, `hx/views.templ` 143, the `<style>` rules included).

### The SDK against the standard library

- The ds-raw handler is 27 lines longer than ds-sdk's: it renders each element to a string before
  sending it, passes the patch mode, and answers 500 when a stream cannot start, where the SDK's
  `NewSSE` panics (each column's `TestStreamSetupFailure`). The plain answers are the same code in
  both columns.
- The SDK ends each event with one more blank line, 1 B an event. `TestSDKAndRawEmitSameEvents`
  runs the page and answers of `/next`, `/test` and `/create` in both columns, failing, passing
  and bad requests, and finds the same status and Content-Type for every answer, the same events
  in each stream and the same body in each plain answer.
- A test that passes after its client has gone is still remembered, and the answer is 503, as for
  a test the request's end cut short: both columns check the request's context before rendering
  the result (`TestTestClientGoneAfterResult` in each column). The stream answered 200 with no
  events; templ's handler, left to find the ended context itself, would answer 500.
- Create checks the same way: a workspace created after its client has gone is kept, and the
  answer is 503 with the context's error in place of the done view
  (`TestCreateClientGone` in each column), where templ's handler answered 500.

### What was awkward

- **Clearing steps 1 and 3 is a cost chosen for Back.** The Datastar page keeps every step, so a
  step left shows whatever was last patched into it; a good Next from step 1 or 3 sends that
  step's fields again without messages, 428 or 400 B, so that Back shows no stale message. htmx
  renders only the current step, from the draft, and pays for each step it shows instead, 642 to
  1,284 B a Next or Back.
- **Each library's morph needs care on one path.** Datastar's leaves an unchanged `data-init`
  alone, so a failing step's fields are replaced. htmx's keeps an input's live value only while its
  `value` attribute is unchanged, so the test's answer sends the fields holding the draft, not what
  was sent, to keep what is typed while a test runs.
- **htmx's empty answer needs a modifier.** A malformed test's answer is empty but for its
  out-of-band fields, and htmx skips an empty main swap when out-of-band content came with it, so
  the result line would keep the last result without `swapEmpty:true`.
- **Where the draft lives decides what a reload keeps.** Datastar's draft is gone with the page;
  htmx's survives, but only as last sent by Next or Back.
- **Focus after a step change needs a target in every column.** The button pressed is hidden in
  Datastar and replaced in htmx, so without one focus falls to `<body>`. Datastar names the heading
  once, in the page, 144 B (59 B with gzip) at every page load, and its answers carry nothing; htmx
  names it in each answer that changes step, 24 B (15 to 18 B with gzip), as its edit-in-place demo
  marks the field it focuses. Over the standard sequence (The sequence), not the focus check's,
  whose bytes are under Requests and bytes for the sequence, with 2 page loads and 7 htmx answers
  that change step, that comes to 288 B in each Datastar column against 168 B in htmx with gzip off,
  and 118 B against 118 B with gzip on (counted from the figures of Focus after a step change, each
  htmx answer matched to the same kind of answer there).
- **A failing step answers 422 in htmx,** which the browser logs as an error in the console;
  Datastar answers 200, which it does not.
- No column keeps a workaround.
