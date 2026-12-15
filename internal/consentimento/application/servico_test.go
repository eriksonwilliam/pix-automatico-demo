package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/infrastructure/memoria"
)

var (
	criadoEm = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	inicio   = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	fim      = time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	ctx      = context.Background()
)

const valorFicticio int64 = 12_990

type relogioControlado struct{ agora time.Time }

func (r *relogioControlado) Agora() time.Time { return r.agora }

func geradorSequencial() application.GeradorID {
	proximo := 0
	return func() string {
		proximo++
		return fmt.Sprintf("consentimento-ficticio-%03d", proximo)
	}
}

func comandoFicticio() application.ComandoCriar {
	return application.ComandoCriar{
		PagadorID:           "pagador-ficticio-001",
		RecebedorID:         "recebedor-ficticio-academia",
		ValorMaximoCentavos: 12_990,
		Periodicidade:       domain.PeriodicidadeMensal,
		Vigencia:            domain.Vigencia{Inicio: inicio, Fim: fim},
	}
}

type cenario struct {
	servico     *application.Servico
	repositorio application.Repositorio
	relogio     *relogioControlado
}

func novoCenario(repositorio application.Repositorio) *cenario {
	relogio := &relogioControlado{agora: criadoEm}
	return &cenario{
		servico:     application.NovoServico(repositorio, relogio.Agora, geradorSequencial()),
		repositorio: repositorio,
		relogio:     relogio,
	}
}

func (c *cenario) criar(t *testing.T) string {
	t.Helper()
	consentimento, err := c.servico.Criar(ctx, comandoFicticio())
	if err != nil {
		t.Fatalf("Criar: %v", err)
	}
	return consentimento.ID()
}

func (c *cenario) persistido(t *testing.T, id string) *domain.Consentimento {
	t.Helper()
	consentimento, err := c.repositorio.Buscar(ctx, id)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	return consentimento
}

func estadosDaTrilha(consentimento *domain.Consentimento) []domain.Estado {
	var estados []domain.Estado
	for _, evento := range consentimento.Trilha() {
		estados = append(estados, evento.Para)
	}
	return estados
}

func TestRevogacaoBloqueiaDebitosFuturos(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio())
	id := c.criar(t)
	c.relogio.agora = criadoEm.Add(time.Hour)
	if _, err := c.servico.Confirmar(ctx, id); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}
	c.relogio.agora = time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	if err := c.servico.AutorizarDebito(ctx, id, valorFicticio); err != nil {
		t.Fatalf("débito antes da revogação deveria ser autorizado: %v", err)
	}

	c.relogio.agora = time.Date(2027, 3, 20, 9, 0, 0, 0, time.UTC)
	if _, err := c.servico.Revogar(ctx, id); err != nil {
		t.Fatalf("Revogar: %v", err)
	}

	for _, agora := range []time.Time{c.relogio.agora, time.Date(2027, 4, 10, 9, 0, 0, 0, time.UTC), fim.Add(-time.Second)} {
		c.relogio.agora = agora
		if err := c.servico.AutorizarDebito(ctx, id, valorFicticio); !errors.Is(err, domain.ErrConsentimentoRevogado) {
			t.Errorf("débito em %s = %v, quer ErrConsentimentoRevogado", agora, err)
		}
	}
	persistido := c.persistido(t, id)
	if persistido.Estado() != domain.EstadoRevogado {
		t.Errorf("estado persistido = %s", persistido.Estado())
	}
	if got := fmt.Sprint(estadosDaTrilha(persistido)); got != "[PENDENTE ATIVO REVOGADO]" {
		t.Errorf("trilha = %s", got)
	}
}

func TestExpiracaoBloqueiaDebitosMesmoSemExpirarExplicito(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio())
	id := c.criar(t)
	if _, err := c.servico.Confirmar(ctx, id); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}

	c.relogio.agora = fim
	if err := c.servico.AutorizarDebito(ctx, id, valorFicticio); !errors.Is(err, domain.ErrConsentimentoExpirado) {
		t.Fatalf("débito no fim da vigência sem Expirar = %v, quer ErrConsentimentoExpirado", err)
	}
	if _, err := c.servico.Revogar(ctx, id); !errors.Is(err, domain.ErrTransicaoInvalida) {
		t.Errorf("Revogar após o fim = %v, quer ErrTransicaoInvalida", err)
	}

	if _, err := c.servico.Expirar(ctx, id); err != nil {
		t.Fatalf("Expirar: %v", err)
	}
	c.relogio.agora = fim.AddDate(1, 0, 0)
	if err := c.servico.AutorizarDebito(ctx, id, valorFicticio); !errors.Is(err, domain.ErrConsentimentoExpirado) {
		t.Errorf("débito após Expirar = %v, quer ErrConsentimentoExpirado", err)
	}
	if got := fmt.Sprint(estadosDaTrilha(c.persistido(t, id))); got != "[PENDENTE ATIVO EXPIRADO]" {
		t.Errorf("trilha = %s", got)
	}
}

func TestValorAcimaDoLimiteRejeitadoAntesDoDebito(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio())
	id := c.criar(t)
	if _, err := c.servico.Confirmar(ctx, id); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}
	c.relogio.agora = time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)

	if err := c.servico.AutorizarDebito(ctx, id, valorFicticio); err != nil {
		t.Errorf("valor igual ao máximo = %v, quer nil", err)
	}
	if err := c.servico.AutorizarDebito(ctx, id, valorFicticio+1); !errors.Is(err, domain.ErrValorAcimaDoLimite) {
		t.Errorf("máximo + 1 = %v, quer ErrValorAcimaDoLimite", err)
	}
}

func TestPendenteRevogadoNuncaAutorizaDebito(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio())
	id := c.criar(t)

	if _, err := c.servico.Revogar(ctx, id); err != nil {
		t.Fatalf("Revogar pendente: %v", err)
	}
	if _, err := c.servico.Confirmar(ctx, id); !errors.Is(err, domain.ErrTransicaoInvalida) {
		t.Errorf("Confirmar revogado = %v, quer ErrTransicaoInvalida", err)
	}
	c.relogio.agora = time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)
	if err := c.servico.AutorizarDebito(ctx, id, valorFicticio); !errors.Is(err, domain.ErrConsentimentoRevogado) {
		t.Errorf("AutorizarDebito = %v, quer ErrConsentimentoRevogado", err)
	}
	if got := fmt.Sprint(estadosDaTrilha(c.persistido(t, id))); got != "[PENDENTE REVOGADO]" {
		t.Errorf("trilha = %s", got)
	}
}

func TestPendenteExpiradoSemConfirmacao(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio())
	id := c.criar(t)
	c.relogio.agora = fim

	if _, err := c.servico.Confirmar(ctx, id); !errors.Is(err, domain.ErrTransicaoInvalida) {
		t.Errorf("Confirmar no fim = %v, quer ErrTransicaoInvalida", err)
	}
	consentimento, err := c.servico.Expirar(ctx, id)
	if err != nil || consentimento.Estado() != domain.EstadoExpirado {
		t.Fatalf("Expirar = %v, %v", consentimento, err)
	}
}

func TestOperacaoRecusadaNaoPersiste(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio())
	id := c.criar(t)

	if _, err := c.servico.Expirar(ctx, id); !errors.Is(err, domain.ErrTransicaoInvalida) {
		t.Fatalf("Expirar antes do fim = %v, quer ErrTransicaoInvalida", err)
	}

	if persistido := c.persistido(t, id); persistido.Estado() != domain.EstadoPendente || len(persistido.Trilha()) != 1 {
		t.Errorf("persistido = %s %+v", persistido.Estado(), persistido.Trilha())
	}
}

func TestCriarRejeitaDadosInvalidosSemPersistir(t *testing.T) {
	repositorio := &repositorioEspiao{Repositorio: memoria.NovoRepositorio()}
	c := novoCenario(repositorio)
	comando := comandoFicticio()
	comando.ValorMaximoCentavos = 0

	_, err := c.servico.Criar(ctx, comando)

	var erroValidacao *domain.ErroValidacao
	if !errors.As(err, &erroValidacao) {
		t.Fatalf("erro = %v, quer *ErroValidacao", err)
	}
	if repositorio.salvos != 0 {
		t.Errorf("%d consentimentos salvos, quer 0", repositorio.salvos)
	}
}

func TestIDInexistente(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio())
	const id = "consentimento-ficticio-inexistente"

	operacoes := map[string]func() error{
		"Confirmar":       func() error { _, err := c.servico.Confirmar(ctx, id); return err },
		"Revogar":         func() error { _, err := c.servico.Revogar(ctx, id); return err },
		"Expirar":         func() error { _, err := c.servico.Expirar(ctx, id); return err },
		"AutorizarDebito": func() error { return c.servico.AutorizarDebito(ctx, id, valorFicticio) },
	}
	for nome, operacao := range operacoes {
		if err := operacao(); !errors.Is(err, domain.ErrConsentimentoNaoEncontrado) {
			t.Errorf("%s = %v, quer ErrConsentimentoNaoEncontrado", nome, err)
		}
	}
}

func TestFalhaAoSalvarEhPropagada(t *testing.T) {
	falha := errors.New("falha simulada de persistência")
	repositorio := &repositorioEspiao{Repositorio: memoria.NovoRepositorio()}
	c := novoCenario(repositorio)
	id := c.criar(t)

	repositorio.erroSalvar = falha
	if _, err := c.servico.Criar(ctx, comandoFicticio()); !errors.Is(err, falha) {
		t.Errorf("Criar = %v, quer falha simulada", err)
	}
	if _, err := c.servico.Confirmar(ctx, id); !errors.Is(err, falha) {
		t.Errorf("Confirmar = %v, quer falha simulada", err)
	}
	if persistido := c.persistido(t, id); persistido.Estado() != domain.EstadoPendente {
		t.Errorf("estado persistido = %s, quer PENDENTE", persistido.Estado())
	}
}

// Os exemplos de testdata representam cenários de uso; todos devem ser
// aceitos e percorrer o ciclo completo até a expiração.
func TestExemplosFicticiosPercorremOCiclo(t *testing.T) {
	type exemplo struct {
		PagadorID           string    `json:"pagadorId"`
		RecebedorID         string    `json:"recebedorId"`
		ValorMaximoCentavos int64     `json:"valorMaximoCentavos"`
		Periodicidade       string    `json:"periodicidade"`
		IntervaloDias       int       `json:"intervaloDias"`
		Inicio              time.Time `json:"inicio"`
		Fim                 time.Time `json:"fim"`
	}
	conteudo, err := os.ReadFile("testdata/consentimentos.json")
	if err != nil {
		t.Fatalf("ler exemplos: %v", err)
	}
	var exemplos []exemplo
	if err := json.Unmarshal(conteudo, &exemplos); err != nil {
		t.Fatalf("decodificar exemplos: %v", err)
	}
	if len(exemplos) == 0 {
		t.Fatal("nenhum exemplo")
	}

	for _, e := range exemplos {
		t.Run(e.RecebedorID, func(t *testing.T) {
			c := novoCenario(memoria.NovoRepositorio())
			consentimento, err := c.servico.Criar(ctx, application.ComandoCriar{
				PagadorID:           e.PagadorID,
				RecebedorID:         e.RecebedorID,
				ValorMaximoCentavos: e.ValorMaximoCentavos,
				Periodicidade:       domain.Periodicidade(e.Periodicidade),
				IntervaloDias:       e.IntervaloDias,
				Vigencia:            domain.Vigencia{Inicio: e.Inicio, Fim: e.Fim},
			})
			if err != nil {
				t.Fatalf("Criar: %v", err)
			}
			id := consentimento.ID()
			if _, err := c.servico.Confirmar(ctx, id); err != nil {
				t.Fatalf("Confirmar: %v", err)
			}
			c.relogio.agora = e.Inicio
			if err := c.servico.AutorizarDebito(ctx, id, e.ValorMaximoCentavos); err != nil {
				t.Errorf("débito do valor máximo no início da vigência: %v", err)
			}
			if err := c.servico.AutorizarDebito(ctx, id, e.ValorMaximoCentavos+1); !errors.Is(err, domain.ErrValorAcimaDoLimite) {
				t.Errorf("débito acima do máximo = %v, quer ErrValorAcimaDoLimite", err)
			}
			c.relogio.agora = e.Fim
			if _, err := c.servico.Expirar(ctx, id); err != nil {
				t.Fatalf("Expirar: %v", err)
			}
			if err := c.servico.AutorizarDebito(ctx, id, valorFicticio); !errors.Is(err, domain.ErrConsentimentoExpirado) {
				t.Errorf("débito após expirar = %v", err)
			}
		})
	}
}

type repositorioEspiao struct {
	application.Repositorio
	salvos     int
	erroSalvar error
}

func (r *repositorioEspiao) Salvar(ctx context.Context, consentimento *domain.Consentimento) error {
	if r.erroSalvar != nil {
		return r.erroSalvar
	}
	r.salvos++
	return r.Repositorio.Salvar(ctx, consentimento)
}
