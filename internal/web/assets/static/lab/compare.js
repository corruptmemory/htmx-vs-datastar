// compare.js runs a comparison page. It opens the lab stream of the page's
// example and fills each column's panels from it: the wire entries, newest
// first, with running totals of requests and bytes (an open stream's bytes
// so far included), and the server state.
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
"use strict";

(() => {
  const slug = document.body.dataset.slug;
  const columns = Array.from(document.querySelectorAll(".pane"), (pane) => pane.dataset.column);
  const maxRows = 200; // wire rows kept per column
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

  // body formats a recorded body for display.
  function body(b) {
    if (!b || b.size === 0) {
      return "(empty)";
    }
    return b.truncated ? `${b.text}\n… truncated; ${size(b.size)} in all` : b.text;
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
    const path = el("span", "path", target(entry));
    // A narrow pane cuts the path, but never below 8 characters wide, its
    // ellipsis included.
    path.style.minWidth = Math.min(path.textContent.length, 8) + "ch";
    summary.append(
      el("span", "req", "#" + entry.req),
      el("span", "method", entry.method),
      path,
      el("span", "meta", entry.proto),
      el("span", statusClass(entry.status), entry.status || "–"),
      ...(type ? [el("span", "meta type", type)] : []),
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
      el("span", "data", ev.data || ""),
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
    section(details, "data", ev.data || "(empty)");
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

  function addEntry(entry) {
    const list = document.getElementById("wire-" + entry.pane.column);
    const make = rows[entry.kind];
    if (!list || !make) {
      return;
    }
    const item = el("li", entry.kind);
    item.append(make(entry));
    list.prepend(item);
    while (list.childElementCount > maxRows) {
      list.lastElementChild.remove();
    }
    count(entry);
  }

  // clearWire empties every column's wire panel and its totals.
  function clearWire() {
    for (const col of columns) {
      document.getElementById("wire-" + col).replaceChildren();
      totals[col] = { requests: 0, wire: 0, raw: 0, open: new Map() };
      showTotals(col);
    }
  }

  // --- The lab stream. It starts every connection, the first and each
  // reconnection, with each column's state and the session's kept wire
  // entries, so the panels it fills start over on each open.

  const stream = new EventSource("/lab/stream/" + encodeURIComponent(slug));
  stream.addEventListener("open", () => {
    clearWire();
    for (const col of columns) {
      document.getElementById("server-" + col).textContent = "";
    }
    say("");
  });
  stream.addEventListener("error", () =>
    say(
      stream.readyState === EventSource.CLOSED
        ? "lab stream closed; reload the page to reopen it"
        : "lab stream lost; reconnecting",
    ),
  );
  stream.addEventListener("wire", (e) => addEntry(JSON.parse(e.data)));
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
  // least the lab's latency, and its timings would land in the emptied line;
  // so a reloading column's timings are ignored until the iframe's load.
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
  // keystroke that gave none when ms is null.
  function addTiming(msg) {
    const t = timings[msg.column];
    if (!t || reloading.has(msg.column)) {
      return; // the example times nothing, or the timing is the old page's
    }
    if (msg.ms === null) {
      t.misses++;
    } else if (Number.isFinite(msg.ms)) {
      t.samples.push(msg.ms);
    } else {
      return;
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

  for (const col of columns) {
    const line = document.getElementById("timing-" + col);
    if (line) {
      timingText[col] = line.textContent;
      timings[col] = { samples: [], misses: 0 };
    }
  }

  // messages holds, by its lab field, what to do with a pane's message.
  const messages = { "client-state": showClientState, timing: addTiming };

  window.addEventListener("message", (e) => {
    const msg = e.data;
    if (e.origin !== location.origin || !msg || !Object.hasOwn(messages, msg.lab) || !columns.includes(msg.column)) {
      return;
    }
    const frame = document.querySelector(`#pane-${msg.column} iframe`);
    if (e.source !== frame.contentWindow) {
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
    for (const col of columns) {
      document.getElementById("client-" + col).textContent = "";
    }
    for (const col of columns) {
      const frame = document.querySelector(`#pane-${col} iframe`);
      if (timings[col]) {
        reloading.add(col);
        frame.addEventListener("load", () => reloading.delete(col), { once: true });
      }
      frame.src = frame.getAttribute("src"); // back to the pane's first page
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
