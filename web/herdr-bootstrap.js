const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.1-574-d7d9acd9bc2ed5a8/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
