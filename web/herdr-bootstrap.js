const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.4-579-27dcc3a0808d92dd/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
