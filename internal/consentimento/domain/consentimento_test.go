package domain

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"
)

var (
	criadoEm   = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	inicio     = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	fim        = time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	dentro     = time.Date(2027, 6, 15, 10, 0, 0, 0, time.UTC)
	depoisFim  = fim.Add(24 * time.Hour)
	saoPaulo   = time.FixedZone("UTC-3", -3*60*60)
	operacoes  = []Operacao{OperacaoConfirmar, OperacaoRevogar, OperacaoExpirar}
	todosEstad = []Estado{EstadoPendente, EstadoAtivo, EstadoRevogado, EstadoExpirado}
)

func dadosFicticios() DadosConsentimento {
	return DadosConsentimento{
		ID:                  "consentimento-ficticio-001",
		PagadorID:           "pagador-ficticio-001",
		RecebedorID:         "recebedor-ficticio-001",
		ValorMaximoCentavos: 15_000,
		Periodicidade:       PeriodicidadeMensal,
		Vigencia:            Vigencia{Inicio: inicio, Fim: fim},
	}
}

func novoPendente(t *testing.T) *Consentimento {
	t.Helper()
	c, err := Novo(dadosFicticios(), criadoEm)
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	return c
}

// consentimentoEm leva um consentimento novo até o estado pedido pelo único
// caminho válido, usando instantes anteriores a `dentro`.
func consentimentoEm(t *testing.T, estado Estado) *Consentimento {
	t.Helper()
	c := novoPendente(t)
	var err error
	switch estado {
	case EstadoAtivo:
		err = c.Confirmar(criadoEm.Add(time.Hour))
	case EstadoRevogado:
		err = c.Revogar(criadoEm.Add(time.Hour))
	case EstadoExpirado:
		err = c.Expirar(fim)
	}
	if err != nil {
		t.Fatalf("levar a %s: %v", estado, err)
	}
	return c
}

func aplicar(c *Consentimento, operacao Operacao, agora time.Time) error {
	switch operacao {
	case OperacaoConfirmar:
		return c.Confirmar(agora)
	case OperacaoRevogar:
		return c.Revogar(agora)
	default:
		return c.Expirar(agora)
	}
}

func TestNovo_criaPendenteComEventoDeCriacaoEmUTC(t *testing.T) {
	dados := dadosFicticios()
	dados.Vigencia.Inicio = inicio.In(saoPaulo)
	dados.Vigencia.Fim = fim.In(saoPaulo)

	c, err := Novo(dados, criadoEm.In(saoPaulo))
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}

	if c.Estado() != EstadoPendente {
		t.Errorf("estado = %s, quer PENDENTE", c.Estado())
	}
	if c.ID() != dados.ID || c.PagadorID() != dados.PagadorID || c.RecebedorID() != dados.RecebedorID {
		t.Errorf("identificadores não preservados: %s %s %s", c.ID(), c.PagadorID(), c.RecebedorID())
	}
	if c.ValorMaximoCentavos() != 15_000 || c.Periodicidade() != PeriodicidadeMensal {
		t.Errorf("valor/periodicidade = %d/%s", c.ValorMaximoCentavos(), c.Periodicidade())
	}
	if v := c.Vigencia(); v.Inicio.Location() != time.UTC || v.Fim.Location() != time.UTC || !v.Inicio.Equal(inicio) || !v.Fim.Equal(fim) {
		t.Errorf("vigência não normalizada para UTC: %+v", v)
	}
	quer := []Evento{{Operacao: OperacaoCriar, De: "", Para: EstadoPendente, Instante: criadoEm}}
	if got := c.Trilha(); !reflect.DeepEqual(got, quer) {
		t.Errorf("trilha = %+v, quer %+v", got, quer)
	}
}

func TestNovo_rejeitaDadosInvalidos(t *testing.T) {
	casos := []struct {
		nome   string
		mudar  func(*DadosConsentimento)
		campo  string
		motivo string
	}{
		{"id vazio", func(d *DadosConsentimento) { d.ID = "" }, "id", "obrigatório"},
		{"pagador vazio", func(d *DadosConsentimento) { d.PagadorID = "" }, "pagadorId", "obrigatório"},
		{"recebedor vazio", func(d *DadosConsentimento) { d.RecebedorID = "" }, "recebedorId", "obrigatório"},
		{"valor zero", func(d *DadosConsentimento) { d.ValorMaximoCentavos = 0 }, "valorMaximoCentavos", "maior que zero"},
		{"valor negativo", func(d *DadosConsentimento) { d.ValorMaximoCentavos = -1 }, "valorMaximoCentavos", "maior que zero"},
		{"periodicidade desconhecida", func(d *DadosConsentimento) { d.Periodicidade = "DIARIA" }, "periodicidade", "desconhecida"},
		{"periodicidade vazia", func(d *DadosConsentimento) { d.Periodicidade = "" }, "periodicidade", "desconhecida"},
		{"início ausente", func(d *DadosConsentimento) { d.Vigencia.Inicio = time.Time{} }, "vigencia.inicio", "obrigatório"},
		{"fim ausente", func(d *DadosConsentimento) { d.Vigencia.Fim = time.Time{} }, "vigencia.fim", "obrigatório"},
		{"fim igual ao início", func(d *DadosConsentimento) { d.Vigencia.Fim = inicio }, "vigencia.fim", "posterior ao início"},
		{"fim antes do início", func(d *DadosConsentimento) { d.Vigencia.Fim = inicio.Add(-time.Hour) }, "vigencia.fim", "posterior ao início"},
		{"vigência já encerrada", func(d *DadosConsentimento) {
			d.Vigencia = Vigencia{Inicio: criadoEm.Add(-48 * time.Hour), Fim: criadoEm}
		}, "vigencia.fim", "já encerrada"},
		{"personalizada sem intervalo", func(d *DadosConsentimento) {
			d.Periodicidade = PeriodicidadePersonalizada
		}, "intervaloDias", "maior ou igual a 1"},
		{"personalizada com intervalo negativo", func(d *DadosConsentimento) {
			d.Periodicidade, d.IntervaloDias = PeriodicidadePersonalizada, -3
		}, "intervaloDias", "maior ou igual a 1"},
		{"intervalo em periodicidade não personalizada", func(d *DadosConsentimento) {
			d.IntervaloDias = 10
		}, "intervaloDias", "só se aplica"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			dados := dadosFicticios()
			caso.mudar(&dados)

			c, err := Novo(dados, criadoEm)

			if c != nil {
				t.Errorf("consentimento criado com dados inválidos")
			}
			var erroValidacao *ErroValidacao
			if !errors.As(err, &erroValidacao) {
				t.Fatalf("erro = %v, quer *ErroValidacao", err)
			}
			if erroValidacao.Campo != caso.campo || !strings.Contains(erroValidacao.Motivo, caso.motivo) {
				t.Errorf("erro = %+v, quer campo %q motivo contendo %q", erroValidacao, caso.campo, caso.motivo)
			}
			if !strings.Contains(err.Error(), caso.campo) {
				t.Errorf("mensagem %q não cita o campo", err.Error())
			}
		})
	}
}

func TestNovo_personalizadaRegistraIntervalo(t *testing.T) {
	dados := dadosFicticios()
	dados.Periodicidade, dados.IntervaloDias = PeriodicidadePersonalizada, 1

	c, err := Novo(dados, criadoEm)

	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	if c.Periodicidade() != PeriodicidadePersonalizada || c.IntervaloDias() != 1 {
		t.Errorf("periodicidade/intervalo = %s/%d", c.Periodicidade(), c.IntervaloDias())
	}
	if novoPendente(t).IntervaloDias() != 0 {
		t.Error("periodicidade mensal deveria ter intervalo zero")
	}
}

func TestPeriodicidade_Valida(t *testing.T) {
	for _, p := range []Periodicidade{PeriodicidadeSemanal, PeriodicidadeMensal, PeriodicidadeTrimestral, PeriodicidadeSemestral, PeriodicidadeAnual, PeriodicidadePersonalizada} {
		if !p.Valida() {
			t.Errorf("%s deveria ser válida", p)
		}
	}
	if Periodicidade("QUINZENAL").Valida() {
		t.Error("QUINZENAL não deveria ser válida")
	}
}

func TestEstado_Final(t *testing.T) {
	quer := map[Estado]bool{EstadoPendente: false, EstadoAtivo: false, EstadoRevogado: true, EstadoExpirado: true}
	for estado, final := range quer {
		if estado.Final() != final {
			t.Errorf("%s.Final() = %v, quer %v", estado, estado.Final(), final)
		}
	}
}

// TestMatrizDeTransicoes percorre todo par estado x operação, dentro da
// vigência e exatamente no seu fim. Destino vazio significa transição proibida.
func TestMatrizDeTransicoes(t *testing.T) {
	type chave struct {
		de       Estado
		operacao Operacao
		vencido  bool
	}
	permitidas := map[chave]Estado{
		{EstadoPendente, OperacaoConfirmar, false}: EstadoAtivo,
		{EstadoPendente, OperacaoRevogar, false}:   EstadoRevogado,
		{EstadoPendente, OperacaoExpirar, true}:    EstadoExpirado,
		{EstadoAtivo, OperacaoRevogar, false}:      EstadoRevogado,
		{EstadoAtivo, OperacaoExpirar, true}:       EstadoExpirado,
	}

	totalCasos := 0
	for _, de := range todosEstad {
		for _, operacao := range operacoes {
			for _, vencido := range []bool{false, true} {
				totalCasos++
				agora := dentro
				if vencido {
					agora = fim
				}
				destino, permitida := permitidas[chave{de, operacao, vencido}]
				nome := string(de) + "/" + string(operacao)
				if vencido {
					nome += "/no-fim"
				}
				t.Run(nome, func(t *testing.T) {
					c := consentimentoEm(t, de)
					trilhaAntes := c.Trilha()

					err := aplicar(c, operacao, agora.In(saoPaulo))

					if permitida {
						if err != nil {
							t.Fatalf("erro inesperado: %v", err)
						}
						if c.Estado() != destino {
							t.Errorf("estado = %s, quer %s", c.Estado(), destino)
						}
						trilha := c.Trilha()
						if len(trilha) != len(trilhaAntes)+1 {
							t.Fatalf("trilha com %d eventos, quer %d", len(trilha), len(trilhaAntes)+1)
						}
						quer := Evento{Operacao: operacao, De: de, Para: destino, Instante: agora}
						ultimo := trilha[len(trilha)-1]
						if ultimo != quer || ultimo.Instante.Location() != time.UTC {
							t.Errorf("evento = %+v, quer %+v em UTC", ultimo, quer)
						}
						return
					}

					if !errors.Is(err, ErrTransicaoInvalida) {
						t.Fatalf("erro = %v, quer ErrTransicaoInvalida", err)
					}
					var erroTransicao *ErroTransicao
					if !errors.As(err, &erroTransicao) || erroTransicao.Operacao != operacao || erroTransicao.Estado != de || erroTransicao.Motivo == "" {
						t.Errorf("erro sem contexto: %#v", err)
					}
					if !strings.Contains(err.Error(), string(operacao)) || !strings.Contains(err.Error(), string(de)) {
						t.Errorf("mensagem %q não cita operação e estado", err.Error())
					}
					if c.Estado() != de || !reflect.DeepEqual(c.Trilha(), trilhaAntes) {
						t.Errorf("transição proibida alterou o consentimento: %s %+v", c.Estado(), c.Trilha())
					}
				})
			}
		}
	}
	if totalCasos != 24 {
		t.Fatalf("matriz com %d casos, quer 4 estados x 3 operações x 2 instantes", totalCasos)
	}
}

func TestAutorizarDebito(t *testing.T) {
	casos := []struct {
		nome   string
		estado Estado
		agora  time.Time
		quer   error
	}{
		{"pendente", EstadoPendente, dentro, ErrConsentimentoPendente},
		{"ativo dentro da vigência", EstadoAtivo, dentro, nil},
		{"ativo exatamente no início", EstadoAtivo, inicio, nil},
		{"ativo um instante antes do fim", EstadoAtivo, fim.Add(-time.Nanosecond), nil},
		{"ativo antes do início", EstadoAtivo, inicio.Add(-time.Nanosecond), ErrForaDaVigencia},
		{"ativo exatamente no fim, sem Expirar", EstadoAtivo, fim, ErrConsentimentoExpirado},
		{"ativo depois do fim, sem Expirar", EstadoAtivo, depoisFim, ErrConsentimentoExpirado},
		{"revogado dentro da vigência", EstadoRevogado, dentro, ErrConsentimentoRevogado},
		{"expirado", EstadoExpirado, depoisFim, ErrConsentimentoExpirado},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			c := consentimentoEm(t, caso.estado)
			antes := c.Clonar()

			err := c.AutorizarDebito(caso.agora.In(saoPaulo), 15_000)

			if !errors.Is(err, caso.quer) || (caso.quer == nil && err != nil) {
				t.Errorf("AutorizarDebito = %v, quer %v", err, caso.quer)
			}
			if !reflect.DeepEqual(c, antes) {
				t.Errorf("AutorizarDebito alterou o consentimento")
			}
		})
	}
}

func TestAutorizarDebito_valorContraOLimite(t *testing.T) {
	c := consentimentoEm(t, EstadoAtivo)

	if err := c.AutorizarDebito(dentro, 15_000); err != nil {
		t.Errorf("valor igual ao máximo = %v, quer nil", err)
	}
	if err := c.AutorizarDebito(dentro, 15_001); !errors.Is(err, ErrValorAcimaDoLimite) {
		t.Errorf("máximo + 1 = %v, quer ErrValorAcimaDoLimite", err)
	}
	for _, valor := range []int64{0, -1} {
		var erroValidacao *ErroValidacao
		if err := c.AutorizarDebito(dentro, valor); !errors.As(err, &erroValidacao) || erroValidacao.Campo != "valorCentavos" {
			t.Errorf("valor %d = %v, quer *ErroValidacao em valorCentavos", valor, err)
		}
	}
	if err := consentimentoEm(t, EstadoRevogado).AutorizarDebito(dentro, 1); !errors.Is(err, ErrConsentimentoRevogado) {
		t.Errorf("revogado com valor válido = %v, quer ErrConsentimentoRevogado", err)
	}
}

// Propriedade: em ATIVO dentro da vigência, o débito é autorizado se e
// somente se 0 < valor <= máximo.
func TestPropriedade_valorAutorizadoSeESomenteSeDentroDoLimite(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(3, 3))
	c := consentimentoEm(t, EstadoAtivo)
	for range 2_000 {
		valor := sorteio.Int64N(40_000) - 5_000
		err := c.AutorizarDebito(dentro, valor)
		if (err == nil) != (valor > 0 && valor <= c.ValorMaximoCentavos()) {
			t.Fatalf("valor %d: AutorizarDebito = %v", valor, err)
		}
		if valor > c.ValorMaximoCentavos() && !errors.Is(err, ErrValorAcimaDoLimite) {
			t.Fatalf("valor %d acima do limite: erro = %v", valor, err)
		}
	}
}

// Propriedade: uma vez em estado final, nenhum instante posterior autoriza
// débito e nenhuma operação muda o estado.
func TestPropriedade_estadoFinalBloqueiaDebitosParaSempre(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(1, 1))
	finais := map[Estado]error{EstadoRevogado: ErrConsentimentoRevogado, EstadoExpirado: ErrConsentimentoExpirado}
	for estado, erroEsperado := range finais {
		c := consentimentoEm(t, estado)
		trilhaFinal := c.Trilha()
		instanteFinal := trilhaFinal[len(trilhaFinal)-1].Instante
		for range 500 {
			agora := instanteFinal.Add(time.Duration(sorteio.Int64N(int64(20 * 365 * 24 * time.Hour))))
			if err := c.AutorizarDebito(agora, 15_000); !errors.Is(err, erroEsperado) {
				t.Fatalf("%s em %s: AutorizarDebito = %v", estado, agora, err)
			}
			operacao := operacoes[sorteio.IntN(len(operacoes))]
			if err := aplicar(c, operacao, agora); !errors.Is(err, ErrTransicaoInvalida) {
				t.Fatalf("%s em %s: %s = %v", estado, agora, operacao, err)
			}
		}
		if c.Estado() != estado || !reflect.DeepEqual(c.Trilha(), trilhaFinal) {
			t.Errorf("%s mudou: %s %+v", estado, c.Estado(), c.Trilha())
		}
	}
}

// Propriedade: para qualquer sequência de operações com relógio crescente, a
// trilha é uma cadeia contínua que termina no estado atual, e débito só é
// autorizado em ATIVO dentro da vigência.
func TestPropriedade_trilhaEhCadeiaContinua(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(2, 2))
	for range 300 {
		c := novoPendente(t)
		agora := criadoEm
		for range 6 {
			agora = agora.Add(time.Duration(sorteio.Int64N(int64(120 * 24 * time.Hour))))
			_ = aplicar(c, operacoes[sorteio.IntN(len(operacoes))], agora)

			err := c.AutorizarDebito(agora, 15_000)
			podeDebitar := c.Estado() == EstadoAtivo && !agora.Before(inicio) && agora.Before(fim)
			if (err == nil) != podeDebitar {
				t.Fatalf("estado %s em %s: AutorizarDebito = %v", c.Estado(), agora, err)
			}
		}

		trilha := c.Trilha()
		if trilha[0].Operacao != OperacaoCriar || trilha[0].De != "" {
			t.Fatalf("primeiro evento não é a criação: %+v", trilha[0])
		}
		for i := 1; i < len(trilha); i++ {
			if trilha[i].De != trilha[i-1].Para || trilha[i].Instante.Before(trilha[i-1].Instante) || trilha[i-1].Para.Final() {
				t.Fatalf("trilha quebrada em %d: %+v", i, trilha)
			}
		}
		if trilha[len(trilha)-1].Para != c.Estado() {
			t.Fatalf("trilha termina em %s, estado é %s", trilha[len(trilha)-1].Para, c.Estado())
		}
	}
}

func TestTrilha_devolveCopia(t *testing.T) {
	c := novoPendente(t)
	trilha := c.Trilha()
	trilha[0].Para = EstadoAtivo

	if c.Trilha()[0].Para != EstadoPendente {
		t.Error("alterar a cópia alterou a trilha interna")
	}
}

func TestClonar_ehIndependente(t *testing.T) {
	original := novoPendente(t)
	clone := original.Clonar()

	if err := clone.Confirmar(dentro); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}

	if original.Estado() != EstadoPendente || len(original.Trilha()) != 1 {
		t.Errorf("clonar compartilhou estado: %s %+v", original.Estado(), original.Trilha())
	}
}
