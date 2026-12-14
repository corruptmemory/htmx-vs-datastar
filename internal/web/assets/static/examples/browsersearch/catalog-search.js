// CatalogSearch searches the product catalog in the browser. It downloads the
// chosen size's packed catalog once, decodes it, and searches it at every
// call to CatalogSearch.show(q, size), drawing the results into the page.
// Each library's page calls show with the field's text and the chosen size
// when the page loads and whenever either changes.
//
// The page holds, by id, the status line #status (the live region), the
// results' body #rows, the catalog's facts #catalog-facts and the search time
// #search-time, and for each size an <option value="<size>"> whose data-url
// is that size's catalog URL. The status line holds one of four lines: the
// prompt, the count, the no-match line, or "Could not load the catalog:
// <reason>." when the chosen size's catalog could not be loaded. Loading
// shows in the facts line alone. A catalog that could not be loaded is asked
// for again at the next call, from a keystroke or from its size chosen again.
//
// The search takes the same steps as the server's in example 8a
// (internal/domain/catalog), so both show the same results:
//
//  1. The query loses its control characters (U+0000 to U+001F and U+007F),
//     then the spaces (U+0020, and only those) at both ends; it keeps its
//     first 100 code points and loses the spaces at both ends again.
//  2. An empty query searches nothing and shows the prompt.
//  3. A to Z fold to a to z, and nothing else does.
//  4. A product's search text is its SKU, name, brand and category, joined
//     by U+001F and folded. The catalog is printable ASCII.
//  5. The results are the first 50 products whose search text holds the
//     query, in catalog order, and the total counts every match.
//  6. Each result marks the query's first occurrence in its search text,
//     which lies inside one field, since no query holds U+001F.
//
// The results are built with DOM methods and textContent, never from HTML.
"use strict";

(() => {
  const limit = 50; // the most results shown
  const maxQuery = 100; // the code points a query keeps
  const sep = "\x1f"; // between the fields of a search text

  // catalogs holds each catalog asked for, by URL: {size, state, facts} with
  // state "loading", "ready" (with data and texts) or "failed".
  const catalogs = new Map();
  let chosen = null; // the last call's {url, q}

  // count writes n with commas between groups of three digits.
  function count(n) {
    return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  }

  // price writes cents as dollars: 123456 is "$1,234.56".
  function price(cents) {
    return "$" + count(Math.floor(cents / 100)) + "." + String(cents % 100).padStart(2, "0");
  }

  // stock writes how many of a product are in stock.
  function stock(n) {
    return n === 0 ? "Out of stock" : count(n) + " in stock";
  }

  // normalize is step 1: it returns q without control characters, cut to
  // its first 100 code points, with no spaces at either end. Case is kept.
  function normalize(q) {
    const trim = (s) => s.replace(/^ +| +$/g, "");
    q = trim(q.replace(/[\x00-\x1f\x7f]/g, ""));
    const points = Array.from(q);
    return points.length > maxQuery ? trim(points.slice(0, maxQuery).join("")) : q;
  }

  // fold is step 3: it lowers A to Z, and only those.
  function fold(s) {
    return s.replace(/[A-Z]+/g, (m) => m.toLowerCase());
  }

  // prompt is the status line for an empty query over size products.
  function prompt(size) {
    return `Search ${count(size)} products by SKU, name, brand or category.`;
  }

  // matches is the status line for total matches, of which shown are shown.
  function matches(shown, total) {
    if (total === 1) {
      return "1 match";
    }
    return total === shown ? `${count(total)} matches` : `${count(shown)} of ${count(total)} matches`;
  }

  const el = (id) => document.getElementById(id);

  // setStatus puts line in the status line, keeping its node, and changes
  // nothing when it already reads line.
  function setStatus(line) {
    const status = el("status");
    if (status.textContent !== line) {
      status.textContent = line;
    }
  }

  // showFailure shows line, the copy of a catalog that could not be loaded,
  // in the facts line and in the status line, with no rows, so that the live
  // region announces it.
  function showFailure(line) {
    el("catalog-facts").textContent = line;
    el("rows").replaceChildren();
    setStatus(line);
    el("search-time").textContent = "";
  }

  // texts is step 4: the search text of each product of the packed catalog
  // d. The catalog is printable ASCII, where toLowerCase lowers A to Z and
  // nothing else.
  function texts(d) {
    const out = new Array(d.size);
    for (let i = 0; i < d.size; i++) {
      out[i] = (d.sku[i] + sep + d.name[i] + sep + d.brands[d.brand[i]] + sep + d.categories[d.category[i]]).toLowerCase();
    }
    return out;
  }

  // search is step 5: the first 50 products of c whose search text holds
  // folded, each as [index, where the match starts], and the total.
  function search(c, folded) {
    const hits = [];
    let total = 0;
    for (let i = 0; i < c.texts.length; i++) {
      const at = c.texts[i].indexOf(folded);
      if (at >= 0) {
        total++;
        if (hits.length < limit) {
          hits.push([i, at]);
        }
      }
    }
    return { hits, total };
  }

  // cell returns a table cell holding text.
  function cell(text) {
    const td = document.createElement("td");
    td.textContent = text;
    return td;
  }

  // row returns the table row of product i of c, with step 6's mark: the
  // match of length n starts at at in its search text.
  function row(c, i, at, n) {
    const d = c.data;
    const fields = [d.sku[i], d.name[i], d.brands[d.brand[i]], d.categories[d.category[i]]];
    // The match lies in the field after as many separators as come before it.
    let field = 0;
    let from = 0; // where that field starts in the search text
    for (let s = c.texts[i].indexOf(sep); s !== -1 && s < at; s = c.texts[i].indexOf(sep, s + 1)) {
      field++;
      from = s + 1;
    }
    const tr = document.createElement("tr");
    fields.forEach((text, f) => {
      if (f !== field) {
        tr.append(cell(text));
        return;
      }
      const start = at - from;
      const td = document.createElement("td");
      const mark = document.createElement("mark");
      mark.textContent = text.slice(start, start + n);
      td.append(...[text.slice(0, start), mark, text.slice(start + n)].filter((part) => part !== ""));
      tr.append(td);
    });
    tr.append(cell(price(d.price[i])), cell(stock(d.stock[i])));
    return tr;
  }

  // draw shows the search of c, a ready catalog, for q: the rows, then the
  // status line, then the time the search took.
  function draw(c, q) {
    const query = normalize(q);
    if (query === "") {
      el("rows").replaceChildren();
      setStatus(prompt(c.size));
      el("search-time").textContent = "";
      return;
    }
    const folded = fold(query);
    const start = performance.now();
    const { hits, total } = search(c, folded);
    const took = performance.now() - start;
    el("rows").replaceChildren(...hits.map(([i, at]) => row(c, i, at, folded.length)));
    setStatus(total === 0 ? `No products match “${query}”.` : matches(hits.length, total));
    el("search-time").textContent = `Searched ${count(c.size)} products in ${took.toFixed(1)} ms.`;
  }

  // resourceTiming returns the newest Resource Timing entry for url, read
  // after a task, by when the browser has added the entry of a fetch whose
  // body has been read.
  function resourceTiming(url) {
    const name = new URL(url, location.href).href;
    return new Promise((resolve) => {
      setTimeout(() => resolve(performance.getEntriesByName(name, "resource").at(-1)), 0);
    });
  }

  // facts is the line of facts about a catalog of size products, loaded as
  // entry, its Resource Timing entry, and decoded in parsed ms of JSON.parse
  // and built ms of building the search text.
  function facts(size, entry, parsed, built) {
    let line = `Loaded ${count(size)} products`;
    if (entry === undefined) {
      line += " (no Resource Timing entry, so no load time or bytes)";
    } else {
      const bytes = entry.transferSize === 0 ? "from the browser cache" : `${count(entry.transferSize)} bytes downloaded`;
      line += ` in ${Math.round(entry.responseEnd - entry.startTime)} ms, ${bytes}`;
    }
    return `${line}; JSON parsed in ${parsed.toFixed(1)} ms, search text built in ${built.toFixed(1)} ms.`;
  }

  // load starts loading the catalog of size products at url, and returns its
  // entry in catalogs. Once it is ready or has failed, the page shows it if
  // its URL is still the one chosen.
  function load(url, size) {
    const c = { size, state: "loading", facts: "" };
    catalogs.set(url, c);
    (async () => {
      try {
        const res = await fetch(url);
        if (!res.ok) {
          throw new Error(`the server answered ${res.status}`);
        }
        const body = await res.text();
        const entry = await resourceTiming(url);
        let start = performance.now();
        const data = JSON.parse(body);
        const parsed = performance.now() - start;
        start = performance.now();
        const t = texts(data);
        const built = performance.now() - start;
        Object.assign(c, { state: "ready", data, texts: t, facts: facts(size, entry, parsed, built) });
      } catch (err) {
        Object.assign(c, { state: "failed", facts: `Could not load the catalog: ${err.message}.` });
      }
      if (chosen.url === url) {
        if (c.state === "ready") {
          el("catalog-facts").textContent = c.facts;
          draw(c, chosen.q);
        } else {
          showFailure(c.facts);
        }
      }
    })();
    return c;
  }

  // show shows the search for q in the catalog of size products, loading
  // that catalog first when the page does not hold it yet. While it loads,
  // the page shows no rows and the prompt, and once it arrives the page
  // searches the latest q, if size is still the one chosen. A catalog that
  // failed to load is asked for again by the next call, and calls made while
  // that load is in flight start no other. When its size has just been
  // chosen again, the page shows the load as above; after a keystroke, the
  // failure stays in the facts line and the status line until the load ends.
  function show(q, size) {
    const n = Number(size);
    const url = document.querySelector(`option[value="${n}"]`)?.dataset.url;
    if (!url) {
      chosen = { url: null, q };
      showFailure(`Could not load the catalog: the page names no catalog of ${size} products.`);
      return;
    }
    const fresh = chosen === null || chosen.url !== url; // the size has just been chosen
    chosen = { url, q };
    let c = catalogs.get(url);
    if (c === undefined || c.state === "failed") {
      c = load(url, n);
    }
    if (c.state === "ready") {
      if (fresh) {
        el("catalog-facts").textContent = c.facts;
      }
      draw(c, q);
    } else if (fresh) {
      el("catalog-facts").textContent = `Loading ${count(n)} products…`;
      el("rows").replaceChildren();
      setStatus(prompt(n));
      el("search-time").textContent = "";
    }
  }

  window.CatalogSearch = { show };
})();
