package handlers

import (
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

const (
	// tamanhoBloco é o pedaço enviado a cada Flush.
	tamanhoBloco = 64 << 10
	// prazoBloco é quanto o cliente tem para receber cada bloco. O WriteTimeout
	// do servidor (30 s) vale para a resposta inteira e cortaria um download
	// lento que está andando.
	prazoBloco = 30 * time.Second
)

// BaixarDados: POST /conta/dados — o arquivo JSON com tudo o que o app guarda
// da pessoa logada. O usuário vem só da sessão; query e corpo são ignorados.
//
// POST, e não GET: outro site não dispara o download (CSRF), o service worker
// não toca no pedido e, com a sessão expirada, a volta do login é a Conta (o
// Referer), não o arquivo.
//
// O arquivo é montado inteiro na memória antes do status: um erro no meio vira
// uma página de erro, nunca um JSON pela metade. Depois vai em blocos, sem
// Content-Length, porque a Vercel limita a 4,5 MB as respostas que não são
// streaming (docs/ARQUITETURA.md › Baixar meus dados).
func (h *Handlers) BaixarDados(w http.ResponseWriter, r *http.Request) {
	comGzip := aceitaGzip(r.Header.Values("Accept-Encoding"))
	var arquivo blocos
	exportadoEm, err := h.montarDados(r, &arquivo, comGzip)

	rc := http.NewResponseController(w)
	// Erro ignorado aqui e abaixo: sem suporte a prazo, vale o do servidor.
	_ = rc.SetWriteDeadline(time.Now().Add(prazoBloco))
	if err != nil {
		h.log.ErrorContext(r.Context(), "erro interno", "erro", err, "caminho", r.URL.Path)
		h.paginaErroCom(w, r, http.StatusInternalServerError,
			"Não deu para gerar o arquivo. Tente de novo em instantes.", views.URLConta, "Voltar à Conta")
		return
	}

	cab := w.Header()
	cab.Set("Content-Type", "application/json; charset=utf-8")
	cab.Set("Content-Disposition", `attachment; filename="checkin-dados-`+domain.DataDe(exportadoEm).String()+`.json"`)
	cab.Set("Cache-Control", "no-store")
	cab.Add("Vary", "Accept-Encoding")
	if comGzip {
		cab.Set("Content-Encoding", "gzip")
	}
	w.WriteHeader(http.StatusOK)
	for i, b := range arquivo.lista {
		_ = rc.SetWriteDeadline(time.Now().Add(prazoBloco))
		_, err := w.Write(b)
		if err == nil {
			if err = rc.Flush(); errors.Is(err, http.ErrNotSupported) {
				err = nil
			}
		}
		if err != nil {
			// Derruba a conexão sem o fim da resposta: o navegador vê um
			// download que falhou, não um arquivo cortado que parece inteiro.
			h.log.WarnContext(r.Context(), "envio dos dados interrompido",
				"blocos_enviados", i, "blocos", len(arquivo.lista), "prazo_esgotado", errors.Is(err, os.ErrDeadlineExceeded))
			panic(http.ErrAbortHandler)
		}
		// Solta o bloco já enviado: num download lento, o arquivo inteiro não
		// fica na memória até o fim.
		arquivo.lista[i] = nil
	}
}

func (h *Handlers) montarDados(r *http.Request, w io.Writer, comGzip bool) (time.Time, error) {
	id := usuario(r).ID
	if !comGzip {
		return h.app.ExportarDados(r.Context(), id, w)
	}
	gz := gzip.NewWriter(w)
	em, err := h.app.ExportarDados(r.Context(), id, gz)
	if err != nil {
		return time.Time{}, err
	}
	return em, gz.Close()
}

// blocos guarda o que foi escrito em pedaços de tamanhoBloco: não copia tudo a
// cada crescimento, como um bytes.Buffer, e já é o que vai em cada envio.
type blocos struct{ lista [][]byte }

func (b *blocos) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		u := len(b.lista) - 1
		if u < 0 || len(b.lista[u]) == tamanhoBloco {
			b.lista = append(b.lista, make([]byte, 0, tamanhoBloco))
			u++
		}
		k := min(len(p), tamanhoBloco-len(b.lista[u]))
		b.lista[u] = append(b.lista[u], p[:k]...)
		p = p[k:]
	}
	return n, nil
}

// aceitaGzip lê o Accept-Encoding: gzip (ou x-gzip) vale mais que "*", e q=0 é
// recusa. Sem o cabeçalho, ou com um q que não dá para ler, não comprime.
func aceitaGzip(valores []string) bool {
	curinga := false
	for item := range strings.SplitSeq(strings.Join(valores, ","), ",") {
		nome, params, _ := strings.Cut(item, ";")
		aceito := true
		for p := range strings.SplitSeq(params, ";") {
			k, v, _ := strings.Cut(p, "=")
			if strings.EqualFold(strings.TrimSpace(k), "q") {
				q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
				aceito = err == nil && q > 0
			}
		}
		switch strings.ToLower(strings.TrimSpace(nome)) {
		case "gzip", "x-gzip":
			return aceito
		case "*":
			curinga = aceito
		}
	}
	return curinga
}
