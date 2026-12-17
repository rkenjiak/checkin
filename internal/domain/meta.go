package domain

// Meta é a configuração de cobrança de uma atividade (RF-04): o modo e os
// campos que valem nele. Campos que não se aplicam ao modo ficam zerados, então
// duas metas iguais são == (é assim que se sabe se a meta mudou, RN-13).
type Meta struct {
	Modo        ModoMeta
	AlvoDia     Centesimos // 0 em Sem meta
	VezesSemana int        // só em X por semana
	DiasSemana  DiasSemana // só em Dias fixos
}

// VersaoMeta é uma meta que já valeu (tabela metas_anteriores): de Desde
// (inclusivo) até Ate (exclusivo, = início da versão seguinte).
type VersaoMeta struct {
	Meta
	Desde Data
	Ate   Data
}

// Meta devolve a meta atual da atividade (a que vale desde MetaDesde).
func (a Atividade) Meta() Meta {
	return Meta{Modo: a.ModoMeta, AlvoDia: a.AlvoDia, VezesSemana: a.VezesSemana, DiasSemana: a.DiasSemana}
}

// Meta devolve a meta dos dados validados do formulário.
func (d DadosAtividade) Meta() Meta {
	return Meta{Modo: d.ModoMeta, AlvoDia: d.AlvoDia, VezesSemana: d.VezesSemana, DiasSemana: d.DiasSemana}
}

// MetaVigente devolve a meta que valia na data d (RN-14): a atual se
// d ≥ metaDesde; senão, a versão anterior com Desde ≤ d < Ate; se d é anterior
// a todas, a mais antiga. anteriores vem em ordem de Desde (como o store
// devolve). Sem versões anteriores, a atual vale para qualquer data.
func MetaVigente(atual Meta, metaDesde Data, anteriores []VersaoMeta, d Data) Meta {
	if !d.Antes(metaDesde) {
		return atual
	}
	// As versões são contíguas (o Ate de uma é o Desde da seguinte), então a
	// primeira que termina depois de d é a que a contém, ou a mais antiga se d
	// vem antes de todas.
	for _, v := range anteriores {
		if d.Antes(v.Ate) {
			return v.Meta
		}
	}
	return atual
}
