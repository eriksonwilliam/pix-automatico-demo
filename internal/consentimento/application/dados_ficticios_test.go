package application_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Padrões de dado pessoal real que não podem aparecer em exemplos nem na
// documentação. Pegam formatos comuns; não substituem revisão humana.
var padroesProibidos = map[string]*regexp.Regexp{
	"CPF":      regexp.MustCompile(`\b\d{3}\.\d{3}\.\d{3}-\d{2}\b|\b\d{11}\b`),
	"CNPJ":     regexp.MustCompile(`\b\d{2}\.\d{3}\.\d{3}/\d{4}-\d{2}\b|\b\d{14}\b`),
	"e-mail":   regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.]+`),
	"telefone": regexp.MustCompile(`\(\d{2}\)\s?9?\d{4}-?\d{4}|\+55\s?\d{2}`),
	"chave aleatória Pix": regexp.MustCompile(
		`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`),
}

// fixturesDoRepositorio devolve as massas de teste de todos os módulos.
func fixturesDoRepositorio(t *testing.T) []string {
	t.Helper()
	fixtures, err := filepath.Glob("../../*/*/testdata/*.json")
	if err != nil || len(fixtures) < 2 {
		t.Fatalf("fixtures não encontradas (%d): %v", len(fixtures), err)
	}
	return fixtures
}

func TestExemplosEDocumentacaoNaoTemDadoPessoal(t *testing.T) {
	arquivos := append(fixturesDoRepositorio(t), "../../../README.md")
	for _, padrao := range []string{"../../../docs/*.md", "../../../docs/posts/*.md", "../../exemplos/*.go"} {
		encontrados, err := filepath.Glob(padrao)
		if err != nil || len(encontrados) == 0 {
			t.Fatalf("nada encontrado em %s: %v", padrao, err)
		}
		arquivos = append(arquivos, encontrados...)
	}

	for _, arquivo := range arquivos {
		conteudo, err := os.ReadFile(arquivo)
		if err != nil {
			t.Fatalf("ler %s: %v", arquivo, err)
		}
		for nome, padrao := range padroesProibidos {
			if achado := padrao.Find(conteudo); achado != nil {
				t.Errorf("%s contém algo com formato de %s: %q", arquivo, nome, achado)
			}
		}
	}
}

// Todo campo terminado em "Id", em qualquer fixture e em qualquer nível,
// precisa ser um identificador fictício.
func TestIdentificadoresDosExemplosSaoFicticios(t *testing.T) {
	for _, arquivo := range fixturesDoRepositorio(t) {
		conteudo, err := os.ReadFile(arquivo)
		if err != nil {
			t.Fatalf("ler %s: %v", arquivo, err)
		}
		var raiz any
		if err := json.Unmarshal(conteudo, &raiz); err != nil {
			t.Fatalf("decodificar %s: %v", arquivo, err)
		}
		verificados := conferirIdentificadores(t, arquivo, raiz)
		if strings.HasSuffix(arquivo, "consentimentos.json") && verificados == 0 {
			t.Errorf("%s: nenhum identificador encontrado", arquivo)
		}
	}
}

func conferirIdentificadores(t *testing.T, arquivo string, valor any) int {
	t.Helper()
	verificados := 0
	switch v := valor.(type) {
	case []any:
		for _, item := range v {
			verificados += conferirIdentificadores(t, arquivo, item)
		}
	case map[string]any:
		for campo, item := range v {
			if texto, ehTexto := item.(string); ehTexto && strings.HasSuffix(campo, "Id") {
				verificados++
				if !strings.Contains(texto, "-ficticio-") {
					t.Errorf("%s: %s = %q não é identificador fictício", arquivo, campo, texto)
				}
			}
			verificados += conferirIdentificadores(t, arquivo, item)
		}
	}
	return verificados
}

func TestPadroesProibidosDetectamDadoReal(t *testing.T) {
	amostras := map[string]string{
		"CPF":                 "000.000.000-00",
		"CNPJ":                "00.000.000/0000-00",
		"e-mail":              "alguem@exemplo.invalid",
		"telefone":            "(00) 90000-0000",
		"chave aleatória Pix": "00000000-0000-0000-0000-000000000000",
	}
	for nome, amostra := range amostras {
		if !padroesProibidos[nome].MatchString(amostra) {
			t.Errorf("padrão de %s não detecta %q", nome, amostra)
		}
	}
}
