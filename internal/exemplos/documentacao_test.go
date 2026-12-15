package exemplos_test

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const raiz = "../.."

var (
	linkMarkdown = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	linkDeIssue  = regexp.MustCompile(`\]\(https://github\.com/eriksonwilliam/pix-automatico-demo/issues/[1-5]\)`)
	// O arquivo de exemplos não conta: o link tem que ser para o módulo do tema.
	linkDeCodigo  = regexp.MustCompile(`\]\(\.\./\.\./internal/(consentimento|debito|idempotencia|conciliacao)/[^)]+\.go\)`)
	secaoLimites  = regexp.MustCompile(`(?m)^## Limitações\n\n- \S`)
	testeCitado   = regexp.MustCompile("`(Test\\w+)`")
	exemploCitado = regexp.MustCompile("`(Example_\\w+)`")
)

func ler(t *testing.T, caminho string) string {
	t.Helper()
	conteudo, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatalf("ler %s: %v", caminho, err)
	}
	return string(conteudo)
}

func encontrar(t *testing.T, padrao string) []string {
	t.Helper()
	arquivos, err := filepath.Glob(filepath.Join(raiz, padrao))
	if err != nil || len(arquivos) == 0 {
		t.Fatalf("nada encontrado em %s: %v", padrao, err)
	}
	return arquivos
}

// Todo link relativo da documentação aponta para algo que existe.
func TestLinksRelativosExistem(t *testing.T) {
	arquivos := append(encontrar(t, "README.md"), encontrar(t, "docs/*.md")...)
	arquivos = append(arquivos, encontrar(t, "docs/posts/*.md")...)
	for _, arquivo := range arquivos {
		for _, link := range linkMarkdown.FindAllStringSubmatch(ler(t, arquivo), -1) {
			if strings.HasPrefix(link[1], "https://") {
				continue
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(arquivo), link[1])); err != nil {
				t.Errorf("%s: link quebrado %s", arquivo, link[1])
			}
		}
	}
}

// Cada post liga para issue e código, declara limitações e cita um exemplo
// com a saída que o go test confere.
func TestPostsCumpremOCombinado(t *testing.T) {
	saidas := saidasDosExemplos(t)
	testes := testesDoRepositorio(t)
	for _, arquivo := range encontrar(t, "docs/posts/*.md") {
		post := ler(t, arquivo)
		for nome, padrao := range map[string]*regexp.Regexp{
			"link para a issue":  linkDeIssue,
			"link para o código": linkDeCodigo,
			"seção Limitações":   secaoLimites,
		} {
			if !padrao.MatchString(post) {
				t.Errorf("%s: falta %s", arquivo, nome)
			}
		}
		for _, citado := range testeCitado.FindAllStringSubmatch(post, -1) {
			if !testes[citado[1]] {
				t.Errorf("%s: cita o teste inexistente %s", arquivo, citado[1])
			}
		}
		citados := exemploCitado.FindAllStringSubmatch(post, -1)
		if len(citados) == 0 {
			t.Errorf("%s: não cita nenhum exemplo", arquivo)
		}
		for _, citado := range citados {
			saida, existe := saidas[citado[1]]
			if !existe || !strings.Contains(post, "```\n"+saida+"```\n") {
				t.Errorf("%s: a saída de %s não é a do código", arquivo, citado[1])
			}
		}
	}
}

func saidasDosExemplos(t *testing.T) map[string]string {
	t.Helper()
	arquivo, err := parser.ParseFile(token.NewFileSet(), "exemplos_test.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("analisar exemplos: %v", err)
	}
	saidas := map[string]string{}
	for _, exemplo := range doc.Examples(arquivo) {
		saidas["Example"+exemplo.Name] = exemplo.Output
	}
	return saidas
}

func testesDoRepositorio(t *testing.T) map[string]bool {
	t.Helper()
	testes := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(raiz, "internal"), func(caminho string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(caminho, "_test.go") {
			return err
		}
		arquivo, err := parser.ParseFile(token.NewFileSet(), caminho, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, declaracao := range arquivo.Decls {
			if funcao, ehFuncao := declaracao.(*ast.FuncDecl); ehFuncao {
				testes[funcao.Name.Name] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("listar testes: %v", err)
	}
	return testes
}
