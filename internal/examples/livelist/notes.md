A short list that every session and every window of a column shares. It starts with three items
added by Ada: "Book the meeting room", "Order printer paper" and "Water the plants". Each item shows
its text, "added by" its user, a done box labelled by its text, and a Delete button named "Delete"
and the text; a done item is struck through, and items keep the order they were added in. The add
field adds to the end. Text loses its control characters and outer spaces and is cut to 80 code
points; empty text is refused with "Type something to add.", an add to a list of 50 items with "The
list is full: 50 items.", and a box or Delete whose item has gone with "That item is no longer on
the list.", each in one error line, `role="status"`, that stays the same element. An add carried out
empties the field and keeps its focus; a refused one keeps the text. The page says "You are Ada.",
or names the user in its `user` query parameter when that is 1 to 12 ASCII letters, and each add
names that user in its URL. Each page opens one event stream, and every change reaches every open
pane of the column over it, with a line such as "Connected: 2", the number of the column's streams
open. The "open as Bea" link in each pane's header opens the column in a new window as the next
user. Reset restores the column's list for everyone, and each column has a list of its own. The
state panel shows the column's list, the same for every session. The styles are in `components.css`,
under the example's page, `.live-page`.

## Configuration

**Both columns.**

- Each stream begins with the whole list and the count, sent as the server subscribes, so a pane
  that opens or reopens its stream is current at once. Every later change, the count's included,
  sends the whole list again. The list's own notices merge, so changes close together can arrive as
  one list.
- A box sends the state it asks for, done or not done, never "toggle", so a request sent twice
  leaves the same state.
- Delete moves focus to the add field when it is pressed, from one click handler on the list's
  section. Moving it once the item has gone would need an event from the request, and the item can
  leave by the stream before its own answer arrives; htmx sends the request events of an element
  that has left the page to `document` (read from source, `dist/htmx.js`, `trigger`).
- While an add is open its button is disabled, so a second click does nothing, and neither does a
  second Enter: a form whose submit button is disabled is not submitted by Enter.
- Requests the page never sends: an item id that is not a whole number of 0 or more gives 400 `bad
  item id`; a done value other than the page's gives 400; malformed signals give 400 `bad signals:
  …`. An unknown id is answered as an item that has gone. A closed list gives 503.

**Datastar.** The column follows Datastar's [TodoMVC](https://data-star.dev/examples/todomvc)
example: a section that opens its stream with `data-init="@get(…)"`, a stream that sends the whole
list after each change, an `@post` or `@delete` for each item's controls, and a box whose click is
prevented, so that it shows what the server last sent. The add button's busy state is [click to
load](https://data-star.dev/examples/click_to_load)'s, `data-indicator` and `data-attr`; the one
click handler on the list is [event bubbling](https://data-star.dev/examples/event_bubbling)'s; the
stream's options are the [actions](https://data-star.dev/reference/actions#options) reference's.

- The stream: `data-init="@get('…/stream', {retry: 'always', retryMaxCount: Infinity, retryMaxWait:
  5000})"` on the list's section, as the dashboard opens its stream and for its reasons (the
  dashboard's notes, Configuration). Each replaces a default: `retry: 'auto'`, which does not reopen
  a stream the server ends cleanly; `retryMaxCount: 10`, which ends the stream for good at its
  eleventh drop, since a successful reconnect does not reset the count; and `retryMaxWait: 30000`.
  The count is spent here too: a page's first Kill waited 1 s before its stream was asked for again,
  its second 2 s (A tick that is killed).
- Each event is one `datastar-patch-elements` of `<div id="live-list">`, morphed by its id. Each
  `<li>` carries `id="item-…"`, so the morph keeps each item's elements, and the focus on them, when
  an item before it goes.
- `openWhenHidden` keeps its default, `false` for `@get`: a hidden page closes its stream, which
  lowers the count, and reopens it when shown.
- Adds, boxes and deletes keep their defaults. `retry: 'auto'` sends a request that met a network
  error again after 1 s, and the column keeps it: a box ticked and killed before the server heard it
  was saved by the request sent again (A tick that is killed). `requestCancellation: 'auto'` aborts
  an open request with the same method and URL (`fetch.ts:58-63`), and two boxes' URLs differ, so a
  second box ticked while the first is open does not abort the first.
- `data-signals:_error="''"` on `<main>`. The add field is `data-bind:text`, which creates the
  `text` signal from the field's value when it is missing (`bind.ts:137-144`, `ifMissing`); the
  error line is `data-text="$_error"`. The form posts the signals with
  `data-on:submit="@post('…/add?user=Ada')"`; `data-indicator:_adding` on the form and
  `data-attr:disabled="$_adding"` on its button. A Delete is `@delete('…/items/3')`.
- A box is `data-on:click__prevent="@post('…/items/3/done?done=' + el.checked)"`, the click
  prevented as in TodoMVC. When the handler runs the browser has already changed `el.checked` to the
  state asked for, and the prevented click puts it back afterwards, so the box changes only when a
  list from the stream adds or removes its `checked` attribute, which the morph applies to
  `.checked` (`patchElements.ts:686-722`). The box shows the server's state, and a tick shows once
  the list that has it arrives. TodoMVC sets the state with `data-init="el.checked = true"` in place
  of the attribute (The forms tried).
- An add carried out answers 200 `application/json`, `{"_error":"","text":""}`, which Datastar
  patches into the signals. A box or a Delete carried out answers 204 with no body, as TodoMVC's
  actions do; its click has already emptied the error line, the list's click handler beginning
  `$_error = '';`, so any click in the list empties it. A refusal answers 200 `{"_error":"…"}`
  alone, so the field keeps its text. Datastar patches nothing from an answer that is not 200
  (`fetch.ts:594-607`), so refusals are 200 too. datastar-go v1.2.2 writes event streams only, so
  ds-sdk writes these answers with `encoding/json`, as ds-raw does, and reads the add's signals with
  the SDK's `ReadSignals`.

**htmx.**

- The stream: `hx-sse:connect="…/stream"` on the list's section, with hx-sse's defaults: it
  reconnects without limit, after 500 ms ±30%, doubling up to 60 s, and closes while the page is
  hidden (`sse.pauseOnBackground`; `hx-sse.js:13-19`, `:199-208`). Each unnamed message is swapped
  into the section, `innerHTML`, the default. Each box carries `id="done-…"` and each Delete
  `id="delete-…"`, by which htmx gives focus back to the element that had it after the swap.
- A workaround: `hx-trigger="load, htmx:error delay:1s"` on the section, in place of the default
  `load`. hx-sse retries a stream that has opened, but a first connection that fails is an ordinary
  request, never retried: without the trigger the pane kept its first list and "Connected: 1" for
  good (A first connection that fails). The docs give `hx-trigger` on the connecting element "to
  connect after an event", with every modifier ([hx-sse](https://four.htmx.org/extensions/hx-sse)),
  and `htmx:error` is the event for a network error
  ([htmx:response:error](https://four.htmx.org/reference/events/htmx-response-error)). While a
  stream exists the trigger does nothing, so the errors of a box or a Delete that reach the section
  open nothing. It does not back off: until a first stream has opened, a server that stays down is
  asked again every second for as long as the page is open, where Datastar's attempts wait up to 5 s
  and hx-sse's own reconnects up to 60 s.
- `hx-target:inherited="#live-error"` on `<main>`: every action's answer goes to the error line. The
  section restates its own target, `hx-target="this"`, because it would otherwise inherit the error
  line for its messages.
- The form: `hx-post="…/add?user=Ada" hx-disable="find button"
  hx-on::after:request="ctx.response.status == 200 && this.reset()"`, the reset-on-submit pattern
  (`hx-on:htmx:after:request="this.reset()"`,
  [patterns](https://four.htmx.org/patterns/reset-on-submit/)) kept for an add carried out. A box is
  `name="done" hx-post="…/items/3/done"`, which sends `done=on` when ticked and nothing when not; a
  Delete `hx-delete="…/items/3"`.
- An action carried out answers 200 with no body, which empties the error line. A refusal answers
  its copy: 422 for empty text, 409 for a full list, 404 for an item that has gone. htmx swaps every
  status but 204 and 304, so the copy lands in the error line.

## Findings

Observed in the lab in headless Brave over HTTP/2, in a 1280 × 800 window with the three panes side
by side, at 0 ms of latency unless stated. Each check is one Playwright script; keys are pressed on
the focused element, and requests are the browser's request events. User B is a second browser
context, so a second lab session, opening the column's page itself. Bytes are the wire inspector's
counts of response bodies (`/lab/stream/livelist`); bytes sent are the browser's: the characters of
each query after the `?` and each request body's size. Statements read from source say so: htmx
4.0.2's `dist/htmx.js` and `dist/ext/hx-sse.js`, and Datastar 1.0.5's `library/src/…`.

### The standard sequence

Reset, then in each pane: add "Milk", "Bread" and "Eggs" with Enter; tick item 1; delete item 2;
then B opens the column and adds "Tea". Every pane ended with the six items in order, item 1 done
and "Connected: 2". Each stream sent 8 lists: the first, three adds, the tick, the delete, B's
arrival and B's add. Bytes gzip off / gzip on, for pane A:

| | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page | 2,411 / 900 | 2,411 / 900 | 2,186 / 826 |
| stream, 8 events | 14,498 / 655 | 14,490 / 655 | 11,888 / 607 |
| 5 answers | 69 / 144 | 69 / 144 | 0 / 0 |
| sent | 158 | 158 | 59 |
| all of it | 17,136 / 1,857 | 17,128 / 1,857 | 14,133 / 1,492 |

- Ids are never used again, so the gzip-off pass, the second on its server, gave Eggs and Tea
  two-digit ids, 10 and 11: 18 B more in the Datastar streams and 24 B in htmx's than the same lists
  with gzip on.
- Datastar answered each add 200 `application/json`, 23 B, and the tick and the Delete 204 with no
  body; htmx answered every action 200 with no body. With gzip on each add's answer was larger on
  the wire than raw, 48 B.
- A list of the three starting items was one event of 1,165 B in Datastar and 943 B in htmx. An item
  was 349 B against 297 B ("Water the plants"): the `<li>`'s id, 12 B; the box, 116 B against 87 B,
  with `data-on:click__prevent`, `&#39;` for each `'` around the URL in the expression and `?done='
  + el.checked`, against htmx's `id` and `name`; the Delete, 122 B against 111 B. Each Datastar
  event adds 48 B of framing in ds-raw and 49 B in ds-sdk, `event: datastar-patch-elements`, `data:
  elements ` and the blank lines, and 26 B for the `<div id="live-list">` it morphs; htmx's adds
  8 B, `data: ` and the blank line. Every URL is 2 B longer in Datastar, its column's name being
  `ds-sdk` or `ds-raw` against `htmx`.
- Re-sending the whole list compresses well inside one stream: 14,480 B came to 655 B.
- Sent: Datastar adds the signals to the stream's query and a Delete's,
  `datastar=%7B%22text%22%3A%22%22%7D`, 34 characters each, and to a box's body, `{"text":""}`,
  11 B. An add sent `{"text":"Milk"}`, 15 B, against `text=Milk`, 9 B.
- The page was 225 B longer in Datastar, 74 B with gzip: the list 182 B (its three items 156 B and
  the `<div>` 26 B); the section's opening tag 43 B; the Add button's tag 30 B, the field's 3 B and
  the error line's 4 B; the markup before `<main>` 14 B, Datastar's one script and the lab's hidden
  `<pre id="lab-signals">` against htmx's two scripts; less 42 B on the form's tag, which in htmx
  carries the disable and the reset, and 9 B on `<main>`'s.

### Typed text, focus and the busy add

At 0 ms and at 500 ms for pane A, in every pane:

- A typed `half typed` and moved the caret back to after `half`; B added an item. When it showed in
  A, A's field still held `half typed`, kept focus, and its `selectionStart` and `selectionEnd` were
  4.
- Five Tabs from the field reached item 2's Delete; Enter deleted it, and focus was in the add field
  once the item had gone.
- Spaces in the field were refused: "Type something to add." showed, the field kept its three spaces
  and its focus. An add then emptied the field and the error line, with focus kept.
- At 0 ms, focus on item 2's box, then on its Delete, stayed on that element when B's add arrived,
  and focus on item 3's box stayed there when B deleted item 2, in every pane. Without the ids on
  htmx's boxes and buttons it fell to the page's body; without the ids on Datastar's `<li>`s it
  stayed on an element that then showed another item (The forms tried).
- At 500 ms a second Enter 154 to 155 ms after the first, while the add was open (it was answered at
  503 ms), sent nothing: the button was disabled. One item was added.
- At 500 ms item 2's box was ticked 100 ms after item 1's: its request started 363 to 387 ms before
  the first was answered, and both were saved and shown ticked.

### Checked state

- A ticked item 1 and B cleared it: A's box was clear once B's change arrived, at 0 ms and at
  500 ms, and stayed clear when B's next add repeated the list.
- **The box a user ticked, against later lists** (each column's swap). The script aborted A's
  request, so the server never heard the tick, then B added an item, ticked item 1, added, cleared
  it and added again. Every pane's box matched the server after each of B's five changes: in
  Datastar the box never took A's tick, its click being prevented, and in htmx each list replaced
  the box. With the click not prevented, Datastar's box kept A's tick while the next list repeated
  it unticked, and followed only once B's tick and clear changed the attribute: the morph sets
  `.checked` only when the `checked` attribute appears or goes (read from source,
  `library/src/plugins/watchers/patchElements.ts:686-722`). Swapped by `innerMorph`, htmx's box
  stayed ticked after B cleared it: the morph copies the attribute only, and a box the user has
  changed no longer follows its attribute (The forms tried).
- **A tick that is killed**, at 500 ms: A ticked item 1 and Kill came 150 ms later, while the
  request waited. Times are from the Kill: when the browser sent a request, and when the wire shows
  it answered, 500 ms of latency later. Datastar sent the tick again at 1,011 to 1,013 ms and the
  wire shows it saved at 1,513 ms; its stream was sent for at 2,011 to 2,013 ms, answered at 2,512
  to 2,514 ms, and its list showed the box ticked. htmx did not send the tick again; its stream was
  sent for at 499 ms and answered at 999 ms, with the item not done, which cleared the box. In every
  pane, once its stream was back and no new request had shown for 3 s, every box matched the state
  panel.

### Streams that drop

- **Kill streams**, with B connected: B added an item while A reconnected. A showed it and
  "Connected: 2" 1,091 to 1,098 ms after the Kill in Datastar and 585 ms in htmx; at 500 ms,
  1,598 ms and 986 ms. Datastar waits `retryInterval`, 1 s; htmx 500 ms ±30%.
- **A first connection that fails**, at 500 ms: the script reloaded the pane and clicked Kill 228 to
  236 ms into its first stream request's wait. Each Datastar pane sent for its stream again 1,036 to
  1,039 ms after the Kill, by the browser's clock, and the wire shows it answered at 1,537 to
  1,539 ms, after the latency; it then showed B's next add and "Connected: 2". The htmx pane, with
  the trigger, sent again at 1,037 ms, answered at 1,538 ms. Without it the htmx pane sent nothing
  more in 12 s and kept "Connected: 1" and the list it loaded with.
- **A hidden page.** Brave driven by Playwright, headed, kept `document.visibilityState` at
  `visible` for a page behind another tab and for a minimized window, so a hidden tab could not be
  made. The hide was simulated in each pane instead: `document.hidden` and `visibilityState`
  overridden and `visibilitychange` dispatched, which is what both libraries act on. The count fell
  to 1 within 103 ms in every column; B's add did not show while hidden. Shown again, the pane had
  B's item and "Connected: 2" after 105 ms in Datastar, which reopens at once, and 514 ms in htmx,
  which waits its reconnect delay.

### Hand-made requests

From the pane, with `fetch`. No request got a 500, and none that was refused changed the list.

- Spaces and control characters: Datastar 200 `{"_error":"Type something to add."}`, htmx 422 `Type
  something to add.`
- 10,000 characters: added, cut to 80. `<b>&amp;"'` showed as typed in its label; each column's
  `TestEscaped` finds it escaped in the label and in the Delete's name. A user `<script>` added as
  Ada.
- An unknown id, ticked or deleted: Datastar 200 `{"_error":"That item is no longer on the list."}`,
  htmx 404 with the same copy.
- Malformed signals, `{"text":` and `{"text":7}`: 400 `bad signals: …` in both Datastar columns. An
  id of `1.5` or `-1`: 400 `bad item id`. A done of `maybe`: 400 in Datastar; `done=maybe`,
  `done=on&done=on` or `done=yes`: 400 in htmx.

### Windows opened as another user

In every pane, the link "open as Bea" opened `…/?user=Bea` in a new window of the same browser
context, which said "You are Bea."; the link then read "open as Cy", and a middle click opened Cy.
Each added an item, which showed in the pane "added by" that user, with "Connected: 2" then 3, and
each add showed in the pane's wire panel, `/add?user=Bea` and `/add?user=Cy`: the windows share the
lab session.

### Console

Datastar itself logged nothing. The browser logged each request that Kill ended,
`net::ERR_HTTP2_PROTOCOL_ERROR`, and each answer of 400 or more, `Failed to load resource: the
server responded with a status of …`, the hand-made ones included. htmx's refusals are such answers
(422, 404), so each refused add or vanished item logged a line in htmx alone. htmx also logged
`htmx:sse:error: network error` each time a pane reloaded on Reset, as its old stream ended, and
`htmx:error` for each request Kill ended.

### The forms tried

Each was built in ds-sdk for Datastar and in htmx, run through the standard sequence, gzip on and
off, and compared with the build it differs from in that form only; gzip on decides. Figures are all
of the sequence, gzip off / gzip on. Two builds served as the reference. The first had none of the
adopted forms below: 16,817 B / 1,929 B in ds-sdk, 14,094 B / 1,468 B in htmx. The second added the
box's prevented click in Datastar, 17,161 B / 1,934 B, and the trigger in htmx, 14,133 B / 1,492 B.
Each form names its reference.

Adopted:

- **htmx: the trigger that connects again after a failed first connection,** against the first:
  14,133 B / 1,492 B, 39 B and 24 B more, all on the page.
- **Datastar: the box's click prevented,** `data-on:click__prevent` in place of `data-on:change`,
  against the first: 17,161 B / 1,934 B, 344 B and 5 B more, 8 B in each box. Without it a box A
  ticked kept its tick while later lists repeated it unticked (Checked state).
- **Datastar: a box and a Delete answered 204,** the error line emptied by the click that sent them,
  `$_error = '';` at the head of the list's click handler, against the second: 17,149 B / 1,866 B,
  12 B and 68 B less, the two answers' 26 B gone and the handler's 14 B added. The error line of a
  refused add was empty after the next tick, as with the 200 answers.
- **Datastar: no `text` in `data-signals`,** which `data-bind:text` creates, against the second:
  17,151 B / 1,928 B, 10 B and 6 B less; and with the one signal left written keyed,
  `data-signals:_error="''"` in place of `data-signals="{_error: ''}"`, 17,148 B / 1,925 B, 3 B and
  3 B less again. The requests carried the same signals, `{"text":""}`.

Not adopted:

- **Datastar: TodoMVC's own box,** `data-init="el.checked = true"` (or `false`) in place of the
  `checked` attribute, with the same prevented click, against the first: 18,458 B / 1,977 B, 1,297 B
  and 43 B more than the prevented click with the attribute. Every box matched the server after each
  list, as with the attribute; only the focus check's assertion that the attribute follows the box
  failed, there being no attribute.
- **Datastar: a box put back when its request fails,** `{retryMaxCount: 0}` on each box's `@post`,
  so that a network error fails at once, and on the list `data-on:datastar-fetch="evt.detail.type ==
  'retries-failed' && evt.detail.el.type == 'checkbox' && (evt.detail.el.checked =
  evt.detail.el.defaultChecked)"`, against the first: 17,832 B / 2,014 B, 1,015 B and 85 B more,
  671 B and 80 B more than the prevented click. Every box matched the server after each list; a tick
  killed before the server heard it was put back, not sent again.
- **Datastar: no `<li>` ids,** against the second: 16,639 B / 1,896 B, 522 B and 38 B less. With
  focus on item 3's box, B deleted item 2: focus stayed on the same element, which the morph, with
  no ids to match by, had given the next item's text and URL, so it was on another item's box.
  htmx's counterpart, no ids on its boxes and buttons, is below.
- **htmx: a box and a Delete answered 204,** the error line emptied by the list's click handler,
  against the second: 14,189 B / 1,512 B, 56 B and 20 B more, the answers having no body already.
- **Both: a box and a Delete answered 204, with nothing to empty the error line,** against the
  first: Datastar 16,791 B / 1,853 B, 26 B and 76 B less; htmx unchanged. In both columns a refused
  add's error line then stayed after the next tick.
- **Both: actions answered with their change,** each answer carrying the list as well, against the
  first: Datastar's an event stream of two events, the signals and the list, htmx's the list and the
  emptied error line out of band. Datastar 26,252 B / 4,137 B, 9,435 B and 2,208 B more; htmx
  22,278 B / 3,379 B, 8,184 B and 1,911 B more. The stream still sends every change to the pane that
  made it.
- **Both: per-item patches,** against the first: the stream keeping the last list it sent and
  sending only the count, the items added (appended to the `<ul>`), changed (by id) and removed:
  Datastar one event each, htmx one message of out-of-band elements. Datastar 6,061 B / 2,238 B,
  10,756 B less and 309 B more; htmx 5,113 B / 1,710 B, 8,981 B less and 242 B more. Gzip made the
  whole lists 652 B and 607 B, the per-item events 951 B and 826 B. It ended the sequence the same,
  kept focus on a box through B's add, and followed B's change of a box A had ticked.
- **Datastar: `contentType: 'form'` for the add,** the field named `text` and still bound, so that
  the answer can empty it, against the first: 16,842 B / 1,928 B, 25 B more and 1 B less: the page
  43 B longer, the adds 18 B shorter.
- **Datastar: backtick strings,** `` @post(`…`) `` in place of `@post('…')`, which templ writes with
  `&#39;`, against the first: 16,105 B / 1,913 B, 712 B and 16 B less. Datastar's docs and examples
  write `@get('/endpoint')`, so the columns keep the quotes, as earlier examples do.
- **htmx: `innerMorph`,** with ids on the `<li>`s and none on the boxes and buttons, since a morph
  keeps the elements, against the first: 13,507 B / 1,442 B, 587 B and 26 B less. A box A ticked
  stayed ticked after B cleared it, at 0 ms and 500 ms, and did not match the server.
- **htmx: no ids on the boxes and Delete buttons,** against the second: 13,003 B / 1,408 B, 1,130 B
  and 84 B less. Focus on a box or a Delete fell to the body whenever another user's change arrived.

### Line counts

From the source panel. Every column also uses `internal/domain/livelist`, which the panel names
without counting.

- **ds-sdk:** 189 lines (`ds/signals.go` 22, `ds/views.templ` 37, `dssdk/handlers.go` 130), nothing
  shared in the repository.
- **ds-raw:** 198 lines (`ds/signals.go` 22, `ds/views.templ` 37, `dsraw/handlers.go` 139) + 146
  shared (`internal/dsraw` 85, `internal/sse` 61).
- **htmx:** 168 lines (`hx/handlers.go` 134, `hx/views.templ` 34) + 61 shared (`internal/sse`).

### The SDK against the standard library

- The ds-raw handler is 9 lines longer than ds-sdk's: it renders each list to a string before
  sending it, and answers 500 when a stream cannot start.
- The SDK ends each event with one more blank line, 1 B an event: 8 B over the sequence.
  `TestSDKAndRawEmitSameEvents` runs, in both columns, the page, then with a stream open an add, an
  add of spaces, a box ticked and cleared, a delete and the same delete again, a full list's refusal
  and the hand-made requests. It finds the same page, the same events and the same answers, but for
  the JSON decoder's own words after `bad signals: `.

### What was awkward

- **A morph leaves a box the user ticked alone** while later lists repeat its old state, in both
  libraries: Datastar's sets `.checked` only when the `checked` attribute appears or goes, and
  htmx's `innerMorph` copies the attribute only. Datastar's column prevents the click, as its
  TodoMVC example does, so that the box shows only what the server sent, and a tick waits for the
  list that has it. htmx's column swaps `innerHTML`, which replaces every box and button on each
  list and so needs an id on each for htmx to give focus back.
- **htmx does not retry a first connection.** The column keeps a workaround for it, the trigger
  above, which, unlike either library's own retries, never backs off.
- **htmx's inherited target needs an exception:** the stream's section names its own target, since
  every action's answer goes to the error line.
- **Delete moves focus as it is pressed,** in both, with a line of script on the section: when an
  item goes, the browser leaves focus on the page's body, and neither library moves it.
- **htmx's refusals show in the console** as failed resources, being 4xx answers; Datastar's are
  200.
