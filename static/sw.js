// Service worker do CheckIn (docs/UX.md §8, REQUISITOS RF-13). Servido em
// /sw.js (escopo: o site inteiro) por static.ServiceWorkerHandler, que põe
// antes deste corpo as constantes CACHE (nome com a versão do app) e
// PRECACHE (/offline e os assets com ?v=).
//
// Regras:
// - Só entram no cache os assets versionados (/static/…?v=) e a /offline.
//   Nenhum HTML autenticado, nada do /mcp ou de /conta/assistentes, nenhum
//   POST: o que não é GET de asset versionado nem navegação passa direto
//   para a rede, sem o service worker tocar.
// - Navegação: rede primeiro; sem rede, a /offline do cache. A resposta da
//   rede nunca é guardada.
// - Assets com ?v=: cache primeiro (o hash muda junto com o conteúdo).
// - activate apaga todo cache que não seja o desta versão.

self.addEventListener("install", (evento) => {
  evento.waitUntil(
    caches
      .open(CACHE)
      .then((cache) => cache.addAll(PRECACHE.map((url) => new Request(url, { cache: "reload" }))))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (evento) => {
  evento.waitUntil(
    caches
      .keys()
      .then((nomes) => Promise.all(nomes.filter((nome) => nome !== CACHE).map((nome) => caches.delete(nome))))
      .then(() => self.clients.claim()),
  );
});

function assetVersionado(url) {
  return url.pathname.startsWith("/static/") && url.searchParams.has("v");
}

self.addEventListener("fetch", (evento) => {
  const pedido = evento.request;
  if (pedido.method !== "GET") return;
  const url = new URL(pedido.url);
  if (url.origin !== self.location.origin) return;

  if (pedido.mode === "navigate") {
    evento.respondWith(fetch(pedido).catch(() => paginaOffline()));
    return;
  }
  if (assetVersionado(url)) {
    evento.respondWith(assetDoCache(pedido));
  }
  // Todo o resto (pedidos do htmx, /mcp, /health…) vai direto à rede.
});

function paginaOffline() {
  return caches.match(CAMINHO_OFFLINE, { cacheName: CACHE }).then(
    (resposta) =>
      resposta ||
      new Response("Você está sem internet.", {
        status: 503,
        headers: { "Content-Type": "text/plain; charset=utf-8" },
      }),
  );
}

function assetDoCache(pedido) {
  return caches.open(CACHE).then((cache) =>
    cache.match(pedido).then((guardada) => {
      if (guardada) return guardada;
      return fetch(pedido).then((resposta) => {
        if (resposta.ok && resposta.type === "basic") cache.put(pedido, resposta.clone());
        return resposta;
      });
    }),
  );
}
