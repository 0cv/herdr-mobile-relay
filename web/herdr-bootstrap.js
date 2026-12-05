const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-572-965606d9677ba4ae/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
