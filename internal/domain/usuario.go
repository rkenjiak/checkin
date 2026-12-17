package domain

// Usuario é quem faz os check-ins. Criado no primeiro login.
type Usuario struct {
	ID    int64
	Email string
	Nome  string
	// Admin: o e-mail está em ADMIN_EMAILS (ou é o usuário local do modo sem
	// auth). Calculado a cada requisição pelo middleware, nunca guardado na
	// sessão nem no banco (RN-26).
	Admin bool
}

// PrimeiroNome devolve só o primeiro nome, para saudações curtas.
func (u Usuario) PrimeiroNome() string {
	for i, r := range u.Nome {
		if r == ' ' {
			return u.Nome[:i]
		}
	}
	return u.Nome
}
