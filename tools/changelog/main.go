// Comando changelog: lê e atualiza o CHANGELOG.md (formato Keep a Changelog,
// versões SemVer). Usado pelo scripts/release.sh e pelo workflow de release.
//
//	go run ./tools/changelog versao          # última versão lançada (ex. 0.2.0)
//	go run ./tools/changelog notas 0.2.0     # texto da seção 0.2.0 (notas do GitHub Release)
//	go run ./tools/changelog lancar 0.2.0    # move [Não lançado] para [0.2.0] - <hoje>
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	arquivo      = "CHANGELOG.md"
	tituloAberto = "## [Não lançado]"
)

var (
	reSemver     = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
	reSecaoVers  = regexp.MustCompile(`^## \[(\d+\.\d+\.\d+)\]`)
	reLinkAberto = regexp.MustCompile(`(?m)^\[Não lançado\]: (\S+)/compare/\S+\.\.\.develop$`)
)

func main() {
	if err := executar(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "changelog:", err)
		os.Exit(1)
	}
}

func executar(args []string) error {
	if len(args) == 0 {
		return errors.New("uso: changelog versao | notas <x.y.z> | lancar <x.y.z>")
	}
	conteudo, err := os.ReadFile(arquivo)
	if err != nil {
		return err
	}
	texto := string(conteudo)

	switch args[0] {
	case "versao":
		v, ok := ultimaVersao(texto)
		if !ok {
			return errors.New("nenhuma versão lançada ainda")
		}
		fmt.Println(v)
	case "notas":
		if len(args) != 2 {
			return errors.New("uso: changelog notas <x.y.z>")
		}
		n, err := notas(texto, args[1])
		if err != nil {
			return err
		}
		fmt.Println(n)
	case "lancar":
		if len(args) != 2 {
			return errors.New("uso: changelog lancar <x.y.z>")
		}
		novo, err := lancar(texto, args[1], time.Now().Format("2006-01-02"))
		if err != nil {
			return err
		}
		return os.WriteFile(arquivo, []byte(novo), 0o644) //nolint:gosec // arquivo do repositório, legível por todos
	default:
		return fmt.Errorf("comando desconhecido %q", args[0])
	}
	return nil
}

// ultimaVersao devolve a primeira "## [x.y.z]" do arquivo (a mais recente).
func ultimaVersao(texto string) (string, bool) {
	for l := range strings.Lines(texto) {
		if m := reSecaoVers.FindStringSubmatch(l); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// fimDaSecao devolve o índice da linha onde a seção iniciada em i termina:
// o próximo "## " ou o bloco de links no fim do arquivo.
func fimDaSecao(linhas []string, i int) int {
	for j := i + 1; j < len(linhas); j++ {
		if strings.HasPrefix(linhas[j], "## ") || reLinkDef(linhas[j]) {
			return j
		}
	}
	return len(linhas)
}

func reLinkDef(l string) bool {
	return strings.HasPrefix(l, "[") && strings.Contains(l, "]: ")
}

func notas(texto, versao string) (string, error) {
	linhas := strings.Split(texto, "\n")
	for i, l := range linhas {
		if m := reSecaoVers.FindStringSubmatch(l); m != nil && m[1] == versao {
			corpo := strings.Join(linhas[i+1:fimDaSecao(linhas, i)], "\n")
			return strings.TrimSpace(corpo), nil
		}
	}
	return "", fmt.Errorf("versão %s não encontrada no %s", versao, arquivo)
}

// lancar transforma o conteúdo de [Não lançado] na seção da nova versão e
// atualiza os links de comparação no fim do arquivo.
func lancar(texto, versao, data string) (string, error) {
	if !reSemver.MatchString(versao) {
		return "", fmt.Errorf("versão %q não é SemVer (x.y.z, sem o v)", versao)
	}
	anterior, temAnterior := ultimaVersao(texto)
	if temAnterior && !maior(versao, anterior) {
		return "", fmt.Errorf("versão %s precisa ser maior que a última (%s)", versao, anterior)
	}

	linhas := strings.Split(texto, "\n")
	inicio := -1
	for i, l := range linhas {
		if strings.TrimSpace(l) == tituloAberto {
			inicio = i
			break
		}
	}
	if inicio < 0 {
		return "", fmt.Errorf("seção %q não encontrada", tituloAberto)
	}
	fim := fimDaSecao(linhas, inicio)
	temItem := false
	for _, l := range linhas[inicio+1 : fim] {
		if strings.HasPrefix(strings.TrimSpace(l), "- ") {
			temItem = true
			break
		}
	}
	if !temItem {
		return "", fmt.Errorf("nada para lançar: %q está vazia", tituloAberto)
	}

	novas := make([]string, 0, len(linhas)+3)
	novas = append(novas, linhas[:inicio+1]...)
	novas = append(novas, "", fmt.Sprintf("## [%s] - %s", versao, data))
	novas = append(novas, linhas[inicio+1:]...)
	texto = strings.Join(novas, "\n")

	m := reLinkAberto.FindStringSubmatch(texto)
	if m == nil {
		return "", errors.New("link de [Não lançado] não encontrado no fim do arquivo (formato: [Não lançado]: <repo>/compare/<ref>...develop)")
	}
	base := m[1]
	linkVersao := fmt.Sprintf("[%s]: %s/releases/tag/v%s", versao, base, versao)
	if temAnterior {
		linkVersao = fmt.Sprintf("[%s]: %s/compare/v%s...v%s", versao, base, anterior, versao)
	}
	links := fmt.Sprintf("[Não lançado]: %s/compare/v%s...develop\n%s", base, versao, linkVersao)
	return reLinkAberto.ReplaceAllLiteralString(texto, links), nil
}

// maior compara duas versões x.y.z já validadas.
func maior(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range 3 {
		na, _ := strconv.Atoi(pa[i])
		nb, _ := strconv.Atoi(pb[i])
		if na != nb {
			return na > nb
		}
	}
	return false
}
