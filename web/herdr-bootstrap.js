const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.29.3-577-c2af31be4b493a32/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
