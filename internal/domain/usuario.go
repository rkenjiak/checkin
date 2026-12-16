package domain

// Usuario é quem faz os check-ins. Criado no primeiro login.
type Usuario struct {
	ID    int64
	Email string
	Nome  string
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
