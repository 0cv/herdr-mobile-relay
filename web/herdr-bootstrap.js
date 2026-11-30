const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-567-be46dcae3af3be2f/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
