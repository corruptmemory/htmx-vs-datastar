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
signal `step` holds its number, Back changes that signal in the browser, and Next, Test and Create
post every signal as JSON. htmx keeps the draft on the server: the page holds one step, each Next
or Back posts the step's fields and the answer is the next step, holding the draft's values.

## Configuration

**Both columns.** Every form carries `novalidate`, so every draft reaches the server, which
validates it; the fields still carry `required` and the email field `type="email"`. Port is a text
field with `inputmode="numeric"`, so "0" or "abc" reaches the server and comes back as a message.
Each step's fields sit in `<div id="step-<n>-fields">`, the unit both columns send back with
messages. The result line sits beside the Test button, outside that block, and each answer that
changes it sets its text and keeps the element: a live region has to be in the page before its
text changes for a screen reader to announce the change. In the browser a property set on
`#conn-result` stayed on it through every answer in all three panes (Findings).

**Datastar.** One setting replaces a default, the patch mode of a failing step's fields.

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
  data-on:click="@post('…/test')" data-text="$_testing ? 'Testing…' : 'Test connection'"`.
  `data-indicator` "creates a signal and sets its value to `true` while a fetch request is in
  flight" (attributes); `_testing` starts with an underscore, so requests leave it out
  (`exclude = /(^|\.)_/`, read from source, `fetch.ts:40`).
- The review: each `<dd>` reads the signals with `data-text`, so step 4 needs no request.
- A failing Next or Create answers with two events: `{"step": <failing step>}`, then the failing
  step's fields with their messages and `data-init="el.focus()"` on the first invalid field. The
  signals go first, so the step is shown before the field in it is focused; an element under
  `display: none` cannot take focus.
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
  the signals patch alone.
- Next on step 3 with no test of the host and port answers `{"step": 3}`, step 3's fields without
  messages, then `#conn-result` holding "Test the connection before going on."; Create answers
  the same.
- Test answers step 3's fields, then `#conn-result` with the result. A malformed host or port is
  answered at once with the fields and their messages, replaced as on a failing Next, and an empty
  `#conn-result`; any other answer morphs the fields in without messages, which clears those a
  malformed test left. `#conn-result` is patched in the default mode: the morph matches it by id
  and changes its text.
- Create's success patches `#wizard` with the done view, in the default mode.
- `requestCancellation` stays `'auto'` (`fetch.ts:43`, `:58-62`): a second `@post` to the same URL,
  from any element, would abort the first. The vendored bundle keys its abort controllers by
  method, then URL: `Ee("post","POST")` makes the action, and `'auto'` runs
  `tn.get(t)`, then `j.get(a)?.abort()`, with `t` the method and `a` the URL. No second Test
  reached it: the button is disabled while one runs.

**htmx.** Each setting below replaces a default on one path.

- The step's form: `hx-post="…/step/<n>" hx-target="#wizard" hx-swap="outerMorph"`. The defaults
  are the element itself and `innerHTML`. Every answer is the whole `#wizard`: the step, its
  fields holding the draft and, on step 3, the result line. The step forms and fields have ids of
  their own, and the morph soft-matches an element only when it has no id or the same id
  (`dist/htmx.js:2154-2160`), so a step's inputs are never morphed into another step's. In the
  browser no value crossed from one step to another. `outerMorph` keeps `#conn-result` and the
  focused button through a step-3 answer; with `outerHTML` on the form and Back, measured, the
  422 for an untested connection put in a new `#conn-result`, the tagged element gone, and focus
  fell to `<body>`, where the morph kept it on Next.
- Back: `hx-post="…/back"` with its own `hx-target="#wizard" hx-swap="outerMorph"`, since htmx 4
  does not inherit attributes unless asked (`implicitInheritance: false`, `dist/htmx.js:204`).
  A POST includes its enclosing form (`:483-487`), so Back sends the step's fields; `/back` keeps
  them in the draft, unchecked, when the form holds the draft's step, by the step's first field.
  This matches the Datastar columns, whose signals keep what was typed on a step left with Back.
  Measured with `/back` ignoring them, the htmx pane lost such an edit: a theme changed to light
  came back dark after Back and Next, and a host typed on step 3 came back empty. Keeping them
  costs nothing on the wire, since htmx sends the fields either way.
- Test connection: `hx-post="…/test" hx-target="#conn-result" hx-swap="innerHTML swapEmpty:true"
  hx-include="closest form" hx-indicator="this" hx-disable="this"`. `hx-disable` disables the
  button for the request; `hx-indicator` puts the request class on it.
- `swapEmpty:true` replaces the default for an answer whose main content is empty: when an answer
  carries out-of-band content, htmx skips an empty main swap (`allowEmptySwapAfterOOB: false`,
  `dist/htmx.js:206`, `:1279-1281`, `:1334-1339`). The answer to a malformed host is empty but for
  the fields out of band, and the modifier makes it empty `#conn-result`. Measured without it: after
  "Connected to db.example.com:5432.", a Test of "bad host" showed the message beside Host and left
  "Connected to db.example.com:5432." in the result line.
- The test's answer: the result as text, the main content, and step 3's fields out of band as
  `<div id="step-3-fields" hx-swap-oob="outerMorph">`, with their messages on a malformed host or
  port, which answers 422 at once. `hx-swap-oob="true"` means `outerHTML` (`dist/htmx.js:1096`).
  The fields hold the draft's values, as the page's do, not the values the form sent. Both
  choices keep what is typed while the test runs. The morph sets an input's live value only when
  its `value` attribute changes and the input is not focused (`:2205-2216`); with the draft's
  values the attribute does not change. Measured, typing "x" after the host 400 ms into a test:
  with `outerMorph` and the draft's values the host kept "db.example.comx" with focus still on
  Host and after moving to Port; with the form's values, it reverted after moving to Port; with
  `outerHTML`, it reverted in both cases.
- Focus: the first invalid field carries `autofocus`, which htmx 4 focuses after each swap, out
  of band too (`dist/htmx.js:1196-1200`).
- A failing step answers 422 with the failing step, its messages and the draft. htmx 4.0.2 swaps
  every response but 204 and 304 (`config.noSwap`, `dist/htmx.js:203`), so the 422 lands in
  `#wizard`.
- The busy text: the button holds `<span class="idle">Test connection</span><span
  class="busy">Testing…</span>`, and a `<style>` in the page shows one or the other by the request
  class, as in example 5.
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

### The sequence

Reset, then in each pane in turn: Next on the empty step 1, twice; fill in Acme Ops and
ada@example.com and Next; on step 2 choose Europe/Berlin and dark, untick the digest, and Next; on
step 3 type "zzz" in Host and Back; on step 2 choose light and Back; Next, Next; on step 3 type
db.invalid and Next; Test; type db.example.com and Test; reload the pane; in the Datastar panes
fill in step 1 again and Next twice; type db.example.com on step 3 and Next; Create. In all three
panes:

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
two Tests, the untested Next, and in a second run a Test of "bad host" twice, of port 0, of
db.example.com again, and a Next with "bad host". The Datastar consoles stayed empty. The htmx
console logged the browser's "Failed to load resource: the server responded with a status of 422"
for each 422.

**Malformed host or port.** A Test of "bad host" showed "Host names have no spaces." beside Host,
marked Host invalid, focused it and emptied the result line, at once, in all three panes; a second
Test did the same, focus on Host again. Port 0 did the same on Port with "Enter a port from 1 to
65535.".

**A failing Next on step 3 after a test.** Datastar patches only the fields, so the result line
kept "Connected to db.example.com:5432." beside "Host names have no spaces."; htmx renders the
whole step, so its result line emptied. Emptying it in Datastar would take one more event on that
path; not done, since the line still describes the last test.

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
  draft fields and `"_testing": false`. Every POST carried the eight non-underscore signals as JSON,
  108 B with the empty step 1 and up to 155 B with the whole draft.
- **Browser, htmx:** the current step's fields; at step 3 the client panel showed `host` and
  `port`. Each POST carried the step's fields form-encoded: 17 to 42 B for Next, 18 to 36 B for
  Back, nothing for Create, whose step has no fields.

### Requests and bytes for the sequence

Datastar's Back made no request. Bytes per answer, gzip off / gzip on, as the wire panel counts
them (response bodies); with gzip off each answer was the same size on the wire as its raw size,
and every pane behaved the same.

| step | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page, step 1 | 4,365 / 1,264 | 4,365 / 1,264 | 1,336 / 590 |
| Next on step 1, empty | 701 / 376 | 699 / 374 | 816 / 372 (422) |
| Next on step 1, empty, again | 701 / 376 | 699 / 374 | 816 / 372 (422) |
| Next on step 1 | 485 / 284 | 483 / 282 | 1,260 / 484 |
| Next on step 2 | 57 / 92 | 56 / 91 | 1,076 / 455 |
| Back from step 3 | none | none | 1,252 / 482 |
| Back from step 2 | none | none | 655 / 316 |
| Next on step 1 | 485 / 284 | 483 / 282 | 1,252 / 482 |
| Next on step 2 | 57 / 92 | 56 / 91 | 1,079 / 458 |
| Next on step 3, untested | 580 / 414 | 577 / 411 | 1,122 / 477 (422) |
| Test db.invalid | 533 / 302 | 531 / 301 | 448 / 237 |
| Test db.example.com | 520 / 344 | 518 / 342 | 435 / 233 |
| reload at step 3 | 4,365 / 1,264 | 4,365 / 1,264 | 1,790 / 751 |
| Next on step 1, after the reload | 485 / 284 | 483 / 282 | none |
| Next on step 2, after the reload | 57 / 92 | 56 / 91 | none |
| Next on step 3 | 457 / 281 | 455 / 279 | 618 / 336 |
| Create | 183 / 173 | 182 / 173 | 132 / 131 |
| 14 requests after the page | 9,666 / 4,658 | 9,643 / 4,637 | 12,751 / 5,586 |

- The Datastar page holds all four steps, 4,365 B against htmx's 1,336 B for one step; htmx sends
  each step as it is reached, 618 to 1,260 B a Next or Back.
- The 14 requests include the reload, whose page is 4,365 B in Datastar, all four steps, against
  htmx's 1,790 B for step 3. Without it, the Datastar answers came to 5,301 B against htmx's
  10,961 B, gzip off.
- A Datastar Next answers with events. A good Next is the signals patch, 57 B, then, from step 1
  or 3, that step's fields without messages, 428 B or 400 B; from step 2 the signals patch alone,
  92 B with gzip, whose own header and trailer outweigh its saving on so small an answer. A
  failing Next on step 1 sends 644 B of fields with messages. Requests carried 108 to 155 B of
  signals, against htmx's 0 to 42 B.
- A Test answered 520 to 533 B in Datastar and 435 to 448 B in htmx. Both carry step 3's fields,
  about 400 B, so a good test clears the messages a malformed one left. A malformed host is
  answered at once: 605 B in ds-sdk, 603 B in ds-raw and 478 B in htmx, 422.

### Lighter markup, considered and not adopted

Raw bytes unless stated; "counted" means worked out from the answers above, not run.

- **htmx: `hx-include="closest form"`.** A POST includes its enclosing form already
  (`dist/htmx.js:483-487`), so it adds nothing to the request; 26 B wherever step 3 is rendered.
  Kept: the plan's markup names it.
- **htmx: `hx-indicator="this"`** is the default, the requesting element (`dist/htmx.js:1758-1765`);
  20 B. Kept: the plan names it.
- **htmx: `hx-swap="swapEmpty:true"`.** A swap spec that starts with a modifier takes the default
  style, `innerHTML` (`dist/htmx.js:1142-1150`), so `innerHTML ` could go, 10 B. Kept: the swap
  reads more plainly with its style named.
- **htmx: emptying `#conn-result` out of band** in the 422 answer to a malformed test, in place of
  `swapEmpty:true`: `<p id="conn-result" role="status" hx-swap-oob="innerHTML"></p>`, 62 B for
  each such answer, against the modifier's 15 B for each render of step 3 (counted). Not adopted:
  the modifier keeps the answer to one shape for every test.
- **htmx: `hx-target:inherited` and `hx-swap:inherited` on the form,** which htmx 4 reads for its
  descendants (`dist/htmx.js:288-300`), would let Back drop its own `hx-target` and `hx-swap`,
  41 B, for 20 B more on the form: 21 B less on steps 2 to 4, 20 B more on step 1 (counted). Not
  adopted: Back's own attributes say where its answer goes, as the plan's markup does.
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
- **Datastar: `filterSignals` on Test.** `/test` reads only `host` and `port`; an
  `{filterSignals: {include: /^(host|port)$/}}` option would cut a test's request from about 150 B
  to about 40 B, for about 45 B on the page (counted). Not adopted: the docs' default sends every
  signal, and Next and Create need them all.

### Line counts

From the source panel. Every column also uses `internal/domain/wizard`, which the panel names
without counting.

- **ds-sdk:** 258 lines (`ds/signals.go` 16, `ds/views.templ` 144, `dssdk/handlers.go` 98),
  nothing shared in the repository.
- **ds-raw:** 284 lines (`ds/signals.go` 16, `ds/views.templ` 144, `dsraw/handlers.go` 124) + 196
  shared (`internal/dsraw` 85, `internal/sse` 111).
- **htmx:** 233 lines (`hx/handlers.go` 95, `hx/views.templ` 138, the `<style>` rules included).

### The SDK against the standard library

- The ds-raw handler is 26 lines longer than ds-sdk's: it renders each element to a string before
  sending it, passes the patch mode, and answers 500 when a stream cannot start, where the SDK's
  `NewSSE` panics (each column's `TestStreamSetupFailure`).
- The SDK ends each event with one more blank line, 1 B an event. `TestSDKAndRawEmitSameEvents`
  runs the page and answers of `/next`, `/test` and `/create` in both columns, failing, passing
  and bad requests, and finds the same events.

### What was awkward

- **Clearing steps 1 and 3 is a cost chosen for Back.** The Datastar page keeps every step, so a
  step left shows whatever was last patched into it; a good Next from step 1 or 3 sends that
  step's fields again without messages, 428 or 400 B, so that Back shows no stale message. htmx
  renders only the current step, from the draft, and pays for each step it shows instead, 618 to
  1,260 B a Next or Back.
- **Each library's morph needs care on one path.** Datastar's leaves an unchanged `data-init`
  alone, so a failing step's fields are replaced. htmx's keeps an input's live value only while its
  `value` attribute is unchanged, so the test's answer sends the fields holding the draft, not what
  was sent, to keep what is typed while a test runs.
- **htmx's empty answer needs a modifier.** A malformed test's answer is empty but for its
  out-of-band fields, and htmx skips an empty main swap when out-of-band content came with it, so
  the result line would keep the last result without `swapEmpty:true`.
- **Where the draft lives decides what a reload keeps.** Datastar's draft is gone with the page;
  htmx's survives, but only as last sent by Next or Back.
- **Focus after a good Next or Back** fell to `<body>` in all three panes: the button pressed is
  hidden in Datastar and replaced in htmx. No column moves focus to the new step.
- **A failing step answers 422 in htmx,** which the browser logs as an error in the console;
  Datastar answers 200, which it does not.
- No column keeps a workaround.
