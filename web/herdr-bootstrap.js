const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.30.1-582-c445152a6d3c6874/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
