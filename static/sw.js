// Service worker do CheckIn (docs/UX.md §8, REQUISITOS RF-13). Servido em
// /sw.js (escopo: o site inteiro) por static.ServiceWorkerHandler, que põe
// antes deste corpo as constantes CACHE (nome com a versão do app) e
// PRECACHE (/offline e os assets com ?v=).
//
// Regras:
// - Só entram no cache a /offline e os assets versionados (/static/…?v=)
//   que ela usa, todos listados em PRECACHE. Nenhum HTML autenticado, nada
//   do /mcp ou de /conta/assistentes, nenhum POST: o que não é navegação nem
//   asset de PRECACHE passa direto para a rede, sem o service worker tocar
//   (pedidos do htmx e com Range também).
// - Navegação: rede primeiro; sem rede, a /offline do cache. A resposta da
//   rede nunca é guardada.
// - Assets de PRECACHE: cache primeiro. Os outros assets com ?v= (ícones do
//   manifest etc.) ficam no cache HTTP do navegador (immutable, 1 ano): o
//   servidor ignora o ?v= e serve o conteúdo atual, então guardar aqui um
//   ?v= que não é desta versão poderia prender um conteúdo novo sob a chave
//   antiga.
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

// Caminho + busca dos assets pré-carregados (a /offline fica de fora: só
// é servida no fallback da navegação).
const ASSETS = new Set(PRECACHE.filter((url) => url !== CAMINHO_OFFLINE));

function assetVersionado(url) {
  return url.pathname.startsWith("/static/") && Boolean(url.searchParams.get("v"));
}

self.addEventListener("fetch", (evento) => {
  const pedido = evento.request;
  if (pedido.method !== "GET") return;
  if (pedido.headers.has("Range") || pedido.headers.has("HX-Request")) return;
  const url = new URL(pedido.url);
  if (url.origin !== self.location.origin) return;

  if (pedido.mode === "navigate") {
    evento.respondWith(fetch(pedido).catch(() => paginaOffline()));
    return;
  }
  if (assetVersionado(url) && ASSETS.has(url.pathname + url.search)) {
    evento.respondWith(assetDoCache(pedido));
  }
  // Todo o resto (outros assets, /mcp, /health…) vai direto à rede.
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
        // Repõe uma entrada do PRECACHE que o navegador tenha despejado.
        if (resposta.status === 200 && resposta.type === "basic") {
          cache.put(pedido, resposta.clone()).catch(() => {});
        }
        return resposta;
      });
    }),
  );
}
