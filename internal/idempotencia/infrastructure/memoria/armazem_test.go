package memoria

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/domain"
)

const chave = "consentimento-ficticio-001:2027-02-28:1"

type relogio struct{ agora time.Time }

func (r *relogio) Agora() time.Time { return r.agora }

func novoArmazem(t *testing.T) (*Armazem[string], *relogio) {
	t.Helper()
	r := &relogio{agora: time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)}
	armazem, err := NovoArmazem[string](7*24*time.Hour, r.Agora)
	if err != nil {
		t.Fatalf("NovoArmazem: %v", err)
	}
	return armazem, r
}

func impressao(valor string) domain.Impressao {
	return domain.Impressao{"pagadorId": "pagador-ficticio-001", "valorCentavos": valor}
}

func TestTTLObrigatorio(t *testing.T) {
	for _, ttl := range []time.Duration{0, -time.Second} {
		if _, err := NovoArmazem[string](ttl, time.Now); !errors.Is(err, ErrTTLInvalido) {
			t.Errorf("TTL %s: erro = %v", ttl, err)
		}
	}
}

func TestReservarConcluirEReusar(t *testing.T) {
	armazem, _ := novoArmazem(t)

	_, reusada, err := armazem.Reservar(chave, impressao("12990"))
	if err != nil || reusada {
		t.Fatalf("primeira reserva = %v, %v", reusada, err)
	}
	if _, _, err := armazem.Reservar(chave, impressao("12990")); !errors.Is(err, domain.ErrRequisicaoEmAndamento) {
		t.Errorf("repetida em andamento = %v", err)
	}
	if _, _, err := armazem.Consultar(chave); !errors.Is(err, domain.ErrRequisicaoEmAndamento) {
		t.Errorf("consulta em andamento = %v", err)
	}

	armazem.Concluir(chave, "transacao-ficticia-1")

	resposta, reusada, err := armazem.Reservar(chave, impressao("12990"))
	if err != nil || !reusada || resposta != "transacao-ficticia-1" {
		t.Errorf("repetida concluída = %q, %v, %v", resposta, reusada, err)
	}
	resposta, encontrada, err := armazem.Consultar(chave)
	if err != nil || !encontrada || resposta != "transacao-ficticia-1" {
		t.Errorf("consulta = %q, %v, %v", resposta, encontrada, err)
	}
}

func TestMesmaChaveComValorDiferenteEhConflito(t *testing.T) {
	armazem, _ := novoArmazem(t)
	_, _, _ = armazem.Reservar(chave, impressao("12990"))
	armazem.Concluir(chave, "transacao-ficticia-1")

	_, _, err := armazem.Reservar(chave, impressao("99999"))

	var conflito *domain.ErroConflito
	if !errors.As(err, &conflito) || conflito.Campo != "valorCentavos" {
		t.Fatalf("erro = %v, quer conflito em valorCentavos", err)
	}
	if resposta, _, _ := armazem.Consultar(chave); resposta != "transacao-ficticia-1" {
		t.Errorf("conflito alterou o registro original: %q", resposta)
	}
}

func TestImpressaoGuardadaEhCopia(t *testing.T) {
	armazem, _ := novoArmazem(t)
	original := impressao("12990")
	_, _, _ = armazem.Reservar(chave, original)
	armazem.Concluir(chave, "transacao-ficticia-1")

	original["valorCentavos"] = "1"

	if _, reusada, err := armazem.Reservar(chave, impressao("12990")); err != nil || !reusada {
		t.Errorf("alterar o mapa de quem chamou mudou o registro: %v, %v", reusada, err)
	}
}

func TestChaveVencidaEhTratadaComoNova(t *testing.T) {
	armazem, r := novoArmazem(t)
	_, _, _ = armazem.Reservar(chave, impressao("12990"))
	armazem.Concluir(chave, "transacao-ficticia-1")

	r.agora = r.agora.Add(7*24*time.Hour - time.Nanosecond)
	if _, reusada, _ := armazem.Reservar(chave, impressao("12990")); !reusada {
		t.Error("um instante antes do TTL a chave ainda deveria proteger")
	}

	r.agora = r.agora.Add(time.Nanosecond)
	if _, encontrada, err := armazem.Consultar(chave); encontrada || err != nil {
		t.Errorf("consulta de chave vencida = %v, %v", encontrada, err)
	}
	if _, reusada, err := armazem.Reservar(chave, impressao("99999")); reusada || err != nil {
		t.Errorf("chave vencida deveria ser nova, mesmo com outra impressão: %v, %v", reusada, err)
	}
}

func TestConsultarChaveInexistente(t *testing.T) {
	armazem, _ := novoArmazem(t)

	if _, encontrada, err := armazem.Consultar("consentimento-ficticio-404:2027-02-28:1"); encontrada || err != nil {
		t.Errorf("= %v, %v", encontrada, err)
	}
}

// Propriedade: de N reservas simultâneas da mesma chave, só uma recebe o
// direito de executar.
func TestReservasConcorrentes(t *testing.T) {
	armazem, _ := novoArmazem(t)
	var grupo sync.WaitGroup
	var mu sync.Mutex
	executores, emAndamento := 0, 0
	for range 50 {
		grupo.Go(func() {
			_, reusada, err := armazem.Reservar(chave, impressao("12990"))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil && !reusada:
				executores++
			case errors.Is(err, domain.ErrRequisicaoEmAndamento):
				emAndamento++
			}
		})
	}
	grupo.Wait()

	if executores != 1 || emAndamento != 49 {
		t.Errorf("%d executores e %d em andamento, quer 1 e 49", executores, emAndamento)
	}
}
