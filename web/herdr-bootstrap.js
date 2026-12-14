const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.30.0-581-eba53ae4abe2f3ef/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
