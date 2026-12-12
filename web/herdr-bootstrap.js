const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.4-580-fa916fb8d0d8c07c/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
