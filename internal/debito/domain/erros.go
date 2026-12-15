package domain

import (
	"errors"
	"fmt"
)

var (
	ErrTentativaEmAndamento = errors.New("há uma tentativa em andamento para este débito")
	ErrForaDaJanela         = errors.New("janela de tentativa ainda não abriu")
	ErrJanelaEncerrada      = errors.New("janela de tentativa encerrada; o débito deve ser expirado")
	ErrAntesDoIntervalo     = errors.New("intervalo mínimo entre tentativas ainda não passou")
)

// Erros devolvidos pelo repositório de débitos.
var (
	ErrDebitoJaAgendado    = errors.New("já existe débito agendado para esta cobrança")
	ErrDebitoNaoEncontrado = errors.New("débito não encontrado")
	ErrConflitoDeVersao    = errors.New("débito alterado por outra execução")
)

// ErrTransicaoInvalida é a raiz de todo ErroTransicao, para uso com errors.Is.
var ErrTransicaoInvalida = errors.New("transição inválida")

// ErroTransicao descreve uma operação proibida a partir do estado atual.
type ErroTransicao struct {
	Operacao Operacao
	Estado   Estado
	Motivo   string
}

func (e *ErroTransicao) Error() string {
	return fmt.Sprintf("transição inválida: %s a partir de %s: %s", e.Operacao, e.Estado, e.Motivo)
}

func (e *ErroTransicao) Unwrap() error {
	return ErrTransicaoInvalida
}
