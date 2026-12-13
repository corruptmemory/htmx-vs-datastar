// compare.js runs a comparison page. It opens the lab stream of the page's
// example and fills each column's panels from it: the wire entries, newest
// first, with running totals of requests and bytes, and the server state.
// It shows the client state each pane posts (see pane.js), posts the
// latency and gzip prefs, resets the example and reloads its panes, kills
// its open streams, and switches the source panels' tabs.
"use strict";

(() => {
  const slug = document.body.dataset.slug;
  const columns = Array.from(document.querySelectorAll(".pane"), (pane) => pane.dataset.column);
  const maxRows = 200; // wire rows kept per column
  const totals = {}; // per column: {requests, wire, raw, streams}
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

  // --- Totals: requests are exchange entries; bytes are those of plain
  // responses (their exchange entry) and of streams (their end entry), since
  // a stream's event entries carry running totals. A stream's bytes count
  // only when its exchange was counted, so a stream that ends just after
  // the panel was cleared counts in neither.

  function isStream(entry) {
    return (entry.respType || "").startsWith("text/event-stream");
  }

  function showTotals(col) {
    const t = totals[col];
    document.getElementById("totals-" + col).textContent =
      `${t.requests} req · ${sizes(t.wire, t.raw)}`;
  }

  function count(entry) {
    const t = totals[entry.pane.column];
    if (entry.kind === "exchange") {
      t.requests++;
      if (isStream(entry)) {
        t.streams.add(entry.req);
      }
    }
    const plainResponse = entry.kind === "exchange" && !isStream(entry);
    const countedStreamEnd = entry.kind === "end" && t.streams.delete(entry.req);
    if (plainResponse || countedStreamEnd) {
      t.wire += entry.wireBytes;
      t.raw += entry.rawBytes;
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
    summary.append(
      el("span", "req", "#" + entry.req),
      el("span", "method", entry.method),
      el("span", "path", target(entry)),
      el("span", "meta", entry.proto),
      el("span", statusClass(entry.status), entry.status || "–"),
      el("span", "meta", [type, bytes, entry.elapsedMs + " ms"].filter(Boolean).join(" · ")),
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
      totals[col] = { requests: 0, wire: 0, raw: 0, streams: new Set() };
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
  stream.addEventListener("error", () => say("lab stream lost; reconnecting"));
  stream.addEventListener("wire", (e) => addEntry(JSON.parse(e.data)));
  stream.addEventListener("state", (e) => {
    const msg = JSON.parse(e.data);
    const pre = document.getElementById("server-" + msg.column);
    if (pre) {
      pre.textContent = JSON.stringify(msg.server, null, 2);
    }
  });

  // --- Client state, posted by each pane's pane.js.

  function describeClient(msg) {
    if (msg.kind === "page") {
      const lines = ["url " + msg.state.url];
      for (const [name, value] of msg.state.forms) {
        lines.push(`${name} = ${value}`);
      }
      if (msg.state.forms.length === 0) {
        lines.push("no form values");
      }
      return lines.join("\n");
    }
    return JSON.stringify(msg.state, null, 2);
  }

  window.addEventListener("message", (e) => {
    const msg = e.data;
    if (e.origin !== location.origin || !msg || msg.lab !== "client-state" || !columns.includes(msg.column)) {
      return;
    }
    const frame = document.querySelector(`#pane-${msg.column} iframe`);
    if (e.source !== frame.contentWindow) {
      return;
    }
    document.getElementById("client-" + msg.column).textContent = describeClient(msg);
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
    for (const col of columns) {
      document.getElementById("client-" + col).textContent = "";
    }
    for (const frame of document.querySelectorAll(".pane iframe")) {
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
