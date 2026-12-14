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
- A box sends the state it now shows, done or not done, never "toggle", so a request sent twice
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

**Datastar.**

- The stream: `data-init="@get('…/stream', {retry: 'always', retryMaxCount: Infinity, retryMaxWait:
  5000})"` on the list's section, as the dashboard opens its stream and for its reasons (the
  dashboard's notes, Configuration). Each replaces a default: `retry: 'auto'`, which does not reopen
  a stream the server ends cleanly; `retryMaxCount: 10`, which ends the stream for good at its
  eleventh drop, since a successful reconnect does not reset the count; and `retryMaxWait: 30000`.
  The count is spent here too: a page's first Kill waited 1 s before its stream was asked for again,
  its second 2 s (Streams that drop).
- Each event is one `datastar-patch-elements` of `<div id="live-list">`, morphed by its id. Each
  `<li>` carries `id="item-…"`, so the morph keeps each item's elements, and the focus on them, when
  an item before it goes.
- `openWhenHidden` keeps its default, `false` for `@get`: a hidden page closes its stream, which
  lowers the count, and reopens it when shown.
- Adds, boxes and deletes keep their defaults. `retry: 'auto'` sends a request that met a network
  error again after 1 s, and the column keeps it: a box ticked and killed before the server heard it
  was saved by the request sent again (Streams that drop). `requestCancellation: 'auto'` aborts an
  open request with the same method and URL (`fetch.ts:58-63`), and two boxes' URLs differ, so a
  second box ticked while the first is open does not abort the first.
- `data-signals="{text: '', _error: ''}"` on `<main>`. The add field is `data-bind:text`; the error
  line `data-text="$_error"`. The form posts the signals with
  `data-on:submit="@post('…/add?user=Ada')"`; `data-indicator:_adding` on the form and
  `data-attr:disabled="$_adding"` on its button. A box posts `@post('…/items/3/done?done=' +
  el.checked)` on `change`, a Delete `@delete('…/items/3')`.
- Every action answers 200 `application/json`, which Datastar patches into the signals: an add
  carried out `{"_error":"","text":""}`, a box or Delete `{"_error":""}`, a refusal `{"_error":"…"}`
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
  open nothing.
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
| page | 2,386 / 899 | 2,386 / 899 | 2,186 / 826 |
| stream, 8 events | 14,178 / 652 | 14,170 / 650 | 11,888 / 607 |
| 5 answers | 95 / 220 | 95 / 220 | 0 / 0 |
| sent | 158 | 158 | 59 |
| all of it | 16,817 / 1,929 | 16,809 / 1,927 | 14,133 / 1,492 |

- Ids are never used again, so the gzip-off pass, the second on its server, gave Eggs and Tea
  two-digit ids, 10 and 11: 18 B more in the Datastar streams and 24 B in htmx's than the same lists
  with gzip on.
- Every answer was 200: `application/json` in Datastar, 23 B for an add and 13 B for a tick or a
  Delete, and with no body in htmx. With gzip on each Datastar answer was larger on the wire than
  raw, 48 B and 38 B.
- A list of the three starting items was one event of 1,141 B in Datastar and 943 B in htmx. An item
  was 341 B against 297 B ("Water the plants"): the `<li>`'s id, 12 B; the box, 108 B against 87 B,
  with `&#39;` for each `'` around the URL in the expression and `?done=' + el.checked`, against
  htmx's `id` and `name`; the Delete, 122 B against 111 B. Each Datastar event adds 48 B of framing
  in ds-raw and 49 B in ds-sdk, `event: datastar-patch-elements`, `data: elements ` and the blank
  lines, and 26 B for the `<div id="live-list">` it morphs; htmx's adds 8 B, `data: ` and the blank
  line. Every URL is 2 B longer in Datastar, its column's name being `ds-sdk` or `ds-raw` against
  `htmx`.
- Re-sending the whole list compresses well inside one stream: 14,160 B came to 652 B.
- Sent: Datastar adds the signals to the stream's query and a Delete's,
  `datastar=%7B%22text%22%3A%22%22%7D`, 34 characters each, and to a box's body, `{"text":""}`, 11
  B. An add sent `{"text":"Milk"}`, 15 B, against `text=Milk`, 9 B.
- The page was 200 B longer in Datastar, 73 B with gzip: the list 158 B (its three items 132 B and
  the `<div>` 26 B); the section's opening tag 29 B; the Add button's tag 30 B, the field's 3 B, the
  error line's 4 B and `<main>`'s 4 B; the markup before `<main>` 14 B, Datastar's one script and
  the lab's hidden `<pre id="lab-signals">` against htmx's two scripts; less 42 B on the form's tag,
  which in htmx carries the disable and the reset.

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
  htmx's boxes and buttons it fell to the page's body (The forms tried).
- At 500 ms a second Enter 153 to 155 ms after the first, while the add was open (it was answered at
  503 ms), sent nothing: the button was disabled. One item was added.
- At 500 ms item 2's box was ticked 100 ms after item 1's: its request started 367 to 371 ms before
  the first was answered, and both were saved and shown ticked.

### Checked state

- A ticked item 1 and B cleared it: A's box was clear once B's change arrived, at 0 ms and at 500
  ms, and stayed clear when B's next add repeated the list.
- **The box a user ticked, against later lists** (each column's swap). The script aborted A's
  request, so the server never heard the tick, then B added an item, ticked item 1, added, cleared
  it and added again. In Datastar A's box stayed ticked while the lists repeated it unticked, and
  followed once B ticked it and cleared it: the morph sets `.checked` only when the `checked`
  attribute appears or goes (read from source,
  `library/src/plugins/watchers/patchElements.ts:686-722`). In htmx each list replaced the box,
  which matched the server after every list. Swapped by `innerMorph`, htmx's box stayed ticked after
  B cleared it: the morph copies the attribute only, and a box the user has changed no longer
  follows its attribute (The forms tried).
- **A tick that is killed**, at 500 ms: A ticked item 1 and Kill came 150 ms later, while the
  request waited. Datastar sent it again 1.5 s after the Kill, saved it, and its stream came back at
  2.5 s; htmx did not send it again, and its stream came back at 0.9 s with the item not done, which
  cleared the box. In every pane, once its stream was back and no new request had shown for 3 s,
  every box matched the state panel.

### Streams that drop

- **Kill streams**, with B connected: B added an item while A reconnected. A showed it and
  "Connected: 2" 1,093 to 1,099 ms after the Kill in Datastar and 684 ms in htmx; at 500 ms, 1,599
  to 1,608 ms and 1,085 ms. Datastar waits `retryInterval`, 1 s; htmx 500 ms ±30%.
- **A first connection that fails**, at 500 ms: the script reloaded the pane and clicked Kill 232 to
  237 ms into its first stream request's wait. Each Datastar pane asked again 1,036 ms after the
  Kill and had its stream at 1,537 ms; it then showed B's next add and "Connected: 2". The htmx
  pane, with the trigger, asked again at 1,037 ms and had its stream at 1,537 ms. Without it the
  htmx pane sent nothing more in 12 s and kept "Connected: 1" and the list it loaded with.
- **A hidden page.** Brave driven by Playwright, headed, kept `document.visibilityState` at
  `visible` for a page behind another tab and for a minimized window, so a hidden tab could not be
  made. The hide was simulated in each pane instead: `document.hidden` and `visibilityState`
  overridden and `visibilitychange` dispatched, which is what both libraries act on. The count fell
  to 1 within 105 ms in every column; B's add did not show while hidden. Shown again, the pane had
  B's item and "Connected: 2" after 105 to 106 ms in Datastar, which reopens at once, and 515 ms in
  htmx, which waits its reconnect delay.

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
of the sequence, gzip off / gzip on, against 16,817 B / 1,929 B in ds-sdk, and in htmx against
14,094 B / 1,468 B for the forms tried before the trigger and 14,133 B / 1,492 B for the last, tried
after it.

- **htmx, adopted: the trigger that connects again after a failed first connection.** 14,133 B /
  1,492 B, 39 B and 24 B more, all on the page.
- **Both, not adopted: actions answered 204,** a box and a Delete, the change arriving by the stream
  alone. Datastar 16,791 B / 1,853 B, 26 B and 76 B less; htmx unchanged, its answers having no body
  already. In both columns a refused add's error line then stayed after the next tick, where the 200
  answers empty it.
- **Both, not adopted: actions answered with their change,** each answer carrying the list as well:
  Datastar's an event stream of two events, the signals and the list, htmx's the list and the
  emptied error line out of band. Datastar 26,252 B / 4,137 B, 9,435 B and 2,208 B more; htmx 22,278
  B / 3,379 B, 8,184 B and 1,911 B more. The stream still sends every change to the pane that made
  it.
- **Both, not adopted: per-item patches,** the stream keeping the last list it sent and sending only
  the count, the items added (appended to the `<ul>`), changed (by id) and removed: Datastar one
  event each, htmx one message of out-of-band elements. Datastar 6,061 B / 2,238 B, 10,756 B less
  and 309 B more; htmx 5,113 B / 1,710 B, 8,981 B less and 242 B more. Gzip made the whole lists 652
  B and 607 B, the per-item events 951 B and 826 B. It ended the sequence the same, kept focus on a
  box through B's add, and followed B's change of a box A had ticked.
- **Datastar, not adopted: `contentType: 'form'` for the add,** the field named `text` and still
  bound, so that the answer can empty it. 16,842 B / 1,928 B, 25 B more and 1 B less: the page 43 B
  longer, the adds 18 B shorter.
- **Datastar, not adopted: backtick strings,** `` @post(`…`) `` in place of `@post('…')`, which
  templ writes with `&#39;`: 16,105 B / 1,913 B, 712 B and 16 B less. Datastar's docs and examples
  write `@get('/endpoint')`, so the columns keep the quotes, as earlier examples do.
- **htmx, not adopted: `innerMorph`,** with ids on the `<li>`s and none on the boxes and buttons,
  since a morph keeps the elements: 13,507 B / 1,442 B, 587 B and 26 B less. A box A ticked stayed
  ticked after B cleared it, at 0 ms and 500 ms, and did not match the server.
- **htmx, not adopted: no ids on the boxes and Delete buttons:** 13,003 B / 1,408 B, 1,130 B and 84
  B less. Focus on a box or a Delete fell to the body whenever another user's change arrived.

### Line counts

From the source panel. Every column also uses `internal/domain/livelist`, which the panel names
without counting.

- **ds-sdk:** 186 lines (`ds/signals.go` 23, `ds/views.templ` 37, `dssdk/handlers.go` 126), nothing
  shared in the repository.
- **ds-raw:** 195 lines (`ds/signals.go` 23, `ds/views.templ` 37, `dsraw/handlers.go` 135) + 146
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

- **A box the user ticked, in Datastar,** keeps its tick while later lists repeat it unticked, until
  the attribute itself changes. Here the request sent again after a network error saves the tick, so
  the box and the server agree once it lands; a tick that never reaches the server stays shown.
  Datastar's TodoMVC example avoids this by setting `checked` with `data-init="el.checked = …"` and
  preventing the click's default, at the cost of the tick showing only when the server's answer
  does.
- **A morph does not suit htmx's boxes here.** The column swaps `innerHTML`, which replaces every
  box and button on each list, and carries an id on each for htmx to give focus back.
- **htmx does not retry a first connection.** The column keeps a workaround for it, the trigger
  above.
- **htmx's inherited target needs an exception:** the stream's section names its own target, since
  every action's answer goes to the error line.
- **Delete moves focus as it is pressed,** in both, with a line of script on the section: when an
  item goes, the browser leaves focus on the page's body, and neither library moves it.
- **htmx's refusals show in the console** as failed resources, being 4xx answers; Datastar's are
  200.
