// Package memoria guarda chaves de idempotência em memória, com reserva
// atômica e expiração por TTL.
package memoria

import (
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/domain"
)

var ErrTTLInvalido = errors.New("TTL da chave de idempotência deve ser maior que zero")

type Armazem[R any] struct {
	mu        sync.Mutex
	ttl       time.Duration
	agora     func() time.Time
	registros map[string]domain.Registro[R]
}

// NovoArmazem exige TTL explícito. Ele deve cobrir todo o período em que uma
// requisição pode ser repetida; chave vencida é tratada como nova.
func NovoArmazem[R any](ttl time.Duration, agora func() time.Time) (*Armazem[R], error) {
	if ttl <= 0 {
		return nil, ErrTTLInvalido
	}
	return &Armazem[R]{ttl: ttl, agora: agora, registros: map[string]domain.Registro[R]{}}, nil
}

// Reservar devolve a resposta original (reusada = true) ou reserva a chave
// para quem chamou executar. Reserva e verificação acontecem sob o mesmo
// lock: de requisições simultâneas com a mesma chave, só uma executa.
func (a *Armazem[R]) Reservar(chave string, impressao domain.Impressao) (resposta R, reusada bool, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	agora := a.agora()
	var existente *domain.Registro[R]
	if registro, existe := a.registros[chave]; existe {
		existente = &registro
	}
	decisao, err := domain.Avaliar(existente, chave, impressao, agora)
	if err != nil {
		return resposta, false, err
	}
	if decisao == domain.DecisaoReusar {
		return existente.Resposta, true, nil
	}
	a.registros[chave] = domain.Registro[R]{
		Chave:     chave,
		Impressao: maps.Clone(impressao),
		Estado:    domain.EstadoEmAndamento,
		CriadoEm:  agora,
		ExpiraEm:  agora.Add(a.ttl),
	}
	return resposta, false, nil
}

// Concluir grava a resposta da execução reservada. Registros nunca são
// apagados, então a reserva feita por Reservar ainda está lá.
func (a *Armazem[R]) Concluir(chave string, resposta R) {
	a.mu.Lock()
	defer a.mu.Unlock()
	registro := a.registros[chave]
	registro.Estado = domain.EstadoConcluida
	registro.Resposta = resposta
	a.registros[chave] = registro
}

// Consultar devolve a resposta de uma chave concluída e ainda válida, sem
// executar nada.
func (a *Armazem[R]) Consultar(chave string) (resposta R, encontrada bool, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	registro, existe := a.registros[chave]
	if !existe || registro.Vencido(a.agora()) {
		return resposta, false, nil
	}
	if registro.Estado == domain.EstadoEmAndamento {
		return resposta, false, domain.ErrRequisicaoEmAndamento
	}
	return registro.Resposta, true, nil
}
