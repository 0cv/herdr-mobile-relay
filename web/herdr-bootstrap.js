const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-571-0a943d2a6df18cac/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
