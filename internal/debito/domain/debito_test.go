package domain

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"

	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

var (
	criadoEm     = time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC)
	abertura     = time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)
	encerramento = time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC)
	primeira     = abertura.Add(9 * time.Hour)
	umDia        = 24 * time.Hour
	saoPaulo     = time.FixedZone("UTC-3", -3*60*60)
)

var (
	sucesso         = ResultadoProcessamento{Resultado: ResultadoSucesso}
	saldoInsuf      = ResultadoProcessamento{Resultado: ResultadoFalhaTemporaria, Motivo: MotivoSaldoInsuficiente}
	contaEncerrada  = ResultadoProcessamento{Resultado: ResultadoRecusaDefinitiva, Motivo: MotivoContaEncerradaFicticia}
	semResposta     = ResultadoProcessamento{Resultado: ResultadoIndeterminado, Motivo: MotivoResultadoDesconhecido, Detalhe: "timeout simulado"}
	resultadosAceit = []ResultadoProcessamento{sucesso, saldoInsuf, contaEncerrada, semResposta}
)

func dadosFicticios() DadosDebito {
	return DadosDebito{
		ID:              "consentimento-ficticio-001/3",
		ConsentimentoID: "consentimento-ficticio-001",
		Competencia:     time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC),
		ValorCentavos:   12_990,
		JanelaInicio:    abertura,
		JanelaFim:       time.Date(2027, 3, 4, 0, 0, 0, 0, time.UTC),
		Politica:        Politica{MaxTentativas: 3, Intervalo: umDia},
	}
}

func novoAgendado(t *testing.T) *Debito {
	t.Helper()
	d, err := Novo(dadosFicticios(), criadoEm)
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	return d
}

func exigir(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
}

func TestNovo_criaAgendadoComJanelaEmUTC(t *testing.T) {
	dados := dadosFicticios()
	dados.JanelaInicio = time.Date(2027, 3, 2, 15, 30, 0, 0, time.UTC).In(saoPaulo)

	d, err := Novo(dados, criadoEm.In(saoPaulo))

	exigir(t, err)
	if d.Estado() != EstadoAgendado || d.ID() != dados.ID || d.ConsentimentoID() != dados.ConsentimentoID ||
		d.ValorCentavos() != 12_990 || d.Politica() != dados.Politica {
		t.Errorf("dados não preservados: %+v", d)
	}
	if !d.Abertura().Equal(abertura) || !d.Encerramento().Equal(encerramento) || !d.ProximaTentativaEm().Equal(abertura) {
		t.Errorf("janela = [%s, %s), próxima %s", d.Abertura(), d.Encerramento(), d.ProximaTentativaEm())
	}
	quer := []Evento{{Operacao: OperacaoAgendar, De: "", Para: EstadoAgendado, Instante: criadoEm}}
	if !reflect.DeepEqual(d.Trilha(), quer) || len(d.Tentativas()) != 0 {
		t.Errorf("trilha = %+v, tentativas = %+v", d.Trilha(), d.Tentativas())
	}
}

func TestNovo_rejeitaDadosInvalidos(t *testing.T) {
	casos := []struct {
		nome  string
		mudar func(*DadosDebito)
		campo string
	}{
		{"id vazio", func(d *DadosDebito) { d.ID = "" }, "id"},
		{"consentimento vazio", func(d *DadosDebito) { d.ConsentimentoID = "" }, "consentimentoId"},
		{"competência vazia", func(d *DadosDebito) { d.Competencia = time.Time{} }, "competencia"},
		{"valor zero", func(d *DadosDebito) { d.ValorCentavos = 0 }, "valorCentavos"},
		{"valor negativo", func(d *DadosDebito) { d.ValorCentavos = -1 }, "valorCentavos"},
		{"janela sem início", func(d *DadosDebito) { d.JanelaInicio = time.Time{} }, "janelaInicio"},
		{"janela invertida", func(d *DadosDebito) { d.JanelaFim = abertura.AddDate(0, 0, -1) }, "janelaFim"},
		{"janela já encerrada", func(d *DadosDebito) {
			d.JanelaInicio, d.JanelaFim = criadoEm.AddDate(0, 0, -3), criadoEm.AddDate(0, 0, -1)
		}, "janelaFim"},
		{"sem tentativas", func(d *DadosDebito) { d.Politica.MaxTentativas = 0 }, "politica.maxTentativas"},
		{"intervalo zero", func(d *DadosDebito) { d.Politica.Intervalo = 0 }, "politica.intervalo"},
		{"intervalo negativo", func(d *DadosDebito) { d.Politica.Intervalo = -time.Hour }, "politica.intervalo"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			dados := dadosFicticios()
			caso.mudar(&dados)

			d, err := Novo(dados, criadoEm)

			var erroValidacao *consentimento.ErroValidacao
			if d != nil || !errors.As(err, &erroValidacao) || erroValidacao.Campo != caso.campo {
				t.Errorf("= %v, %v; quer *ErroValidacao em %s", d, err, caso.campo)
			}
		})
	}
	dados := dadosFicticios()
	dados.JanelaFim = dados.JanelaInicio
	if _, err := Novo(dados, criadoEm); err != nil {
		t.Errorf("janela de um único dia deveria ser aceita: %v", err)
	}
}

func TestEstado_Final(t *testing.T) {
	quer := map[Estado]bool{EstadoAgendado: false, EstadoProcessando: false, EstadoConcluido: true, EstadoRecusado: true, EstadoExpirado: true}
	for estado, final := range quer {
		if estado.Final() != final {
			t.Errorf("%s.Final() = %v", estado, estado.Final())
		}
	}
}

func TestSucessoNaPrimeiraTentativa(t *testing.T) {
	d := novoAgendado(t)

	exigir(t, d.IniciarTentativa(primeira.In(saoPaulo)))
	if d.Estado() != EstadoProcessando {
		t.Fatalf("estado = %s, quer PROCESSANDO", d.Estado())
	}
	if aberta := d.Tentativas()[0]; aberta.Numero != 1 || !aberta.IniciadaEm.Equal(primeira) || aberta.Concluida() {
		t.Fatalf("tentativa aberta = %+v", aberta)
	}
	exigir(t, d.RegistrarResultado(primeira.Add(time.Second), sucesso))

	quer := Tentativa{Numero: 1, Chave: "consentimento-ficticio-001:2027-02-28:1", IniciadaEm: primeira, ConcluidaEm: primeira.Add(time.Second), Resultado: ResultadoSucesso}
	if d.Estado() != EstadoConcluido || !reflect.DeepEqual(d.Tentativas(), []Tentativa{quer}) {
		t.Errorf("estado %s, tentativas %+v", d.Estado(), d.Tentativas())
	}
	if d.Tentativas()[0].IniciadaEm.Location() != time.UTC {
		t.Error("instante da tentativa não está em UTC")
	}
}

func TestRecusaDefinitivaNaoVoltaParaAgendado(t *testing.T) {
	d := novoAgendado(t)
	exigir(t, d.IniciarTentativa(primeira))

	exigir(t, d.RegistrarResultado(primeira, contaEncerrada))

	ultimo := d.Trilha()[len(d.Trilha())-1]
	if d.Estado() != EstadoRecusado || ultimo.Motivo != MotivoContaEncerradaFicticia {
		t.Errorf("estado %s, evento %+v", d.Estado(), ultimo)
	}
	if err := d.IniciarTentativa(primeira.Add(umDia)); !errors.Is(err, ErrTransicaoInvalida) {
		t.Errorf("nova tentativa após recusa = %v", err)
	}
}

func TestFalhaTemporariaRespeitaIntervalo(t *testing.T) {
	d := novoAgendado(t)
	exigir(t, d.IniciarTentativa(primeira))
	exigir(t, d.RegistrarResultado(primeira, saldoInsuf))

	if d.Estado() != EstadoAgendado || !d.ProximaTentativaEm().Equal(primeira.Add(umDia)) {
		t.Fatalf("estado %s, próxima %s", d.Estado(), d.ProximaTentativaEm())
	}
	antes := d.Clonar()
	if err := d.IniciarTentativa(primeira.Add(umDia - time.Nanosecond)); !errors.Is(err, ErrAntesDoIntervalo) {
		t.Errorf("antes do intervalo = %v, quer ErrAntesDoIntervalo", err)
	}
	if !reflect.DeepEqual(d, antes) {
		t.Error("tentativa recusada alterou o débito")
	}

	exigir(t, d.IniciarTentativa(primeira.Add(umDia)))
	exigir(t, d.RegistrarResultado(primeira.Add(umDia), sucesso))
	if d.Estado() != EstadoConcluido || len(d.Tentativas()) != 2 || d.Tentativas()[0].Motivo != MotivoSaldoInsuficiente {
		t.Errorf("estado %s, tentativas %+v", d.Estado(), d.Tentativas())
	}
}

func TestTentativasEsgotadasLevamARecusado(t *testing.T) {
	dados := dadosFicticios()
	dados.Politica.Intervalo = time.Hour
	d, err := Novo(dados, criadoEm)
	exigir(t, err)

	for i := range 3 {
		instante := primeira.Add(time.Duration(i) * time.Hour)
		exigir(t, d.IniciarTentativa(instante))
		exigir(t, d.RegistrarResultado(instante, saldoInsuf))
	}

	ultimo := d.Trilha()[len(d.Trilha())-1]
	if d.Estado() != EstadoRecusado || ultimo.Motivo != MotivoTentativasEsgotadas || len(d.Tentativas()) != 3 {
		t.Errorf("estado %s, evento %+v, %d tentativas", d.Estado(), ultimo, len(d.Tentativas()))
	}
	if d.Tentativas()[2].Motivo != MotivoSaldoInsuficiente {
		t.Errorf("última tentativa deveria guardar o motivo original: %+v", d.Tentativas()[2])
	}
}

func TestJanelaEsgotadaLevaAExpirado(t *testing.T) {
	d := novoAgendado(t)
	ultimoDia := encerramento.Add(-10 * time.Hour)
	exigir(t, d.IniciarTentativa(ultimoDia))

	exigir(t, d.RegistrarResultado(ultimoDia, saldoInsuf))

	ultimo := d.Trilha()[len(d.Trilha())-1]
	if d.Estado() != EstadoExpirado || ultimo.Motivo != MotivoJanelaEncerrada {
		t.Errorf("estado %s, evento %+v", d.Estado(), ultimo)
	}
}

func TestLimiteEJanelaEsgotadosJuntosLevamARecusado(t *testing.T) {
	dados := dadosFicticios()
	dados.Politica.MaxTentativas = 1
	d, err := Novo(dados, criadoEm)
	exigir(t, err)
	exigir(t, d.IniciarTentativa(encerramento.Add(-time.Hour)))

	exigir(t, d.RegistrarResultado(encerramento.Add(-time.Hour), saldoInsuf))

	if d.Estado() != EstadoRecusado {
		t.Errorf("estado = %s, quer RECUSADO", d.Estado())
	}
}

func TestResultadoIndeterminadoTravaSemRetentativa(t *testing.T) {
	d := novoAgendado(t)
	exigir(t, d.IniciarTentativa(primeira))

	exigir(t, d.RegistrarResultado(primeira.Add(30*time.Second), semResposta))

	if d.Estado() != EstadoProcessando {
		t.Fatalf("estado = %s, quer PROCESSANDO", d.Estado())
	}
	if tentativa := d.Tentativas()[0]; tentativa.Resultado != ResultadoIndeterminado || tentativa.Detalhe != "timeout simulado" {
		t.Errorf("tentativa = %+v", tentativa)
	}
	depois := primeira.Add(2 * umDia)
	if err := d.IniciarTentativa(depois); !errors.Is(err, ErrTentativaEmAndamento) {
		t.Errorf("IniciarTentativa = %v, quer ErrTentativaEmAndamento", err)
	}
	if err := d.RegistrarResultado(depois, sucesso); !errors.Is(err, ErrTransicaoInvalida) || !strings.Contains(err.Error(), "já registrado") {
		t.Errorf("RegistrarResultado de novo = %v", err)
	}
	if err := d.Expirar(encerramento.Add(umDia)); !errors.Is(err, ErrTentativaEmAndamento) {
		t.Errorf("Expirar = %v, quer ErrTentativaEmAndamento", err)
	}
}

func TestBloquearTentativa(t *testing.T) {
	d := novoAgendado(t)

	exigir(t, d.BloquearTentativa(primeira, "consentimento revogado"))

	quer := Tentativa{Numero: 1, Chave: "consentimento-ficticio-001:2027-02-28:1", IniciadaEm: primeira, ConcluidaEm: primeira, Resultado: ResultadoBloqueada,
		Motivo: MotivoConsentimentoNaoAutoriza, Detalhe: "consentimento revogado"}
	if d.Estado() != EstadoRecusado || !reflect.DeepEqual(d.Tentativas(), []Tentativa{quer}) {
		t.Errorf("estado %s, tentativas %+v", d.Estado(), d.Tentativas())
	}
}

func TestRegistrarResultadoRejeitaResultadoNaoAceito(t *testing.T) {
	for _, resultado := range []Resultado{ResultadoBloqueada, "", "DESCONHECIDO"} {
		d := novoAgendado(t)
		exigir(t, d.IniciarTentativa(primeira))
		antes := d.Clonar()

		err := d.RegistrarResultado(primeira, ResultadoProcessamento{Resultado: resultado})

		var erroValidacao *consentimento.ErroValidacao
		if !errors.As(err, &erroValidacao) || erroValidacao.Campo != "resultado" {
			t.Errorf("%q: erro = %v", resultado, err)
		}
		if !reflect.DeepEqual(d, antes) {
			t.Errorf("%q: resultado rejeitado alterou o débito", resultado)
		}
	}
}

func TestExpirar(t *testing.T) {
	d := novoAgendado(t)
	if err := d.Expirar(encerramento.Add(-time.Nanosecond)); !errors.Is(err, ErrTransicaoInvalida) || !strings.Contains(err.Error(), "janela ainda aberta") {
		t.Errorf("antes do encerramento = %v", err)
	}

	exigir(t, d.Expirar(encerramento))

	if d.Estado() != EstadoExpirado || d.Trilha()[1].Motivo != MotivoJanelaEncerrada {
		t.Errorf("estado %s, trilha %+v", d.Estado(), d.Trilha())
	}
}

// estadosDeTeste monta um débito em cada situação relevante, pelo único
// caminho válido.
func estadosDeTeste(t *testing.T) map[string]*Debito {
	t.Helper()
	agendado := novoAgendado(t)
	processando := novoAgendado(t)
	exigir(t, processando.IniciarTentativa(primeira))
	indeterminado := processando.Clonar()
	exigir(t, indeterminado.RegistrarResultado(primeira, semResposta))
	concluido := processando.Clonar()
	exigir(t, concluido.RegistrarResultado(primeira, sucesso))
	recusado := processando.Clonar()
	exigir(t, recusado.RegistrarResultado(primeira, contaEncerrada))
	expirado := novoAgendado(t)
	exigir(t, expirado.Expirar(encerramento))
	return map[string]*Debito{
		"AGENDADO": agendado, "PROCESSANDO": processando, "PROCESSANDO-indeterminado": indeterminado,
		"CONCLUIDO": concluido, "RECUSADO": recusado, "EXPIRADO": expirado,
	}
}

// TestMatrizDeTransicoes aplica cada operação a cada situação. Destino vazio
// significa operação recusada, sem nenhuma alteração.
func TestMatrizDeTransicoes(t *testing.T) {
	dentro := primeira.Add(umDia)
	operacoes := map[string]func(*Debito) error{
		"Iniciar":          func(d *Debito) error { return d.IniciarTentativa(dentro) },
		"Bloquear":         func(d *Debito) error { return d.BloquearTentativa(dentro, "revogado") },
		"Sucesso":          func(d *Debito) error { return d.RegistrarResultado(dentro, sucesso) },
		"FalhaTemporaria":  func(d *Debito) error { return d.RegistrarResultado(dentro, saldoInsuf) },
		"Expirar":          func(d *Debito) error { return d.Expirar(encerramento) },
		"Retomar":          func(d *Debito) error { return d.RetomarTentativa(dentro) },
		"ResolverConsulta": func(d *Debito) error { return d.ResolverPorConsulta(encerramento, &sucesso) },
	}
	permitidas := map[string]Estado{
		"AGENDADO/Iniciar":                           EstadoProcessando,
		"AGENDADO/Bloquear":                          EstadoRecusado,
		"AGENDADO/Expirar":                           EstadoExpirado,
		"PROCESSANDO/Sucesso":                        EstadoConcluido,
		"PROCESSANDO/FalhaTemporaria":                EstadoAgendado,
		"PROCESSANDO-indeterminado/Retomar":          EstadoProcessando,
		"PROCESSANDO-indeterminado/ResolverConsulta": EstadoConcluido,
	}
	erroEsperado := map[string]error{
		"PROCESSANDO/Iniciar":                ErrTentativaEmAndamento,
		"PROCESSANDO/Bloquear":               ErrTentativaEmAndamento,
		"PROCESSANDO/Expirar":                ErrTentativaEmAndamento,
		"PROCESSANDO-indeterminado/Iniciar":  ErrTentativaEmAndamento,
		"PROCESSANDO-indeterminado/Bloquear": ErrTentativaEmAndamento,
		"PROCESSANDO-indeterminado/Expirar":  ErrTentativaEmAndamento,
	}

	casos := 0
	for situacao := range estadosDeTeste(t) {
		for nomeOperacao, operacao := range operacoes {
			casos++
			chave := situacao + "/" + nomeOperacao
			t.Run(chave, func(t *testing.T) {
				d := estadosDeTeste(t)[situacao]
				antes := d.Clonar()

				err := operacao(d)

				if destino, permitida := permitidas[chave]; permitida {
					exigir(t, err)
					if d.Estado() != destino || len(d.Trilha()) != len(antes.Trilha())+1 {
						t.Errorf("estado %s, trilha %+v", d.Estado(), d.Trilha())
					}
					return
				}
				quer, especifico := erroEsperado[chave]
				if !especifico {
					quer = ErrTransicaoInvalida
				}
				if !errors.Is(err, quer) {
					t.Fatalf("erro = %v, quer %v", err, quer)
				}
				var erroTransicao *ErroTransicao
				if errors.As(err, &erroTransicao) && (erroTransicao.Estado != antes.Estado() || !strings.Contains(err.Error(), string(antes.Estado()))) {
					t.Errorf("erro sem contexto: %v", err)
				}
				if !reflect.DeepEqual(d, antes) {
					t.Errorf("operação recusada alterou o débito")
				}
			})
		}
	}
	if casos != 42 {
		t.Fatalf("matriz com %d casos, quer 6 situações x 7 operações", casos)
	}
}

func TestTentativaForaDaJanela(t *testing.T) {
	for nome, tentar := range map[string]func(*Debito, time.Time) error{
		"Iniciar":  (*Debito).IniciarTentativa,
		"Bloquear": func(d *Debito, agora time.Time) error { return d.BloquearTentativa(agora, "x") },
	} {
		d := novoAgendado(t)
		if err := tentar(d, abertura.Add(-time.Nanosecond)); !errors.Is(err, ErrForaDaJanela) {
			t.Errorf("%s antes da abertura = %v", nome, err)
		}
		if err := tentar(d, encerramento); !errors.Is(err, ErrJanelaEncerrada) {
			t.Errorf("%s no encerramento = %v", nome, err)
		}
		exigir(t, tentar(d, abertura))
	}
}

func TestCopiasSaoIndependentes(t *testing.T) {
	d := novoAgendado(t)
	exigir(t, d.IniciarTentativa(primeira))
	copia := d.Clonar()
	tentativas, trilha := d.Tentativas(), d.Trilha()
	tentativas[0].Resultado = ResultadoSucesso
	trilha[0].Para = EstadoConcluido

	exigir(t, copia.RegistrarResultado(primeira, sucesso))

	if d.Estado() != EstadoProcessando || d.Tentativas()[0].Concluida() || d.Trilha()[0].Para != EstadoAgendado {
		t.Errorf("cópias compartilham memória com o original: %+v", d)
	}
}

// Propriedade: para qualquer sequência de operações com relógio crescente,
// as tentativas são numeradas em sequência, respeitam janela, intervalo e
// limite, há no máximo um sucesso, e a trilha é uma cadeia contínua.
func TestPropriedade_tentativasRespeitamPoliticaETrilhaEhContinua(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(6, 6))
	for range 500 {
		dados := dadosFicticios()
		dados.Politica = Politica{MaxTentativas: 1 + sorteio.IntN(5), Intervalo: time.Duration(1+sorteio.IntN(36)) * time.Hour}
		d, err := Novo(dados, criadoEm)
		exigir(t, err)
		agora := abertura.Add(-6 * time.Hour)
		for range 25 {
			agora = agora.Add(time.Duration(sorteio.Int64N(int64(20 * time.Hour))))
			switch sorteio.IntN(6) {
			case 0, 1:
				_ = d.IniciarTentativa(agora)
			case 2:
				_ = d.RegistrarResultado(agora, resultadosAceit[sorteio.IntN(len(resultadosAceit))])
			case 3:
				_ = d.RetomarTentativa(agora)
			case 4:
				consultado := resultadosAceit[sorteio.IntN(3)]
				_ = d.ResolverPorConsulta(agora, &consultado)
			default:
				_ = d.Expirar(agora)
			}
		}

		tentativas := d.Tentativas()
		if len(tentativas) > dados.Politica.MaxTentativas {
			t.Fatalf("%d tentativas, limite %d", len(tentativas), dados.Politica.MaxTentativas)
		}
		sucessos := 0
		for i, tentativa := range tentativas {
			if tentativa.Numero != i+1 || tentativa.IniciadaEm.Before(abertura) || !tentativa.IniciadaEm.Before(encerramento) {
				t.Fatalf("tentativa fora de ordem ou da janela: %+v", tentativa)
			}
			if i > 0 && tentativa.IniciadaEm.Sub(tentativas[i-1].IniciadaEm) < dados.Politica.Intervalo {
				t.Fatalf("intervalo desrespeitado: %+v", tentativas)
			}
			if !tentativa.Concluida() && (i != len(tentativas)-1 || d.Estado() != EstadoProcessando) {
				t.Fatalf("tentativa aberta fora do lugar: %+v em %s", tentativas, d.Estado())
			}
			if tentativa.Resultado == ResultadoSucesso {
				sucessos++
			}
		}
		if sucessos > 1 || (d.Estado() == EstadoConcluido) != (sucessos == 1) {
			t.Fatalf("%d sucessos em estado %s", sucessos, d.Estado())
		}

		trilha := d.Trilha()
		for i := 1; i < len(trilha); i++ {
			if trilha[i].De != trilha[i-1].Para || trilha[i-1].Para.Final() || trilha[i].Instante.Before(trilha[i-1].Instante) {
				t.Fatalf("trilha quebrada em %d: %+v", i, trilha)
			}
		}
		if trilha[len(trilha)-1].Para != d.Estado() {
			t.Fatalf("trilha termina em %s, estado %s", trilha[len(trilha)-1].Para, d.Estado())
		}
	}
}

func TestChaveDeIdempotencia(t *testing.T) {
	d := novoAgendado(t)
	if d.ChaveDaTentativa() != "" || d.Indeterminado() {
		t.Fatalf("débito sem tentativa: chave %q, indeterminado %v", d.ChaveDaTentativa(), d.Indeterminado())
	}
	exigir(t, d.IniciarTentativa(primeira))
	if d.ChaveDaTentativa() != "consentimento-ficticio-001:2027-02-28:1" {
		t.Errorf("chave = %q", d.ChaveDaTentativa())
	}
	exigir(t, d.RegistrarResultado(primeira, saldoInsuf))
	exigir(t, d.IniciarTentativa(primeira.Add(umDia)))

	if d.ChaveDaTentativa() != "consentimento-ficticio-001:2027-02-28:2" {
		t.Errorf("nova tentativa lógica deveria ter chave nova: %q", d.ChaveDaTentativa())
	}
	if !d.Competencia().Equal(time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC)) || d.Dados().ID != d.ID() {
		t.Errorf("competência %s, dados %+v", d.Competencia(), d.Dados())
	}
}

func TestLerChave(t *testing.T) {
	for _, original := range []Chave{
		{ConsentimentoID: "consentimento-ficticio-001", Competencia: time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC), TentativaLogica: 1},
		{ConsentimentoID: "consentimento:ficticio:2027-01-01:9", Competencia: time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC), TentativaLogica: 12},
	} {
		lida, err := LerChave(original.String())
		if err != nil || lida != original {
			t.Errorf("LerChave(%q) = %+v, %v", original, lida, err)
		}
	}
	for _, invalida := range []string{
		"", "chave-ilegivel", ":2027-02-28:1", "c:2027-02-28", "c:2027-2-28:1", "c:2027-02-28:0", "c:2027-02-28:01", "c:2027-02-28:-1",
		"c:2027-02-30:1", "c:2027-02-28:99999999999999999999",
	} {
		_, err := LerChave(invalida)
		var erroValidacao *consentimento.ErroValidacao
		if !errors.As(err, &erroValidacao) || erroValidacao.Campo != "chave" {
			t.Errorf("LerChave(%q): %v; quer *ErroValidacao em chave", invalida, err)
		}
	}
}

func TestImpressaoDe(t *testing.T) {
	dados := dadosFicticios()
	comHorario := dados
	comHorario.Competencia = dados.Competencia.Add(15 * time.Hour)
	comHorario.JanelaInicio = dados.JanelaInicio.Add(9 * time.Hour)
	if !reflect.DeepEqual(ImpressaoDe(dados), ImpressaoDe(comHorario)) {
		t.Error("o horário não deveria mudar a impressão: só a data conta")
	}
	outroValor := dados
	outroValor.ValorCentavos++
	if ImpressaoDe(outroValor)["valorCentavos"] == ImpressaoDe(dados)["valorCentavos"] {
		t.Error("valor diferente deveria mudar a impressão")
	}
	if len(ImpressaoDe(dados)) != 7 {
		t.Errorf("impressão = %+v", ImpressaoDe(dados))
	}
}

func indeterminado(t *testing.T) *Debito {
	t.Helper()
	d := novoAgendado(t)
	exigir(t, d.IniciarTentativa(primeira))
	exigir(t, d.RegistrarResultado(primeira.Add(time.Minute), semResposta))
	return d
}

func TestRetomarTentativaReenviaAMesmaChave(t *testing.T) {
	d := indeterminado(t)
	if !d.Indeterminado() {
		t.Fatal("deveria estar indeterminado")
	}

	exigir(t, d.RetomarTentativa(primeira.Add(10*time.Minute)))

	tentativas := d.Tentativas()
	quer := Tentativa{Numero: 1, Chave: "consentimento-ficticio-001:2027-02-28:1", Reenvios: 1, IniciadaEm: primeira}
	if len(tentativas) != 1 || tentativas[0] != quer || d.Indeterminado() || d.Estado() != EstadoProcessando {
		t.Fatalf("tentativas %+v, estado %s", tentativas, d.Estado())
	}
	ultimo := d.Trilha()[len(d.Trilha())-1]
	if ultimo.Operacao != OperacaoRetomarTentativa || ultimo.De != EstadoProcessando || ultimo.Motivo != MotivoResultadoDesconhecido {
		t.Errorf("evento = %+v", ultimo)
	}
	if err := d.RetomarTentativa(primeira.Add(time.Hour)); !errors.Is(err, ErrTransicaoInvalida) {
		t.Errorf("retomar tentativa já reaberta = %v", err)
	}

	sucessoComTransacao := sucesso
	sucessoComTransacao.TransacaoID = "transacao-ficticia-1"
	exigir(t, d.RegistrarResultado(primeira.Add(11*time.Minute), sucessoComTransacao))
	if d.Estado() != EstadoConcluido || d.Tentativas()[0].TransacaoID != "transacao-ficticia-1" {
		t.Errorf("estado %s, tentativa %+v", d.Estado(), d.Tentativas()[0])
	}
}

func TestRetomarDepoisDaJanelaERecusado(t *testing.T) {
	d := indeterminado(t)
	antes := d.Clonar()

	if err := d.RetomarTentativa(encerramento); !errors.Is(err, ErrJanelaEncerrada) {
		t.Errorf("= %v, quer ErrJanelaEncerrada", err)
	}
	if !reflect.DeepEqual(d, antes) {
		t.Error("retomada recusada alterou o débito")
	}
}

func TestResolverPorConsulta(t *testing.T) {
	esgotavel := func(t *testing.T) *Debito {
		dados := dadosFicticios()
		dados.Politica.MaxTentativas = 1
		d, err := Novo(dados, criadoEm)
		exigir(t, err)
		exigir(t, d.IniciarTentativa(primeira))
		exigir(t, d.RegistrarResultado(primeira, semResposta))
		return d
	}
	casos := []struct {
		nome      string
		debito    func(*testing.T) *Debito
		resultado *ResultadoProcessamento
		estado    Estado
		tentativa Resultado
		motivo    Motivo
	}{
		{"chave não encontrada", indeterminado, nil, EstadoExpirado, ResultadoNaoRecebido, MotivoJanelaEncerrada},
		{"sucesso original", indeterminado, &sucesso, EstadoConcluido, ResultadoSucesso, ""},
		{"recusa original", indeterminado, &contaEncerrada, EstadoRecusado, ResultadoRecusaDefinitiva, MotivoContaEncerradaFicticia},
		{"falha temporária sem janela", indeterminado, &saldoInsuf, EstadoExpirado, ResultadoFalhaTemporaria, MotivoJanelaEncerrada},
		{"falha temporária sem tentativas", esgotavel, &saldoInsuf, EstadoRecusado, ResultadoFalhaTemporaria, MotivoTentativasEsgotadas},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			d := caso.debito(t)

			exigir(t, d.ResolverPorConsulta(encerramento.Add(time.Hour), caso.resultado))

			ultimo := d.Trilha()[len(d.Trilha())-1]
			tentativa := d.Tentativas()[len(d.Tentativas())-1]
			if d.Estado() != caso.estado || tentativa.Resultado != caso.tentativa || ultimo.Motivo != caso.motivo || ultimo.Operacao != OperacaoResolverPorConsulta {
				t.Errorf("estado %s, tentativa %+v, evento %+v", d.Estado(), tentativa, ultimo)
			}
			if !tentativa.ConcluidaEm.Equal(encerramento.Add(time.Hour)) {
				t.Errorf("conclusão = %s", tentativa.ConcluidaEm)
			}
		})
	}
	if tentativa := func() Tentativa {
		d := indeterminado(t)
		exigir(t, d.ResolverPorConsulta(encerramento, nil))
		return d.Tentativas()[0]
	}(); tentativa.Motivo != MotivoChaveNaoEncontrada {
		t.Errorf("tentativa não recebida = %+v", tentativa)
	}
}

func TestResolverPorConsultaRecusas(t *testing.T) {
	d := indeterminado(t)
	antes := d.Clonar()
	if err := d.ResolverPorConsulta(encerramento.Add(-time.Nanosecond), nil); !errors.Is(err, ErrTransicaoInvalida) || !strings.Contains(err.Error(), "janela aberta") {
		t.Errorf("com a janela aberta = %v", err)
	}
	var erroValidacao *consentimento.ErroValidacao
	if err := d.ResolverPorConsulta(encerramento, &semResposta); !errors.As(err, &erroValidacao) {
		t.Errorf("consulta com resultado indeterminado = %v", err)
	}
	if !reflect.DeepEqual(d, antes) {
		t.Error("consulta recusada alterou o débito")
	}
}

func TestAssumirAbandono(t *testing.T) {
	const prazo = time.Minute
	reenviada := primeira.Add(time.Hour)
	aberta := func(t *testing.T) *Debito {
		d := novoAgendado(t)
		exigir(t, d.IniciarTentativa(primeira))
		return d
	}
	casos := []struct {
		nome       string
		preparar   func(*testing.T) *Debito
		agora      time.Time
		abandonada bool
	}{
		{"um instante antes do prazo", aberta, primeira.Add(prazo - time.Nanosecond), false},
		{"exatamente no prazo", aberta, primeira.Add(prazo), true},
		{"depois da janela", aberta, encerramento.Add(umDia), true},
		{"reenvio conta prazo novo", func(t *testing.T) *Debito {
			d := aberta(t)
			exigir(t, d.RegistrarResultado(primeira, semResposta))
			exigir(t, d.RetomarTentativa(reenviada))
			return d
		}, reenviada.Add(prazo - time.Nanosecond), false},
		{"reenvio também abandonado", func(t *testing.T) *Debito {
			d := aberta(t)
			exigir(t, d.RegistrarResultado(primeira, semResposta))
			exigir(t, d.RetomarTentativa(reenviada))
			return d
		}, reenviada.Add(prazo), true},
		{"sem tentativa", novoAgendado, encerramento, false},
		{"já indeterminada", func(t *testing.T) *Debito {
			d := aberta(t)
			exigir(t, d.RegistrarResultado(primeira, semResposta))
			return d
		}, encerramento, false},
		{"concluído", func(t *testing.T) *Debito {
			d := aberta(t)
			exigir(t, d.RegistrarResultado(primeira, sucesso))
			return d
		}, encerramento, false},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			d := caso.preparar(t)
			antes := d.Clonar()

			d.AssumirAbandono(caso.agora.In(saoPaulo), prazo)

			if !caso.abandonada {
				if !reflect.DeepEqual(d, antes) {
					t.Fatalf("débito alterado: %+v", d.Tentativas())
				}
				return
			}
			anterior, atual := antes.Tentativas()[0], d.Tentativas()[0]
			quer := anterior
			quer.ConcluidaEm, quer.Resultado, quer.Motivo = caso.agora, ResultadoIndeterminado, MotivoResultadoDesconhecido
			quer.Detalhe = "resultado não registrado dentro do prazo de resposta"
			if atual != quer || !d.Indeterminado() || !reflect.DeepEqual(d.Trilha(), antes.Trilha()) {
				t.Errorf("tentativa = %+v, quer %+v", atual, quer)
			}
		})
	}
}
