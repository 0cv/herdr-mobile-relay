const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.2-575-ed2052f026c37a1e/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
