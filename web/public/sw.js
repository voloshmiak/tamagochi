const VERSION = "v2";
const SHELL_CACHE = `tamagochi-shell-${VERSION}`;
const API_CACHE = "tamagochi-api";
const SHELL_FILES = [
  "/",
  "/manifest.json",
  "/icons/icon-192.png",
  "/icons/icon-512.png",
  "/icons/icon-maskable-512.png",
];

// ---------- установка: кешуємо оболонку застосунку ----------

async function precacheShell() {
  const cache = await caches.open(SHELL_CACHE);
  await cache.addAll(SHELL_FILES);
  // index.html посилається на зібрані файли з /assets/ (імена з хешем) — кешуємо і їх
  const page = await cache.match("/");
  const html = page ? await page.text() : "";
  const assets = [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]);
  await cache.addAll(assets);
}

self.addEventListener("install", (event) => {
  event.waitUntil(precacheShell().then(() => self.skipWaiting()));
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((key) => key.startsWith("tamagochi-shell-") && key !== SHELL_CACHE)
            .map((key) => caches.delete(key)),
        ),
      )
      .then(() => self.clients.claim()),
  );
});

// ---------- запити ----------

function offlineResponse() {
  return new Response(JSON.stringify({ error: "offline", message: "offline" }), {
    status: 503,
    headers: { "Content-Type": "application/json" },
  });
}

// API: спершу мережа, без мережі — останній збережений відповідь
async function apiNetworkFirst(request) {
  const cache = await caches.open(API_CACHE);
  try {
    const response = await fetch(request);
    if (response.ok) {
      await cache.put(request, response.clone());
    } else if (response.status === 401) {
      await cache.delete(request);
    }
    return response;
  } catch {
    const cached = await cache.match(request);
    return cached || offlineResponse();
  }
}

// сторінка: спершу мережа, без мережі — збережений index.html
async function pageNetworkFirst(request) {
  const cache = await caches.open(SHELL_CACHE);
  try {
    const response = await fetch(request);
    if (response.ok) await cache.put("/", response.clone());
    return response;
  } catch {
    return (await cache.match("/")) || Response.error();
  }
}

// статика з хешем в імені не змінюється — спершу кеш
async function cacheFirst(request) {
  const cache = await caches.open(SHELL_CACHE);
  const cached = await cache.match(request);
  if (cached) return cached;
  const response = await fetch(request);
  if (response.ok) await cache.put(request, response.clone());
  return response;
}

self.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET") return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return; // радіо та інші чужі домени не чіпаємо

  if (url.pathname.startsWith("/api/")) {
    // переходи на /api/ — це OAuth і підтвердження email, їх не кешуємо
    if (request.mode === "navigate") return;
    event.respondWith(apiNetworkFirst(request));
    return;
  }
  if (request.mode === "navigate") {
    event.respondWith(pageNetworkFirst(request));
    return;
  }
  if (url.pathname.startsWith("/assets/") || url.pathname.startsWith("/icons/")) {
    event.respondWith(cacheFirst(request));
  }
});


self.addEventListener("push", (event) => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch {
    data = { title: "Тамагочі", body: event.data ? event.data.text() : "" };
  }
  const title = data.title || "Тамагочі";
  event.waitUntil(
    self.registration.showNotification(title, {
      body: data.body || "",
      tag: data.tag || undefined,
      icon: "/icons/icon-192.png",
      data: { url: data.url || "/" },
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const target = new URL(event.notification.data?.url || "/", self.location.origin).href;
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((list) => {
      for (const client of list) {
        if (new URL(client.url).origin === self.location.origin && "focus" in client) {
          client.navigate(target);
          return client.focus();
        }
      }
      return self.clients.openWindow(target);
    }),
  );
});

self.addEventListener("pushsubscriptionchange", (event) => {
  const old = event.oldSubscription;
  event.waitUntil(
    fetch("/api/v1/notifications/push-key", { credentials: "include" })
      .then((res) => (res.ok ? res.json() : Promise.reject(res.status)))
      .then(({ publicKey }) =>
        self.registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: publicKey }),
      )
      .then((sub) =>
        fetch("/api/v1/notifications/subscriptions", {
          method: "POST",
          credentials: "include",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(sub.toJSON()),
        }),
      )
      .then(() =>
        old
          ? fetch("/api/v1/notifications/subscriptions", {
              method: "DELETE",
              credentials: "include",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ endpoint: old.endpoint }),
            })
          : undefined,
      )
      .catch(() => undefined),
  );
});