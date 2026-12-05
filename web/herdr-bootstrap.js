const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-570-73928d637c325919/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
