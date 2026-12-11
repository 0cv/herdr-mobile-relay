const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.4-578-84b7c6cd2a1f6804/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
