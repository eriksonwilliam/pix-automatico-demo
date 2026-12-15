package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var agora = time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)

const chave = "consentimento-ficticio-001:2027-02-28:1"

func impressao() Impressao {
	return Impressao{"debitoId": "consentimento-ficticio-001/2", "pagadorId": "pagador-ficticio-001", "valorCentavos": "12990"}
}

func TestComparar(t *testing.T) {
	if err := Comparar(chave, impressao(), impressao()); err != nil {
		t.Errorf("impressões iguais: %v", err)
	}

	casos := []struct {
		nome   string
		mudar  func(Impressao)
		campo  string
		antes  string
		depois string
	}{
		{"valor diferente", func(i Impressao) { i["valorCentavos"] = "12991" }, "valorCentavos", "12990", "12991"},
		{"pagador diferente", func(i Impressao) { i["pagadorId"] = "pagador-ficticio-002" }, "pagadorId", "pagador-ficticio-001", "pagador-ficticio-002"},
		{"campo a menos", func(i Impressao) { delete(i, "debitoId") }, "debitoId", "consentimento-ficticio-001/2", ""},
		{"campo a mais", func(i Impressao) { i["recebedorId"] = "recebedor-ficticio-academia" }, "recebedorId", "", "recebedor-ficticio-academia"},
		{"primeiro divergente em ordem alfabética", func(i Impressao) {
			i["valorCentavos"], i["pagadorId"] = "1", "pagador-ficticio-009"
		}, "pagadorId", "pagador-ficticio-001", "pagador-ficticio-009"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			recebida := impressao()
			caso.mudar(recebida)

			err := Comparar(chave, impressao(), recebida)

			var conflito *ErroConflito
			if !errors.Is(err, ErrConflitoIdempotencia) || !errors.As(err, &conflito) {
				t.Fatalf("erro = %v, quer ErroConflito", err)
			}
			quer := ErroConflito{Chave: chave, Campo: caso.campo, Original: caso.antes, Recebido: caso.depois}
			if *conflito != quer {
				t.Errorf("conflito = %+v, quer %+v", *conflito, quer)
			}
			if !strings.Contains(err.Error(), chave) || !strings.Contains(err.Error(), caso.campo) {
				t.Errorf("mensagem %q não cita chave e campo", err.Error())
			}
		})
	}
}

func TestAvaliar(t *testing.T) {
	concluido := Registro[string]{Chave: chave, Impressao: impressao(), Estado: EstadoConcluida, Resposta: "original", ExpiraEm: agora.Add(time.Hour)}
	emAndamento := concluido
	emAndamento.Estado = EstadoEmAndamento
	vencido := concluido
	vencido.ExpiraEm = agora
	divergente := impressao()
	divergente["valorCentavos"] = "1"

	casos := []struct {
		nome      string
		existente *Registro[string]
		impressao Impressao
		decisao   Decisao
		erro      error
	}{
		{"chave nova", nil, impressao(), DecisaoExecutar, nil},
		{"concluída com mesma impressão", &concluido, impressao(), DecisaoReusar, nil},
		{"em andamento", &emAndamento, impressao(), "", ErrRequisicaoEmAndamento},
		{"concluída com impressão diferente", &concluido, divergente, "", ErrConflitoIdempotencia},
		{"em andamento com impressão diferente", &emAndamento, divergente, "", ErrConflitoIdempotencia},
		{"vencida exatamente agora é nova", &vencido, impressao(), DecisaoExecutar, nil},
		{"vencida com impressão diferente é nova", &vencido, divergente, DecisaoExecutar, nil},
	}
	for _, caso := range casos {
		decisao, err := Avaliar(caso.existente, chave, caso.impressao, agora)
		if decisao != caso.decisao || !errors.Is(err, caso.erro) || (caso.erro == nil && err != nil) {
			t.Errorf("%s: = %q, %v; quer %q, %v", caso.nome, decisao, err, caso.decisao, caso.erro)
		}
	}
}
