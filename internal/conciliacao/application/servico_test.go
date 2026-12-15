package application_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	agendaapp "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/application"
	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/infrastructure/memoria"
	consentimentoapp "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/application"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	consentimentomemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/infrastructure/memoria"
	debitoapp "github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	debito "github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	debitomemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/memoria"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/simulado"
	idempotenciamemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/infrastructure/memoria"
)

const (
	valorPrevisto = int64(12_990)
	// TTL menor que a janela: a configuração arriscada descrita em
	// docs/idempotencia.md, que permite cobrar duas vezes.
	ttlCurto = time.Hour
)

var (
	ctx = context.Background()
	// Vigência a partir de 02/03/2027 (terça), janela de 2 dias úteis: 02 a 04/03.
	ancora     = time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)
	execucao   = ancora.Add(9 * time.Hour)
	aposJanela = time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC)
)

// cenario liga os módulos reais: consentimento, agenda, débito, processador
// simulado e conciliação, todos com o mesmo relógio.
type cenario struct {
	agora          time.Time
	consentimentos *consentimentoapp.Servico
	agenda         *agendaapp.Servico
	debitos        *debitoapp.Servico
	processador    *simulado.Processador
	esperados      *memoria.Esperados
	relatorios     *memoria.Relatorios
	conciliacao    *application.Servico
}

func sequencial(prefixo string) func() string {
	proximo := 0
	return func() string { proximo++; return fmt.Sprintf("%s-ficticio-%03d", prefixo, proximo) }
}

func novoCenario(t *testing.T, saldos map[string]int64) *cenario {
	t.Helper()
	c := &cenario{agora: ancora.Add(-24 * time.Hour), esperados: memoria.NovosEsperados(), relatorios: memoria.NovosRelatorios()}
	relogio := func() time.Time { return c.agora }
	armazem, err := idempotenciamemoria.NovoArmazem[debitoapp.Resposta](ttlCurto, relogio)
	if err != nil {
		t.Fatalf("NovoArmazem: %v", err)
	}
	repositorio := consentimentomemoria.NovoRepositorio()
	c.consentimentos = consentimentoapp.NovoServico(repositorio, relogio, sequencial("consentimento"))
	c.agenda = agendaapp.NovoServico(repositorio, agenda.NovoCalendario(nil), relogio)
	c.processador = simulado.NovoProcessador(saldos, nil, armazem, sequencial("transacao"), relogio)
	c.debitos, err = debitoapp.NovoServico(debitomemoria.NovoRepositorio(), repositorio, c.processador, time.Minute, relogio)
	if err != nil {
		t.Fatalf("NovoServico: %v", err)
	}
	c.conciliacao = application.NovoServico(c.esperados, c.processador, c.relatorios, relogio)
	return c
}

// agendar cria o consentimento, registra as duas primeiras cobranças (março
// e abril) como esperadas e agenda o débito da primeira.
func (c *cenario) agendar(t *testing.T, pagadorID string) string {
	t.Helper()
	c.agora = ancora.Add(-24 * time.Hour)
	criado, err := c.consentimentos.Criar(ctx, consentimentoapp.ComandoCriar{
		PagadorID:           pagadorID,
		RecebedorID:         "recebedor-ficticio-academia",
		ValorMaximoCentavos: 15_000,
		Periodicidade:       consentimento.PeriodicidadeMensal,
		Vigencia:            consentimento.Vigencia{Inicio: ancora, Fim: ancora.AddDate(1, 0, 0)},
	})
	if err != nil {
		t.Fatalf("Criar: %v", err)
	}
	if _, err := c.consentimentos.Confirmar(ctx, criado.ID()); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}
	cobrancas, err := c.agenda.ProximasCobrancas(ctx, criado.ID(), agenda.Parametros{ValorPrevistoCentavos: valorPrevisto, JanelaDiasUteis: 2}, 2)
	if err != nil {
		t.Fatalf("ProximasCobrancas: %v", err)
	}
	c.esperados.Registrar(cobrancas...)
	agendado, err := c.debitos.Agendar(ctx, cobrancas[0], debito.Politica{MaxTentativas: 3, Intervalo: time.Hour})
	if err != nil {
		t.Fatalf("Agendar: %v", err)
	}
	return agendado.ID()
}

func (c *cenario) executar(t *testing.T, debitoID string) {
	t.Helper()
	if _, err := c.debitos.Executar(ctx, debitoID); err != nil {
		t.Fatalf("Executar %s: %v", debitoID, err)
	}
}

func marco(t *testing.T) domain.Periodo {
	t.Helper()
	periodo, err := domain.NovoPeriodo(time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NovoPeriodo: %v", err)
	}
	return periodo
}

func classes(relatorio domain.Relatorio) map[string]domain.Classe {
	porDebito := map[string]domain.Classe{}
	for _, item := range relatorio.Itens {
		porDebito[item.DebitoID] = item.Classe
	}
	return porDebito
}

func TestPontaAPonta(t *testing.T) {
	c := novoCenario(t, map[string]int64{"pagador-ficticio-001": 50_000, "pagador-ficticio-003": 50_000})
	pago := c.agendar(t, "pagador-ficticio-001")
	semSaldo := c.agendar(t, "pagador-ficticio-002")
	duplicado := c.agendar(t, "pagador-ficticio-003")

	c.agora = execucao
	c.executar(t, pago)
	c.executar(t, semSaldo)
	c.processador.PerderProximasRespostas(1)
	c.executar(t, duplicado)

	parcial, err := c.conciliacao.Conciliar(ctx, marco(t))
	quer := map[string]domain.Classe{pago: domain.ClasseConciliado, semSaldo: domain.ClassePendente, duplicado: domain.ClasseConciliado}
	if err != nil || !reflect.DeepEqual(classes(parcial), quer) {
		t.Fatalf("com a janela aberta: %v, %v", classes(parcial), err)
	}

	// A chave vence antes do reenvio e o processador cobra de novo.
	c.agora = execucao.Add(2 * ttlCurto)
	c.executar(t, duplicado)
	c.agora = aposJanela
	final, err := c.conciliacao.Conciliar(ctx, marco(t))
	quer = map[string]domain.Classe{pago: domain.ClasseConciliado, semSaldo: domain.ClasseAusente, duplicado: domain.ClasseDuplicado}
	if err != nil || !reflect.DeepEqual(classes(final), quer) {
		t.Fatalf("depois da janela: %v, %v", classes(final), err)
	}
	if final.Totais.Esperado != (domain.Total{Quantidade: 3, ValorCentavos: 3 * valorPrevisto}) ||
		final.Totais.Recebido.ValorCentavos != c.processador.TotalDebitado(pago)+c.processador.TotalDebitado(duplicado) ||
		final.Totais.ExcedenteDuplicadoCentavos != valorPrevisto {
		t.Errorf("totais = %+v", final.Totais)
	}

	guardado, err := c.conciliacao.Relatorio(ctx, marco(t))
	if err != nil || c.relatorios.Quantidade() != 1 || !reflect.DeepEqual(guardado, final) {
		t.Errorf("%d relatórios guardados, último = %+v, %v", c.relatorios.Quantidade(), guardado, err)
	}
}

func TestReprocessarNaoDuplica(t *testing.T) {
	c := novoCenario(t, map[string]int64{"pagador-ficticio-001": 50_000})
	pago := c.agendar(t, "pagador-ficticio-001")
	c.agendar(t, "pagador-ficticio-002")
	c.agora = execucao
	c.executar(t, pago)
	c.agora = aposJanela

	primeiro, err := c.conciliacao.Conciliar(ctx, marco(t))
	if err != nil || len(primeiro.Itens) != 2 {
		t.Fatalf("= %+v, %v", primeiro, err)
	}
	periodo := marco(t)
	var grupo sync.WaitGroup
	for range 20 {
		grupo.Go(func() {
			repetido, err := c.conciliacao.Conciliar(ctx, periodo)
			if err != nil || !reflect.DeepEqual(repetido, primeiro) {
				t.Errorf("reprocessado = %+v, %v", repetido, err)
			}
		})
	}
	grupo.Wait()
	guardado, err := c.conciliacao.Relatorio(ctx, periodo)
	if err != nil || c.relatorios.Quantidade() != 1 || !reflect.DeepEqual(guardado, primeiro) {
		t.Errorf("%d relatórios, guardado = %+v, %v", c.relatorios.Quantidade(), guardado, err)
	}
}

var errFalhaFicticia = errors.New("falha fictícia")

type esperadosComFalha struct{}

func (esperadosComFalha) Cobrancas(context.Context, domain.Periodo) ([]agenda.Cobranca, error) {
	return nil, errFalhaFicticia
}

type extratoFixo struct {
	lancamentos []domain.Lancamento
	err         error
}

func (e extratoFixo) Lancamentos(context.Context) ([]domain.Lancamento, error) {
	return e.lancamentos, e.err
}

type relatoriosComFalha struct{ *memoria.Relatorios }

func (relatoriosComFalha) Salvar(context.Context, domain.Relatorio) error { return errFalhaFicticia }

func TestFalhaPreservaORelatorioAnterior(t *testing.T) {
	agora := func() time.Time { return aposJanela }
	esperados, relatorios := memoria.NovosEsperados(), memoria.NovosRelatorios()
	anterior, err := application.NovoServico(esperados, extratoFixo{}, relatorios, agora).Conciliar(ctx, marco(t))
	if err != nil {
		t.Fatalf("Conciliar: %v", err)
	}
	falhaFicticia := func(err error) bool { return errors.Is(err, errFalhaFicticia) }
	validacao := func(err error) bool {
		var erroValidacao *consentimento.ErroValidacao
		return errors.As(err, &erroValidacao)
	}
	extratoInvalido := extratoFixo{lancamentos: []domain.Lancamento{{}}}
	casos := map[string]struct {
		servico *application.Servico
		quer    func(error) bool
	}{
		"esperados":        {application.NovoServico(esperadosComFalha{}, extratoFixo{}, relatorios, agora), falhaFicticia},
		"extrato":          {application.NovoServico(esperados, extratoFixo{err: errFalhaFicticia}, relatorios, agora), falhaFicticia},
		"extrato inválido": {application.NovoServico(esperados, extratoInvalido, relatorios, agora), validacao},
		"salvar":           {application.NovoServico(esperados, extratoFixo{}, relatoriosComFalha{relatorios}, agora), falhaFicticia},
	}
	for nome, caso := range casos {
		if _, err := caso.servico.Conciliar(ctx, marco(t)); !caso.quer(err) {
			t.Errorf("%s: erro = %v", nome, err)
		}
		if guardado, err := caso.servico.Relatorio(ctx, marco(t)); err != nil || !reflect.DeepEqual(guardado, anterior) {
			t.Errorf("%s: relatório anterior perdido: %+v, %v", nome, guardado, err)
		}
	}
}

func TestRelatorioDePeriodoNuncaConciliado(t *testing.T) {
	servico := application.NovoServico(memoria.NovosEsperados(), extratoFixo{}, memoria.NovosRelatorios(), func() time.Time { return aposJanela })
	if _, err := servico.Relatorio(ctx, marco(t)); !errors.Is(err, domain.ErrRelatorioNaoEncontrado) {
		t.Errorf("= %v", err)
	}
}
