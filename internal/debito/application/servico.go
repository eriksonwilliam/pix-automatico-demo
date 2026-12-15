package application

import (
	"context"
	"fmt"
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

// Servico agenda e executa débitos simulados.
type Servico struct {
	debitos        Repositorio
	consentimentos Consentimentos
	processador    ProcessadorDebito
	agora          func() time.Time
}

func NovoServico(debitos Repositorio, consentimentos Consentimentos, processador ProcessadorDebito, agora func() time.Time) *Servico {
	return &Servico{debitos: debitos, consentimentos: consentimentos, processador: processador, agora: agora}
}

// Agendar cria o débito de uma cobrança da agenda. Cada cobrança tem no
// máximo um débito.
func (s *Servico) Agendar(ctx context.Context, cobranca agenda.Cobranca, politica domain.Politica) (*domain.Debito, error) {
	debito, err := domain.Novo(domain.DadosDebito{
		ID:              cobranca.ID,
		ConsentimentoID: cobranca.ConsentimentoID,
		ValorCentavos:   cobranca.ValorPrevistoCentavos,
		JanelaInicio:    cobranca.DataPrevista,
		JanelaFim:       cobranca.JanelaFim,
		Politica:        politica,
	}, s.agora())
	if err != nil {
		return nil, err
	}
	if err := s.debitos.Inserir(ctx, debito); err != nil {
		return nil, fmt.Errorf("agendar débito %s: %w", debito.ID(), err)
	}
	return debito, nil
}

// Executar faz no máximo uma tentativa do débito no instante atual:
//   - janela encerrada com o débito AGENDADO: expira, sem tentativa;
//   - consentimento sem autorizar: registra tentativa bloqueada e recusa,
//     sem chamar o processador;
//   - caso contrário: grava PROCESSANDO e só então chama o processador.
//
// Gravar antes de chamar é o que impede cobrar duas vezes: uma execução
// concorrente perde no controle de versão ou encontra a tentativa em
// andamento.
func (s *Servico) Executar(ctx context.Context, id string) (*domain.Debito, error) {
	debito, versao, err := s.debitos.Buscar(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("buscar débito %s: %w", id, err)
	}
	agora := s.agora()
	if debito.Estado() == domain.EstadoAgendado && !agora.Before(debito.Encerramento()) {
		return s.gravar(ctx, debito, versao, func() error { return debito.Expirar(agora) })
	}

	consentimento, err := s.consentimentos.Buscar(ctx, debito.ConsentimentoID())
	if err != nil {
		return nil, fmt.Errorf("buscar consentimento %s: %w", debito.ConsentimentoID(), err)
	}
	if recusa := consentimento.AutorizarDebito(agora, debito.ValorCentavos()); recusa != nil {
		return s.gravar(ctx, debito, versao, func() error { return debito.BloquearTentativa(agora, recusa.Error()) })
	}
	if _, err := s.gravar(ctx, debito, versao, func() error { return debito.IniciarTentativa(agora) }); err != nil {
		return nil, err
	}

	resposta, errProcessador := s.processador.Processar(ctx, Solicitacao{
		DebitoID:        debito.ID(),
		ConsentimentoID: debito.ConsentimentoID(),
		PagadorID:       consentimento.PagadorID(),
		RecebedorID:     consentimento.RecebedorID(),
		ValorCentavos:   debito.ValorCentavos(),
		Tentativa:       len(debito.Tentativas()),
	})
	resultado := domain.ResultadoProcessamento{Resultado: resposta.Resultado, Motivo: resposta.Motivo}
	if errProcessador != nil {
		resultado = domain.ResultadoProcessamento{
			Resultado: domain.ResultadoIndeterminado,
			Motivo:    domain.MotivoResultadoDesconhecido,
			Detalhe:   errProcessador.Error(),
		}
	}
	return s.gravar(ctx, debito, versao+1, func() error { return debito.RegistrarResultado(s.agora(), resultado) })
}

func (s *Servico) gravar(ctx context.Context, debito *domain.Debito, versao int, operacao func() error) (*domain.Debito, error) {
	if err := operacao(); err != nil {
		return nil, err
	}
	if err := s.debitos.Atualizar(ctx, debito, versao); err != nil {
		return nil, fmt.Errorf("gravar débito %s: %w", debito.ID(), err)
	}
	return debito, nil
}
