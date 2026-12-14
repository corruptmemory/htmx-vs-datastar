TodoMVC, as its [app spec](https://github.com/tastejs/todomvc/blob/master/app-spec.md) (MIT) describes
it, in full, with one departure: the todos live on the server, a list for each lab session and
column, not in the browser's `localStorage`. As the app spec asks, an edit in progress is not kept
across a reload. The page is the app spec's structure, with the class names that the TodoMVC style
sheet, [todomvc-app-css](https://github.com/tastejs/todomvc-app-css) 2.4.3 (CC-BY-4.0), expects; the
sheet is vendored unchanged and linked from this example's pages alone, since it styles `body`. The
example's one addition, its error line, is styled in `components.css` under the example's page,
`.todo-page`.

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

- The server applies the route. A hash never reaches the server with a page's request, so the page
  is rendered under `#/`; under another route, the first answer after it loads shows that route's
  todos and selects its link. Datastar sends the route to its stream as the signal `filter`; htmx
  sends the page's URL, hash included, in its `HX-Current-URL` header, from which the server reads
  the route.
- A box sends the state it asks for, `?completed=true` or `false`, never "toggle", so a request sent
  twice leaves the same state. Its click is prevented, so it shows only what the server last sent,
  and a click changes it once the answer that has the change arrives. The toggle-all box does the
  same for every todo, at `/todos/all/completed`.
- An edit saves from its field's blur alone. Enter moves focus to the new-todo field, which ends
  the edit by that blur; Escape puts the title back first, so the blur finds nothing changed and
  sends nothing. One edit therefore sends at most one save. A double-click and a key in an edit
  field are handled by one handler each on the list, as events bubble up to it.
- Requests the page never sends: an id that is not a whole number of 0 or more gives 400 `bad todo
  id`, a `completed` other than `true` or `false` gives 400, an id the list does not hold gives 404,
  and anything asked of a closed store 503.
- An add to a full list: Datastar answers 200 with the error line as a signal, since it patches
  nothing from any other status; htmx answers 409 with the copy.
- While an add is in flight, a second Enter sends nothing. The field empties only when the answer
  arrives, so that a refused add keeps its text; until then a second Enter would send the same
  title again.

**Datastar.** The columns follow Datastar's [TodoMVC](https://data-star.dev/examples/todomvc)
example: a section that keeps a stream open, a stream that sends the whole app after each change,
an `@post` or `@delete` for each control, and a box whose click is prevented. That example keeps its
filter on the server, chosen by buttons, and its blur cancels an edit; these columns follow the app
spec instead, with the hash routes and a blur that saves. Its add field is emptied as the add is
sent; here the answer empties it, so a refused add keeps the text. The stream's options are the
[actions](https://data-star.dev/reference/actions#options) reference's; the one handler on the list
for each event is [event bubbling](https://data-star.dev/examples/event_bubbling)'s.

- The stream: `data-effect="@get('…/stream', {payload: {filter: $_filter}, retry: 'always',
  retryMaxCount: Infinity, retryMaxWait: 5000})"` on the app's section. The retry options replace
  `retry: 'auto'`, which does not reopen a stream the server ends cleanly, `retryMaxCount: 10`,
  which ends the stream for good at its eleventh drop, and `retryMaxWait: 30000`, as the live
  dashboard's and the shared live list's streams do. `payload` replaces the signals the request
  would carry with the route alone. `data-effect` in place of `data-init` runs the `@get` again
  whenever `_filter` changes; the URL is the same, so `requestCancellation: 'auto'`, kept, aborts
  the stream under the old route (`fetch.ts:58-63`). `openWhenHidden` keeps its default, `false`
  for `@get`.
- `data-signals="{_editing: '', _error: '', _filter: location.hash}"` on the section, with
  `data-on:hashchange__window="$_filter = location.hash"`. The new-todo field is `data-bind:title`,
  which creates the `title` signal, `data-indicator:_adding` and `data-on:keydown="evt.key ==
  'Enter' && !$_adding && @post('…/todos')"`; the error line is `data-text="$_error"`.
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
- An add carried out answers 200 `application/json`, `{"_error":"","title":""}`, which Datastar
  patches into the signals. Every other action carried out, and an add of an empty title, answers
  204 with no body, as the TodoMVC example's actions do: the stream brings the change. A full list
  answers 200 `{"_error":"The list is full: 500 todos."}` alone. Datastar patches nothing from an
  answer that is not 200 (`fetch.ts:594-607`). datastar-go v1.2.2 writes event streams only, so
  ds-sdk writes these answers with `encoding/json`, as ds-raw does.
- Actions keep their defaults, `retry: 'auto'` and `requestCancellation: 'auto'`; two boxes' URLs
  differ, so a second box clicked while the first is open does not abort the first.

**htmx.** htmx has no TodoMVC example. The column follows four.htmx.org's record patterns, [delete
in place](https://four.htmx.org/patterns/delete-in-place/) and [edit in
place](https://four.htmx.org/patterns/edit-in-place/): an inherited target, the record, which the
answer replaces, `outerHTML`. The counter and the rest go out of band
([hx-swap-oob](https://four.htmx.org/reference/attributes/hx-swap-oob/)). The add form is the
[reset on submit](https://four.htmx.org/patterns/reset-on-submit/) pattern, kept for an add
carried out, with [hx-status](https://four.htmx.org/reference/attributes/hx-status/) for a refusal.

- The app's section: `hx-get="…/todos" hx-trigger="load[location.hash.length > 2], hashchange
  from:window"`, which asks for the list under the route when the page loads under a route other
  than `#/` and whenever the route changes, and `hx-target:inherited="#todo-list"
  hx-swap:inherited="innerHTML swapEmpty:true"`, which the toggle-all box and "Clear completed"
  inherit. htmx sends `HX-Current-URL` on every request
  ([HX-Current-URL](https://four.htmx.org/reference/headers/HX-Current-URL/)).
- `swapEmpty:true` replaces the default of skipping the main swap of an answer that is empty once
  its out-of-band parts are taken out
  ([allowEmptySwapAfterOOB](https://four.htmx.org/reference/config/htmx-config-allowEmptySwapAfterOOB/),
  `false`). Without it, a route or an action whose answer shows no item would leave the items on
  the page, and an item that leaves its route or is deleted would stay.
- The list: `hx-target:inherited="closest li" hx-swap:inherited="outerHTML swapEmpty:true"`, so each
  item's box, destroy button and edit field answer into their item, which the answer replaces or,
  with no item, removes.
- A box is `id="toggle-3" hx-post="…/todos/3/completed?completed=true" hx-trigger="click prevent"`
  ([hx-trigger](https://four.htmx.org/reference/attributes/hx-trigger/), `prevent`). The answer
  replaces the item, so the box is new and follows its `checked` attribute; its id is how htmx gives
  focus back to it after the swap. htmx's morph copies the `checked` attribute only, and a box once
  clicked no longer follows the attribute (the shared live list's notes, Checked state), so boxes
  are replaced, never morphed: the item, and the toggle-all box out of band, `hx-swap-oob="true"`.
- The footer goes out of band as `hx-swap-oob="outerMorph"`, which keeps its links and its button,
  so focus on them stays through an answer. The main section goes out of band whole, replaced, when
  it shows or hides: with an add of the first todo, and with an action that leaves the list empty.
- An edit field is `name="title" hx-post="…/todos/3/title" hx-trigger="blur[this.value !=
  this.defaultValue]"`; the list's `hx-on:dblclick`, `hx-on:keydown` and `hx-on:focusout` open and
  close it. The keydown handler calls `event.preventDefault()` for Enter and Escape: it moves focus
  to the new-todo field, and the browser sends the rest of the key there, where Enter would submit
  the add form, adding whatever the field holds. The Datastar columns' new-todo field is no form
  and acts on `keydown` alone, so they need no such line.
- The form: `hx-post="…/todos" hx-sync="drop" hx-swap="beforeend"
  hx-status:409="target:#todo-error swap:innerHTML" hx-on::after:request="ctx.response.status ==
  200 && this.reset()"`. An add carried out answers 200 with its item and `<p id="todo-error"
  hx-swap-oob="innerHTML"></p>`, which empties the error line and keeps its node; an add of an
  empty title answers 204, which htmx does not swap.
- `hx-sync="drop"` ([hx-sync](https://four.htmx.org/reference/attributes/hx-sync/)) drops a submit
  while the form's add is in flight. It replaces the default with no `hx-sync`, `queue first`
  (`htmx.js:690`); the hx-sync reference calls `drop` the default, but the code queues. htmx
  collects the form when the submit fires (`htmx.js:490`). Under `queue first`, at 500 ms latency,
  a second Enter 150 ms after the first queued a second add of the same title, sent once the first
  was answered: the server added it, and its item went to the list the first answer had just
  replaced out of band, so the page showed one todo while the server held two.
