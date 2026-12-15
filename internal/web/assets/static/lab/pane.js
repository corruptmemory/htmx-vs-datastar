// pane.js runs in every pane of the lab, beside the example's own code, and
// reports the pane's client state to the comparison page that holds it. It
// posts {lab: "client-state", column, state} to the parent window, at most
// once every 100 ms, where state holds, for both libraries:
//
//   - url: the page's path, query and hash;
//   - controls: [[name, value], ...], the values the page's named controls
//     hold: each form's as its submission would send them, then those of
//     named controls outside any form, leaving out buttons, unchecked
//     checkboxes and radio buttons, and disabled controls;
//   - disabled: the controls the page has disabled, each described;
//
// and, by library:
//
//   - in a Datastar pane (data-library="datastar"), signals: the page's
//     signals, which Datastar's data-json-signals keeps as JSON in the text
//     of #lab-signals;
//   - in an htmx pane (data-library="htmx"), requesting: the elements that
//     carry htmx's request class (htmx-request unless htmx.config.requestClass
//     says otherwise) while their request is in flight, each described.
//
// When the pane's iframe carries data-timing "answered" or "frame", pane.js
// also times each keystroke in a text field (a text or search input, or a
// textarea) to its results drawn, and posts {lab: "timing", column, ms} for
// each sample, or the same with ms: null for a keystroke that gave none. The clock starts at
// the timeStamp of the keystroke's input event, one the browser sent, not a
// script. It stops when a task, posted from the first frame callback once
// the mode's moment has come, runs, so a sample includes that frame's paint.
// The moment, by data-timing:
//
//   - "answered": at least one request has started since the keystroke, and
//     every request started since then has ended. Requests already in flight
//     at the keystroke do not count. A Datastar pane learns a request's start
//     and end from the datastar-fetch events "started" and "finished", an
//     htmx pane from htmx:before:request and htmx:finally:request;
//   - "frame": the keystroke's handlers have run.
//
// A keystroke gives no sample when another keystroke comes before its clock
// stops, when its clock has not stopped 5 s after it, or when the pane's page
// unloads first: pagehide then posts its ms: null.
//
// When data-timing is "frames", pane.js instead counts the frames the pane
// shows, the same way in every column, and posts {lab: "frames", column,
// shown}, shown being the frames counted from the window's load event on. The
// comparison page clears its counts at the iframe's load, which follows the
// window's at once, so a pane that reloads starts both counts together. A
// MutationObserver over the document watches for changes to text and nodes
// (childList and characterData), leaving out those inside the lab's
// #lab-signals element; each animation frame that follows such a change
// counts as one frame shown. Attribute changes, such as a busy class, do not
// count; text or nodes that change for other reasons than an update, such as
// a status line, do. The count is posted within 250 ms of any change to it,
// and no more often than every 250 ms. A document that is hidden draws no
// frames, so it counts none.
"use strict";

(() => {
  const library = document.currentScript.dataset.library;
  const match = location.pathname.match(/^\/x\/[^/]+\/([^/]+)\//);
  if (!match || window.parent === window) {
    return; // not a pane in a comparison page
  }
  const column = match[1];
  const interval = 100; // ms between reports, at least

  // signals returns the Datastar signals shown in #lab-signals.
  function signals() {
    const text = document.getElementById("lab-signals").textContent.trim();
    if (text === "") {
      return {};
    }
    try {
      return JSON.parse(text);
    } catch {
      return { unreadable: text };
    }
  }

  // buttonTypes are the input types that make a button. FormData leaves a
  // form's buttons out, so controls leaves out those outside forms too.
  const buttonTypes = new Set(["submit", "button", "reset", "image"]);

  // controls returns the values of the page's named controls: each form's,
  // then those of named controls outside any form.
  function controls() {
    const out = [];
    for (const form of document.forms) {
      for (const [name, value] of new FormData(form)) {
        out.push([name, typeof value === "string" ? value : value.name]);
      }
    }
    for (const c of document.querySelectorAll("input[name], select[name], textarea[name]")) {
      if (c.form || c.disabled || buttonTypes.has(c.type) ||
          ((c.type === "checkbox" || c.type === "radio") && !c.checked)) {
        continue;
      }
      if (c.type === "file") {
        for (const f of c.files) {
          out.push([c.name, f.name]);
        }
      } else if (c.type === "select-multiple") {
        for (const o of c.selectedOptions) {
          out.push([c.name, o.value]);
        }
      } else {
        out.push([c.name, c.value]);
      }
    }
    return out;
  }

  // describe names el for the state panel: its tag, then its id or else its
  // own classes (not the htmx-* classes htmx adds and removes), and the text
  // of a button.
  function describe(el) {
    let d = el.tagName.toLowerCase();
    if (el.id) {
      d += "#" + el.id;
    } else {
      for (const cls of el.classList) {
        if (!cls.startsWith("htmx-")) {
          d += "." + cls;
        }
      }
    }
    if (el.tagName === "BUTTON") {
      d += ` "${el.textContent.trim()}"`;
    }
    return d;
  }

  // describeAll describes each element that matches selector.
  function describeAll(selector) {
    return Array.from(document.querySelectorAll(selector), describe);
  }

  function read() {
    const state = {
      url: location.pathname + location.search + location.hash,
      controls: controls(),
      disabled: describeAll("button[disabled], input[disabled], select[disabled], textarea[disabled], fieldset[disabled]"),
    };
    if (library === "datastar") {
      state.signals = signals();
    } else {
      const requestClass = window.htmx?.config?.requestClass || "htmx-request";
      state.requesting = describeAll("." + CSS.escape(requestClass));
    }
    return state;
  }

  function report() {
    window.parent.postMessage({ lab: "client-state", column, state: read() }, location.origin);
  }

  // schedule reports the state once the interval since the last report has
  // passed; changes until then are reported together.
  let last = -Infinity;
  let timer = 0;
  function schedule() {
    if (timer !== 0) {
      return;
    }
    const wait = Math.max(0, last + interval - performance.now());
    timer = setTimeout(() => {
      timer = 0;
      last = performance.now();
      report();
    }, wait);
  }

  // Any change to the page may change its state: a control's value (input,
  // change), the DOM a library patches or morphs, the classes and disabled
  // attributes it sets, the signals Datastar writes into #lab-signals, and
  // the URL.
  new MutationObserver(schedule).observe(document.documentElement, {
    subtree: true,
    childList: true,
    attributes: true,
    characterData: true,
  });
  for (const type of ["input", "change", "htmx:after:history:update"]) {
    document.addEventListener(type, schedule);
  }
  window.addEventListener("popstate", schedule);
  window.addEventListener("hashchange", schedule);
  schedule(); // the state on load

  // --- Keystroke timing (see above).

  const keystrokeTimeout = 5000; // ms before a keystroke's clock gives up

  // isTextField reports whether el is a field whose keystrokes are timed.
  function isTextField(el) {
    return (
      el instanceof HTMLTextAreaElement ||
      (el instanceof HTMLInputElement && (el.type === "text" || el.type === "search"))
    );
  }

  // afterPaint runs fn in a task posted from the next frame callback, once
  // that frame has been painted.
  const painted = [];
  let paintChannel = null;
  function afterPaint(fn) {
    if (paintChannel === null) {
      paintChannel = new MessageChannel();
      paintChannel.port1.onmessage = () => painted.shift()();
    }
    requestAnimationFrame(() => {
      painted.push(fn);
      paintChannel.port2.postMessage(null);
    });
  }

  // datastarRequests follows a Datastar pane's requests through the
  // datastar-fetch events on document: "started" before a fetch action's
  // request, "finished" in a finally once its answer is processed or it is
  // aborted. They name the element whose action it is (detail.el), not the
  // request, and they are not always paired:
  //
  //   - an action with no URL sends "finished" alone;
  //   - a contentType 'form' action whose form is invalid sends "started"
  //     alone;
  //   - so does an action answered with text/javascript, whose script
  //     Datastar runs without ever sending "finished".
  //
  // So requests are counted per element, never below zero, and an element's
  // "finished" ends first those of its requests that were in flight at the
  // keystroke. An aborted request's "finished" comes after the "started" of
  // the request that aborted it. A request that sent "started" alone stays in
  // flight for good, so every later keystroke whose requests come from its
  // element gives no sample: each "finished" from that element ends the
  // older request first, and the keystroke's own never seem to end. An older
  // request on the same element that the keystroke's does not abort, and
  // that ends later, likewise holds the clock until it ends. changed is
  // called after each "finished".
  function datastarRequests(changed) {
    // decrement takes one from counts' count of el, if it has one.
    const decrement = (counts, el) => {
      const n = counts.get(el) ?? 0;
      if (n > 1) {
        counts.set(el, n - 1);
      } else {
        counts.delete(el);
      }
    };
    const inflight = new Map(); // element → its requests in flight
    let before = new Map(); // element → how many of them were in flight at the keystroke
    let started = false; // whether a request has started since the keystroke
    document.addEventListener("datastar-fetch", (e) => {
      const { type, el } = e.detail;
      const n = inflight.get(el) ?? 0;
      if (type === "started") {
        inflight.set(el, n + 1);
        started = true;
      } else if (type === "finished" && n > 0) {
        decrement(inflight, el);
        decrement(before, el);
        changed();
      }
    });
    return {
      keystroke() {
        before = new Map(inflight);
        started = false;
      },
      done() {
        if (!started) {
          return false;
        }
        for (const [el, n] of inflight) {
          if (n > (before.get(el) ?? 0)) {
            return false;
          }
        }
        return true;
      },
    };
  }

  // htmxRequests follows an htmx pane's requests through the events htmx
  // dispatches on the requesting element, which bubble to document:
  // htmx:before:request just before the fetch, and htmx:finally:request in a
  // finally after the swap, for an aborted request too. Both carry the
  // request's context (detail.ctx), which pairs them; a finally whose
  // request never sent before:request ends nothing. htmx.config.metaCharacter,
  // when set, replaces the colons in the names. changed is called after each
  // request started since the keystroke ends.
  function htmxRequests(changed) {
    const meta = window.htmx?.config?.metaCharacter;
    const name = (n) => (meta ? n.replace(/:/g, meta) : n);
    const fresh = new Set(); // contexts of the requests started since the keystroke, not yet ended
    let started = false;
    document.addEventListener(name("htmx:before:request"), (e) => {
      fresh.add(e.detail.ctx);
      started = true;
    });
    document.addEventListener(name("htmx:finally:request"), (e) => {
      if (fresh.delete(e.detail.ctx)) {
        changed();
      }
    });
    return {
      keystroke() {
        fresh.clear();
        started = false;
      },
      done: () => started && fresh.size === 0,
    };
  }

  // moments holds, for each timing mode, a function that returns what tells
  // a clock its moment has come: keystroke() is called at each keystroke,
  // once its clock has started, and done() says whether the moment has come.
  // A moment that may have come calls check.
  const moments = {
    answered: () => (library === "datastar" ? datastarRequests : htmxRequests)(check),
    frame: () => ({ keystroke: check, done: () => true }),
  };

  let clock = null; // the keystroke being timed: {start, timer, painting}
  let moment = null;

  // stop stops the clock and posts its sample, ms, or null for none.
  function stop(ms) {
    clearTimeout(clock.timer);
    clock = null;
    window.parent.postMessage({ lab: "timing", column, ms }, location.origin);
  }

  // check stops the clock after the next paint, if its moment has come and
  // still holds then: a request may start in between, and its end calls
  // check again.
  function check() {
    const c = clock;
    if (c === null || c.painting || !moment.done()) {
      return;
    }
    c.painting = true;
    afterPaint(() => {
      c.painting = false;
      if (clock === c && moment.done()) {
        stop(performance.now() - c.start);
      }
    });
  }

  // --- Frame counting (see above).

  const framesInterval = 250; // ms between frames messages, at least

  // inSignals reports whether node is the lab's #lab-signals element or
  // inside it.
  function inSignals(node) {
    const el = node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement;
    return el?.closest("#lab-signals") != null;
  }

  // countFrames counts the frames the pane shows from the window's load on
  // and posts the count.
  function countFrames() {
    let shown = 0;
    let frameWanted = false; // whether a frame callback is waiting to count
    let posted = -Infinity; // when the last frames message went
    let postTimer = 0;
    const post = () => {
      postTimer = 0;
      posted = performance.now();
      window.parent.postMessage({ lab: "frames", column, shown }, location.origin);
    };
    const counted = () => {
      frameWanted = false;
      shown++;
      if (postTimer === 0) {
        postTimer = setTimeout(post, Math.max(0, posted + framesInterval - performance.now()));
      }
    };
    const observer = new MutationObserver((records) => {
      if (frameWanted || records.every((r) => inSignals(r.target))) {
        return;
      }
      frameWanted = true;
      requestAnimationFrame(counted);
    });
    const start = () => observer.observe(document.documentElement, { subtree: true, childList: true, characterData: true });
    if (document.readyState === "complete") {
      start();
    } else {
      window.addEventListener("load", start, { once: true });
    }
  }

  const mode = window.frameElement?.dataset.timing;
  if (mode === "frames") {
    countFrames();
  } else if (mode && !moments[mode]) {
    console.error(`pane.js: unknown timing mode "${mode}"; nothing is measured`);
  } else if (mode) {
    moment = moments[mode]();
    // In the capture phase, so the clock starts before any handler of the
    // page sees the keystroke and starts a request.
    window.addEventListener(
      "input",
      (e) => {
        if (!e.isTrusted || !isTextField(e.target)) {
          return;
        }
        if (clock !== null) {
          stop(null);
        }
        clock = { start: e.timeStamp, timer: setTimeout(() => stop(null), keystrokeTimeout), painting: false };
        moment.keystroke();
      },
      true,
    );
    window.addEventListener("pagehide", () => {
      if (clock !== null) {
        stop(null);
      }
    });
  }
})();
