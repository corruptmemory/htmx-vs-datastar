A made-up job of 20 steps, each taking a fraction of a second on a seeded runner on the server,
which the page starts, follows to the end, cancels, or sets to fail at a chosen step. The server
holds one job per session, so a reload, a second tab or a dropped connection finds the job where
it is. Starting a job answers with the panel of the running job, and that panel holds the element
that opens the job's event stream; each message replaces the panel, until the job ends and the
last panel, which has no such element, closes it. Datastar opens the stream with
`data-init="@get(…)"` and morphs each `datastar-patch-elements` event into the panel; htmx opens it
with `hx-sse:connect` and morphs each message into the panel (`hx-swap="outerMorph"`), or, in its
poll mode, asks for the panel every second while the job runs. Kill streams drops the streams
mid-job, which shows how each library resumes one.

## Configuration

**Start, then watch.** `POST /start` starts the job and answers at once with the running panel;
`GET /watch` is the only stream. It sends the current panel, then a panel for every change, and
ends once the job has finished. The stream belongs to a GET because a library resumes a dropped
stream by sending the same request again. Sent again, a POST that starts work would start a second
job, or find the first one running and say so, and the progress would stop. A GET only watches, so
it can be sent any number of times, by a retry, a reload or a second tab. Datastar's own
[progress bar](https://data-star.dev/examples/progress_bar) example has the same shape: its
progress element opens a GET stream with `data-init`, and its finished panel holds no stream.

The element that opens the stream has an id, `job-progress`, in both libraries, so each morph
matches it to itself on every patch of the panel and leaves its attributes as they are. An
unchanged element is not opened again: Datastar runs a `data-*` attribute again only when the
morph changes it, and htmx sets an element up again only when one of its `hx-*` attributes changes.
In the lab, each running pane kept the same element and made one `/watch` request per job.

The Datastar panel opens its stream with a plain `@get('…/watch')`, keeping `openWhenHidden` at its
default, `false` for `@get`. A hidden page closes the stream, and the page reopens it as soon as it
is shown, without spending a retry. The progress bar example sets `openWhenHidden: true` because
there the GET itself drives the progress: the server sends the bar while the request runs, so the
stream must stay open for the progress to go on. Here the server owns the job, which runs whether
anyone watches or not, and `/watch` opens with the current panel, so a page that was hidden loses
nothing. In the lab:

- A pane hidden at step 3 for 2 s reopened its stream 2 ms after it was shown, and was at the
  current step, 8, within 100 ms.
- A pane hidden until the job had finished reopened its stream on show and received the finished
  panel, and the stream ended.

htmx closes and reopens the same way by default.

Datastar's other fetch options keep their defaults as well (Datastar 1.0.5,
`library/src/plugins/actions/fetch.ts`), unlike the live dashboard's retry options:

- `retry: 'auto'` retries a dropped stream but not one the server ends cleanly. That is the right
  answer here, because `/watch` ends cleanly exactly when the job has ended. `'always'` would
  request the finished job's panel again every time the stream ends, until the retries ran out
  with an error.
- `retryMaxCount: 10` counts retries per `@get` call. Each running panel's element makes a new
  call, so every job starts with 10 retries, ample for a job of a few seconds. The dashboard's
  single stream lasts as long as the page, so its count and its doubling wait run on through the
  page's life.
- `requestCancellation: 'auto'` cancels an earlier request with the same method and URL. It does
  not cancel a request when its element leaves the page; only `'cleanup'` does. The finished panel
  removes the element, but the server has already ended the stream, so nothing needs cancelling.

In the lab, Kill streams mid-job was followed by a new `/watch` 1004 ms later in both Datastar
panes, starting from the current step, and the job ran to the end.

The htmx stream needs no settings. `hx-sse:connect` reconnects after a dropped stream with a delay
of 500 ms ±30%; in the lab Kill streams was followed by a new `/watch` 638 ms later. It would also
reconnect after a clean end, but the finished panel removes the element first, and htmx closes a
connection when its element leaves the page (`hx-sse.js` keeps reading only while the element is
connected, and closes the stream when htmx cleans the element up). By default
(`sse.pauseOnBackground`) a hidden page closes the stream and reopens it when shown; in the lab it
reopened 387 ms after the pane was shown, and its first message brought the pane to the current
step.

The htmx poll mode puts `hx-get`, `hx-trigger="every 1s"` and `hx-swap="outerMorph"` on the root of
a running panel. The finished panel's root has none of them, and when a morph removes an `hx-*`
attribute htmx sets the element up again, which clears its interval, so the polling stops with the
job. The htmx docs also describe load polling, an element that replaces itself and polls again on
each `load` with a delay, for a poll that has an end point; both stop when the server stops sending
the attribute.

htmx 4 streams any response whose type is `text/event-stream`, a POST's included, so `/start`
could stream the job itself. `sse.reconnect` is off for such a request by default, and when it is
on, a reconnect sends the same request again: here, a POST that starts a job. The docs describe no
streamed response that resumes another way, so htmx uses the same start-then-watch shape.

## Findings
