const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.30.1-583-d28b624750449581/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
