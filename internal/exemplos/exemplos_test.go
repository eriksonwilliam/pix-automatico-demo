// Package exemplos_test reúne os exemplos executáveis citados nos posts de
// docs/posts. A saída de cada um é conferida pelo go test.
package exemplos_test

import (
	"context"
	"fmt"
	"time"

	agendaapp "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/application"
	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	conciliacaoapp "github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/application"
	conciliacao "github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
	conciliacaomemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/infrastructure/memoria"
	consentimentoapp "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/application"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	consentimentomemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/infrastructure/memoria"
	debitoapp "github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	debito "github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	debitomemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/memoria"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/simulado"
	idempotenciamemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/infrastructure/memoria"
)

const seteDias = 7 * 24 * time.Hour

var (
	ctx      = context.Background()
	politica = debito.Politica{MaxTentativas: 3, Intervalo: time.Hour}
)

func em(mes time.Month, dia, hora int) time.Time {
	return time.Date(2027, mes, dia, hora, 0, 0, 0, time.UTC)
}

// demo liga todos os módulos com o mesmo relógio, que os exemplos adiantam.
type demo struct {
	agora          time.Time
	consentimentos *consentimentoapp.Servico
	agenda         *agendaapp.Servico
	debitos        *debitoapp.Servico
	processador    *simulado.Processador
	esperados      *conciliacaomemoria.Esperados
	conciliacao    *conciliacaoapp.Servico
}

func novaDemo(saldos map[string]int64, ttl time.Duration) *demo {
	d := &demo{agora: em(3, 1, 12), esperados: conciliacaomemoria.NovosEsperados()}
	relogio := func() time.Time { return d.agora }
	repositorio := consentimentomemoria.NovoRepositorio()
	armazem := exigir(idempotenciamemoria.NovoArmazem[debitoapp.Resposta](ttl, relogio))
	d.processador = simulado.NovoProcessador(saldos, nil, armazem, sequencial("transacao"), relogio)
	d.consentimentos = consentimentoapp.NovoServico(repositorio, relogio, sequencial("consentimento"))
	d.agenda = agendaapp.NovoServico(repositorio, agenda.NovoCalendario(nil), relogio)
	d.debitos = exigir(debitoapp.NovoServico(debitomemoria.NovoRepositorio(), repositorio, d.processador, time.Minute, relogio))
	d.conciliacao = conciliacaoapp.NovoServico(d.esperados, d.processador, conciliacaomemoria.NovosRelatorios(), relogio)
	return d
}

func sequencial(prefixo string) func() string {
	proximo := 0
	return func() string { proximo++; return fmt.Sprintf("%s-ficticio-%03d", prefixo, proximo) }
}

// exigir interrompe o exemplo em erro inesperado, e o go test falha.
func exigir[T any](valor T, err error) T {
	if err != nil {
		panic(err)
	}
	return valor
}

// assinar cria e confirma um consentimento mensal e agenda as cobranças de
// março (02 a 04/03) e abril (02 a 06/04), de 12990 centavos.
func (d *demo) assinar(pagadorID string) (consentimentoID string, cobrancas []agenda.Cobranca) {
	criado := exigir(d.consentimentos.Criar(ctx, consentimentoapp.ComandoCriar{
		PagadorID:           pagadorID,
		RecebedorID:         "recebedor-ficticio-academia",
		ValorMaximoCentavos: 15_000,
		Periodicidade:       consentimento.PeriodicidadeMensal,
		Vigencia:            consentimento.Vigencia{Inicio: em(3, 2, 0), Fim: em(12, 31, 0)},
	}))
	exigir(d.consentimentos.Confirmar(ctx, criado.ID()))
	parametros := agenda.Parametros{ValorPrevistoCentavos: 12_990, JanelaDiasUteis: 2}
	cobrancas = exigir(d.agenda.ProximasCobrancas(ctx, criado.ID(), parametros, 2))
	for _, cobranca := range cobrancas {
		exigir(d.debitos.Agendar(ctx, cobranca, politica))
	}
	d.esperados.Registrar(cobrancas...)
	return criado.ID(), cobrancas
}

func (d *demo) executar(agora time.Time, debitoID string) {
	d.agora = agora
	executado := exigir(d.debitos.Executar(ctx, debitoID))
	tentativas := executado.Tentativas()
	fmt.Printf("%s %s: %s\n", agora.Format("02/01 15h"), executado.Estado(), tentativas[len(tentativas)-1].Resultado)
}

func Example_revogacao() {
	d := novaDemo(map[string]int64{"pagador-ficticio-001": 50_000}, seteDias)
	id, cobrancas := d.assinar("pagador-ficticio-001")

	d.executar(em(3, 2, 9), cobrancas[0].ID)

	d.agora = em(3, 20, 10)
	revogado := exigir(d.consentimentos.Revogar(ctx, id))

	d.executar(em(4, 2, 9), cobrancas[1].ID)

	fmt.Println("chamadas ao processador:", d.processador.Chamadas())
	fmt.Println("saldo fictício:", d.processador.Saldo("pagador-ficticio-001"))
	for _, evento := range revogado.Trilha() {
		fmt.Printf("%s %s -> %s\n", evento.Instante.Format("02/01"), evento.Operacao, evento.Para)
	}
	// Output:
	// 02/03 09h CONCLUIDO: SUCESSO
	// 02/04 09h RECUSADO: BLOQUEADA_PELO_CONSENTIMENTO
	// chamadas ao processador: 1
	// saldo fictício: 37010
	// 01/03 CRIAR -> PENDENTE
	// 01/03 CONFIRMAR -> ATIVO
	// 20/03 REVOGAR -> REVOGADO
}

func Example_respostaPerdida() {
	d := novaDemo(map[string]int64{"pagador-ficticio-001": 50_000}, seteDias)
	_, cobrancas := d.assinar("pagador-ficticio-001")

	d.processador.PerderProximasRespostas(1)
	d.executar(em(3, 2, 9), cobrancas[0].ID)
	fmt.Println("saldo fictício:", d.processador.Saldo("pagador-ficticio-001"))

	d.executar(em(3, 2, 10), cobrancas[0].ID)
	fmt.Println("saldo fictício:", d.processador.Saldo("pagador-ficticio-001"))
	fmt.Printf("%d chamadas, %d execução\n", d.processador.Chamadas(), d.processador.Execucoes())

	tentativa := exigir(d.debitos.Agendar(ctx, cobrancas[0], politica)).Tentativas()[0]
	fmt.Printf("chave %s, %d reenvio\n", tentativa.Chave, tentativa.Reenvios)

	alterada := cobrancas[0]
	alterada.ValorPrevistoCentavos = 13_000
	_, err := d.debitos.Agendar(ctx, alterada, politica)
	fmt.Println(err)
	// Output:
	// 02/03 09h PROCESSANDO: INDETERMINADO
	// saldo fictício: 37010
	// 02/03 10h CONCLUIDO: SUCESSO
	// saldo fictício: 37010
	// 2 chamadas, 1 execução
	// chave consentimento-ficticio-001:2027-03-02:1, 1 reenvio
	// conflito de idempotência na chave consentimento-ficticio-001/1: valorCentavos era "12990" e veio "13000"
}

func Example_conciliacao() {
	// TTL de 1 hora, menor que a janela: configuração errada de propósito.
	d := novaDemo(map[string]int64{"pagador-ficticio-001": 50_000, "pagador-ficticio-003": 50_000}, time.Hour)
	_, pago := d.assinar("pagador-ficticio-001")
	_, semSaldo := d.assinar("pagador-ficticio-002")
	_, duplicado := d.assinar("pagador-ficticio-003")

	d.executar(em(3, 2, 9), pago[0].ID)
	d.executar(em(3, 2, 9), semSaldo[0].ID)
	d.processador.PerderProximasRespostas(1)
	d.executar(em(3, 2, 9), duplicado[0].ID)
	// A chave venceu às 10h: o reenvio é executado como se fosse novo.
	d.executar(em(3, 2, 11), duplicado[0].ID)

	d.agora = em(3, 5, 0)
	relatorio := exigir(d.conciliacao.Conciliar(ctx, exigir(conciliacao.NovoPeriodo(em(3, 1, 0), em(3, 31, 0)))))
	for _, item := range relatorio.Itens {
		fmt.Println(item.DebitoID, item.Classe)
	}
	for _, item := range relatorio.Divergencias() {
		fmt.Println(item.Classe+":", item.Motivo)
	}
	fmt.Println("esperado:", relatorio.Totais.Esperado.ValorCentavos)
	fmt.Println("recebido:", relatorio.Totais.Recebido.ValorCentavos)
	fmt.Println("excedente duplicado:", relatorio.Totais.ExcedenteDuplicadoCentavos)
	// Output:
	// 02/03 09h CONCLUIDO: SUCESSO
	// 02/03 09h AGENDADO: FALHA_TEMPORARIA
	// 02/03 09h PROCESSANDO: INDETERMINADO
	// 02/03 11h CONCLUIDO: SUCESSO
	// consentimento-ficticio-001/1 CONCILIADO
	// consentimento-ficticio-002/1 AUSENTE
	// consentimento-ficticio-003/1 DUPLICADO
	// AUSENTE: sem lançamento no extrato; janela encerrada em 2027-03-04
	// DUPLICADO: 2 transações para a mesma cobrança: esperado 12990 centavos, recebido 25980
	// esperado: 38970
	// recebido: 38970
	// excedente duplicado: 12990
}
