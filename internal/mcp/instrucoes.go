package mcp

import (
	"strings"

	"checkin/internal/domain"
)

// instrucoesBase é o contexto de domínio e o princípio P2 (Sem culpa) que vai
// no InitializeResult.instructions (docs/MCP.md §4).
var instrucoesBase = []string{
	"O CheckIn registra hábitos pessoais no fuso horário de Brasília (America/Sao_Paulo), com semana de segunda a domingo.",
	"Use sempre as datas, os totais, a sequência e os estados devolvidos pelo servidor — nunca calcule datas em UTC nem deduza sequência por conta própria; o campo calendario de cada resposta traz hoje, ontem e o início da semana atual.",
	"Atividades com modo SEM_META não têm sequência.",
	"Um período em aberto (dia de hoje ou semana atual) ainda pode ser cumprido e não quebra sequência.",
	`Mantenha tom sereno e sem culpa: diga "sem registro" quando não houver dado, nunca cobre ou trate dias perdidos como fracasso.`,
}

// instrucoesEscrita só valem com as tools de escrita (escopo ESCRITA).
var instrucoesEscrita = []string{
	"Em registrar_checkin com somar ou subtrair, se houver falha de rede ou timeout, consulte ver_dia antes de repetir para evitar duplicidade; use corrigir_dia para acertar o total exato de um dia.",
	"Não altere metas nem preencha dias que a pessoa não mencionou.",
}

// temEscrita diz se o servidor de ESCRITA já tem as tools de escrita. Até a
// CI-37 (registrar_checkin e corrigir_dia), os dois escopos veem só a
// leitura, e as instruções não citam tools que não existem.
const temEscrita = false

// Instrucoes são as instruções do servidor do escopo.
func Instrucoes(escopo domain.EscopoChave) string {
	partes := instrucoesBase
	if temEscrita && escopo.PodeEscrever() {
		partes = append(partes[:len(partes):len(partes)], instrucoesEscrita...)
	} else {
		partes = append(partes[:len(partes):len(partes)], "Esta conexão só consulta: para registrar, use o app.")
	}
	return strings.Join(partes, " ")
}
