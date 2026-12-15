// Package domain contém as regras de idempotência: quando uma requisição com
// chave já vista deve ser executada, reaproveitar a resposta original ou ser
// recusada.
package domain

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

var (
	ErrConflitoIdempotencia  = errors.New("mesma chave de idempotência com dados diferentes")
	ErrRequisicaoEmAndamento = errors.New("requisição com esta chave ainda em andamento")
)

// Impressao resume os dados de uma requisição. Mesma chave com impressão
// diferente é conflito.
type Impressao map[string]string

// ErroConflito aponta o primeiro campo divergente, em ordem alfabética.
type ErroConflito struct {
	Chave    string
	Campo    string
	Original string
	Recebido string
}

func (e *ErroConflito) Error() string {
	return fmt.Sprintf("conflito de idempotência na chave %s: %s era %q e veio %q", e.Chave, e.Campo, e.Original, e.Recebido)
}

func (e *ErroConflito) Unwrap() error {
	return ErrConflitoIdempotencia
}

// Comparar devolve ErroConflito se as impressões divergirem em algum campo.
func Comparar(chave string, original, recebida Impressao) error {
	campos := slices.Collect(maps.Keys(original))
	for campo := range recebida {
		if _, existe := original[campo]; !existe {
			campos = append(campos, campo)
		}
	}
	slices.Sort(campos)
	for _, campo := range campos {
		if original[campo] != recebida[campo] {
			return &ErroConflito{Chave: chave, Campo: campo, Original: original[campo], Recebido: recebida[campo]}
		}
	}
	return nil
}

type Estado string

const (
	EstadoEmAndamento Estado = "EM_ANDAMENTO"
	EstadoConcluida   Estado = "CONCLUIDA"
)

// Registro guarda o que foi feito com uma chave até ela expirar.
type Registro[R any] struct {
	Chave     string
	Impressao Impressao
	Estado    Estado
	Resposta  R
	CriadoEm  time.Time
	ExpiraEm  time.Time
}

// Vencido indica que a chave já não protege: uma nova requisição com ela é
// tratada como inédita.
func (r Registro[R]) Vencido(agora time.Time) bool {
	return !agora.Before(r.ExpiraEm)
}

type Decisao string

const (
	DecisaoExecutar Decisao = "EXECUTAR"
	DecisaoReusar   Decisao = "REUSAR"
)

// Avaliar decide o que fazer com uma requisição, dado o registro da chave
// (nil se nunca vista).
func Avaliar[R any](existente *Registro[R], chave string, impressao Impressao, agora time.Time) (Decisao, error) {
	if existente == nil || existente.Vencido(agora) {
		return DecisaoExecutar, nil
	}
	if err := Comparar(chave, existente.Impressao, impressao); err != nil {
		return "", err
	}
	if existente.Estado == EstadoEmAndamento {
		return "", ErrRequisicaoEmAndamento
	}
	return DecisaoReusar, nil
}
