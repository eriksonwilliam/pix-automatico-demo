package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	idempotencia "github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/domain"
)

// Servico agenda e executa débitos simulados.
type Servico struct {
	debitos        Repositorio
	consentimentos Consentimentos
	processador    ProcessadorDebito
	prazoResposta  time.Duration
	agora          func() time.Time
}

// NovoServico exige prazoResposta, sem valor padrão: depois dele, uma
// tentativa sem resultado registrado é considerada abandonada. Precisa ser
// maior que o tempo máximo de uma ida ao processador; se for menor, uma
// tentativa ainda em andamento é tratada como abandonada.
func NovoServico(debitos Repositorio, consentimentos Consentimentos, processador ProcessadorDebito, prazoResposta time.Duration, agora func() time.Time) (*Servico, error) {
	if prazoResposta <= 0 {
		return nil, &consentimento.ErroValidacao{Campo: "prazoResposta", Motivo: "deve ser maior que zero"}
	}
	return &Servico{debitos: debitos, consentimentos: consentimentos, processador: processador, prazoResposta: prazoResposta, agora: agora}, nil
}

// Agendar cria o débito de uma cobrança da agenda. É idempotente pelo ID da
// cobrança: repetir com os mesmos dados devolve o débito já existente;
// repetir com dados diferentes devolve idempotencia.ErroConflito.
func (s *Servico) Agendar(ctx context.Context, cobranca agenda.Cobranca, politica domain.Politica) (*domain.Debito, error) {
	dados := domain.DadosDebito{
		ID:              cobranca.ID,
		ConsentimentoID: cobranca.ConsentimentoID,
		Competencia:     cobranca.DataNominal,
		ValorCentavos:   cobranca.ValorPrevistoCentavos,
		JanelaInicio:    cobranca.DataPrevista,
		JanelaFim:       cobranca.JanelaFim,
		Politica:        politica,
	}
	// A busca vem antes da validação para que repetir o agendamento depois
	// da janela ainda devolva o débito existente.
	if existente, encontrado, err := s.existente(ctx, dados); encontrado || err != nil {
		return existente, err
	}
	debito, err := domain.Novo(dados, s.agora())
	if err != nil {
		return nil, err
	}
	err = s.debitos.Inserir(ctx, debito)
	if errors.Is(err, domain.ErrDebitoJaAgendado) {
		// Outro agendamento simultâneo inseriu entre a busca e a inserção.
		existente, _, err := s.existente(ctx, dados)
		return existente, err
	}
	if err != nil {
		return nil, fmt.Errorf("agendar débito %s: %w", debito.ID(), err)
	}
	return debito, nil
}

func (s *Servico) existente(ctx context.Context, dados domain.DadosDebito) (*domain.Debito, bool, error) {
	debito, _, err := s.debitos.Buscar(ctx, dados.ID)
	if errors.Is(err, domain.ErrDebitoNaoEncontrado) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("buscar débito %s: %w", dados.ID, err)
	}
	if err := idempotencia.Comparar(dados.ID, domain.ImpressaoDe(debito.Dados()), domain.ImpressaoDe(dados)); err != nil {
		return nil, false, err
	}
	return debito, true, nil
}

// Executar faz no máximo uma ida ao processador no instante atual:
//   - tentativa sem resultado depois do prazo de resposta: passa a ser
//     indeterminada; antes do prazo, devolve ErrTentativaEmAndamento;
//   - tentativa indeterminada dentro da janela: reenvia a mesma chave;
//   - tentativa indeterminada depois da janela: só consulta a chave;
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
	// Não precisa ser gravado à parte: se esta execução também parar, a
	// próxima chega à mesma conclusão.
	debito.AssumirAbandono(agora, s.prazoResposta)
	if debito.Indeterminado() && !agora.Before(debito.Encerramento()) {
		return s.consultar(ctx, debito, versao, agora)
	}
	if debito.Estado() == domain.EstadoAgendado && !agora.Before(debito.Encerramento()) {
		return s.gravar(ctx, debito, versao, func() error { return debito.Expirar(agora) })
	}

	consentimento, err := s.consentimentos.Buscar(ctx, debito.ConsentimentoID())
	if err != nil {
		return nil, fmt.Errorf("buscar consentimento %s: %w", debito.ConsentimentoID(), err)
	}
	recusa := consentimento.AutorizarDebito(agora, debito.ValorCentavos())
	if debito.Indeterminado() {
		// Reenviar pode executar pela primeira vez, se a requisição original
		// nunca chegou; por isso o consentimento precisa autorizar. Sem
		// autorização, espera-se o fim da janela para consultar a chave.
		if recusa != nil {
			return nil, fmt.Errorf("retomar tentativa indeterminada de %s: %w", debito.ID(), recusa)
		}
		if _, err := s.gravar(ctx, debito, versao, func() error { return debito.RetomarTentativa(agora) }); err != nil {
			return nil, err
		}
		return s.enviar(ctx, debito, versao+1, consentimento)
	}
	if recusa != nil {
		return s.gravar(ctx, debito, versao, func() error { return debito.BloquearTentativa(agora, recusa.Error()) })
	}
	if _, err := s.gravar(ctx, debito, versao, func() error { return debito.IniciarTentativa(agora) }); err != nil {
		return nil, err
	}
	return s.enviar(ctx, debito, versao+1, consentimento)
}

// enviar chama o processador com a chave da tentativa e grava o resultado.
// Qualquer erro, inclusive requisição em andamento, é resultado
// indeterminado: não se sabe se o débito saiu.
func (s *Servico) enviar(ctx context.Context, debito *domain.Debito, versao int, c *consentimento.Consentimento) (*domain.Debito, error) {
	resposta, errProcessador := s.processador.Processar(ctx, Solicitacao{
		Chave:           debito.ChaveDaTentativa(),
		DebitoID:        debito.ID(),
		ConsentimentoID: debito.ConsentimentoID(),
		PagadorID:       c.PagadorID(),
		RecebedorID:     c.RecebedorID(),
		ValorCentavos:   debito.ValorCentavos(),
		Tentativa:       len(debito.Tentativas()),
	})
	resultado := domain.ResultadoProcessamento{Resultado: resposta.Resultado, Motivo: resposta.Motivo, TransacaoID: resposta.TransacaoID}
	if errProcessador != nil {
		resultado = domain.ResultadoProcessamento{
			Resultado: domain.ResultadoIndeterminado,
			Motivo:    domain.MotivoResultadoDesconhecido,
			Detalhe:   errProcessador.Error(),
		}
	}
	return s.gravar(ctx, debito, versao, func() error { return debito.RegistrarResultado(s.agora(), resultado) })
}

// consultar resolve uma tentativa indeterminada depois da janela, sem
// reenviar: só se aplica o que o processador guardou para a chave.
func (s *Servico) consultar(ctx context.Context, debito *domain.Debito, versao int, agora time.Time) (*domain.Debito, error) {
	resposta, encontrada, err := s.processador.Consultar(ctx, debito.ChaveDaTentativa())
	if err != nil {
		return nil, fmt.Errorf("consultar chave %s: %w", debito.ChaveDaTentativa(), err)
	}
	var resultado *domain.ResultadoProcessamento
	if encontrada {
		resultado = &domain.ResultadoProcessamento{Resultado: resposta.Resultado, Motivo: resposta.Motivo, TransacaoID: resposta.TransacaoID}
	}
	return s.gravar(ctx, debito, versao, func() error { return debito.ResolverPorConsulta(agora, resultado) })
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
