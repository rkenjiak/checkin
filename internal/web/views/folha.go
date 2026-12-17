package views

import "github.com/a-h/templ"

// Folha (docs/UX.md §5.4): um único <dialog id="folha"> por página logada.
// Contrato com o static/js/app.js:
//
//   - Abrir: um link com href (sem JS, abre a mesma tela como página) e
//     AlvoFolha(url); o servidor responde, para htmx, um fragmento em
//     ConteudoFolha(titulo). Depois da troca o app.js chama showModal().
//     Só abre se a resposta trocar de fato #folha-conteudo (swap ≠ none).
//   - Fechar: ✕/[Cancelar] (data-fechar-folha), Esc ou toque no fundo; ou o
//     servidor manda HX-Trigger: fechar-folha (EventoFecharFolha); ou um
//     hx-post/put/patch/delete iniciado dentro da folha volta 2xx sem
//     HX-Redirect/HX-Location/HX-Refresh e não troca nada dentro dela
//     (hx-swap="none" + OOB de #corpo-N, HX-Reswap: none, 204 ou alvo fora).
//     Um 422 que re-renderiza o conteúdo da folha a mantém aberta. Pedido
//     iniciado dentro da folha nunca a reabre.
//   - Erro (4xx/5xx não tratado, sem conexão) com a folha aberta aparece em
//     #folha-erro (role="alert"), dentro do top layer; some ao fechar, no
//     próximo pedido iniciado dentro dela ou na próxima troca do conteúdo.
//   - Ao fechar, o conteúdo é limpo e o foco volta ao gatilho (ou ao elemento
//     com o mesmo id, se o gatilho foi trocado enquanto a folha estava aberta).
const (
	IDFolha           = "folha"
	IDFolhaConteudo   = "folha-conteudo"
	IDFolhaTitulo     = "folha-titulo"
	IDFolhaDescricao  = "folha-descricao"
	IDFolhaErro       = "folha-erro"
	EventoFecharFolha = "fechar-folha"
)

// AlvoFolha são os atributos de um link que, com htmx, abre url na folha. O
// hx-sync ":replace" cancela um carregamento anterior ainda em andamento e
// segue com o novo: dois toques rápidos em gatilhos diferentes abrem a folha
// do último.
func AlvoFolha(url string) templ.Attributes {
	return templ.Attributes{
		"hx-get":    url,
		"hx-target": "#" + IDFolhaConteudo,
		"hx-swap":   "innerHTML",
		"hx-sync":   "#" + IDFolhaConteudo + ":replace",
	}
}
