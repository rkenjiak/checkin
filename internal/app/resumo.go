package app

import (
	"context"

	"checkin/internal/domain"
)

// ResumoSemana é a página "Resumo da semana" (#144): a semana de segunda a
// domingo (RN-02) e cada atividade nela, com a meta da época (RN-14, RN-15).
type ResumoSemana struct {
	// Segunda é o primeiro dia da semana exibida.
	Segunda domain.Data
	// Atividades: as ativas e, depois, as arquivadas com registro na semana.
	Atividades []AtividadeNaSemana
}

// AtividadeNaSemana é uma linha do resumo.
type AtividadeNaSemana struct {
	Atividade domain.Atividade
	Resumo    domain.ResumoSemana
}

// TemRegistro: alguma atividade tem registro na semana.
func (r ResumoSemana) TemRegistro() bool {
	for _, a := range r.Atividades {
		if a.Resumo.DiasComRegistro > 0 {
			return true
		}
	}
	return false
}

// ResumirSemana lê a semana que contém seg (até hoje) numa consulta só,
// sem N+1 (RNF-04) e sem o histórico inteiro: só os registros da semana e o
// primeiro registro de cada atividade (o início da avaliação, RN-19).
func (s *Servico) ResumirSemana(ctx context.Context, usuarioID int64, seg, hoje domain.Data) (ResumoSemana, error) {
	seg = domain.InicioSemana(seg)
	linhas, err := s.store.ListarResumoSemana(ctx, usuarioID, seg, seg.SomarDias(6))
	if err != nil {
		return ResumoSemana{}, err
	}
	r := ResumoSemana{Segunda: seg, Atividades: make([]AtividadeNaSemana, len(linhas))}
	for i, l := range linhas {
		metaEm := domain.MetaDaEpoca(l.Atividade, l.Anteriores)
		r.Atividades[i] = AtividadeNaSemana{
			Atividade: l.Atividade,
			Resumo:    domain.ResumirSemana(metaEm, l.Registros, l.PrimeiroRegistro, seg, hoje),
		}
	}
	return r, nil
}
