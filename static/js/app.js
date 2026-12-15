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
  mostrarAviso(mensagem);
});

document.addEventListener("htmx:sendError", () => {
  mostrarAviso("Sem conexão com o servidor.");
});

function mostrarAviso(mensagem) {
  const aviso = document.getElementById("aviso");
  if (!aviso) return;
  aviso.querySelector("[data-mensagem]").textContent = mensagem;
  aviso.hidden = false;
  clearTimeout(aviso._timer);
  aviso._timer = setTimeout(() => (aviso.hidden = true), 6000);
}

document.addEventListener("click", (evento) => {
  if (evento.target.closest("[data-fechar-aviso]")) {
    document.getElementById("aviso").hidden = true;
  }
});
