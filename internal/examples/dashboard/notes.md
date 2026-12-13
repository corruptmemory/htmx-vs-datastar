Six cards of made-up metrics, one with a sparkline, each updated at its own rate by a seeded
feed on the server. Each page opens one event stream when it loads, and the server sends a card
whenever that card changes. Datastar opens it with `data-init="@get(…)"` and morphs each
`datastar-patch-elements` event into the card with the same id; htmx opens it with
`hx-sse:connect` and morphs each message's `<hx-partial>` into the card it targets
(`hx-swap="outerMorph"`). Kill streams drops every stream at once, as a lost connection would,
which shows how each library notices and reconnects, and what the cards show until it does.

## Findings
