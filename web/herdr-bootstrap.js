const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.0-573-9e0df9c9d8092920/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
