TodoMVC, as its [app spec](https://github.com/tastejs/todomvc/blob/master/app-spec.md) (MIT)
describes it, in full, with one departure: the todos live on the server, a list for each lab session
and column, not in the browser's `localStorage`. As the app spec asks, an edit in progress is not
kept across a reload. The page is the app spec's structure, with the class names that the TodoMVC
style sheet, [todomvc-app-css](https://github.com/tastejs/todomvc-app-css) 2.4.3 (CC-BY-4.0),
expects; the sheet is vendored unchanged and linked from this example's pages alone, since it styles
`body`. `components.css` adds, under the example's page, `.todo-page`, the error line, the new-todo
field's look while an add is in flight, and the two rules that hide the items a route does not show.

Enter in the new-todo field adds a todo and empties the field. A title loses its control characters
and outer spaces and is cut to 200 code points; a title left empty adds nothing and leaves the field
as it was. A session holds at most 500 todos: an add beyond that adds nothing, keeps the field's
text and shows "The list is full: 500 todos." in one error line, `role="status"`, that stays the
same element. Each todo's box completes it or makes it active again; the box above the list, "Mark
all as complete", is checked exactly when every todo is completed and sets them all one way. A
double-click on a todo's label opens its edit field, focused, with the caret at the end: Enter or
leaving the field saves the trimmed title, an empty title deletes the todo, and Escape puts the
title back, so that leaving the field saves nothing. The footer counts the active todos, "1 item
left" or "2 items left", links the routes `#/`, `#/active` and `#/completed`, which show all, the
active or the completed todos, and shows "Clear completed" while any todo is completed. The main
section and the footer are hidden while there are no todos. The route is the URL's hash: it is kept
when the pane's own page is reloaded, Back returns to the route before, and the state panel's
client state shows it. Opened in its own window, the page has focus in the new-todo field; focus
moves to that field when Enter or Escape ends an edit, and at no other time. The state panel shows
the session's todos; Reset empties them.

## Configuration

**Both columns.**

- Each page keeps one event stream open, which sends the whole app when it opens and again after
  each change to the session's list. An action carried out is answered with no app: the stream
  brings the change.
- The browser applies the route; the server never learns it. The page sets the attribute
  `data-route` on its section to the URL's hash when it loads and at each `hashchange`, and the
  class `selected` on the route's link. `components.css` hides `li.completed` under `#/active` and
  `li:not(.completed)` under `#/completed`. The server sends every todo, each completed one with the
  class `completed` that the app spec asks for, and the link All selected; every patch and message
  leaves the page's links alone, by `data-ignore-morph` in Datastar and `hx-morph-skip` in htmx, so
  the route's link stays selected. A hash the app does not route, such as `#/elsewhere`, shows every
  todo with All selected, as `#/` does. A route change sends no request. The server applying the
  route is measured in The forms tried.
- A box sends the state it asks for, `?completed=true` or `false`, never "toggle", so a request sent
  twice leaves the same state. Its click is prevented, so it shows only what the server last sent,
  and a click changes it once the stream's message that has the change arrives. The toggle-all box
  does the same for every todo, at `/todos/all/completed`.
- An edit saves from its field's blur alone. Enter moves focus to the new-todo field, which ends
  the edit by that blur; Escape puts the title back first, so the blur finds nothing changed and
  sends nothing. One edit therefore sends at most one save. A double-click and a key in an edit
  field are handled by one handler each on the app's section, as events bubble up to it, so the
  patches and messages that carry the list carry no handler.
- Requests the page never sends: an id that is not a whole number of 0 or more gives 400 `bad todo
  id`, a `completed` other than `true` or `false` gives 400, an edit's save with no title at all,
  signals without `title` or a form without the field, gives 400 where it would otherwise save an
  empty title and delete the todo, an id the list does not hold gives 404, and anything asked of a
  closed store 503.
- An add to a full list: Datastar answers 200 with the error line as a signal, since it patches
  nothing from any other status; htmx answers 409 with the copy.
- While an add is in flight, a second Enter sends nothing. The field empties only when the answer
  arrives, so that a refused add keeps its text; until then a second Enter would send the same
  title again. So that the wait shows, the field is `aria-busy="true"` while the add is in flight,
  and `components.css` greys its text under `.todo-page .new-todo[aria-busy="true"]`.

**Datastar.** The columns follow Datastar's [TodoMVC](https://data-star.dev/examples/todomvc)
example: a section that keeps a stream open, a stream that sends the whole app after each change,
an `@post` or `@delete` for each control, and a box whose click is prevented. Where they depart from
it is in Findings, Datastar's TodoMVC. The stream's options are the
[actions](https://data-star.dev/reference/actions#options) reference's; the one handler on the app's
section for each event is [event bubbling](https://data-star.dev/examples/event_bubbling)'s.

- The stream: `data-init="@get('…/stream', {retry: 'always', retryMaxCount: Infinity,
  retryMaxWait: 5000})"` on the app's section. The retry options replace `retry: 'auto'`, which
  does not reopen a stream the server ends cleanly, `retryMaxCount: 10`, which ends the stream for
  good at its eleventh drop, and `retryMaxWait: 30000`, as the live dashboard's and the shared live
  list's streams do. `openWhenHidden` keeps its default, `false` for `@get`. The stream sends the
  page's signals, none, as `?datastar=%7B%7D`, and reads nothing from them.
- `data-signals="{_editing: '', _error: '', _filter: location.hash}"` on the section, with
  `data-on:hashchange__window="$_filter = location.hash"`, `data-attr:data-route="$_filter"` and
  `data-effect="const f = ['#/active', '#/completed'].includes($_filter) ? $_filter : '#/'; for
  (const a of el.querySelectorAll('.filters a')) a.classList.toggle('selected', a.hash == f)"`,
  which apply the route ([data-attr](https://data-star.dev/reference/attributes#data-attr),
  [data-effect](https://data-star.dev/reference/attributes#data-effect)). The footer's `<ul
  class="filters">` carries `data-ignore-morph`
  ([data-ignore-morph](https://data-star.dev/reference/attributes#data-ignore-morph)).
- The new-todo field is `data-bind:_title`, which creates the local `_title` signal,
  `data-indicator:_adding`, `data-attr:aria-busy="$_adding && 'true'"` and `data-on:keydown="evt.key
  == 'Enter' && !$_adding && @post('…/todos', {payload: {title: $_title}})"`; the error line is
  `data-text="$_error"`. Every signal of the page is local, so an action sends `{}` and a `@delete`
  `?datastar=%7B%7D`; the add sends the field's text alone, as the signal `title`, in its `payload`,
  as an edit's save sends its field's. `data-attr` writes `aria-busy=""` for `true`, so the
  expression gives the string `'true'`, and `false`, which removes the attribute.
- `_adding` guards the add, as in the shared live list's add form. Without it, the second add
  aborts the first, the URL being the same (`requestCancellation: 'auto'`). At 500 ms latency a
  second Enter 150 ms after the first aborted the first add in the lab's wait, so one todo was
  added; an abort does not undo an add the server has already made, so with the delay in the
  network instead the todo would be added twice.
- Each event is one `datastar-patch-elements` of `<section id="main">` and `<footer id="footer">`,
  each morphed by its id. Each `<li>` carries `id="todo-…"`, so the morph keeps each item's
  elements, and the focus on them, when an item before it goes.
- A box is `data-on:click__prevent="@post('…/todos/3/completed?completed=true')"`. The morph sets
  `.checked` when the `checked` attribute appears or goes (`patchElements.ts:686-722`), and the
  prevented click never changes the box, so the box follows the server.
- An item keeps its class `editing` through a patch with `data-class:editing="$_editing == el.id"`:
  the double-click sets `_editing` to the item's id, the morph gives the item the server's class,
  which never holds `editing`, and `data-class` adds it again as the class attribute changes
  (`attributes/class.ts:19-47`). The double-click also adds the class itself, since the effect runs
  only after the handler, and the field must show before it can take focus.
- An edit's save: `data-on:blur="$_editing = ''; el.value != el.defaultValue &&
  @post('…/todos/3/title', {payload: {title: el.value}})"`, whose `payload` sends the field's text
  as the signal `title`.
- An add carried out answers 200 `application/json`, `{"_error":"","_title":""}`, which Datastar
  patches into the signals. Every other action carried out, and an add of an empty title, answers
  204 with no body, as the TodoMVC example's actions do: the stream brings the change. A full list
  answers 200 `{"_error":"The list is full: 500 todos."}` alone. Datastar patches nothing from an
  answer that is not 200 (`fetch.ts:594-607`). datastar-go v1.2.2 writes event streams only, so
  ds-sdk writes these answers with `encoding/json`, as ds-raw does.
- Actions keep their defaults, `retry: 'auto'` and `requestCancellation: 'auto'`; two boxes' URLs
  differ, so a second box clicked while the first is open does not abort the first.

**htmx.** htmx has no TodoMVC example. The column keeps an event stream with htmx's
[hx-sse](https://four.htmx.org/extensions/hx-sse) extension, as the shared live list's htmx column
does, and the page morphs each message, the whole app, in ([morphing
swaps](https://four.htmx.org/docs/morphing-swaps-guide), "Using Morph Swaps"), as the Datastar
columns' stream does. The add form is the [reset on
submit](https://four.htmx.org/patterns/reset-on-submit/) pattern, kept for an add carried out.
Answering each action with the app, and answering it into its own item, the record patterns' way,
are in The forms tried.

- The app's section: `hx-sse:connect="…/stream"`, `hx-target:inherited="#main"
  hx-swap:inherited="outerMorph"`, which hold for the section itself, so for the stream's messages,
  and which every control inherits but the add form, which sets its own (`htmx.js:293`), and
  `hx-on="load, hashchange from:window -> this.dataset.route = location.hash; let f = ['#/active',
  '#/completed'].includes(location.hash) ? location.hash : '#/'; for (const a of
  this.querySelectorAll('.filters a')) a.classList.toggle('selected', a.hash == f)"`, which applies
  the route ([hx-on](https://four.htmx.org/reference/attributes/hx-on/)). The footer's `<ul
  class="filters">` carries `hx-morph-skip`
  ([hx-morph-skip](https://four.htmx.org/reference/attributes/hx-morph-skip/)).
- The stream keeps hx-sse's defaults: it reconnects without limit, after 500 ms ±30%, doubling up
  to 60 s, and closes while the page is hidden (`hx-sse.js:13-19`, `:199-208`). Each unnamed
  message is swapped as the answer to the section's own request would be, into `#main` with
  `outerMorph` (`hx-sse.js:306-311`).
- A workaround, as in the shared live list: `hx-trigger="load, htmx:error delay:1s"` on the
  section, in place of the default `load` (`hx-sse.js:341`). hx-sse retries a stream that has
  opened, but a first connection that fails is an ordinary request, never retried; the trigger asks
  again a second after a network error. While a stream exists it does nothing (`hx-sse.js:343`), so
  the errors of the controls inside the section, which reach it, open nothing.
- Each message is `<section id="main">` for the target and `<footer id="footer"
  hx-swap-oob="outerMorph">`
  ([hx-swap-oob](https://four.htmx.org/reference/attributes/hx-swap-oob/)). Each `<li>` carries
  `id="todo-…"`, which the morph matches items by, so that it keeps each item's elements, and the
  focus on them, when an item before it goes; the morph also keeps the footer's links and button.
- htmx's morph copies the `checked` attribute only (`htmx.js:2205-2228`), and a box whose click was
  prevented no longer follows the attribute (Findings, Checked state). The morph also takes away
  the class `editing` from an item being edited, the server never sending it, while it leaves the
  text of a focused field alone (`htmx.js:2213-2215`). So the section also carries
  `hx-on::after:settle="for (const b of this.querySelectorAll('[type=checkbox]')) b.checked =
  b.defaultChecked; let e = document.activeElement; e.classList.contains('edit') &&
  e.closest('li').classList.add('editing')"`, which sets every box to its attribute once a message
  is in and gives the item whose edit field has focus its class back. hx-sse swaps a message with
  htmx's own swap (`hx-sse.js:311`), and
  [htmx:after:settle](https://four.htmx.org/reference/events/htmx-after-settle/) fires on each
  swap's target, `#main` or an out-of-band element, all inside the section (`htmx.js:1502`). For a
  morph it fires in the same task as the swap, with no wait between them (`htmx.js:1383-1502`).
- A box is `hx-post="…/todos/3/completed?completed=true" hx-trigger="click prevent"`
  ([hx-trigger](https://four.htmx.org/reference/attributes/hx-trigger/), `prevent`), as is the
  toggle-all box at `/todos/all/completed`.
- An edit field is `name="title" hx-post="…/todos/3/title" hx-trigger="blur[this.value !=
  this.defaultValue]"`; the section's `hx-on:dblclick`, `hx-on:keydown` and `hx-on:focusout` open
  and close it. The keydown handler calls `event.preventDefault()` for Enter and Escape: it moves
  focus to the new-todo field, and the browser sends the rest of the key there, where Enter would
  submit the add form, adding whatever the field holds. The Datastar columns' new-todo field is no
  form and acts on `keydown` alone, so they need no such line.
- The form: `hx-post="…/todos" hx-sync="drop" hx-target="#todo-error" hx-swap="innerHTML"
  hx-on::before:request="this.elements.title.ariaBusy = 'true'"
  hx-on::finally:request="this.elements.title.ariaBusy = null; ctx.response?.status == 200 &&
  this.reset()"`. Its own `hx-target` and `hx-swap` replace the section's inherited `#main` and
  `outerMorph`, so its answer goes to the error line: an add carried out answers 200 with no body,
  which empties the line, keeping its node, and resets the form; a full list answers 409 with the
  copy, which htmx swaps as it swaps every status but 204 and 304 (`htmx.js:203`); an add of an
  empty title answers 204, which htmx does not swap. `htmx:finally:request` fires once the answer
  is swapped, or once the request fails
  ([htmx:finally:request](https://four.htmx.org/reference/events/htmx-finally-request/)), so the
  field is busy for the whole add; `ctx.response` is missing when the request failed.
- Every other action carried out answers 204 with no body, which htmx does not swap. An answer of
  another status with no body would be swapped into `#main` as nothing (`htmx.js:1334-1339`). An
  id the list does not hold answers 404 with the app as it stands, morphed in as a message is.
- `hx-sync="drop"` ([hx-sync](https://four.htmx.org/reference/attributes/hx-sync/)) drops a submit
  while the form's add is in flight. It replaces the default with no `hx-sync`, `queue first`
  (`htmx.js:690`); the hx-sync reference calls `drop` the default, but the code queues. htmx
  collects the form when the submit fires (`htmx.js:490`). Under `queue first`, at 500 ms latency,
  a second Enter 150 ms after the first queued a second add of the same title, sent once the first
  was answered, and the server added the todo twice.

## Findings

Observed in the lab in headless Brave over HTTP/2, in a 1280 × 800 window with the three panes side
by side, at 0 ms of latency unless stated. Each check is one Playwright script; keys are pressed on
the focused element, and requests are the browser's request events. Times are the browser's, from
its request events or read from the page, unless they are said to be the wire's: the wire
inspector's record of each request. A second window is a second page of the same browser context, so
the same lab session, opening the column's page itself. Bytes are the wire inspector's counts of
response bodies (`/lab/stream/todomvc`); bytes sent are the browser's: the characters of each query
after the `?` and each request body's size. Statements read from source say so: htmx 4.0.2's
`dist/htmx.js`, and Datastar 1.0.5's `library/src/…`.

### The standard sequence

Reset, which reloads the panes and so opens each page; then in each pane: add "Milk", "Bread" and
"Eggs" with Enter; complete item 2 with its box; double-click item 1's label, type " now" at the end
and press Enter; choose Active, then All; click "Mark all as complete"; click "Clear completed".
Every pane ended with no todos, its main section and footer hidden. Bytes gzip off / gzip on:

| | ds-sdk | ds-raw | htmx |
|---|---|---|---|
| page | 2,808 / 1,279 | 2,808 / 1,279 | 3,084 / 1,319 |
| stream, 8 events | 13,847 / 926 | 13,839 / 925 | 11,548 / 814 |
| 7 answers | 75 / 150 | 75 / 150 | 0 / 0 |
| sent | 131 | 131 | 73 |
| all of it | 16,861 / 2,486 | 16,853 / 2,485 | 14,705 / 2,206 |

- Requests: 9 in each pane, the page, one stream and seven actions. Choosing a route sent nothing
  in any pane.
- Each stream sent 8 events, the app on opening and again after each change. Re-sent whole in one
  stream, the apps compress against each other: 13,847 B came to 926 B in ds-sdk, 11,548 B to 814 B
  in htmx. Sent instead as the answer to each of htmx's seven actions, one app fewer, the apps came
  to 10,940 B, and to 3,561 B with each answer compressed on its own (The forms tried).
- An event of the app with three todos, read from each stream with curl, was 2,297 B in ds-sdk and
  1,869 B in htmx. Its framing was 49 B against 8 B: the line `event: datastar-patch-elements`, 31 B
  with its line end, `data: elements ` before its one data line, 15 B, and three line ends, one of
  them the SDK's extra blank line; against `data: ` and two line ends. The eleven controls' actions
  were 1,097 B against 771 B: `data-on:click__prevent="@post(&#39;…&#39;)"` and the like, against
  `hx-post="…"` and, on the four boxes and the three edit fields, `hx-trigger`. Each item's
  `data-class:editing`, 40 B, came to 120 B for the three; htmx's messages carry nothing in its
  place, its column giving the class back from one handler on the section, in the page, after each
  swap (Configuration). The Datastar reference names no event that follows a patch of elements: the
  `datastar-fetch` event's types are `started`, `finished`, `error`, `retrying` and `retries-failed`
  ([actions](https://data-star.dev/reference/actions#events)), and `data-on-signal-patch` follows
  signals; so the Datastar columns give the class back on each item, with `data-class`. htmx's
  footer carries `hx-swap-oob="outerMorph"`, 25 B.
- Datastar answered each add 200 `application/json`, `{"_error":"","_title":""}`, 25 B, 50 B with
  gzip; htmx answered each add 200 with no body. Every other action was answered 204 with no body.
- Sent: Datastar's add sent `{"title":"Milk"}`, 16 B, against `title=Milk`, 10 B; a box and the
  toggle-all box sent `{}`, 2 B, where htmx's send no body; the stream and "Clear completed" sent
  `datastar=%7B%7D` in the query, 15 characters each, where htmx's send none. The edit's save sent
  `{"title":"Milk now"}`, 20 B, against `title=Milk+now`, 14 B.
- The page was 276 B longer in htmx, 40 B with gzip. The htmx page also loads hx-sse,
  `ext/hx-sse.min.js`, 5,912 B, which the figures leave out, as they leave out htmx and Datastar
  themselves.

### Typed text, focus and answers in flight

- **The app spec, point by point**, in every pane at 0 ms and at 500 ms, one script for each: the
  main section and footer hidden with no todos; Enter adds a trimmed todo and empties the field,
  focus kept; spaces add nothing, the field keeping them and its focus; each box, "Mark all as
  complete" and its mirroring of the boxes; a double-click opens the edit field, focused, holding
  the title, caret at the end; Enter saves, with one request; leaving the field saves the trimmed
  edit, with one request; Escape puts the title back, focus goes to the new-todo field, and the blur
  sends nothing; an edit left empty deletes the todo; the counter's words; "Clear completed"; the
  routes, each with its link selected and the state panel's client state showing the hash; a todo
  completed under Active, or made active under Completed, leaves the view; the pane's own document
  reloaded under `#/completed` keeps it; Back steps through the routes to the page's first URL.
- **Focus on load.** Each column opened as its own window in a new lab session, at 0 ms and at 500
  ms: focus was in the new-todo field two animation frames after the load event, and 2 s later,
  after a Datastar stream's first patch; so too with three todos under `#/active` loaded by the URL,
  which showed that route. At the load event itself focus was still on the page's body in 5 of the
  12 loads, all of them Datastar's. A plain page of one field with `autofocus`, opened three times
  from a file, had focus in the field at the load event each time. The HTML standard has the browser
  focus an `autofocus` field as it updates the rendering ("flush autofocus candidates"); that is
  read there, not observed.
- **A change that lands during an edit,** at 500 ms: item 1's box clicked, or "Mark all as
  complete", then at once item 2's label double-clicked and " more" typed, while the request was
  open. The stream's message showed the change 466 to 475 ms after the typing ended; item 2's edit
  field kept focus, sampled every 20 ms, and its text, `Bread more`, caret at 10, in every pane.
  Escape then ended the edit, sending nothing, and every box, the counter and the list matched the
  server, in every pane. With htmx's item kept out of the morph instead, Bread's box stayed clear
  after "Mark all as complete" (The forms tried).
- **An edit's save, then a box:** item 1's edit, " x" typed, then item 2's box clicked while the
  save was open: both were saved and shown, and focus was on item 2's box, in every pane.
- **Two boxes**, at 500 ms: item 2's box clicked 100 ms after item 1's, while item 1's request was
  open: both saved and shown, in every pane.
- **A box, then its item's destroy button**, at 500 ms, the destroy button clicked while the toggle
  was open: the item went and every box, the counter and the list matched the server, in every
  pane. A route chosen at 500 ms showed at once, its link selected, with no request; a box clicked
  under it at once matched the server. The first htmx form failed both (The forms tried).
- **A second Enter**, at 500 ms, 150 ms after the first, while the add was open (the browser's
  request for it ended 352 to 353 ms after the second Enter): one add was sent, the page and the
  server held one todo, and the field was empty, in every pane.
- **The add in flight,** at 500 ms: 150 ms after Enter the field was `aria-busy="true"`, its text
  `rgb(153, 153, 153)` against `rgb(17, 17, 17)`, holding the title, with focus; once the answer
  landed it was empty and no longer busy. Killed 150 ms into its wait, a Datastar add stayed busy
  600 ms after the Kill and was sent again, which added the todo; 4.1 s after the Kill the field was
  empty and idle. htmx's was idle 600 ms after the Kill, the field keeping its text and the server
  not holding the todo.
- **Keyboard on the boxes,** at 0 ms and 500 ms: Tab from the new-todo field to item 2's box and
  Space completed it, focus staying on the box once the change showed; Shift+Tab twice reached the
  toggle-all box, and Space completed every todo, then made every todo active, focus staying on it,
  in every pane.
- **A double-click on the toggle-all arrow,** which todomvc-app-css draws from the "Mark all as
  complete" label, with three todos: no edit opened and nothing was logged; every todo ended
  completed and every box, the counter and the list matched the server, in every pane. In each
  Datastar pane one of the two toggle-all requests, both `?completed=true`, failed as aborted,
  `net::ERR_ABORTED`: with `requestCancellation: 'auto'` a request aborts the open one of the same
  method and URL (read from source, `plugins/actions/fetch.ts:58-62`). htmx's double-click handler
  looks for the item before anything else: without that, the label, in no item, made it throw, and
  htmx logged `htmx:error: Cannot read properties of null`.
- **A hash the app does not route,** `#/elsewhere`, set from `#/` and from `#/active`, and the
  pane's own document reloaded under it: every todo shown, All selected, in every pane. Compared
  with the links' own hashes alone, such a hash selected no link, so each column falls back to All.
- **htmx's autofocus** (read in the browser): with focus on item 2's box, `htmx.swap()` morphing
  the page's header, unchanged, moved focus to the new-todo field, which carries `autofocus`;
  replacing the counter, which holds no such field, left focus on the box. The column's messages
  go to `#main` and the footer, and its answers to `#main` or the error line.

### Checked state

- **What each column needed.** Every box's click is prevented, so a box shows only what the server
  sent. In Datastar the `checked` attribute is enough: its morph sets `.checked` when the attribute
  appears or goes (read from source, `library/src/plugins/watchers/patchElements.ts:686-722`).
  htmx's morph copies the attribute only (`htmx.js:2205-2228`), and in Brave a box whose click was
  prevented no longer follows its attribute: clicked so, then given `checked`, a box stayed clear;
  checked, clicked so, then losing `checked`, it stayed checked. So htmx's column sets every box to
  its attribute after each message (Configuration). The first htmx form replaced each box it
  changed, `outerHTML`, and needed nothing.
- **Boxes against the server,** at 0 ms and at 500 ms: after item 2's box, "Mark all as complete"
  and the same again, every box's `.checked` and the toggle-all box's matched the server, in every
  pane.
- **A box clicked, then a message whose control has gone,** at 0 ms: the toggle-all box clicked
  twice, Milk and Bread completed by their boxes, then Eggs, the one active todo, deleted by its
  destroy button, which the stream's message removed. The toggle-all box showed checked, its
  `.checked` and its attribute agreeing, in every pane, and after Bread was made active and the
  completed cleared, every box matched the server.
- **A toggle that is killed,** at 500 ms: item 1's box clicked and Kill 172 to 182 ms after its
  request was sent, while it waited; then item 2's box. Times are from the Kill. Datastar sent item
  1's toggle again at 1,013 ms; the wire shows it answered 204 at 1,514 ms, and the browser's
  request ended at 1,516 ms, in both Datastar panes. htmx did not send it again. Kill also ended
  each pane's stream, which each sent for again (Streams that drop). In every pane, once no new
  request had shown for 3 s, every box matched the state panel.

### Streams that drop

- **Kill**, with three todos shown, ended the pane's stream; at once a second window of the same lab
  session opened the column and added "From window 2". Times are from the Kill. Each Datastar pane
  sent for its stream again at 1,014 to 1,016 ms, at 0 ms and at 500 ms of latency, Datastar waiting
  `retryInterval`, 1 s, and showed the todo at 1,046 to 1,048 ms at 0 ms and 1,549 to 1,560 ms at
  500 ms. Each htmx run sent two stream requests after the Kill, the second window's and the pane's,
  the pane's after hx-sse's wait of 500 ms ±30% (`hx-sse.js:14-18`, `:199-206`): at 0 ms, the second
  window's at 49 ms and the pane's at 529 ms; at 500 ms, the pane's at 415 ms and the second
  window's at 546 ms, the wire showing the second window's page at 519 ms and the pane's stream at
  916 ms. The htmx pane showed the todo at 534 ms at 0 ms and 1,131 ms at 500 ms. A toggle then
  showed through the new stream, in every pane.

### Hand-made requests

From the pane, with `fetch`, at 0 ms and at 500 ms. No request got a 500, and none that was refused
changed the list.

- `<b>&amp;"'` typed showed as typed in the label and the edit field, with no `<b>` element; each
  column's `TestEscaped` finds it escaped.
- Control characters only: 204, nothing added. 10,000 characters: added, cut to 200.
- An unknown id, toggled, renamed or deleted: 404, Datastar's `todos: no such todo`, htmx's the app
  as it stands.
- A save with no title, `{}` or a form without the field: 400, `bad signals: no title` or `bad
  form: no title`. Before, it saved an empty title, which deletes the todo; each column's
  `TestHandMade` has both.
- An id of `-1` or `x`: 400 `bad todo id`. A state of `maybe`, or none for toggle all: 400 `bad
  completed: want true or false`. Malformed signals, and a title that is not a string: 400 `bad
  signals: …`. In htmx, two titles: 400 `bad form: one title at most`; a malformed form: 400.
- **The 501st todo:** 499 added with `fetch`, the 500th typed, then "One more" and Enter. Nothing
  was added, the field kept its text and its focus, and the error line, the same node, said "The
  list is full: 500 todos.", in every pane at 0 ms and 500 ms. Datastar answered 200
  `{"_error":"The list is full: 500 todos."}`, htmx 409 with the copy. After a delete, Enter added
  it, and the field and the error line emptied.

### Console

Datastar itself logged nothing. The browser logged each request that Kill ended, `Failed to load
resource: net::ERR_HTTP2_PROTOCOL_ERROR`, and htmx logged `htmx:error: Failed to fetch` for its own
toggle or add. hx-sse logged `htmx:sse:error: network error` each time its stream ended under it: on
each Kill, and each time the pane reloaded, Reset included; a Datastar stream ending so logs
nothing. Each answer of 400 or more logged `Failed to load resource: the server responded with a
status of …`: the hand-made ones in every column, and htmx's 409 for the 501st todo, which shows
each time a full list refuses an add. Datastar's refusal is a 200 and logs nothing.

### The forms tried

Each was built in ds-sdk for Datastar and in htmx, run through the standard sequence, gzip on and
off, and compared with the build it differs from in that form only; gzip on decides. Figures are all
of the sequence, gzip off / gzip on. The reference, "the first", is the build with none of the
adopted forms below: 25,334 B / 4,367 B in ds-sdk, 14,411 B / 6,008 B in htmx. The first's htmx
answered each action into its own item, `hx-target:inherited="closest li"`, with the counts, the
toggle-all box and the footer out of band, and its two columns applied the route on the server. With
every adopted form the sequence came to 16,861 B / 2,486 B in ds-sdk and 14,705 B / 2,206 B in htmx
(The standard sequence). Each form names its reference. The figures of the forms before the stream
in htmx were measured before the double-click handler looked for the item and before an unknown
hash selected All, which added 59 B to the Datastar page and 68 B to htmx's.

Adopted:

- **htmx: the whole app morphed,** each answer `<section id="main">`, morphed into the page's, and
  the footer morphed out of band, with the box fix and the item being edited kept out of the
  morph, against the first: 23,163 B / 8,343 B, 8,752 B and 2,335 B more. The first failed
  four checks that this passed (Typed text, focus and answers in flight): the route's answer that
  replaced the list after a box was clicked under it, under Active and under Completed; the delete
  of an item whose toggle was in flight; and the toggle-all box's answer, which closed an edit
  opened while it was in flight.
- **Both: the route applied in the browser,** against the server applying it, each with the other
  adopted forms but the busy field. Datastar: 20,505 B / 2,705 B against 25,327 B / 4,339 B,
  4,822 B and 1,634 B less: one stream for the whole sequence instead of three, 8 events instead of
  10, and 131 B sent instead of 242 B. htmx: 18,660 B / 6,844 B against 23,163 B / 8,343 B,
  4,503 B and 1,499 B less: no request for a route, two fewer.
- **Datastar: the field's text a local signal, `_title`,** sent by the add alone, as `{payload:
  {title: $_title}}`, its answer emptying `_title`, against the first: 25,327 B / 4,339 B, 7 B and
  28 B less: the page 30 B longer, each add's answer 1 B longer, and 40 B fewer sent, every action
  but the add sending `{}` where it sent `{"title":""}`.
- **Both: the field `aria-busy` while an add is in flight,** against the first: Datastar
  25,375 B / 4,384 B, 41 B and 17 B more; htmx 14,513 B / 6,045 B, 102 B and 37 B more, all on the
  page.
- **htmx: the class `editing` given back after each answer,** in place of the item being edited
  kept out of the morph, `hx-morph-skip` set by the double-click and taken away by the focusout,
  against the latter, each with the forms above: 18,113 B / 6,712 B against 18,743 B / 6,872 B,
  630 B and 160 B less, the list's handlers being shorter in every answer. Kept out of the morph, an
  item answered during its edit kept its old state once Escape ended the edit: after "Mark all as
  complete", Bread's box stayed clear beside "0 items left" while the server held it completed.
- **Both: the edit handlers on the app's section,** in place of the list, which every patch and
  answer carries, against the build with every form above: Datastar 16,802 B / 2,457 B against
  20,546 B / 2,723 B, 3,744 B and 266 B less; htmx 14,011 B / 4,914 B against 18,113 B / 6,712 B,
  4,102 B and 1,798 B less.
- **htmx: no id on the list,** which nothing uses once the answers go to `#main`, against the build
  with every form above: 13,891 B / 4,890 B against 14,011 B / 4,914 B, 120 B and 24 B less.
- **htmx: the app over a stream,** with hx-sse, each change sent as a message of the app, every
  action carried out answered with no body, against each action answered with the app, both with
  every form above: 14,705 B / 2,206 B against 13,959 B / 4,916 B, 746 B more and 2,710 B less.
  Raw, the stream sends one app more than the answers, the one it opens with, and the page is
  138 B longer; with gzip, the stream's 8 apps came to 814 B where the 7 answers came to 3,561 B.
  It passed every check, the kill and reconnect of its stream included.

Not adopted:

- **htmx: each item answered by its id,** every item, the counts and the footer out of band and the
  list's own target none, so that an answer whose item has gone still lands, against the first:
  14,446 B / 6,024 B, 35 B and 16 B more. It passed the answers in flight under Active and the
  delete of an item whose toggle was in flight, but not the click under Completed: the route's
  answer, sent before the click, came after it and showed an empty list while the server held Bread
  completed. With the route applied in the browser, 11,793 B / 5,183 B, 2,653 B and 841 B less than
  with it on the server, the click under Completed passed, but two others failed: the toggle-all
  box's answer, which replaces the list, closed an edit opened while it was in flight; and a box
  clicked while an edit's save was open showed completed beside "3 items left", where the server
  held two todos active.
- **Datastar: each action answered with its own patch,** no stream: the page loaded the app with
  `@get('…/app')` and again at each `hashchange`, an add answered with an event stream of its
  signals and the app, every other action with the app as `text/html`, against `_title`: 24,368 B /
  8,587 B, 959 B less and 4,248 B more. It passed the app spec's checks at 0 ms and 500 ms, the edit
  and the toggles in flight, the killed toggle, the double Enter and the box focus. Of the answers
  in flight, the delete of an item whose toggle was in flight passed. The box clicked under Active,
  and under Completed, while the route's request was open ended as the server held, but each case
  failed its first assertion, that the route's request was still open when the box was clicked:
  the script looks for the stream's request, which this form does not send, and so could not show
  the overlap, though the page still showed the route before when the box was clicked. With gzip,
  one stream's patches compress against each other, and separate answers do not.
- **htmx: the busy look from htmx's own class,** `.todo-page .htmx-request .new-todo { color:
  #999; }`, which htmx puts on the form while its request is open, in place of the two handlers that
  set `aria-busy`: 14,411 B / 6,008 B, the same as the first, the rule being in `components.css`.
  The field greyed while the add was in flight, but nothing marked it busy for assistive technology,
  which the busy check asks for.
- **htmx: the box fix on `htmx:after:swap`,** which fires on the element that sent the request, or
  on the target when that element has gone (`htmx.js:1317-1321`), against the morph above:
  23,161 B / 8,344 B, 2 B less and 1 B more. It passed the clicked-box check as well.

### Datastar's TodoMVC

[Datastar's TodoMVC](https://data-star.dev/examples/todomvc) keeps a stream open on its section,
`data-init="@get('/examples/todomvc/updates')"`, which sends the whole section after each change;
each control sends an action, answered 204, and the stream brings the change. Each box is
`data-init="el.checked = true"` (or `false`) with `data-on:click__prevent="@post('…/N/toggle')"`.
The columns take that shape and depart from it by name:

- **Routes in the URL's hash.** The example keeps its filter on the server, set by
  `@put('/examples/todomvc/mode/0')` (1, 2), and the URL does not change. The app spec routes by the
  hash, `#/`, `#/active` and `#/completed`, kept on reload and undone by Back, so the columns read
  the hash in the browser and apply it there.
- **The edit in the browser.** The example opens an edit with `@get('/examples/todomvc/N')`, which
  the stream answers with the item's edit field, and a blur cancels it. The app spec puts an edit
  field in every item and saves on blur, an empty title deleting the todo; the columns open the
  field in the browser and save on its blur.
- **The add.** The example binds the signal `input`, which every action then sends, adds with
  `@patch('/examples/todomvc/-1')` and empties the field as the add is sent. The columns bind the
  local `_title`, sent by the add alone in its `payload`, add with `@post('…/todos')`, and leave the
  emptying to the answer, so that a refused add keeps its text.
- **The state a box asks for.** The example toggles, `/N/toggle`, and names toggle all and clear
  completed by the id `-1`. The columns send the state the click asks for, `?completed=true` or
  `false`, and give toggle all and clear completed their own paths.
- **The `checked` attribute.** The columns write `checked` on each box in place of the example's
  `data-init`, with the same prevented click: the morph sets `.checked` when the attribute appears
  or goes.
- **The look.** The example has its own style and icons and counts "items pending"; the columns use
  todomvc-app-css and the app spec's "items left".

### Line counts

From the source panel. Every column also uses `internal/domain/todos`, which the panel names
without counting.

- **ds-sdk:** 261 lines (`ds/signals.go` 13, `ds/views.templ` 81, `dssdk/handlers.go` 167), nothing
  shared in the repository.
- **ds-raw:** 270 lines (`ds/signals.go` 13, `ds/views.templ` 81, `dsraw/handlers.go` 176) + 146
  shared (`internal/dsraw` 85, `internal/sse` 61).
- **htmx:** 306 lines (`hx/handlers.go` 196, `hx/views.templ` 110) + 61 shared (`internal/sse`).

### The SDK against the standard library

- The ds-raw handler is 9 lines longer than ds-sdk's: it renders the app to a string before sending
  it, and answers 500 when a stream cannot start.
- The SDK ends each event with one more blank line, 1 B an event: 8 B over the sequence.
  `TestSDKAndRawEmitSameEvents` runs, in both columns, the page, then with a stream open an add, an
  add of spaces, a todo completed and made active, all completed and made active, a rename, a
  rename to nothing, a delete and the same delete again and "Clear completed", then a full list's
  refusal and the hand-made requests. It finds the same page, the same events and the same answers,
  but for the JSON decoder's own words after `bad signals: `.

### What was awkward

- **htmx drops an answer whose target has gone.** The first htmx form answered each control into
  its item, `closest li`, which htmx finds when the request starts. When the item was replaced
  before the answer came, by a route's answer or by an earlier toggle's, htmx dropped the answer
  (`htmx.js:613`, `if (ctx.target?.isConnected === false) return;`), and the page no longer matched
  the server. Morphing the whole app into `#main`, which the morph keeps, never loses its target.
- **A morph and a box once clicked**, in htmx: its morph copies the `checked` attribute only, and
  a box whose click was prevented no longer follows the attribute, so the column sets every box
  after each message. Datastar's morph sets `.checked` itself.
- **An edit through a morph,** in both: the morph takes away the class `editing`, which the server
  never sends. Datastar's `data-class` puts it back as the class changes; htmx's column puts it back
  after each message, in the same task as the morph.
- **Routes the server never sees.** A hash never reaches the server, so each column applies the
  route with a line of script, and keeps its link selected through every message with
  `data-ignore-morph` or `hx-morph-skip`, and falls back to All for a hash it does not route.
- **htmx: Enter that ends an edit submits the add form,** as the handler moves focus to the
  new-todo field before the key's default action; the handler prevents it.
- **htmx's `hx-sync` default** is `queue first` in the code, where the reference calls it `drop`,
  so a second Enter during an add added the todo twice until the form set `drop`.
- **Datastar sends every signal that is not local with every action.** The columns keep every
  signal local and send the add's title by `payload`, as an edit's save does.
- **htmx's refusals show in the console** as failed resources, being 409s; Datastar's are 200.
- **htmx's stream needs an extension and a workaround:** hx-sse, a second script, and a trigger
  that asks again when a first connection fails, which hx-sse does not retry. Datastar's `@get`
  retries every drop by its options alone.
- **htmx's double-click handler on the section reaches the toggle-all label,** which belongs to no
  item, so the handler looks for the item first, as Datastar's does.
