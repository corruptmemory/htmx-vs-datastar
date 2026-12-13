// pane.js runs in every pane of the lab, beside the example's own code, and
// reports the pane's client state to the comparison page that holds it. It
// posts {lab: "client-state", column, state} to the parent window, at most
// once every 100 ms, where state holds, for both libraries:
//
//   - url: the page's path and query;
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
      url: location.pathname + location.search,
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
  schedule(); // the state on load
})();
