package domain

import (
	"errors"
	"fmt"
)

// Motivos pelos quais um débito é negado. A camada de débito decide o que
// fazer com cada um; aqui só se garante que ele não seja autorizado.
var (
	ErrConsentimentoPendente = errors.New("consentimento ainda não confirmado pelo pagador")
	ErrConsentimentoRevogado = errors.New("consentimento revogado")
	ErrConsentimentoExpirado = errors.New("consentimento expirado")
	ErrForaDaVigencia        = errors.New("instante anterior ao início da vigência")
	ErrValorAcimaDoLimite    = errors.New("valor acima do máximo autorizado no consentimento")
)

// ErrConsentimentoNaoEncontrado é devolvido pelo repositório quando o ID não existe.
var ErrConsentimentoNaoEncontrado = errors.New("consentimento não encontrado")

// ErrTransicaoInvalida é a raiz de todo ErroTransicao, para uso com errors.Is.
var ErrTransicaoInvalida = errors.New("transição inválida")

// ErroValidacao descreve um dado de criação rejeitado.
type ErroValidacao struct {
	Campo  string
	Motivo string
}

func (e *ErroValidacao) Error() string {
	return fmt.Sprintf("validação: %s: %s", e.Campo, e.Motivo)
}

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
