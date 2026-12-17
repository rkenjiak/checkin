// Comportamentos globais pequenos. Scripts inline são bloqueados pela CSP,
// então tudo que for JS próprio fica aqui.

// Respostas de erro do servidor (4xx/5xx não tratadas) não são trocadas na
// página pelo htmx; mostramos um aviso para o usuário não ficar sem retorno.
document.addEventListener("htmx:responseError", (evento) => {
  const status = evento.detail.xhr.status;
  const mensagem =
    status === 404
      ? "Não encontrado. Talvez já tenha sido excluído — recarregue a página."
      : "Algo deu errado. Tente de novo em instantes.";
  mostrarAviso(mensagem, "erro");
});

document.addEventListener("htmx:sendError", () => {
  mostrarAviso("Sem conexão com o servidor.", "erro");
});

// Avisos (docs/UX.md §5.2): região única #avisos (role="status"); erros no
// filho #avisos-erro (role="alert"). Um aviso por vez; info/sucesso somem em
// 5 s (pausa com o ponteiro ou o foco dentro); erro só some ao fechar.
const DURACAO_AVISO = 5000;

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
  aviso._timer = setTimeout(() => {
    if (aviso.matches(":hover, :focus-within")) {
      agendarFechamento(aviso);
      return;
    }
    fecharAviso(aviso);
  }, DURACAO_AVISO);
}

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

// Aviso que chegou por OOB numa resposta htmx (ex.: "Registrado em 15/12
// (ontem)"): um por vez, e some como os outros (erro não some sozinho).
document.addEventListener("htmx:load", (evento) => {
  const aviso = evento.detail.elt;
  if (!aviso.matches || !aviso.matches("#avisos [data-aviso]")) return;
  document.querySelectorAll("#avisos [data-aviso]").forEach((outro) => {
    if (outro !== aviso) fecharAviso(outro);
  });
  if (aviso.dataset.tipo !== "erro") agendarFechamento(aviso);
});

function fecharAviso(aviso) {
  clearTimeout(aviso._timer);
  aviso.remove();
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

// Folha / modal (docs/UX.md §5.4): um <dialog id="folha"> por página. Um
// link com hx-get → #folha-conteudo carrega o conteúdo; depois da troca,
// showModal(). Fecha com ✕/[Cancelar] (data-fechar-folha), Esc (nativo do
// <dialog>) ou toque no fundo; o foco volta a quem abriu. Sem JS, o href do
// link abre a mesma tela como página.
let gatilhoFolha = null;

document.addEventListener("htmx:beforeRequest", (evento) => {
  const alvo = evento.detail.target;
  if (alvo && alvo.id === "folha-conteudo") gatilhoFolha = evento.detail.elt;
});

document.addEventListener("htmx:afterSwap", (evento) => {
  const alvo = evento.detail.target;
  if (!alvo || alvo.id !== "folha-conteudo") return;
  const folha = alvo.closest("dialog");
  if (folha && !folha.open) folha.showModal();
});

document.addEventListener("click", (evento) => {
  const folha = document.getElementById("folha");
  if (!folha || !folha.open) return;
  // Toque no fundo: o alvo é o próprio <dialog> (o ::backdrop), fora da caixa.
  if (evento.target === folha) {
    const caixa = folha.getBoundingClientRect();
    const dentro =
      evento.clientX >= caixa.left && evento.clientX <= caixa.right &&
      evento.clientY >= caixa.top && evento.clientY <= caixa.bottom;
    if (!dentro) folha.close();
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
    if (gatilhoFolha && gatilhoFolha.isConnected) gatilhoFolha.focus();
    gatilhoFolha = null;
  },
  true, // "close" não borbulha: captura no document
);
