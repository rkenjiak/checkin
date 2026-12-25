// Comportamentos globais pequenos. Scripts inline são bloqueados pela CSP,
// então tudo que for JS próprio fica aqui.

// Respostas de erro do servidor (4xx/5xx não tratadas) não são trocadas na
// página pelo htmx; mostramos um aviso para o usuário não ficar sem retorno.
// Com a folha aberta, o aviso vai para dentro dela (#folha-erro): o resto da
// página fica inerte e atrás do top layer do <dialog>.
document.addEventListener("htmx:responseError", (evento) => {
  const status = evento.detail.xhr.status;
  const mensagem =
    status === 404
      ? "Não encontrado. Talvez já tenha sido excluído — recarregue a página."
      : "Algo deu errado. Tente de novo em instantes.";
  mostrarErro(mensagem);
});

// Pedido que nem chegou ao servidor (sem rede): o htmx não troca nada, então
// o card fica como estava; só avisamos (docs/UX.md §3.11). O aviso de erro
// não some sozinho.
const MENSAGEM_SEM_CONEXAO = "Sem conexão. Tente de novo.";

document.addEventListener("htmx:sendError", () => {
  mostrarErro(MENSAGEM_SEM_CONEXAO);
});

function mostrarErro(mensagem) {
  const folha = document.getElementById("folha");
  const erroFolha = document.getElementById("folha-erro");
  if (folha && folha.open && erroFolha) {
    erroFolha.textContent = mensagem;
    return;
  }
  mostrarAviso(mensagem, "erro");
}

// Avisos (docs/UX.md §5.2): região única #avisos (role="status"); erros no
// filho #avisos-erro (role="alert"). Um aviso por vez; info/sucesso somem em
// 5 s com ação (ex.: Desfazer, [data-acao-aviso]) ou 3 s sem ação; o tempo
// pausa com o foco dentro, com o ponteiro dentro (só mouse/caneta em
// aparelho com hover: o :hover "grudado" do toque não pausa) e enquanto a
// ação está em voo (desabilitada pelo hx-disabled-elt); recomeça ao sair ou
// quando o pedido termina; erro só some ao fechar.
const DURACAO_AVISO = 5000;
const DURACAO_AVISO_SEM_ACAO = 3000;

function duracaoAviso(aviso) {
  return aviso.querySelector("[data-acao-aviso]") ? DURACAO_AVISO : DURACAO_AVISO_SEM_ACAO;
}

function mostrarAviso(mensagem, tipo = "info") {
  const modelo = document.getElementById("modelo-aviso");
  const regiao = document.getElementById(tipo === "erro" ? "avisos-erro" : "avisos");
  if (!modelo || !regiao) return;

  document.querySelectorAll("#avisos [data-aviso]").forEach(fecharAviso);

  const aviso = modelo.content.firstElementChild.cloneNode(true);
  aviso.dataset.tipo = tipo;
  aviso.querySelector("[data-mensagem]").textContent = mensagem;
  regiao.appendChild(aviso);
  if (tipo !== "erro") agendarFechamento(aviso);
}

function agendarFechamento(aviso) {
  clearTimeout(aviso._timer);
  aviso._agendado = true;
  if (avisoPausado(aviso)) return; // retoma no pointerleave/focusout
  aviso._timer = setTimeout(() => {
    if (avisoPausado(aviso)) return;
    fecharAviso(aviso);
  }, duracaoAviso(aviso));
}

const comHover = window.matchMedia ? window.matchMedia("(hover: hover)") : { matches: false };

function avisoPausado(aviso) {
  return (
    aviso.matches(":focus-within") ||
    Boolean(aviso._ponteiroDentro) ||
    Boolean(aviso.querySelector("[data-acao-aviso]:disabled"))
  );
}

// Ponteiro: só mouse/caneta em aparelho com hover. pointerenter/leave no
// próprio aviso (não nos filhos) dizem se o ponteiro está dentro dele.
function ponteiroPausa(evento) {
  return comHover.matches && evento.pointerType !== "touch";
}

document.addEventListener(
  "pointerenter",
  (evento) => {
    const aviso = evento.target;
    if (!aviso.matches || !aviso.matches("[data-aviso]") || !ponteiroPausa(evento)) return;
    aviso._ponteiroDentro = true;
    if (aviso._agendado) clearTimeout(aviso._timer);
  },
  true,
);
document.addEventListener(
  "pointerleave",
  (evento) => {
    const aviso = evento.target;
    if (!aviso.matches || !aviso.matches("[data-aviso]") || !aviso._ponteiroDentro) return;
    aviso._ponteiroDentro = false;
    if (aviso._agendado && aviso.isConnected && !avisoPausado(aviso)) agendarFechamento(aviso);
  },
  true,
);

// Foco dentro para o relógio; ao sair, ele recomeça.
document.addEventListener(
  "focusin",
  (evento) => {
    const aviso = evento.target.closest && evento.target.closest("[data-aviso]");
    if (aviso && aviso._agendado) clearTimeout(aviso._timer);
  },
  true,
);
document.addEventListener(
  "focusout",
  (evento) => {
    const aviso = evento.target.closest && evento.target.closest("[data-aviso]");
    if (!aviso || !aviso._agendado || !aviso.isConnected) return;
    // focusout chega antes de o foco sair de fato.
    setTimeout(() => {
      if (aviso.isConnected && !avisoPausado(aviso)) agendarFechamento(aviso);
    });
  },
  true,
);

// A ação do aviso terminou (com erro, ou sem trocar o aviso): o botão volta
// a habilitar e o relógio recomeça. O htmx reabilita no afterRequest; o
// setTimeout espera isso.
document.addEventListener("htmx:afterRequest", (evento) => {
  const aviso = evento.detail.elt && evento.detail.elt.closest && evento.detail.elt.closest("[data-aviso]");
  if (!aviso) return;
  setTimeout(() => {
    if (aviso.isConnected && aviso._agendado && !avisoPausado(aviso)) agendarFechamento(aviso);
  });
});

// Aviso que já veio do servidor (303 com ?aviso=): some como os outros, e o
// ?aviso= sai da URL para não voltar ao recarregar.
document.addEventListener("DOMContentLoaded", () => {
  document.querySelectorAll('#avisos > [data-aviso]:not([data-tipo="erro"])').forEach(agendarFechamento);
  const url = new URL(window.location.href);
  if (url.searchParams.has("aviso")) {
    url.searchParams.delete("aviso");
    history.replaceState(history.state, "", url);
  }
});

// Aviso que chegou por OOB numa resposta htmx (ex.: "Beber água +250 ml ·
// Desfazer"): um por vez, e some como os outros (erro não some sozinho). Os
// anteriores saem já no fim da troca (afterSwap), sem esperar o settle: dois
// avisos nunca aparecem juntos. Toques rápidos podem trazer duas respostas
// antes do settle da primeira: entre os avisos recém-inseridos (ainda com a
// classe htmx-added), fica o último; no htmx:load, um aviso nunca fecha outro
// mais novo (ainda htmx-added).
//
// Com a folha [⋯] aberta, o resto da página está inerte: um aviso inserido
// em #avisos ali não seria anunciado. Ele sai do DOM e volta quando a folha
// fecha (o registro feito de dentro dela a fecha na mesma resposta), já
// fora do inert, para a região role="status" o anunciar.
let avisoAdiado = null;

document.addEventListener("htmx:afterSwap", () => {
  const novos = document.querySelectorAll("#avisos [data-aviso]." + htmx.config.addedClass);
  if (novos.length === 0) return;
  const ultimo = novos[novos.length - 1];
  document.querySelectorAll("#avisos [data-aviso]").forEach((outro) => {
    if (outro !== ultimo) fecharAviso(outro);
  });
  if (folhaAberta() && ultimo.dataset.tipo !== "erro") {
    ultimo.remove();
    avisoAdiado = ultimo;
  } else {
    avisoAdiado = null;
  }
});

function mostrarAvisoAdiado() {
  const aviso = avisoAdiado;
  avisoAdiado = null;
  const regiao = document.getElementById("avisos");
  if (!aviso || !regiao) return;
  document.querySelectorAll("#avisos [data-aviso]").forEach(fecharAviso);
  aviso.classList.remove(htmx.config.addedClass);
  regiao.appendChild(aviso);
  htmx.process(aviso);
  agendarFechamento(aviso);
}

document.addEventListener("htmx:load", (evento) => {
  const aviso = evento.detail.elt;
  if (!aviso.matches || !aviso.matches("#avisos [data-aviso]") || !aviso.isConnected) return;
  document.querySelectorAll("#avisos [data-aviso]").forEach((outro) => {
    if (outro !== aviso && !outro.classList.contains(htmx.config.addedClass)) fecharAviso(outro);
  });
  if (aviso.dataset.tipo !== "erro") agendarFechamento(aviso);
});

// Fechar um aviso com o foco dentro não pode largar o foco no <body>. Se a
// ação do aviso (ex.: Desfazer, com data-foco-apos="<id>") estava em voo — o
// hx-disabled-elt a desabilitou, e o foco já caiu no <body> —, o foco vai
// para o card que ela trocou; senão, para o conteúdo principal.
function fecharAviso(aviso) {
  clearTimeout(aviso._timer);
  aviso._agendado = false;
  const ativo = document.activeElement;
  const acao = aviso.querySelector("[data-foco-apos]");
  const emVoo = acao && acao.disabled && (!ativo || ativo === document.body);
  const tinhaFoco = aviso.contains(ativo) || emVoo;
  aviso.remove();
  if (!tinhaFoco) return;
  let destino = acao ? document.getElementById(acao.dataset.focoApos) : null;
  if (!destino) {
    destino = document.querySelector("main");
    if (destino && !destino.hasAttribute("tabindex")) destino.setAttribute("tabindex", "-1");
  }
  if (destino) destino.focus({ preventScroll: true });
}

document.addEventListener("click", (evento) => {
  const botao = evento.target.closest("[data-fechar-aviso]");
  const aviso = botao && botao.closest("[data-aviso]");
  if (aviso) fecharAviso(aviso);
});

// Formulário de atividade (docs/UX.md §3.6). Tudo aqui é melhoria: sem JS o
// formulário funciona igual (campos condicionais são CSS :has()). Só lemos
// atributos data-* e escrevemos .value/.textContent: nada de HTML montado.

// Stepper [−] n [+]: os botões nascem hidden e só aparecem com JS.
function prepararSteppers(raiz) {
  raiz.querySelectorAll("[data-stepper] [data-passo]").forEach((botao) => {
    botao.hidden = false;
  });
}

document.addEventListener("DOMContentLoaded", () => prepararSteppers(document));
document.addEventListener("htmx:load", (evento) => prepararSteppers(evento.detail.elt));

document.addEventListener("click", (evento) => {
  const botao = evento.target.closest("[data-stepper] [data-passo]");
  if (!botao) return;
  const campo = botao.closest("[data-stepper]").querySelector("input[type=number]");
  if (!campo) return;
  const passo = Number(botao.dataset.passo);
  const minimo = Number(campo.min || 1);
  const maximo = Number(campo.max || 7);
  const atual = Number(campo.value) || minimo;
  campo.value = String(Math.min(maximo, Math.max(minimo, atual + passo)));
  campo.dispatchEvent(new Event("input", { bubbles: true }));
});

document.addEventListener("change", (evento) => {
  const alvo = evento.target;
  const form = alvo.closest && alvo.closest("form.form-atividade");
  if (!form) return;

  // Tipo: Contagem só aceita inteiros (teclado numérico); Quantidade, decimais.
  if (alvo.name === "tipo" && alvo.dataset.modoNumero) {
    form.querySelectorAll("[data-numero]").forEach((campo) => {
      campo.inputMode = alvo.dataset.modoNumero;
    });
  }

  if (alvo.name === "unidade_opcao") {
    // Sem focar o campo livre: roubaria o foco de quem navega pelos chips
    // com as setas do teclado.
    if (alvo.value === "outra") {
      const livre = form.querySelector("[data-unidade-livre]");
      ecoarUnidade(form, livre ? livre.value : "");
      return;
    }
    ecoarUnidade(form, alvo.value);
    sugerirValores(form, alvo.dataset.sugestoes);
  }
});

document.addEventListener("input", (evento) => {
  const alvo = evento.target;
  if (!alvo.matches || !alvo.matches("form.form-atividade [data-unidade-livre]")) return;
  ecoarUnidade(alvo.form, alvo.value);
});

// Mostra a unidade escolhida ao lado dos valores (só texto).
function ecoarUnidade(form, unidade) {
  form.querySelectorAll("[data-eco-unidade]").forEach((eco) => {
    eco.textContent = unidade;
  });
}

// Sugere valores rápidos pela unidade SÓ se todos os campos estiverem vazios:
// nunca sobrescreve o que o usuário digitou (ou o que já estava salvo). O tipo
// marcado pode ter teto (data-maximo, ex.: Contagem até 999): o que passa dele
// não é sugerido.
function sugerirValores(form, sugestoes) {
  if (!sugestoes) return;
  const campos = Array.from(form.querySelectorAll("[data-valor-rapido]"));
  if (campos.some((campo) => campo.value.trim() !== "")) return;
  const tipo = form.querySelector('input[name="tipo"]:checked');
  const maximo = tipo && tipo.dataset.maximo ? Number(tipo.dataset.maximo) : Infinity;
  sugestoes
    .split(" ")
    .filter((valor) => Number(valor) <= maximo)
    .slice(0, campos.length)
    .forEach((valor, i) => {
      campos[i].value = valor;
    });
}

// Folha / modal (docs/UX.md §5.4). Contrato (ver internal/web/views/folha.go):
// - Abrir: elemento FORA da folha com hx-get e hx-target="#folha-conteudo"
//   (views.AlvoFolha). Se a resposta troca de fato #folha-conteudo (swap ≠
//   none), showModal(); se já estava aberta, o foco vai para o [autofocus].
// - Fechar: [data-fechar-folha], Esc, toque no fundo (começado e terminado
//   fora da caixa), evento "fechar-folha" (HX-Trigger do servidor) ou um
//   pedido não-GET iniciado DENTRO dela que volta 2xx, sem HX-Redirect/
//   HX-Location/HX-Refresh, e não troca nada dentro dela (hx-swap="none" +
//   OOB, HX-Reswap: none, 204 ou alvo fora). Um 422 que re-renderiza o
//   conteúdo da folha a mantém aberta.
// - Um pedido iniciado dentro da folha nunca a (re)abre.
// - Erro com a folha aberta: em #folha-erro (role="alert"), ver mostrarErro;
//   limpo a cada pedido iniciado dentro dela e a cada troca do conteúdo.
// - Ao fechar: limpa conteúdo e erro; o foco volta ao gatilho, ou ao elemento
//   com o mesmo id se o gatilho foi trocado (ex.: OOB de um card).
// O estado de cada pedido fica por xhr (o detail.elt do afterSwap é o alvo,
// não quem pediu). Sem JS, o href do gatilho abre a mesma tela como página.
let gatilhoFolha = null;
let idGatilhoFolha = "";
const pedidosFolha = new WeakMap(); // xhr → { elt, dentro, abrir, trocou, fechar }
let fecharPendente = false; // "fechar-folha" chegou na resposta em curso

function folhaAberta() {
  const folha = document.getElementById("folha");
  return folha && folha.open ? folha : null;
}

function fecharFolha() {
  const folha = folhaAberta();
  if (folha) folha.close();
}

function limparErroFolha() {
  const erro = document.getElementById("folha-erro");
  if (erro) erro.replaceChildren();
}

function dentroDaFolha(elemento) {
  return Boolean(elemento && elemento.closest && elemento.closest("#folha"));
}

// Estilo de swap que o htmx vai usar: HX-Reswap, senão o hx-swap herdado,
// senão o padrão (a primeira palavra sem ":" é o estilo).
function estiloDeSwap(elt, sobrescrito) {
  let valor = sobrescrito;
  if (!valor && elt && elt.closest) {
    const comSwap = elt.closest("[hx-swap],[data-hx-swap]");
    if (comSwap) valor = comSwap.getAttribute("hx-swap") || comSwap.getAttribute("data-hx-swap");
  }
  const estilo = (valor || "").split(/\s+/).find((parte) => parte && !parte.includes(":"));
  return estilo || htmx.config.defaultSwapStyle;
}

document.addEventListener("htmx:beforeRequest", (evento) => {
  const { elt, target, xhr } = evento.detail;
  const dentro = dentroDaFolha(elt);
  const abrir = !dentro && Boolean(target && target.id === "folha-conteudo");
  if (xhr) pedidosFolha.set(xhr, { elt, dentro, abrir, trocou: false, fechar: false });
  if (dentro) limparErroFolha();
  if (!abrir) return;
  gatilhoFolha = elt;
  idGatilhoFolha = elt.id || "";
});

// HX-Trigger: fechar-folha chega entre o htmx:beforeOnLoad e o beforeSwap da
// mesma resposta: fecha já e marca o pedido para o afterSwap não reabrir.
document.addEventListener("fechar-folha", () => {
  fecharPendente = true;
  fecharFolha();
});

// HX-Trigger: limpar-dica vem na resposta do 1º check-in (RF-07): a dica
// inline sai, se estiver na página (com histórico antigo ela nem aparece).
document.addEventListener("limpar-dica", () => {
  const dica = document.getElementById("dica-hoje");
  if (dica) dica.remove();
});

document.addEventListener("htmx:beforeOnLoad", () => {
  fecharPendente = false;
});

document.addEventListener("htmx:beforeSwap", (evento) => {
  // detail.elt aqui é o alvo; o estilo vem de quem pediu (info.elt).
  const { xhr, shouldSwap, target, swapOverride } = evento.detail;
  const info = xhr && pedidosFolha.get(xhr);
  if (!info) return;
  if (fecharPendente) info.fechar = true;
  info.trocou = Boolean(shouldSwap && dentroDaFolha(target) && estiloDeSwap(info.elt, swapOverride) !== "none");
});

document.addEventListener("htmx:afterSwap", (evento) => {
  const info = evento.detail.xhr && pedidosFolha.get(evento.detail.xhr);
  const conteudo = document.getElementById("folha-conteudo");
  if (!info || !info.trocou || info.fechar || evento.target !== conteudo) return;
  const folha = document.getElementById("folha");
  if (!folha) return;
  limparErroFolha();
  if (!folha.open) {
    if (info.abrir) folha.showModal(); // já foca o [autofocus]
    return;
  }
  const foco = conteudo.querySelector("[autofocus]");
  if (foco) foco.focus();
});

document.addEventListener("htmx:afterRequest", (evento) => {
  const { xhr, requestConfig } = evento.detail;
  const info = xhr && pedidosFolha.get(xhr);
  if (!info || !info.dentro || info.trocou) return;
  if (xhr.status < 200 || xhr.status >= 300) return;
  if (!requestConfig || requestConfig.verb === "get") return;
  if (["HX-Redirect", "HX-Location", "HX-Refresh"].some((h) => xhr.getResponseHeader(h))) return;
  fecharFolha();
});

// Toque no fundo: o alvo é o próprio <dialog> (o ::backdrop), fora da caixa.
// Só fecha se o toque também COMEÇOU fora: arrastar uma seleção de dentro
// para fora não fecha a folha.
let toqueComecouFora = false;

function foraDaCaixa(folha, evento) {
  if (evento.target !== folha) return false;
  const caixa = folha.getBoundingClientRect();
  return (
    evento.clientX < caixa.left || evento.clientX > caixa.right ||
    evento.clientY < caixa.top || evento.clientY > caixa.bottom
  );
}

document.addEventListener("pointerdown", (evento) => {
  const folha = folhaAberta();
  toqueComecouFora = Boolean(folha && foraDaCaixa(folha, evento));
});

document.addEventListener("click", (evento) => {
  const folha = folhaAberta();
  if (!folha) return;
  if (evento.target === folha) {
    if (toqueComecouFora && foraDaCaixa(folha, evento)) folha.close();
    toqueComecouFora = false;
    return;
  }
  if (evento.target.closest("[data-fechar-folha]")) folha.close();
});

document.addEventListener(
  "close",
  (evento) => {
    const folha = evento.target;
    if (!(folha instanceof HTMLDialogElement) || folha.id !== "folha") return;
    const conteudo = document.getElementById("folha-conteudo");
    if (conteudo) conteudo.replaceChildren();
    limparErroFolha();
    let foco = gatilhoFolha;
    if (!foco || !foco.isConnected) foco = idGatilhoFolha ? document.getElementById(idGatilhoFolha) : null;
    if (foco) foco.focus();
    gatilhoFolha = null;
    idGatilhoFolha = "";
    // Depois de o fundo sair do inert (e do foco voltar ao card).
    if (avisoAdiado) setTimeout(mostrarAvisoAdiado);
  },
  true, // "close" não borbulha: captura no document
);

// Virada do dia (docs/UX.md §5.5). A Hoje leva <body data-hoje="AAAA-MM-DD">
// (a data de São Paulo no servidor). Ao voltar a ficar visível — o PWA vindo
// do segundo plano, a aba de volta, ou a página restaurada do bfcache —, se
// a data em America/Sao_Paulo já é outra, vai para / (hoje), mesmo que
// estivesse em /?data=…: um app aberto ontem não registra no dia errado. Se
// só passou de 30 min no mesmo dia, também recarrega (números velhos), mas
// não com a folha aberta nem com um valor digitado num campo visível: não
// descarta o que o usuário estava fazendo; o próximo visibilitychange
// reavalia. Sem JS, os formulários levam a data exibida e gravam nela.
const PAGINA_VELHA_MS = 30 * 60 * 1000;
const carregadaEm = Date.now();
const formatoDataSaoPaulo = new Intl.DateTimeFormat("en-US", {
  timeZone: "America/Sao_Paulo",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
});

// "AAAA-MM-DD" do instante em São Paulo (formatToParts: não depende da
// ordem que o idioma usa).
function dataEmSaoPaulo(instante) {
  const partes = {};
  formatoDataSaoPaulo.formatToParts(instante).forEach((p) => {
    partes[p.type] = p.value;
  });
  return `${partes.year}-${partes.month}-${partes.day}`;
}

// Algo em andamento que uma recarga perderia: a folha aberta ou um campo de
// valor visível com algo digitado.
function temEdicaoEmCurso() {
  if (folhaAberta()) return true;
  return Array.from(document.querySelectorAll('input[name="valor"]:not([type="hidden"])')).some(
    (campo) => campo.value.trim() !== "" && campo.getClientRects().length > 0,
  );
}

// Devolve true se está saindo da página.
function conferirViradaDoDia() {
  const hoje = document.body && document.body.dataset.hoje;
  if (!hoje || document.visibilityState !== "visible") return false;
  const agora = Date.now();
  const virou = dataEmSaoPaulo(new Date(agora)) !== hoje;
  if (!virou && (agora - carregadaEm <= PAGINA_VELHA_MS || temEdicaoEmCurso())) return false;
  window.location.replace("/");
  return true;
}

document.addEventListener("visibilitychange", conferirViradaDoDia);

// Gravações e bfcache (docs/UX.md §5.8). O navegador pode restaurar uma
// página congelada, com dados de antes de uma gravação feita em outra tela
// (o Chrome e o Firefox fazem isso até com Cache-Control: no-store). O
// localStorage guarda um id sorteado da última gravação enviada, e cada página
// guarda o que já mostra; ao voltar do bfcache com outro id, recarrega. É
// localStorage, e não sessionStorage, porque no Firefox a página restaurada não
// vê o que as seguintes gravaram no sessionStorage. Por isso vale também a
// gravação de outra aba. É id, e não contagem: com o desconto abaixo, uma
// contagem poderia voltar a um número já visto e esconder a gravação de outra
// aba.
//
// Marca no envio, e não na resposta: quem volta com o pedido em voo cancela a
// resposta, mas o servidor pode já ter gravado. Um envio recusado custa só uma
// recarga a mais; um que falhou por falta de rede é desfeito, senão voltar
// trocaria a tela guardada pela /offline.
// A página recarregada não vem do bfcache, então não há recarga em série. Sem
// localStorage o id é sempre "" e nada recarrega.
const CHAVE_GRAVACAO = "checkin:gravacao";

function lerLocal(chave) {
  try {
    return window.localStorage.getItem(chave) || "";
  } catch {
    return "";
  }
}

// Devolve false se não deu para guardar (bloqueado ou cheio).
function guardarLocal(chave, valor) {
  try {
    window.localStorage.setItem(chave, valor);
    return true;
  } catch {
    return false;
  }
}

// Uma lista em JSON; vazia se não há ou se não dá para ler.
function lerListaLocal(chave) {
  try {
    const lista = JSON.parse(lerLocal(chave));
    return Array.isArray(lista) ? lista : [];
  } catch {
    return [];
  }
}

function marcarGravacao() {
  const id = `${Date.now()}-${Math.random()}`;
  guardarLocal(CHAVE_GRAVACAO, id);
  return id;
}

let gravacaoNaTela = lerLocal(CHAVE_GRAVACAO);

// Formulário comum, sem htmx (ex.: criar chave de conexão).
window.addEventListener("submit", (evento) => {
  if (!evento.defaultPrevented && evento.target.method === "post") marcarGravacao();
});

// Pedidos do htmx. Sem HX-Redirect, a resposta já deixou esta página em dia,
// se não há outra em voo nem gravação de outra aba no meio; com ele, ou sem
// resposta, ela ficou velha. Pedidos simultâneos formam um lote: só se todos
// falharem por rede, e ninguém gravou depois, volta o id de antes dele. Os
// eventos são os do próprio xhr, que chegam mesmo se quem pediu já saiu do DOM
// (ex.: folha fechada com o pedido em voo).
let gravacoesEmVoo = 0;
let ultimaGravacao = ""; // a última marcada por esta página
let antesDoLote = "";
let loteFalhou = false;

document.addEventListener("htmx:beforeSend", (evento) => {
  const { xhr, requestConfig } = evento.detail;
  if (requestConfig.verb === "get") return;
  const atual = lerLocal(CHAVE_GRAVACAO);
  if (gravacoesEmVoo === 0) loteFalhou = true;
  if (gravacoesEmVoo === 0 || atual !== ultimaGravacao) antesDoLote = atual;
  ultimaGravacao = marcarGravacao();
  gravacoesEmVoo++;
  const concluir = (falhou) => {
    gravacoesEmVoo--;
    if (!falhou) loteFalhou = false;
    if (gravacoesEmVoo > 0) return;
    if (loteFalhou) {
      if (lerLocal(CHAVE_GRAVACAO) === ultimaGravacao) guardarLocal(CHAVE_GRAVACAO, antesDoLote);
    } else if (antesDoLote === gravacaoNaTela && !xhr.getResponseHeader("HX-Redirect")) {
      gravacaoNaTela = ultimaGravacao;
    }
  };
  xhr.addEventListener("load", () => concluir(false));
  xhr.addEventListener("error", () => concluir(true));
});

// Algo alterado e não salvo em Nova ou Editar.
function temRascunho() {
  return Array.from(document.querySelectorAll("[data-form-pagina] :is(input, textarea)")).some((campo) =>
    campo.type === "radio" || campo.type === "checkbox"
      ? campo.checked !== campo.defaultChecked
      : campo.value !== campo.defaultValue,
  );
}

// A recarga não apaga o que foi digitado no formulário de atividade. Devolve
// true se está recarregando.
function recarregarSeVelha() {
  if (gravacaoNaTela === lerLocal(CHAVE_GRAVACAO) || temRascunho()) return false;
  window.location.reload();
  return true;
}

// Um listener só, e no máximo uma navegação: quem está saindo da página não
// recarrega nem mostra o aviso guardado, que fica para a página que chegar.
window.addEventListener("pageshow", (evento) => {
  if (pularExcluida(evento)) return;
  if (evento.persisted && (conferirViradaDoDia() || recarregarSeVelha())) return;
  mostrarAvisoGuardado();
});

// Calendário da página da atividade (docs/UX.md §3.4 e §7): roving
// tabindex. Só um dia (link, até hoje) fica no Tab: o último focado, senão
// hoje, senão o 1º dia do mês; as setas andam entre os dias (←/→ um dia,
// ↑/↓ uma semana), Home/End vão ao começo/fim da semana e PageUp/PageDown
// ao mesmo dia no mês anterior/seguinte. Passar do mês (setas ou PageUp/
// PageDown) usa o ‹ mês › (htmx, hx-push-url) e, depois da troca, o foco
// vai para o dia pedido (ou o mais próximo com link). Dia futuro não tem
// link: a seta não sai do lugar. Sem JS, nada disso: Tab passa por todos.
let idDiaCalendario = ""; // id ("dia-AAAA-MM-DD") do último dia focado
// "AAAA-MM-DD" a focar depois de trocar o mês. Só vale durante o
// seta.click() de irParaData: o htmx:beforeRequest (síncrono) o prende ao
// xhr do pedido. Um pedido que falha (sem rede, 4xx/5xx, abortado) leva a
// data junto e não deixa resto para um clique seguinte no ‹ mês ›.
let dataDiaPendente = "";
const datasPorPedidoMes = new WeakMap(); // xhr → "AAAA-MM-DD"

function diasDoCalendario(tabela) {
  return Array.from(tabela.querySelectorAll('a.dia[id^="dia-"]'));
}

function prepararCalendario(raiz) {
  if (!raiz.querySelectorAll) return;
  const tabelas = raiz.matches && raiz.matches(".calendario-tabela") ? [raiz] : raiz.querySelectorAll(".calendario-tabela");
  tabelas.forEach((tabela) => {
    const dias = diasDoCalendario(tabela);
    const atual =
      dias.find((d) => d.id === idDiaCalendario) ||
      dias.find((d) => d.getAttribute("aria-current") === "date") ||
      dias[0];
    dias.forEach((d) => {
      d.tabIndex = d === atual ? 0 : -1;
    });
  });
}

document.addEventListener("DOMContentLoaded", () => prepararCalendario(document));
document.addEventListener("htmx:load", (evento) => prepararCalendario(evento.detail.elt));

document.addEventListener("focusin", (evento) => {
  const dia = evento.target.closest && evento.target.closest(".calendario-tabela a.dia");
  if (!dia) return;
  idDiaCalendario = dia.id;
  diasDoCalendario(dia.closest(".calendario-tabela")).forEach((d) => {
    d.tabIndex = d === dia ? 0 : -1;
  });
});

// "AAAA-MM-DD" ± n dias (em UTC: sem horário de verão no meio).
function somarDias(data, n) {
  const d = new Date(data + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

// O mesmo dia em outro mês; dia 31 num mês de 30 vira o último dia.
function somarMeses(data, n) {
  const [ano, mes, dia] = data.split("-").map(Number);
  const ultimo = new Date(Date.UTC(ano, mes - 1 + n + 1, 0)).getUTCDate();
  return new Date(Date.UTC(ano, mes - 1 + n, Math.min(dia, ultimo))).toISOString().slice(0, 10);
}

function focarDia(dia) {
  dia.focus(); // o focusin move o tabindex
}

// Leva o foco à data; se ela é de outro mês, troca o mês pelo ‹ mês ›
// (se existe: não há seta além do mês atual nem antes de 2000-01).
function irParaData(origem, data) {
  const alvo = document.getElementById("dia-" + data);
  if (alvo && alvo.matches("a.dia")) {
    focarDia(alvo);
    return;
  }
  const mesAtual = origem.id.slice(4, 11);
  const mesAlvo = data.slice(0, 7);
  if (mesAlvo === mesAtual) return; // dia futuro deste mês: fica
  const seta = document.getElementById(mesAlvo < mesAtual ? "mes-anterior" : "mes-proximo");
  if (!seta || !(seta.getAttribute("href") || "").endsWith("mes=" + mesAlvo)) return;
  dataDiaPendente = data;
  try {
    seta.click();
  } finally {
    dataDiaPendente = "";
  }
}

document.addEventListener("htmx:beforeRequest", (evento) => {
  const { elt, xhr } = evento.detail;
  const data = dataDiaPendente;
  dataDiaPendente = "";
  if (data && xhr && elt && elt.hasAttribute && elt.hasAttribute("data-nav-mes")) {
    datasPorPedidoMes.set(xhr, data);
  }
});

document.addEventListener("keydown", (evento) => {
  if (evento.altKey || evento.ctrlKey || evento.metaKey || evento.shiftKey) return;
  const dia = evento.target.closest && evento.target.closest(".calendario-tabela a.dia");
  if (!dia) return;
  const data = dia.id.slice(4);
  const linha = () => Array.from(dia.closest("tr").querySelectorAll("a.dia"));
  let destino = "";
  switch (evento.key) {
    case "ArrowLeft": destino = somarDias(data, -1); break;
    case "ArrowRight": destino = somarDias(data, 1); break;
    case "ArrowUp": destino = somarDias(data, -7); break;
    case "ArrowDown": destino = somarDias(data, 7); break;
    case "Home": destino = linha()[0].id.slice(4); break;
    case "End": destino = linha().at(-1).id.slice(4); break;
    case "PageUp": destino = somarMeses(data, -1); break;
    case "PageDown": destino = somarMeses(data, 1); break;
    default: return;
  }
  evento.preventDefault();
  irParaData(dia, destino);
});

// O ‹ mês › troca o corpo e, por OOB, o título (aria-live) e as setas.
// Vindo do teclado num dia (acima), o foco vai para o dia pedido ou o mais
// próximo com link. Se a seta usada deixa de existir (mês atual ou
// 2000-01), o foco iria para o <body>: vai para o título do mês (o <summary>
// do seletor), e o mês novo é anunciado. Vindo do seletor ou do "Ir para"
// (#142), o painel fecha e o foco também vai para o título.
document.addEventListener("htmx:afterSettle", (evento) => {
  const elt = evento.detail.requestConfig && evento.detail.requestConfig.elt;
  if (!elt || !elt.hasAttribute || !elt.hasAttribute("data-nav-mes")) return;
  const xhr = evento.detail.xhr;
  const pendente = xhr ? datasPorPedidoMes.get(xhr) : "";
  if (xhr) datasPorPedidoMes.delete(xhr);
  if (pendente) {
    const tabela = document.querySelector(".calendario-tabela");
    const dias = tabela ? diasDoCalendario(tabela) : [];
    const antes = dias.filter((d) => d.id.slice(4) <= pendente);
    const dia = antes.length > 0 ? antes[antes.length - 1] : dias[0];
    if (dia) {
      focarDia(dia);
      return;
    }
  }
  const seletor = document.getElementById("seletor-mes");
  if (seletor) seletor.open = false;
  const ativo = document.activeElement;
  const seta = elt.id === "mes-anterior" || elt.id === "mes-proximo";
  if (seta && ativo && ativo !== document.body && ativo.isConnected) return;
  const titulo = document.getElementById("abrir-seletor-mes");
  if (titulo) titulo.focus();
});

// Seletor de mês (#142, <details>): escolher um mês fecha o painel (acima) e
// o foco fica no título; o mês já exibido só fecha (não empilha a mesma URL).
// O ‹ ano › troca só o painel: o foco volta à seta usada (e o ano novo é
// anunciado na região viva fora do painel) ou, se ela some (2000 ou o ano de
// hoje), vai ao ano, que é lido pelo foco. Esc fecha e leva o foco ao título,
// menos com uma folha/diálogo aberto por cima; tocar fora fecha. Fechar sem
// escolher volta o painel ao ano do mês exibido. O htmx guarda a página no
// histórico antes de trocar o mês: com o painel fechado, o voltar não o reabre.
function fecharSeletorMes(focar) {
  const seletor = document.getElementById("seletor-mes");
  if (!seletor || !seletor.open) return false;
  seletor.open = false;
  if (focar) seletor.querySelector("summary").focus();
  return true;
}

let painelOriginal = null; // o painel ao abrir; null depois de escolher um mês

document.addEventListener(
  "toggle",
  (evento) => {
    const seletor = evento.target;
    if (!seletor || seletor.id !== "seletor-mes") return;
    const painel = document.getElementById("seletor-mes-painel");
    if (seletor.open) {
      painelOriginal = painel.innerHTML;
    } else if (painelOriginal !== null && painel.innerHTML !== painelOriginal) {
      painel.innerHTML = painelOriginal;
      htmx.process(painel);
    }
    if (!seletor.open) {
      painelOriginal = null;
      limparAvisoAno();
    }
  },
  true,
);

// A região viva só anuncia se o texto muda: vazia, o mesmo ano é lido de novo.
function limparAvisoAno() {
  const aviso = document.getElementById("seletor-ano-aviso");
  if (aviso) aviso.textContent = "";
}

// A resposta do ‹ ano › que chega com o seletor já fechado é descartada.
document.addEventListener("htmx:beforeSwap", (evento) => {
  const alvo = evento.detail.target;
  if (!alvo || alvo.id !== "seletor-mes-painel") return;
  if (!document.getElementById("seletor-mes").open) evento.detail.shouldSwap = false;
});

document.addEventListener("htmx:oobAfterSwap", (evento) => {
  if (evento.detail.target && evento.detail.target.id === "seletor-mes-painel") painelOriginal = null;
});

document.addEventListener("htmx:afterSettle", (evento) => {
  const elt = evento.detail.requestConfig && evento.detail.requestConfig.elt;
  if (!elt || !elt.hasAttribute || !elt.hasAttribute("data-nav-ano")) return;
  const seta = document.getElementById(elt.id);
  if (seta) {
    seta.focus();
    const aviso = document.getElementById("seletor-ano-aviso");
    const ano = document.getElementById("seletor-ano");
    if (aviso && ano) aviso.textContent = ano.textContent;
  } else {
    const ano = document.getElementById("seletor-ano");
    if (ano) ano.focus();
    limparAvisoAno();
  }
});

document.addEventListener("click", (evento) => {
  const exibido = evento.target.closest && evento.target.closest("#seletor-mes [data-fechar-seletor]");
  if (exibido) {
    evento.preventDefault();
    fecharSeletorMes(true);
  } else if (evento.target.closest && !evento.target.closest("#seletor-mes")) {
    fecharSeletorMes(false);
  }
});

document.addEventListener("keydown", (evento) => {
  if (evento.key !== "Escape" || evento.defaultPrevented) return;
  if (document.querySelector("dialog[open]")) return; // o Esc é da folha/diálogo
  if (fecharSeletorMes(true)) evento.preventDefault();
});

document.addEventListener("htmx:beforeHistorySave", () => fecharSeletorMes(false));

// Editor de dia (docs/UX.md §3.5): os valores rápidos da Quantidade somam
// no campo "Total do dia" (não gravam: o [Salvar] grava o total). O grupo
// [data-somas="<id do campo>"] nasce hidden e só aparece com JS; sem JS,
// digita-se o total. O campo vazio conta como 0; o que o servidor recusaria
// (domain.LerTotalDia) fica como foi digitado, com a mesma mensagem dele no
// #<id do campo>-erro e o foco no campo.
function prepararSomas(raiz) {
  if (!raiz.querySelectorAll) return;
  raiz.querySelectorAll("[data-somas]").forEach((grupo) => {
    grupo.hidden = false;
  });
}

document.addEventListener("DOMContentLoaded", () => prepararSomas(document));
document.addEventListener("htmx:load", (evento) => prepararSomas(evento.detail.elt));

// Espelha domain.ParseCentesimos, só com inteiros: um único separador, ","
// ou ".", é sempre decimal, com até 2 casas ("5,2", "5.2"; "1.000" é erro de
// casas); milhar só com os dois separadores e grupos de 3 ("1.250,5"). Sem
// sinal, expoente, hexadecimal ou parte vazia (",5", "5,"). Até 12 dígitos
// inteiros, sem contar zeros à esquerda. Devolve { valor } em centésimos ou
// { erro }: "numero", "casas" ou "grande".
const MAX_DIGITOS_INTEIROS = 12;

// Como strings.TrimSpace (trim() difere em U+0085 e U+FEFF).
function apararEspacos(texto) {
  return texto.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, "");
}

function lerCentesimos(texto) {
  const partes = /^([0-9]+|[1-9][0-9]{0,2}(?:\.[0-9]{3})+(?=,))(?:[.,]([0-9]+))?$/.exec(apararEspacos(texto));
  if (!partes) return { erro: "numero" };
  const inteira = partes[1].replaceAll(".", "").replace(/^0+/, "");
  const fracao = partes[2] || "";
  if (fracao.length > 2) return { erro: "casas" };
  if (inteira.length > MAX_DIGITOS_INTEIROS) return { erro: "grande" };
  // Até 14 dígitos: cabe exato num inteiro do JS.
  return { valor: parseInt(inteira + fracao.padEnd(2, "0"), 10) };
}

// O inverso, como domain.Centesimos.Entrada: "1250", "1250,5", "0,25".
function formatarEntrada(centesimos) {
  const inteiro = Math.floor(centesimos / 100);
  const fracao = centesimos % 100;
  if (fracao === 0) return String(inteiro);
  return `${inteiro},${String(fracao).padStart(2, "0").replace(/0$/, "")}`;
}

// O erro do "Total do dia": o <p> já vem no HTML (hidden sem erro), o mesmo
// do 422 do servidor.
function mostrarErroTotal(campo, mensagem) {
  const erro = document.getElementById(campo.id + "-erro");
  if (!erro) return;
  erro.textContent = mensagem;
  erro.hidden = false;
  campo.setAttribute("aria-invalid", "true");
  campo.setAttribute("aria-describedby", erro.id);
}

function limparErroTotal(campo) {
  const erro = document.getElementById(campo.id + "-erro");
  if (!erro || erro.hidden) return;
  erro.hidden = true;
  erro.textContent = "";
  campo.removeAttribute("aria-invalid");
  campo.removeAttribute("aria-describedby");
}

document.addEventListener("input", (evento) => {
  if (evento.target.id === "total-dia") limparErroTotal(evento.target);
});

document.addEventListener("click", (evento) => {
  const chip = evento.target.closest("[data-somar]");
  const grupo = chip && chip.closest("[data-somas]");
  const campo = grupo && document.getElementById(grupo.dataset.somas);
  if (!campo) return;
  const maximo = Number(grupo.dataset.maximo);
  const eco = grupo.querySelector("[data-eco-total]");
  const lido = apararEspacos(campo.value) === "" ? { valor: 0 } : lerCentesimos(campo.value);
  if (lido.erro || lido.valor > maximo) {
    const { erroNumero, erroCasas, erroIntervalo } = grupo.dataset;
    mostrarErroTotal(campo, { numero: erroNumero, casas: erroCasas }[lido.erro] || erroIntervalo);
    if (eco) eco.textContent = "";
    campo.focus();
    return;
  }
  campo.value = formatarEntrada(Math.min(lido.valor + lerCentesimos(chip.dataset.somar).valor, maximo));
  // Também limpa o erro anterior (acima).
  campo.dispatchEvent(new Event("input", { bubbles: true }));
  // O foco fica no chip (vários toques seguidos); o total é anunciado.
  if (eco) eco.textContent = `Total do dia: ${campo.value} ${grupo.dataset.unidade || ""}`.trim();
});

// [Copiar] da chave de conexão (docs/UX.md §3.9.2). O botão nasce hidden
// (sem JS, seleciona-se o <input readonly> e copia-se pelo sistema) e só
// aparece se a Clipboard API existe (contexto seguro). data-copiar é o id do
// campo; data-copiado, o texto anunciado em #avisos.
function prepararCopiar(raiz) {
  if (!raiz.querySelectorAll || !navigator.clipboard || !navigator.clipboard.writeText) return;
  raiz.querySelectorAll("[data-copiar]").forEach((botao) => {
    botao.hidden = false;
  });
}

document.addEventListener("DOMContentLoaded", () => prepararCopiar(document));
document.addEventListener("htmx:load", (evento) => prepararCopiar(evento.detail.elt));

document.addEventListener("click", (evento) => {
  const botao = evento.target.closest("[data-copiar]");
  const campo = botao && document.getElementById(botao.dataset.copiar);
  if (!campo) return;
  navigator.clipboard.writeText(campo.value).then(
    () => mostrarAviso(botao.dataset.copiado || "Copiado.", "sucesso"),
    () => {
      campo.focus();
      campo.select();
      mostrarAviso("Não deu para copiar. O texto está selecionado: copie pelo sistema.", "erro");
    },
  );
});

// Troca de aba (docs/UX.md §5.7): a aba tocada já aparece marcada enquanto a
// página dela não chega. Só visual (o CSS lê data-pendente no link e
// data-navegando no <nav>): o aria-current continua na página que está na
// tela. A última tocada vence; tocar em outro link comum desfaz. O click não
// dispara no botão do meio nem no "abrir em nova aba"; com Ctrl/Cmd/Shift/Alt
// o link abre fora daqui. No window, para rodar depois de quem chama
// preventDefault (htmx).
let sinalNavegacao = null; // AbortSignal da navegação que a aba pendente espera

function desmarcarAbaPendente() {
  sinalNavegacao = null;
  document.querySelectorAll("[data-pendente]").forEach((aba) => aba.removeAttribute("data-pendente"));
  document.querySelectorAll("[data-navegando]").forEach((nav) => nav.removeAttribute("data-navegando"));
}

window.addEventListener("click", (evento) => {
  if (evento.defaultPrevented || evento.ctrlKey || evento.metaKey || evento.shiftKey || evento.altKey) return;
  const link = evento.target.closest && evento.target.closest("a[href]");
  if (!link) return;
  desmarcarAbaPendente();
  if (!link.matches(".aba-topo, .aba-inferior")) return;
  link.setAttribute("data-pendente", "");
  link.closest("nav").setAttribute("data-navegando", "");
});

// Navegação cancelada (Parar do navegador, Esc): só a Navigation API avisa,
// pelo signal. O de uma navegação trocada por outra mais nova é ignorado. Sem
// a API, a marca fica até o próximo toque num link ou a próxima página.
if (window.navigation) {
  window.navigation.addEventListener("navigate", (evento) => {
    if (evento.destination.sameDocument || !document.querySelector("[data-pendente]")) return;
    const sinal = evento.signal;
    sinalNavegacao = sinal;
    sinal.addEventListener("abort", () => {
      if (sinal === sinalNavegacao) desmarcarAbaPendente();
    });
  });
}

// Página restaurada do bfcache: volta como foi congelada, com a marca.
window.addEventListener("pageshow", (evento) => {
  if (evento.persisted) desmarcarAbaPendente();
});

// Histórico do formulário de atividade (docs/UX.md §5.8): Nova e Editar
// ([data-form-pagina]) ocupam uma entrada só e somem dela ao sair, para o
// voltar do navegador não reabrir um formulário cancelado ou já salvo. Com a
// Navigation API, sair volta para a tela anterior, quando ela serve; sem a
// API, ou sem essa tela, a entrada é trocada pelo destino fixo.

// As telas do app para onde dá para voltar. O resto fica de fora: formulários,
// confirmações, folhas abertas como página, /entrar, /offline. Tela nova do
// app entra aqui (internal/web/historico_test.go cobra).
const TELAS = /^\/(atividades(\/arquivadas|\/resumo|\/[0-9]+(\/semanas)?)?|conta(\/assistentes)?|novidades|admin)?$/;

// Caminhos das últimas atividades excluídas neste navegador ("/atividades/7"):
// as páginas delas que sobraram no histórico dariam 404. Os ids não são
// reaproveitados.
const CHAVE_EXCLUIDAS = "checkin:excluidas";
const MAX_EXCLUIDAS = 50;

function marcarExcluida(caminho) {
  const outras = lerListaLocal(CHAVE_EXCLUIDAS).filter((excluida) => excluida !== caminho);
  guardarLocal(CHAVE_EXCLUIDAS, JSON.stringify([...outras, caminho].slice(-MAX_EXCLUIDAS)));
}

function ehExcluida(caminho) {
  return lerListaLocal(CHAVE_EXCLUIDAS).some((excluida) => caminho === excluida || caminho.startsWith(excluida + "/"));
}

// A entrada mais próxima, para trás, que é uma tela do app; null se não há ou
// sem a Navigation API. entries() só tem entradas da mesma origem.
function telaAnterior() {
  const atual = window.navigation && window.navigation.currentEntry;
  if (!atual) return null;
  return (
    window.navigation
      .entries()
      .slice(0, atual.index)
      .findLast((entrada) => {
        if (!entrada.url) return false;
        const { pathname } = new URL(entrada.url);
        return TELAS.test(pathname) && !ehExcluida(pathname);
      }) || null
  );
}

// A mesma tela é o mesmo caminho com a mesma query, fora mes, seletor e aviso: a página
// da atividade mostra o que foi salvo em qualquer mês do calendário. Já
// /?data=… não é a Hoje de hoje, onde a atividade criada aparece.
function mesmaTela(a, b) {
  const normalizar = (endereco) => {
    const url = new URL(endereco, window.location.href);
    url.searchParams.delete("mes");
    url.searchParams.delete("seletor");
    url.searchParams.delete("aviso");
    url.searchParams.sort();
    return url.pathname + "?" + url.searchParams;
  };
  return normalizar(a) === normalizar(b);
}

// Volta até a entrada. Se não der (a entrada sumiu, a navegação foi
// interrompida), troca a página pelo destino fixo, para ninguém ficar preso no
// formulário; menos se outra navegação já começou: a pessoa foi para outro
// lugar, usou o gesto de voltar ou tocou de novo (vale a última volta).
let ultimaVolta = null;

function voltarPara(entrada, destino) {
  const volta = {};
  ultimaVolta = volta;
  let propria = true; // o próximo navigate para a entrada é o desta chamada
  let outraNavegacao = false;
  const observar = (evento) => {
    if (propria && evento.navigationType === "traverse" && evento.destination.key === entrada.key) propria = false;
    else outraNavegacao = true;
  };
  window.navigation.addEventListener("navigate", observar);
  const { committed, finished } = window.navigation.traverseTo(entrada.key);
  committed.catch(() => {}); // a mesma falha chega em finished
  finished
    .catch(() => {
      if (outraNavegacao || volta !== ultimaVolta) return;
      retirarAvisos([entrada.key]);
      window.location.replace(destino);
    })
    .finally(() => window.navigation.removeEventListener("navigate", observar));
}

// Avisos para as telas a que se volta: elas já estão no histórico, sem o
// ?aviso= do servidor na URL. Cada um vai com a chave da entrada, que é única
// entre as abas: só aparece nela, e outra aba não o mostra nem apaga. O que não
// chega a aparecer (a pessoa foi para outro lugar) sai na próxima tela da aba
// ou, se ela foi fechada, em 5 min. Só o texto fixo do aviso, sem dado da
// pessoa.
const CHAVE_AVISOS = "checkin:avisos";
const VALIDADE_AVISO_MS = 5 * 60 * 1000;

function lerAvisos() {
  const agora = Date.now();
  return lerListaLocal(CHAVE_AVISOS).filter(({ em }) => em <= agora && agora - em < VALIDADE_AVISO_MS);
}

function guardarAviso(entrada, mensagem) {
  const outros = lerAvisos().filter((aviso) => aviso.entrada !== entrada);
  return guardarLocal(CHAVE_AVISOS, JSON.stringify([...outros, { entrada, mensagem, em: Date.now() }]));
}

// Tira da lista os avisos dessas entradas e os vencidos.
function retirarAvisos(entradas) {
  if (!lerLocal(CHAVE_AVISOS)) return;
  guardarLocal(CHAVE_AVISOS, JSON.stringify(lerAvisos().filter((aviso) => !entradas.includes(aviso.entrada))));
}

// Inserido depois da carga, o leitor de tela o anuncia. A /offline não o
// mostra nem descarta: quando a rede volta, ela recarrega a tela pedida.
function mostrarAvisoGuardado() {
  const atual = window.navigation && window.navigation.currentEntry;
  if (!atual || document.body.hasAttribute("data-offline")) return;
  const aviso = lerAvisos().find(({ entrada }) => entrada === atual.key);
  // Também os das outras entradas desta aba: a pessoa não chegou a elas.
  retirarAvisos(window.navigation.entries().map(({ key }) => key));
  if (aviso && TELAS.test(window.location.pathname)) mostrarAviso(aviso.mensagem, "sucesso");
}

// O voltar (ou o avançar) chegou à página de uma atividade excluída, que
// ficou no histórico de uma visita anterior: segue para a tela antes dela.
// Devolve true se está saindo da página.
function pularExcluida(evento) {
  if (!window.navigation || !ehExcluida(window.location.pathname)) return false;
  const [carga] = performance.getEntriesByType("navigation");
  if (!evento.persisted && !(carga && carga.type === "back_forward")) return false;
  const tela = telaAnterior();
  if (tela) voltarPara(tela, "/atividades");
  else window.location.replace("/atividades");
  return true;
}

// Links [data-substituir] (Cancelar, modelos, "Criar do zero"): o clique
// simples troca a entrada em vez de empilhar outra. Cancelar ([data-cancelar])
// volta para a tela anterior, se há uma: o mesmo dia da Hoje, o mesmo mês do
// calendário. No window, depois do listener da aba pendente, que ignora clique
// com preventDefault.
window.addEventListener("click", (evento) => {
  if (evento.defaultPrevented || evento.ctrlKey || evento.metaKey || evento.shiftKey || evento.altKey) return;
  const link = evento.target.closest && evento.target.closest("a[data-substituir]");
  if (!link) return;
  evento.preventDefault();
  const tela = link.hasAttribute("data-cancelar") ? telaAnterior() : null;
  if (tela) voltarPara(tela, link.href);
  else window.location.replace(link.href);
});

// "‹ {nome}" de Últimas semanas ([data-voltar-atividade], #147): o href é a
// página da atividade no mês atual. Se a tela anterior é a mesma atividade,
// em qualquer mês (mesmaTela ignora mes e seletor), volta para ela, sem
// entrada nova no histórico; senão, segue o link. Sem JS, o href.
window.addEventListener("click", (evento) => {
  if (evento.defaultPrevented || evento.ctrlKey || evento.metaKey || evento.shiftKey || evento.altKey) return;
  const link = evento.target.closest && evento.target.closest("a[data-voltar-atividade]");
  if (!link) return;
  const tela = telaAnterior();
  if (!tela || !mesmaTela(tela.url, link.href)) return;
  evento.preventDefault();
  voltarPara(tela, link.href);
});

// HX-Redirect (salvar, arquivar, excluir; também 401 de sessão expirada e 409
// de arquivada): o htmx empilharia uma entrada com location.href. Cancelar o
// evento pula só o tratamento da resposta, que nesse caso é apenas o
// redirecionamento. keepIndicators é o que o próprio htmx marca ao
// redirecionar: o botão (hx-disabled-elt) segue desabilitado até a página
// trocar, sem janela para um segundo envio. É um campo interno do htmx
// 2.0.11: conferir ao atualizar (make atualizar-htmx).
//
// Volta para a tela anterior em vez de trocar a entrada se ela já é o destino
// (senão ficaria repetida) ou se a atividade foi excluída (data-exclui é o
// caminho dela): aí, a tela de onde ela foi aberta. A tela aparece em dia: vem
// da rede ou, restaurada do bfcache, recarrega pelo id da última gravação. O
// ?aviso= do destino vira o data-aviso-destino do formulário, guardado para
// ela. Se este envio não ficou marcado (sem localStorage), ela não recarregaria:
// troca a entrada.
function substituirNoRedirect(evento) {
  const { xhr, elt } = evento.detail;
  const destino = xhr.getResponseHeader("HX-Redirect");
  if (!destino) return;
  evento.preventDefault();
  evento.detail.keepIndicators = true;
  const excluiu = xhr.status === 200 && elt.dataset.exclui;
  const tela = telaAnterior();
  const serve = tela && (excluiu || mesmaTela(tela.url, destino));
  const marcada = lerLocal(CHAVE_GRAVACAO) !== gravacaoNaTela;
  const mensagem = new URL(destino, window.location.href).searchParams.has("aviso") ? elt.dataset.avisoDestino : "";
  if (serve && marcada && (!mensagem || guardarAviso(tela.key, mensagem))) voltarPara(tela, destino);
  else window.location.replace(destino);
}

// Exclusão que deu certo, em Editar ou em Arquivadas.
function anotarExclusao(evento) {
  if (evento.detail.xhr.status === 200) marcarExcluida(evento.detail.elt.dataset.exclui);
}

// No próprio elemento, e não no document: com a folha de exclusão fechada
// durante o pedido, o formulário dela sai do DOM e o evento não borbulha. A
// exclusão é anotada antes: a busca da tela anterior já pula a página dela.
document.addEventListener("htmx:beforeRequest", (evento) => {
  const { elt } = evento.detail;
  if (elt.dataset.exclui) elt.addEventListener("htmx:beforeOnLoad", anotarExclusao);
  if (document.querySelector("[data-form-pagina]")) elt.addEventListener("htmx:beforeOnLoad", substituirNoRedirect);
});

// PWA (docs/UX.md §8 e §3.11). O service worker (/sw.js, na raiz) só guarda
// os assets com ?v= e a /offline; sem rede, a navegação mostra a /offline.
if ("serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch(() => {
      // Sem service worker o app funciona igual, só sem a /offline.
    });
  });
}

// Faixa de conexão (#faixa-conexao, role="status"): vazia com rede (o CSS a
// esconde); com texto ao ficar offline; "Conexão de volta." por 3 s ao
// voltar. Na /offline (<body data-offline>), a volta da rede recarrega a
// página: a URL ainda é a que se tentou abrir.
// A /offline não tem a faixa (a página já diz que não há rede).
const DURACAO_FAIXA_ONLINE = 3000;
const TEXTO_FAIXA_OFFLINE = "Você está sem internet. Os check-ins não serão salvos até a conexão voltar.";
let timerFaixa = null;

function atualizarFaixa(texto) {
  const faixa = document.getElementById("faixa-conexao");
  if (!faixa) return;
  clearTimeout(timerFaixa);
  faixa.textContent = texto;
}

// Faixa conforme navigator.onLine agora: na carga e na volta do bfcache
// (a página congelada perdeu os eventos online/offline).
function sincronizarFaixa() {
  atualizarFaixa(navigator.onLine === false ? TEXTO_FAIXA_OFFLINE : "");
}

window.addEventListener("offline", () => atualizarFaixa(TEXTO_FAIXA_OFFLINE));

window.addEventListener("online", () => {
  if (document.body && document.body.hasAttribute("data-offline")) {
    // Fallback do service worker: a URL é a que se tentou abrir, recarrega.
    // A /offline aberta direto vai para a Hoje.
    if (window.location.pathname === "/offline") window.location.replace("/");
    else window.location.reload();
    return;
  }
  atualizarFaixa("Conexão de volta.");
  timerFaixa = setTimeout(() => atualizarFaixa(""), DURACAO_FAIXA_ONLINE);
});

document.addEventListener("DOMContentLoaded", sincronizarFaixa);
window.addEventListener("pageshow", (evento) => {
  if (evento.persisted) sincronizarFaixa();
});
