package views

import "github.com/a-h/templ"

// OpEntrar são os dados da tela /entrar (docs/UX.md §3.10).
type OpEntrar struct {
	// Erro: e-mail sem acesso ou falha/cancelamento no Google (role=alert).
	Erro string
	// Info: aviso neutro, ex.: "Sua sessão expirou. Entre de novo."
	Info string
	// OutraConta troca o rótulo do botão para "Usar outra conta" (o Google
	// sempre mostra o seletor de contas: prompt=select_account).
	OutraConta bool
	// HrefGoogle inicia o login levando ?volta= adiante. Vazio = /auth/google.
	HrefGoogle string
}

func (o OpEntrar) href() templ.SafeURL {
	if o.HrefGoogle == "" {
		return "/auth/google"
	}
	return templ.SafeURL(o.HrefGoogle) //nolint:gosec // montado por auth.URLGoogle, só caminho local
}
