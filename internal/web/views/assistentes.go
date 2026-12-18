package views

import (
	"fmt"
	"time"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// URLAssistentes é a página das chaves de conexão para assistentes de IA
// (RF-16, docs/UX.md §3.9.2).
const URLAssistentes = "/conta/assistentes"

const (
	idNovaConexao   = "nova-conexao"
	idListaConexoes = "lista-conexoes"
	// IDCampoEndereco e IDCampoChave são os <input readonly> do cartão da
	// chave criada (alvos do [Copiar]).
	IDCampoEndereco = "conexao-endereco"
	IDCampoChave    = "conexao-chave"
)

// URLDesconectar é a confirmação (GET) e a desconexão (POST) de uma chave.
func URLDesconectar(id int64) string { return fmt.Sprintf("/conta/assistentes/%d/desconectar", id) }

// FormChave é o estado do formulário "Nova conexão".
type FormChave struct {
	Nome     string
	Escopo   string // vazio = "Consultar e registrar"
	Validade string // vazio = "1 ano"
	Erros    domain.ErrosValidacao
}

func (f FormChave) escopo() domain.EscopoChave {
	if e := domain.EscopoChave(f.Escopo); e.Valido() {
		return e
	}
	return domain.EscopoEscrita
}

func (f FormChave) validade() domain.ValidadeChave {
	if v := domain.ValidadeChave(f.Validade); v.Valida() {
		return v
	}
	return domain.Validade1Ano
}

func (f FormChave) campo(nome, rotulo string) OpCampo {
	return OpCampo{ID: "chave-" + nome, Nome: nome, Rotulo: rotulo, Erro: f.Erros[nome], Foco: f.primeiroErro() == nome}
}

// primeiroErro é o campo que recebe o foco num 422 (na ordem da tela).
func (f FormChave) primeiroErro() string {
	for _, c := range []string{"nome", "escopo", "validade"} {
		if f.Erros[c] != "" {
			return c
		}
	}
	return ""
}

// DadosAssistentes reúne o que a tela /conta/assistentes exibe.
type DadosAssistentes struct {
	Chaves []domain.ChaveConexao
	Agora  time.Time
	Form   FormChave
	// ChaveNova é a chave recém-criada: só no GET logo depois de criar (cookie
	// flash), nunca de novo.
	ChaveNova   string
	EnderecoMCP string
}

func (d DadosAssistentes) ativas() int { return domain.ContarAtivas(d.Chaves, d.Agora) }

func (d DadosAssistentes) noLimite() bool { return d.ativas() >= domain.MaxChavesAtivas }

func (d DadosAssistentes) tituloLista() string {
	return fmt.Sprintf("Conexões ativas (%d de %d)", d.ativas(), domain.MaxChavesAtivas)
}

var opcoesEscopo = []domain.EscopoChave{domain.EscopoEscrita, domain.EscopoLeitura}

var opcoesValidade = []domain.ValidadeChave{domain.Validade90Dias, domain.Validade1Ano, domain.ValidadeSemVencimento}

func descricaoEscopo(e domain.EscopoChave) string {
	if e == domain.EscopoLeitura {
		return "Vê seus check-ins, mas não registra."
	}
	return "Vê e registra check-ins, inclusive de dias passados."
}

// sufixoVisivel: "…7K9Q".
func sufixoVisivel(c domain.ChaveConexao) string { return "…" + c.Sufixo }

// criadaEUso: "Criada em 18/12 · último uso hoje às 14h".
func criadaEUso(c domain.ChaveConexao, agora time.Time) string {
	criada := "Criada em " + diaCurtoComAno(c.CriadaEm, agora)
	return criada + " · " + ultimoUso(c.UltimoUso, agora)
}

// ultimoUso com precisão de hora (hoje) ou de dia (RF-16), no fuso de São
// Paulo. ultimo_uso_em é gravado no máximo 1× por hora (RN-34).
func ultimoUso(uso, agora time.Time) string {
	if uso.IsZero() {
		return "ainda não usada"
	}
	dia, hoje := domain.DataDe(uso), domain.DataDe(agora)
	switch dia {
	case hoje:
		return fmt.Sprintf("último uso hoje às %dh", uso.In(domain.Fuso).Hour())
	case hoje.SomarDias(-1):
		return "último uso ontem"
	}
	return "último uso em " + diaCurtoComAno(uso, agora)
}

// diaCurtoComAno: "18/12" no ano corrente, "18/12/2025" nos outros.
func diaCurtoComAno(t, agora time.Time) string {
	d := domain.DataDe(t)
	if d.Ano() == domain.DataDe(agora).Ano() {
		return diaCurto(d)
	}
	return d.FormatarBR()
}

// validadeChave: "Vence em 18/12/2027", "Sem vencimento" ou "Venceu em …".
func validadeChave(c domain.ChaveConexao, agora time.Time) string {
	switch {
	case c.SemVencimento():
		return "Sem vencimento"
	case c.Vencida(agora):
		return "Venceu em " + domain.FormatarDataBR(c.ExpiraEm)
	}
	return "Vence em " + domain.FormatarDataBR(c.ExpiraEm)
}

func perguntaDesconectar(c domain.ChaveConexao) string {
	return fmt.Sprintf("Desconectar “%s”?", c.Nome)
}

const avisoDesconectar = "O assistente perde o acesso em até 1 minuto. Seus check-ins não mudam."

func atributosDesconectar(c domain.ChaveConexao) templ.Attributes {
	attrs := AlvoFolha(URLDesconectar(c.ID))
	attrs["aria-label"] = "Desconectar " + c.Nome
	return attrs
}

func atributosFormDesconectar(id int64, emFolha bool) templ.Attributes {
	if !emFolha {
		return nil
	}
	return templ.Attributes{
		"hx-post":         URLDesconectar(id),
		"hx-swap":         "none",
		"hx-sync":         "this:drop",
		"hx-disabled-elt": "find button",
	}
}

func atributosOOB(oob bool) templ.Attributes {
	if !oob {
		return nil
	}
	return templ.Attributes{"hx-swap-oob": "outerHTML"}
}

func atributosOpcaoChave(c OpCampo, i int) templ.Attributes {
	return c.AtributosItem(i)
}
