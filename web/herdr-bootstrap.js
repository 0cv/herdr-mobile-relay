const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.3-577-453f1ec5bbf1ae9f/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
