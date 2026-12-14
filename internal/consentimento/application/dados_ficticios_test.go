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

func TestExemplosEDocumentacaoNaoTemDadoPessoal(t *testing.T) {
	arquivos := []string{"testdata/consentimentos.json", "../../../README.md"}
	documentos, err := filepath.Glob("../../../docs/*.md")
	if err != nil || len(documentos) == 0 {
		t.Fatalf("documentação não encontrada: %v", err)
	}
	arquivos = append(arquivos, documentos...)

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

func TestIdentificadoresDosExemplosSaoFicticios(t *testing.T) {
	conteudo, err := os.ReadFile("testdata/consentimentos.json")
	if err != nil {
		t.Fatalf("ler exemplos: %v", err)
	}
	var exemplos []map[string]any
	if err := json.Unmarshal(conteudo, &exemplos); err != nil {
		t.Fatalf("decodificar exemplos: %v", err)
	}
	for i, exemplo := range exemplos {
		for _, campo := range []string{"pagadorId", "recebedorId"} {
			valor, _ := exemplo[campo].(string)
			if !strings.Contains(valor, "-ficticio-") {
				t.Errorf("exemplo %d: %s = %q não é identificador fictício", i, campo, valor)
			}
		}
	}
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
