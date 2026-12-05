const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-571-64fff30f90b23878/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
