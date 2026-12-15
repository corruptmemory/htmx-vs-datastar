// compare.js runs a comparison page. It opens the lab stream of the page's
// example and fills each column's panels from it: the wire entries, newest
// first, with running totals of requests and bytes (an open stream's bytes
// so far included), and the server state. Every entry counts in the totals
// as it arrives. Rows are built once an animation frame, for at most the
// newest maxRows entries of each column, and not while a column's pane is
// hidden; a pane shown again shows its newest.
// It shows the client state each pane posts (see pane.js), posts the
// latency and gzip prefs, resets the example and reloads its panes, kills
// its open streams, and switches the source panels' tabs.
// In an example that times keystrokes, it keeps the timings each pane posts
// (see pane.js) since the last Reset, and shows them in the column's timing
// line, #timing-<column>: "keystroke → drawn: last 236 ms · median 241 ms of
// 14 · 0 without a sample", the last sample, the median of the samples, their
// number and the number of keystrokes that gave none. Reset empties them and
// puts back the line's first text, and ignores the timings a pane posts
// until its iframe has loaded the pane's new page.
// In an example that counts frames, the same line sets the frames each pane
// posts it has shown (see pane.js) against the updates sent to it, the
// events of its update stream (GET <pane prefix>/updates) received live:
// "frames shown 598 · updates sent 600 · dropped 2", dropped being sent
// minus shown, never below zero. An update counts on receipt, whether or not
// its wire row is ever built; replayed entries never count. Text or nodes
// that change for other reasons than an update count as frames too, so at
// low rates frames shown can pass updates sent, and while updates flow
// dropped includes those still in flight. The line is rewritten at most once
// an animation frame. It adds "· hidden for part of the run, not comparable"
// once the pane or this page has been hidden, and "· lab stream reopened,
// not comparable" once the lab stream has reopened, until the next Reset.
// Reset and each load of the pane's page empty the counts and put back the
// line's first text. The pane counts frames from that same load on, so both
// counts start together; from Reset until the pane's iframe loads, the
// frames it posts are ignored.
"use strict";

(() => {
  const slug = document.body.dataset.slug;
  const columns = Array.from(document.querySelectorAll(".pane"), (pane) => pane.dataset.column);
  const maxRows = 200; // wire rows kept per column
  // floorChars is the fewest characters of a wire row's path, or of an
  // event's data, that the row's first line keeps, the ellipsis included; a
  // shorter one keeps its own length. Parts that then do not fit wrap onto a
  // second line.
  const floorChars = 8;
  const excerptChars = 120; // the most of an event's data its row's summary shows
  const totals = {}; // per column: {requests, wire, raw, open}
  const status = document.getElementById("lab-status");

  // el returns a new element of type tag with class name cls and text.
  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) {
      e.className = cls;
    }
    if (text !== undefined) {
      e.textContent = text;
    }
    return e;
  }

  // size formats n bytes.
  function size(n) {
    if (n < 1024) {
      return n + " B";
    }
    if (n < 1024 * 1024) {
      return (n / 1024).toFixed(1) + " KB";
    }
    return (n / (1024 * 1024)).toFixed(1) + " MB";
  }

  // sizes formats the bytes sent and, when they differ, the bytes before
  // compression.
  function sizes(wire, raw) {
    return wire === raw ? size(raw) : `${size(wire)} (${size(raw)} raw)`;
  }

  function say(text) {
    status.textContent = text;
  }

  // --- Totals: requests are exchange entries. Bytes are those of finished
  // responses, wire and raw, plus those an open stream has sent so far.
  // Every entry of a request carries the request's running byte counts, so
  // an open stream's bytes are its newest entry's, replacing the ones
  // before; its end entry moves them to the finished total. A stream's
  // bytes count only when its exchange was counted, so a stream that ends
  // just after the panel was cleared counts in neither.

  function isStream(entry) {
    return (entry.respType || "").startsWith("text/event-stream");
  }

  function showTotals(col) {
    const t = totals[col];
    let wire = t.wire;
    let raw = t.raw;
    for (const sent of t.open.values()) {
      wire += sent.wire;
      raw += sent.raw;
    }
    document.getElementById("totals-" + col).textContent = `${t.requests} req · ${sizes(wire, raw)}`;
  }

  function count(entry) {
    const t = totals[entry.pane.column];
    const sent = { wire: entry.wireBytes, raw: entry.rawBytes };
    if (entry.kind === "exchange") {
      t.requests++;
    }
    if (entry.kind === "exchange" && isStream(entry)) {
      t.open.set(entry.req, sent);
    } else if (entry.kind === "event" && t.open.has(entry.req)) {
      t.open.set(entry.req, sent);
    } else if (entry.kind === "exchange" || (entry.kind === "end" && t.open.delete(entry.req))) {
      t.wire += sent.wire;
      t.raw += sent.raw;
    }
    showTotals(entry.pane.column);
  }

  // --- Wire rows.

  // target returns the entry's path, relative to its pane, and query.
  function target(entry) {
    const prefix = `/x/${entry.pane.example}/${entry.pane.column}`;
    let path = entry.path.startsWith(prefix) ? entry.path.slice(prefix.length) || "/" : entry.path;
    if (entry.query) {
      path += "?" + entry.query;
    }
    return path;
  }

  // cut formats text that the inspector cut from total bytes.
  function cut(text, total) {
    return `${text}\n… truncated; ${size(total)} in all`;
  }

  // body formats a recorded body for display.
  function body(b) {
    if (!b || b.size === 0) {
      return "(empty)";
    }
    return b.truncated ? cut(b.text, b.size) : b.text;
  }

  // eventData formats an event's recorded data for display, as body does a
  // body; size is set only on data the inspector cut.
  function eventData(ev) {
    if (!ev.data) {
      return "(empty)";
    }
    return ev.size ? cut(ev.data, ev.size) : ev.data;
  }

  // excerpt returns the start of text, at most excerptChars characters, and
  // never half a surrogate pair.
  function excerpt(text) {
    if (text.length <= excerptChars) {
      return text;
    }
    return text.slice(0, excerptChars).replace(/[\uD800-\uDBFF]$/, "") + "…";
  }

  // floor gives part, a row's path or data, its least width: floorChars, or
  // its own length when shorter.
  function floor(part) {
    part.style.minWidth = Math.min(part.textContent.length, floorChars) + "ch";
    return part;
  }

  // section appends a labelled block of text to parent.
  function section(parent, label, text) {
    parent.append(el("div", "label", label), el("pre", "", text));
  }

  function statusClass(code) {
    if (code === 0) {
      return "status none";
    }
    return code >= 400 ? "status bad" : "status ok";
  }

  function exchangeRow(entry) {
    const details = el("details");
    const summary = el("summary");
    const type = (entry.respType || "").split(";")[0];
    const bytes = isStream(entry) ? "stream" : sizes(entry.wireBytes, entry.rawBytes);
    summary.append(
      el("span", "req", "#" + entry.req),
      el("span", "method", entry.method),
      floor(el("span", "path", target(entry))),
      el("span", "meta", entry.proto),
      el("span", statusClass(entry.status), entry.status || "–"),
      ...(type ? [el("span", "meta", type + " ·")] : []),
      el("span", "meta", bytes + " · " + entry.elapsedMs + " ms"),
    );
    summary.title = entry.path + (entry.query ? "?" + entry.query : "");
    details.append(summary);
    const headers = Object.entries(entry.headers || {}).map(([k, v]) => `${k}: ${v}`).join("\n");
    section(details, "request headers", headers || "(none recorded)");
    section(details, "request body", body(entry.reqBody));
    const response = [`status ${entry.status}`, `type ${entry.respType || "–"}`];
    if (entry.respEncoding) {
      response.push(`encoding ${entry.respEncoding}`);
    }
    section(details, "response", response.join("\n"));
    if (!isStream(entry)) {
      section(details, "response body", body(entry.respBody));
    }
    return details;
  }

  function eventRow(entry) {
    const ev = entry.event || {};
    const details = el("details");
    const summary = el("summary");
    summary.append(
      el("span", "req", "#" + entry.req),
      el("span", "event-name", ev.name || "message"),
      floor(el("span", "data", excerpt(ev.data || ""))),
      el("span", "meta", entry.elapsedMs + " ms"),
    );
    details.append(summary);
    const fields = [];
    if (ev.id) {
      fields.push("id " + ev.id);
    }
    if (ev.retry) {
      fields.push(`retry ${ev.retry / 1e6} ms`); // retry is in nanoseconds
    }
    if (fields.length > 0) {
      section(details, "fields", fields.join("\n"));
    }
    section(details, "data", eventData(ev));
    return details;
  }

  function endRow(entry) {
    const line = el("div", "line");
    line.append(
      el("span", "req", "#" + entry.req),
      el("span", "event-name", "end of stream"),
      el("span", "meta", `${sizes(entry.wireBytes, entry.rawBytes)} · ${entry.elapsedMs} ms`),
    );
    return line;
  }

  const rows = { exchange: exchangeRow, event: eventRow, end: endRow };

  // --- Receipt and the row queue. Each column's entries wait in its queue,
  // oldest first, until an animation frame builds their rows. A queue keeps
  // only the newest maxRows, the most a list shows: a page in a background
  // tab, which gets no frames, holds no more, and a hidden pane shows its
  // newest when it is shown again.

  const queues = {}; // per column: entries whose rows are not built yet
  let frame = 0; // the animation frame requested, or 0

  // hideToggles holds each column's hide toggle, which hides its pane.
  const hideToggles = Object.fromEntries(
    columns.map((col) => [col, document.querySelector(`#pane-${col} .hide-toggle`)]),
  );

  // receive takes each wire entry as it arrives: it counts in its column's
  // totals, and as an update sent when it is one, at once, whether or not
  // its row is ever built, and waits in the column's queue for its row.
  function receive(entry) {
    countUpdate(entry);
    const col = entry.pane.column;
    if (!Object.hasOwn(queues, col) || !rows[entry.kind]) {
      return;
    }
    count(entry);
    const queue = queues[col];
    queue.push(entry);
    if (queue.length > maxRows) {
      queue.shift();
    }
    if (frame === 0) {
      frame = requestAnimationFrame(buildAll);
    }
  }

  // buildAll builds the queued rows of every column whose pane is shown.
  function buildAll() {
    frame = 0;
    for (const col of columns) {
      if (!hideToggles[col].checked) {
        build(col);
      }
    }
  }

  // build turns column col's queued entries into rows at the top of its
  // list, newest first, and keeps the list to maxRows rows.
  function build(col) {
    const queue = queues[col];
    if (queue.length === 0) {
      return;
    }
    const built = document.createDocumentFragment();
    for (let i = queue.length - 1; i >= 0; i--) {
      const item = el("li", queue[i].kind);
      item.append(rows[queue[i].kind](queue[i]));
      built.append(item);
    }
    queues[col] = [];
    const list = document.getElementById("wire-" + col);
    list.prepend(built);
    while (list.childElementCount > maxRows) {
      list.lastElementChild.remove();
    }
  }

  for (const col of columns) {
    hideToggles[col].addEventListener("change", (e) => {
      if (!e.target.checked) {
        build(col);
      }
    });
  }

  // clearWire empties every column's wire panel, its queue and its totals.
  function clearWire() {
    for (const col of columns) {
      document.getElementById("wire-" + col).replaceChildren();
      queues[col] = [];
      totals[col] = { requests: 0, wire: 0, raw: 0, open: new Map() };
      showTotals(col);
    }
  }

  // --- The lab stream. It starts every connection, the first and each
  // reconnection, with each column's state and the session's kept wire
  // entries, then a replayed event, so the panels it fills start over on
  // each open. Wire entries after the replayed event are live.

  let replaying = true; // whether the stream's wire entries are replayed ones
  let opened = false; // whether the stream has opened before
  const stream = new EventSource("/lab/stream/" + encodeURIComponent(slug));
  stream.addEventListener("open", () => {
    clearWire();
    for (const col of columns) {
      document.getElementById("server-" + col).textContent = "";
    }
    say("");
    replaying = true;
    if (opened) {
      noteReopened();
    }
    opened = true;
  });
  // The replayed event's data is the Seq of the last entry replayed, or 0.
  stream.addEventListener("replayed", (e) => {
    replaying = false;
    updatesSeq = Math.max(updatesSeq, Number(e.data));
  });
  stream.addEventListener("error", () =>
    say(
      stream.readyState === EventSource.CLOSED
        ? "lab stream closed; reload the page to reopen it"
        : "lab stream lost; reconnecting",
    ),
  );
  stream.addEventListener("wire", (e) => receive(JSON.parse(e.data)));
  stream.addEventListener("state", (e) => {
    const msg = JSON.parse(e.data);
    const pre = document.getElementById("server-" + msg.column);
    if (pre) {
      pre.textContent = JSON.stringify(msg.server, null, 2);
    }
  });

  // --- Client state, posted by each pane's pane.js.

  // describeClient formats a pane's client state (see pane.js): its URL,
  // its signals in a Datastar pane, its controls' values, its disabled
  // controls, and in an htmx pane the elements whose request is in flight.
  function describeClient(state) {
    const lines = ["url " + state.url];
    if (state.signals !== undefined) {
      lines.push("signals " + JSON.stringify(state.signals, null, 2));
    }
    for (const [name, value] of state.controls) {
      lines.push(`${name} = ${value}`);
    }
    if (state.controls.length === 0) {
      lines.push("no control values");
    }
    for (const d of state.disabled) {
      lines.push("disabled " + d);
    }
    for (const d of state.requesting || []) {
      lines.push("requesting " + d);
    }
    return lines.join("\n");
  }

  // showClientState shows a pane's client state in its column's panel.
  function showClientState(msg) {
    document.getElementById("client-" + msg.column).textContent = describeClient(msg.state);
  }

  // --- Keystroke timings, posted by each pane's pane.js when its iframe
  // carries data-timing.

  const timings = {}; // per column: {samples, misses}
  const timingText = {}; // per column: its timing line's first text

  // reloading holds the columns whose iframe is loading a new page after
  // Reset. The old page stays live until the new one arrives, which takes at
  // least the lab's latency, and its timings or frames would land in the
  // emptied line; so a reloading column's are ignored until the iframe's
  // load.
  const reloading = new Set();

  // median returns the median of the numbers xs, which is not empty.
  function median(xs) {
    const s = xs.toSorted((a, b) => a - b);
    const mid = s.length >> 1;
    return s.length % 2 === 1 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
  }

  function showTiming(col) {
    const { samples, misses } = timings[col];
    const line = document.getElementById("timing-" + col);
    const without = `${misses} without a sample`;
    if (samples.length > 0) {
      const ms = (x) => Math.round(x) + " ms";
      line.textContent =
        `keystroke → drawn: last ${ms(samples.at(-1))} · median ${ms(median(samples))} of ${samples.length} · ${without}`;
    } else if (misses > 0) {
      line.textContent = `keystroke → drawn: no sample · ${without}`;
    } else {
      line.textContent = timingText[col];
    }
  }

  // addTiming keeps a pane's timing: a sample of ms milliseconds, or a
  // keystroke that gave none when ms is null. A message whose ms is neither
  // is a fault in pane.js, and is reported.
  function addTiming(msg) {
    if (msg.ms !== null && !Number.isFinite(msg.ms)) {
      console.error("compare.js: a timing message whose ms is neither null nor a finite number:", msg);
      return;
    }
    const t = timings[msg.column];
    if (!t || reloading.has(msg.column)) {
      return; // the example times nothing, or the timing is the old page's
    }
    if (msg.ms === null) {
      t.misses++;
    } else {
      t.samples.push(msg.ms);
    }
    showTiming(msg.column);
  }

  // clearTimings empties every column's timings.
  function clearTimings() {
    for (const col in timings) {
      timings[col] = { samples: [], misses: 0 };
      showTiming(col);
    }
  }

  // paneIframe returns the iframe of column col's pane.
  function paneIframe(col) {
    return document.querySelector(`#pane-${col} iframe`);
  }

  // countsFrames reports whether column col's pane counts frames.
  function countsFrames(col) {
    return paneIframe(col).dataset.timing === "frames";
  }

  for (const col of columns) {
    const line = document.getElementById("timing-" + col);
    if (line) {
      timingText[col] = line.textContent;
      if (!countsFrames(col)) {
        timings[col] = { samples: [], misses: 0 };
      }
    }
  }

  // --- Frames shown and updates sent, in an example that counts frames:
  // the frames each pane posts it has shown, and the events of its update
  // stream received live.

  const frameCounts = {}; // per column: {shown, sent}, since the pane's page loaded
  const notComparable = {}; // per column: {hidden, reopened}, since the last Reset
  let updatesSeq = 0; // the Seq an update's entry must be above to count
  const framesWaiting = new Set(); // columns whose line waits to be rewritten
  let framesLineRequest = 0; // the animation frame requested to rewrite them, or 0

  // showFrames writes column col's frames line.
  function showFrames(col) {
    const { shown, sent } = frameCounts[col];
    const { hidden, reopened } = notComparable[col];
    let text =
      shown === 0 && sent === 0
        ? timingText[col]
        : `frames shown ${shown} · updates sent ${sent} · dropped ${Math.max(0, sent - shown)}`;
    if (hidden) {
      text += " · hidden for part of the run, not comparable";
    }
    if (reopened) {
      text += " · lab stream reopened, not comparable";
    }
    document.getElementById("timing-" + col).textContent = text;
  }

  // showFramesSoon rewrites column col's frames line in the next animation
  // frame, together with any other column's that changed meanwhile.
  function showFramesSoon(col) {
    framesWaiting.add(col);
    if (framesLineRequest !== 0) {
      return;
    }
    framesLineRequest = requestAnimationFrame(() => {
      framesLineRequest = 0;
      for (const c of framesWaiting) {
        showFrames(c);
      }
      framesWaiting.clear();
    });
  }

  // countUpdate counts entry as an update sent to its pane when it is an
  // event of the pane's update stream, received live: after the replay, and
  // with a Seq above the last one counted.
  function countUpdate(entry) {
    const counts = frameCounts[entry.pane.column];
    if (!counts || replaying || entry.kind !== "event" || !entry.path.endsWith("/updates") || entry.seq <= updatesSeq) {
      return;
    }
    updatesSeq = entry.seq;
    counts.sent++;
    showFramesSoon(entry.pane.column);
  }

  // addFrames keeps the frames a pane posts it has shown. A message whose
  // shown is not a whole number is a fault in pane.js, and is reported.
  function addFrames(msg) {
    if (!Number.isInteger(msg.shown) || msg.shown < 0) {
      console.error("compare.js: a frames message whose shown is not a whole number:", msg);
      return;
    }
    const counts = frameCounts[msg.column];
    if (!counts || reloading.has(msg.column)) {
      return; // the example counts no frames, or the frames are the old page's
    }
    counts.shown = msg.shown;
    showFramesSoon(msg.column);
  }

  // clearFrames empties column col's counts and puts back its line's first
  // text, with the notes kept since the last Reset.
  function clearFrames(col) {
    frameCounts[col] = { shown: 0, sent: 0 };
    showFrames(col);
  }

  // noteHidden notes each column whose pane is hidden now, or every column
  // when this page is.
  function noteHidden() {
    for (const col in frameCounts) {
      if ((document.visibilityState === "hidden" || hideToggles[col].checked) && !notComparable[col].hidden) {
        notComparable[col].hidden = true;
        showFramesSoon(col);
      }
    }
  }

  // noteReopened notes on every column that the lab stream reopened.
  function noteReopened() {
    for (const col in frameCounts) {
      notComparable[col].reopened = true;
      showFramesSoon(col);
    }
  }

  for (const col of columns) {
    if (timingText[col] !== undefined && countsFrames(col)) {
      frameCounts[col] = { shown: 0, sent: 0 };
      notComparable[col] = { hidden: false, reopened: false };
      paneIframe(col).addEventListener("load", () => clearFrames(col));
      hideToggles[col].addEventListener("change", noteHidden);
    }
  }
  document.addEventListener("visibilitychange", noteHidden);
  noteHidden();

  // messages holds, by its lab field, what to do with a pane's message.
  const messages = { "client-state": showClientState, timing: addTiming, frames: addFrames };

  window.addEventListener("message", (e) => {
    const msg = e.data;
    if (e.origin !== location.origin || !msg || !Object.hasOwn(messages, msg.lab) || !columns.includes(msg.column)) {
      return;
    }
    // A pane posts from its own iframe. A keystroke's miss posted from
    // pagehide arrives once the pane's document is gone, and so with no
    // source; no other message is taken without one.
    const unloaded = e.source === null && msg.lab === "timing" && msg.ms === null;
    if (e.source !== paneIframe(msg.column).contentWindow && !unloaded) {
      return;
    }
    messages[msg.lab](msg);
  });

  // --- Controls.

  async function post(url, form) {
    const resp = await fetch(url, { method: "POST", body: form });
    if (!resp.ok) {
      throw new Error(`${resp.status} ${(await resp.text()).trim()}`);
    }
    return resp;
  }

  const prefs = document.getElementById("prefs");
  prefs.addEventListener("submit", (e) => e.preventDefault());

  prefs.addEventListener("change", async (e) => {
    const input = e.target;
    const form = new URLSearchParams();
    let done;
    if (input.name === "latency_ms") {
      form.set("latency_ms", input.value);
      done = `latency ${input.value} ms from the next request`;
    } else if (input.name === "gzip") {
      form.set("gzip", input.checked ? "on" : "off");
      done = `gzip ${input.checked ? "on" : "off"} from the next response`;
    } else {
      return;
    }
    try {
      await post("/lab/prefs", form);
      say(done);
    } catch (err) {
      say("prefs not saved: " + err.message);
    }
  });

  async function reset() {
    await post("/lab/reset/" + encodeURIComponent(slug));
    clearWire();
    clearTimings();
    for (const col in frameCounts) {
      notComparable[col] = { hidden: false, reopened: false };
      clearFrames(col);
    }
    noteHidden(); // a pane or page hidden now is hidden since the Reset
    for (const col of columns) {
      document.getElementById("client-" + col).textContent = "";
    }
    for (const col of columns) {
      const iframe = paneIframe(col);
      if (timings[col] || frameCounts[col]) {
        reloading.add(col);
        iframe.addEventListener("load", () => reloading.delete(col), { once: true });
      }
      iframe.src = iframe.getAttribute("src"); // back to the pane's first page
    }
    say("reset");
  }

  async function kill() {
    const resp = await post("/lab/kill/" + encodeURIComponent(slug));
    const { killed } = await resp.json();
    say(`killed ${killed} open ${killed === 1 ? "request" : "requests"}`);
  }

  const actions = { reset, kill };
  prefs.addEventListener("click", async (e) => {
    const button = e.target.closest("button[data-action]");
    if (!button) {
      return;
    }
    try {
      await actions[button.dataset.action]();
    } catch (err) {
      say(`${button.textContent} failed: ${err.message}`);
    }
  });

  // --- Open as another user. A pane's "open as" link moves on to the next
  // name after each use. The browser reads the link's href after the
  // listeners return, so the move is a task queued from the listener: the
  // click itself follows the name the link showed.

  const userNames = ["Bea", "Cy", "Dee", "Eli", "Fay", "Gus", "Hal", "Ivy"];

  function nextUser(e) {
    if (e.button > 1) {
      return; // a right-click may fire auxclick but opens nothing
    }
    const link = e.target.closest("a[data-open-as]");
    if (!link) {
      return;
    }
    setTimeout(() => {
      const current = link.textContent.replace(/^open as /, "");
      const next = userNames[(userNames.indexOf(current) + 1) % userNames.length];
      const url = new URL(link.getAttribute("href"), location.href);
      url.searchParams.set("user", next);
      link.setAttribute("href", url.pathname + url.search);
      link.textContent = "open as " + next;
    });
  }
  document.addEventListener("click", nextUser);
  document.addEventListener("auxclick", nextUser);

  // --- Source tabs.

  document.addEventListener("click", (e) => {
    const tab = e.target.closest('[role="tab"]');
    if (!tab) {
      return;
    }
    for (const t of tab.parentElement.querySelectorAll('[role="tab"]')) {
      const selected = t === tab;
      t.setAttribute("aria-selected", String(selected));
      document.getElementById(t.getAttribute("aria-controls")).hidden = !selected;
    }
  });

  clearWire();
})();
