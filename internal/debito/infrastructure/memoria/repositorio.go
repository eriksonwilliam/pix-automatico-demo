// Package memoria implementa o repositório de débitos em memória, com
// controle otimista de versão.
package memoria

import (
	"context"
	"sync"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

type registro struct {
	debito *domain.Debito
	versao int
}

type Repositorio struct {
	mu    sync.Mutex
	itens map[string]registro
}

func NovoRepositorio() *Repositorio {
	return &Repositorio{itens: map[string]registro{}}
}

// Inserir recusa um segundo débito para a mesma cobrança.
func (r *Repositorio) Inserir(ctx context.Context, debito *domain.Debito) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, existe := r.itens[debito.ID()]; existe {
		return domain.ErrDebitoJaAgendado
	}
	r.itens[debito.ID()] = registro{debito: debito.Clonar(), versao: 1}
	return nil
}

func (r *Repositorio) Buscar(ctx context.Context, id string) (*domain.Debito, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	atual, existe := r.itens[id]
	if !existe {
		return nil, 0, domain.ErrDebitoNaoEncontrado
	}
	return atual.debito.Clonar(), atual.versao, nil
}

// Atualizar só grava se ninguém tiver gravado desde a leitura: das execuções
// concorrentes que leram a mesma versão, apenas uma passa.
func (r *Repositorio) Atualizar(ctx context.Context, debito *domain.Debito, versaoLida int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	atual, existe := r.itens[debito.ID()]
	if !existe {
		return domain.ErrDebitoNaoEncontrado
	}
	if atual.versao != versaoLida {
		return domain.ErrConflitoDeVersao
	}
	r.itens[debito.ID()] = registro{debito: debito.Clonar(), versao: versaoLida + 1}
	return nil
}
