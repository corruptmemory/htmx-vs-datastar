// pane.js runs in every pane of the lab, beside the example's own code, and
// reports the pane's client state to the comparison page that holds it. It
// posts {lab: "client-state", column, kind, state} to the parent window, at
// most once every 100 ms:
//
//   - in a Datastar pane (data-library="datastar"), kind "signals" and the
//     page's signals, which Datastar's data-json-signals keeps as JSON in the
//     text of #lab-signals;
//   - in an htmx pane (data-library="htmx"), kind "page" and
//     {url, forms: [[name, value], ...]}: the page's URL and the values of
//     its forms.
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

  // page returns the htmx page's URL and its forms' values.
  function page() {
    const forms = [];
    for (const form of document.forms) {
      for (const [name, value] of new FormData(form)) {
        forms.push([name, typeof value === "string" ? value : value.name]);
      }
    }
    return { url: location.pathname + location.search + location.hash, forms };
  }

  const kind = library === "datastar" ? "signals" : "page";
  const read = library === "datastar" ? signals : page;

  function report() {
    window.parent.postMessage({ lab: "client-state", column, kind, state: read() }, location.origin);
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

  if (library === "datastar") {
    const shown = document.getElementById("lab-signals");
    new MutationObserver(schedule).observe(shown, { childList: true, characterData: true, subtree: true });
  } else {
    for (const type of ["input", "change", "htmx:after:swap", "htmx:after:history:update"]) {
      document.addEventListener(type, schedule);
    }
    window.addEventListener("popstate", schedule);
  }
  schedule(); // the state on load
})();
