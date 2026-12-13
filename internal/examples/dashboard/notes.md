Six cards of made-up metrics, one with a sparkline, each updated at its own rate by a seeded
feed on the server. Each page opens one event stream when it loads, and the server sends a card
whenever that card changes. Datastar opens it with `data-init="@get(…)"` and morphs each
`datastar-patch-elements` event into the card with the same id; htmx opens it with
`hx-sse:connect` and morphs each message's `<hx-partial>` into the card it targets
(`hx-swap="outerMorph"`). Kill streams drops every stream at once, as a lost connection would,
which shows how each library notices and reconnects, and what the cards show until it does.

## Configuration

Each stream begins with one event holding every card's current state, sent right after the server
subscribes to the feed, so that a page which has just reconnected shows current values at once
instead of stale ones until each card's next update (up to 3 s for the slowest).

The Datastar page opens its stream with
`@get('…/stream', {retry: 'always', retryMaxCount: Infinity, retryMaxWait: 5000})`. Datastar's own
live-update example, [DBmon](https://data-star.dev/examples/dbmon), passes no options and relies
on the defaults; these are what a developer adds once the defaults show their behaviour on a page
that stays open. Each replaces a default that fails this pattern (Datastar 1.0.5,
`library/src/plugins/actions/fetch.ts`; timings measured in the lab with Kill streams):

- `retryMaxCount: Infinity` (default 10). The retry count belongs to the `@get` call, which here
  lasts as long as the page, and a successful reconnect never resets it. With the default, the
  11th drop in the page's life ends the stream for good: Datastar dispatches `retries-failed`,
  throws an uncaught `FetchFailed` into the console, and the cards stop updating with nothing on
  the page to say so.
- `retryMaxWait: 5000` (default 30000). The wait doubles from `retryInterval` (1 s) with every
  retry and returns to 1 s only after a stream that ends cleanly, never after a reconnect that
  follows a drop. With the default, successive drops waited 1, 2, 4, 8, 16 s, then 30 s for every
  drop after that, though the server was back at once. Capped, the waits are 1, 2, 4, then 5 s,
  and attempts are still spaced out during a real outage.
- `retry: 'always'` (default `'auto'`, which retries network errors only). Under `'auto'` a
  stream that the server ends cleanly, as a restart or a proxy's time limit may, is not reopened:
  the cards keep their last values and stop. `'always'` reopens it after `retryInterval`. It also
  retries a 4xx or 5xx answer, such as a failed stream setup; with no retry limit, a page whose
  stream is gone for good keeps asking every 5 s.

`openWhenHidden` keeps its default, `false` for `@get`: a hidden page closes its stream and
reopens it as soon as it is shown, without spending a retry. Every patch carries a whole card, so
nothing is lost while hidden, and on show each card is current again by its next update, within
about 3 s. The reference calls `openWhenHidden: true` "useful for dashboards" at a cost in battery
and connections, and Datastar's [progress bar](https://data-star.dev/examples/progress_bar)
example sets it so that a running job's progress keeps arriving; this dashboard needs nothing from
the stream while no one is looking. htmx closes and reopens the same way by default
(`sse.pauseOnBackground`).

The htmx page needs no settings for this pattern. `hx-sse:connect` reconnects without limit,
after a clean end as well as a drop, waiting 500 ms ±30% and doubling only across failed attempts,
so every drop reconnected in about half a second. Its 60 s cap (`sse.reconnectMaxDelay`) is
reached only after about a minute of failed attempts, an outage this example does not stage.

## Findings
