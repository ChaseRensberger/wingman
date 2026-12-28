const base = new URL(self.registration.scope).pathname;
const prefix = `wingman${base}`;
const cacheName = prefix + "__REVISION__";
const assets = new Set(__ASSETS__.filter(path => !path.startsWith("/app/legacy-"))
  .map(path => base + path.slice(5)));

self.addEventListener("install", event => {
  event.waitUntil(caches.open(cacheName).then(cache => cache.addAll([...assets])));
});

self.addEventListener("activate", event => {
  event.waitUntil(caches.keys().then(keys => Promise.all(keys
    .filter(key => (key.startsWith(prefix) && key !== cacheName) ||
      (base === "/console/" && key === "workbox-precache-v2-" + self.registration.scope))
    .map(key => caches.delete(key)))));
});

self.addEventListener("fetch", event => {
  const { request } = event;
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== location.origin || !url.pathname.startsWith(base)) return;
  if (request.mode === "navigate" && self.navigator.onLine) return;
  const key = request.mode === "navigate" ? base + "index.html" : url.pathname;
  if (!assets.has(key)) return;
  event.respondWith(fetch(request).catch(async () => (await caches.open(cacheName)).match(key)));
});
