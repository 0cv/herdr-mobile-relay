const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-568-a9d6694328293640/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
