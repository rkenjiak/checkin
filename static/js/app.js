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

function fecharAviso(aviso) {
  clearTimeout(aviso._timer);
  aviso.remove();
}

document.addEventListener("click", (evento) => {
  const botao = evento.target.closest("[data-fechar-aviso]");
  const aviso = botao && botao.closest("[data-aviso]");
  if (aviso) fecharAviso(aviso);
});
